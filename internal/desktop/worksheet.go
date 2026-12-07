package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
	"earloop/internal/wordbook"
	"earloop/internal/worksheet"
	"github.com/egoist/mygo/ui"
)

// worksheetPictureSide is the longest side a gap picture is decoded at: it is
// shown small, and these are the pictures of a worksheet, not of a poster.
const worksheetPictureSide = 360

// worksheetState is the practice tab of the open episode: the worksheet of a
// BBC Learning English episode and what the learner has done in it. It
// belongs to one episode and is replaced when another is opened; everything
// here is touched on the UI thread only.
type worksheetState struct {
	episode  string
	sheet    *worksheet.Sheet
	progress worksheet.Progress
	// loading is set while the page and the PDF are being fetched; err is
	// why the last fetch gave no exercises. pdfURL is the original file, once
	// the episode page has said where it is.
	loading bool
	err     string
	pdfURL  string
	// pictures are the decoded gap pictures, typed the words being typed.
	pictures []*ui.Bitmap
	typed    []string
	// say are the replies being typed or spoken to the questions to answer
	// aloud; voice is the one being spoken; assessing and assessErr are where
	// the model's assessments are.
	say       []string
	voice     voiceAnswer
	assessing map[int]bool
	assessErr map[int]string
	// located caches the sentence each term is said in, for one version of the
	// transcript.
	located        map[int]int
	locatedVersion string
}

// worksheetOffered reports whether the open episode is one of the programmes
// whose worksheet is practised in the app.
func (a *app) worksheetOffered() bool {
	item := a.item()
	if item == nil || a.worksheet.episode != item.Episode.ID {
		return false
	}
	_, ok := worksheet.ShowOf(item.Episode.SourceURL)
	return ok
}

// worksheetLabel is the text of the practice tab: how much has been done
// once the worksheet is known.
func (a *app) worksheetLabel() string {
	w := &a.worksheet
	if w.sheet == nil {
		return "练习"
	}
	return fmt.Sprintf("练习  %d/%d", w.sheet.Done(w.progress), w.sheet.Total())
}

// openWorksheet starts the practice tab of an episode that was just opened:
// the worksheet kept from an earlier visit if it reads with the current
// reader, otherwise one fetched from BBC in the background.
func (a *app) openWorksheet(item *library.Item) {
	a.cancelVoiceAnswer()
	a.worksheet = worksheetState{episode: item.Episode.ID}
	if !a.worksheetOffered() {
		return
	}
	if saved, err := a.store.Worksheet(item.Episode.ID); err == nil && saved != "" {
		var sheet worksheet.Sheet
		if json.Unmarshal([]byte(saved), &sheet) == nil && sheet.Version == worksheet.Version && sheet.PageURL == item.Episode.SourceURL {
			a.useWorksheet(&sheet)
			return
		}
	}
	a.fetchWorksheet()
}

// useWorksheet makes a sheet the one shown, with the answers kept for it.
func (a *app) useWorksheet(sheet *worksheet.Sheet) {
	w := &a.worksheet
	w.sheet, w.err, w.pdfURL = sheet, "", sheet.PDFURL
	w.typed = make([]string, len(sheet.Gaps))
	w.pictures = make([]*ui.Bitmap, len(sheet.Gaps))
	for i, gap := range sheet.Gaps {
		if bmp, err := ui.DecodeBitmapScaled(gap.Picture, worksheetPictureSide); err == nil {
			w.pictures[i] = bmp
		}
	}
	w.say = make([]string, 0)
	if sheet.Speak != nil {
		w.say = make([]string, len(sheet.Speak.Questions))
	}
	w.progress = worksheet.Progress{}
	if saved, err := a.store.WorksheetProgress(w.episode); err == nil && saved != "" {
		if json.Unmarshal([]byte(saved), &w.progress) != nil {
			w.progress = worksheet.Progress{}
		}
	}
	for i, typed := range w.progress.Gaps {
		if i >= 0 && i < len(w.typed) {
			w.typed[i] = typed
		}
	}
	for i, text := range w.progress.Say {
		if i >= 0 && i < len(w.say) {
			w.say[i] = text
		}
	}
}

// fetchWorksheet reads the worksheet of the open episode from BBC. A result
// that arrives after another episode was opened is dropped.
func (a *app) fetchWorksheet() {
	item := a.item()
	if item == nil || a.worksheet.loading {
		return
	}
	id, pageURL := item.Episode.ID, item.Episode.SourceURL
	a.worksheet.loading, a.worksheet.err = true, ""
	var sheet *worksheet.Sheet
	var err error
	a.background(func() {
		sheet, err = worksheet.Fetch(context.Background(), a.worksheetFile, pageURL)
	}, func() {
		if a.worksheet.episode != id {
			return
		}
		w := &a.worksheet
		w.loading = false
		if sheet != nil {
			w.pdfURL = sheet.PDFURL
		}
		if err != nil {
			w.err = err.Error()
			recordError(a.dataDir, "读取 BBC 练习失败："+err.Error())
			return
		}
		a.useWorksheet(sheet)
		if encoded, err := json.Marshal(sheet); err == nil {
			err = a.store.SaveWorksheet(id, string(encoded))
			if err != nil {
				a.reportError("练习未保存：" + err.Error())
			}
		}
	})
}

// worksheetFile downloads a page or a PDF for the worksheet; tests replace
// worksheetGet.
func (a *app) worksheetFile(ctx context.Context, url string) ([]byte, error) {
	if a.worksheetGet != nil {
		return a.worksheetGet(ctx, url)
	}
	if a.resolver.HTTP == nil {
		return nil, errors.New("没有可用的网络连接")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return source.DownloadText(ctx, a.resolver.HTTP, url)
}

// saveWorksheetProgress keeps what has been done, after each answer.
func (a *app) saveWorksheetProgress() {
	w := &a.worksheet
	encoded, err := json.Marshal(w.progress)
	if err == nil {
		err = a.store.SaveWorksheetProgress(w.episode, string(encoded))
	}
	if err != nil {
		a.reportError("练习进度未保存：" + err.Error())
	}
}

// resetWorksheet forgets the answers and starts the worksheet again.
func (a *app) resetWorksheet() {
	w := &a.worksheet
	w.progress.Reset()
	for i := range w.typed {
		w.typed[i] = ""
	}
	for i := range w.say {
		w.say[i] = ""
	}
	a.cancelVoiceAnswer()
	w.assessErr = nil
	a.saveWorksheetProgress()
}

// termSentence is the sentence of the episode a term is said in, or -1 when
// it is not found with confidence.
func (a *app) termSentence(term int) int {
	w, item := &a.worksheet, a.item()
	if w.sheet == nil || item == nil {
		return -1
	}
	if w.located == nil || w.locatedVersion != item.Episode.TranscriptVersion {
		w.located, w.locatedVersion = map[int]int{}, item.Episode.TranscriptVersion
	}
	if i, ok := w.located[term]; ok {
		return i
	}
	texts := make([]string, len(item.Episode.Segments))
	for i, s := range item.Episode.Segments {
		texts[i] = s.Text
	}
	i := worksheet.Locate(w.sheet.Terms[term].Phrase, texts)
	w.located[term] = i
	return i
}

// playTermSentence plays the sentence a term is said in, and stops after it.
func (a *app) playTermSentence(sentence int) {
	a.seek(sentence, true)
	a.stopAfterCaption = true
}

// termSaved reports whether a term is in the word book.
func (a *app) termSaved(term worksheet.Term) bool {
	_, ok := a.words().Words[term.ID()]
	return ok
}

// saveTerm puts a term in the word book with the sentence it is said in,
// when that is known.
func (a *app) saveTerm(index int) {
	w, item := &a.worksheet, a.item()
	term := w.sheet.Terms[index]
	word := wordbook.Word{ID: term.ID(), Word: term.ID(), Context: term.Meaning}
	if item != nil {
		word.EpisodeID, word.EpisodeTitle = item.Episode.ID, item.Episode.Title
		if i := a.termSentence(index); i >= 0 {
			seg := item.Episode.Segments[i]
			word.Sentence, word.SentenceZh, word.Start, word.End = seg.Text, seg.Translation, seg.Start, seg.End
		}
	}
	a.words().Save(word, time.Now())
	a.saveWords()
}

// listenFromStart plays the episode from its first sentence, for the
// question the programme opens with.
func (a *app) listenFromStart() {
	if item := a.item(); item != nil && len(item.Episode.Segments) > 0 {
		a.seek(0, true)
	}
}
