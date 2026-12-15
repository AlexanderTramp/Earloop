package desktop

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"earloop/internal/document"
	"earloop/internal/library"
	"earloop/internal/speech"
	"earloop/internal/study"
	"earloop/internal/tools"
	"github.com/egoist/mygo/ui"
)

func readerDocument(id, title string, texts []string) document.Document {
	d := document.Document{Title: title, FileHash: "file-" + id, BodyHash: "body-" + id}
	for i, text := range texts {
		d.Sentences = append(d.Sentences, document.Sentence{ID: fmt.Sprintf("s%d", i+1), Text: text})
	}
	return d
}

func readerApp(t *testing.T, title string, texts []string) (*app, string) {
	t.Helper()
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	a := &app{store: s, current: -1, bookmarks: map[string]bool{}, page: pageLibrary, dataDir: t.TempDir()}
	id, err := s.ImportDocument(readerDocument("doc", title, texts), "")
	if err != nil {
		t.Fatal(err)
	}
	if err = a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	return a, id
}

func readerParagraphs(n int) []string {
	var texts []string
	for i := 1; i <= n; i++ {
		texts = append(texts, fmt.Sprintf("Sentence %02d is a complete line for reading practice.", i))
	}
	return texts
}

func storedSentence(t *testing.T, a *app, id string) string {
	t.Helper()
	_, sentence, err := a.store.ReadDocument(id)
	if err != nil {
		t.Fatal(err)
	}
	return sentence
}

func TestDocumentReaderLeavesPlayerAndSessionAlone(t *testing.T) {
	a := studyApp(t)
	player := a.player
	itemID := a.item().Episode.ID
	segment := a.item().Session.SegmentID
	id, err := a.store.ImportDocument(readerDocument("doc", "A reading lesson", []string{
		"First sentence.", "Second sentence.",
	}), "")
	if err != nil {
		t.Fatal(err)
	}
	a.openDocument(id)
	if a.page != pageDocument || len(a.items) != 1 || a.item().Episode.ID != itemID ||
		a.item().Session.SegmentID != segment || a.player != player {
		t.Fatalf("opening a document changed playback: page=%d items=%d player=%v current=%d",
			a.page, len(a.items), a.player, a.current)
	}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if !tt.HasText("A reading lesson") || !tt.HasText("第 1 / 2 句") {
		t.Fatal("the document page did not show its title and progress")
	}
	if a.player != player {
		t.Fatal("rendering the document page replaced the player")
	}
}

func TestDocumentReaderDiscardsStaleOpenRequests(t *testing.T) {
	a, idA := readerApp(t, "Document A", []string{"First of A."})
	docB := readerDocument("doc-b", "Document B", []string{"First of B."})
	idB, err := a.store.ImportDocument(docB, "")
	if err != nil {
		t.Fatal(err)
	}
	if err = a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	a.openDocument(idA)
	if a.reader.id != idA || a.reader.request == 0 {
		t.Fatalf("first document did not open: %+v", a.reader)
	}
	requestA := a.reader.request
	a.openDocument(idB)
	requestB := a.reader.request
	if requestB == requestA || a.reader.id != idB {
		t.Fatalf("second open did not advance the request: %d -> %d", requestA, requestB)
	}
	// A delayed snapshot for the previous document is dropped.
	a.finishOpenDocument(idA, requestA, readerDocument("doc-a", "Document A", []string{"First of A."}), "", nil)
	if a.reader.id != idB || a.reader.doc.Title != "Document B" {
		t.Fatalf("stale document replaced the current one: %+v", a.reader)
	}
	// Leaving the page drops a snapshot that arrives afterwards.
	a.leaveDocument()
	a.finishOpenDocument(idB, requestB, docB, "", nil)
	if a.page != pageLibrary || a.reader.id != "" || len(a.reader.doc.Sentences) != 0 {
		t.Fatalf("stale document reopened after leaving the page: page=%d reader=%+v", a.page, a.reader)
	}
}

func TestDocumentReaderRestoresScrollClickAndKeyboard(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			texts := readerParagraphs(60)
			a, id := readerApp(t, "Sixty sentences", texts)
			if err := a.store.SaveReadingPosition(id, "s55"); err != nil {
				t.Fatal(err)
			}
			// Reopen after restarting the app with the same store.
			a.openDocument(id)
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.Frame()
			if a.page != pageDocument || a.reader.current != 54 || storedSentence(t, a, id) != "s55" {
				t.Fatalf("open restored current %d, want 54 at s55", a.reader.current)
			}
			if !tt.HasText("第 55 / 60 句") || !tt.Focused("文档正文") {
				t.Fatalf("progress or list focus missing: progress=%v focused=%v", tt.HasText("第 55 / 60 句"), tt.Focused("文档正文"))
			}
			rect, ok := tt.Find(texts[54])
			if !ok || rect.H <= 0 || rect.Y < 0 || rect.Y+rect.H > float32(size[1]) {
				t.Fatalf("saved sentence 55 is not in view after reopening: %+v, found=%v", rect, ok)
			}

			// Click another visible sentence: its position is saved at once.
			target := texts[53]
			if err := tt.Click(target); err != nil {
				t.Fatal(err)
			}
			if a.reader.current != 53 || storedSentence(t, a, id) != "s54" {
				t.Fatalf("click saved current %d, sentence %q", a.reader.current, storedSentence(t, a, id))
			}
			if !tt.HasText("第 54 / 60 句") {
				t.Fatal("progress did not follow the clicked sentence")
			}

			// Keyboard selection moves the choice and persists it.
			tt.Key(0, ui.KeyDown)
			if a.reader.current != 54 || storedSentence(t, a, id) != "s55" {
				t.Fatalf("keyboard saved current %d, sentence %q", a.reader.current, storedSentence(t, a, id))
			}
			tt.Key(0, ui.KeyEnd)
			if a.reader.current != 59 || storedSentence(t, a, id) != "s60" {
				t.Fatalf("End saved current %d, sentence %q", a.reader.current, storedSentence(t, a, id))
			}
			if !tt.HasText("第 60 / 60 句") {
				t.Fatal("progress did not follow the keyboard")
			}

			// Reopening jumps to the sentence saved last, without scrolling by hand.
			a.openDocument(id)
			tt = ui.NewTester(a.view, size[0], size[1])
			tt.Frame()
			last, ok := tt.Find(texts[59])
			if !ok || last.H <= 0 || last.Y < 0 || last.Y+last.H > float32(size[1]) {
				t.Fatalf("reopened document did not show sentence 60: %+v, found=%v", last, ok)
			}
			if !tt.HasText("第 60 / 60 句") {
				t.Fatal("reopened progress is wrong")
			}
		})
	}
}

func TestDocumentReaderWrapsLongSentencesAndKeepsControlsStable(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, dark := range []bool{false, true} {
			theme := "light"
			if dark {
				theme = "dark"
			}
			name := fmt.Sprintf("%dx%d-%s", size[0], size[1], theme)
			t.Run(name, func(t *testing.T) {
				long := strings.Repeat("A long sentence keeps every word readable and wraps at the reading column instead of being cut off. ", 4)
				texts := []string{"Short first sentence.", long, "Third sentence.", "Fourth sentence."}
				titleText := "Close reading with a deliberately long lesson title that stays inside the centred column"
				a, id := readerApp(t, titleText, texts)
				a.prefs.NarrationVoice = "edge"
				a.openDocument(id)
				tt := ui.NewTester(a.view, size[0], size[1])
				tt.SetDark(dark)
				tt.Frame()

				short, ok := tt.Find(texts[0])
				if !ok {
					t.Fatal("short sentence is not shown")
				}
				wrapped, ok := tt.Find(texts[1])
				if !ok || wrapped.H < short.H*1.5 || wrapped.W > formContentWidth {
					t.Fatalf("long sentence did not wrap inside the reading column: short=%+v long=%+v found=%v", short, wrapped, ok)
				}
				if wrapped.X < 0 || wrapped.X+wrapped.W > float32(size[0]) || wrapped.Y < 0 || wrapped.Y+wrapped.H > float32(size[1]) {
					t.Fatalf("long sentence leaves the window: %+v", wrapped)
				}
				back, ok := tt.AccessByRole(ui.RoleButton, "返回素材库")
				if !ok || back.Bounds.H != heightLarge || back.Bounds.Y < 0 {
					t.Fatalf("back button is missing or misaligned: %+v, found=%v", back, ok)
				}
				title, titleOK := tt.Find(titleText)
				progress, progressOK := tt.Find("第 1 / 4 句")
				columnRight := back.Bounds.X + formContentWidth
				if !titleOK || !progressOK || title.Y < 0 || progress.Y < 0 ||
					title.X != back.Bounds.X || progress.X != back.Bounds.X ||
					title.X+title.W > columnRight || progress.X+progress.W > columnRight ||
					title.X+title.W > float32(size[0]) || progress.X+progress.W > float32(size[0]) {
					t.Fatalf("header is missing, misaligned or outside the reading column: back=%+v title=%+v progress=%+v", back.Bounds, title, progress)
				}
				action := readerButton(t, tt, "生成朗读")
				if action.W != documentSpeechActionWidth || action.H != heightLarge ||
					action.X+action.W != back.Bounds.X+formContentWidth || action.X < title.X+title.W {
					t.Fatalf("title action is misaligned: action=%+v title=%+v back=%+v", action, title, back.Bounds)
				}
				if !tt.Focused("文档正文") {
					t.Fatal("the reading list does not hold focus")
				}
				saveScreenshot(t, tt, "document-reader-"+theme, size)
				if err := tt.Click("生成朗读"); err != nil {
					t.Fatal(err)
				}
				if !tt.HasText("Microsoft Edge 在线朗读会将本文全文逐句发送到在线语音服务，并生成合成音。") {
					t.Fatal("confirmation dialog is not shown")
				}
				saveScreenshot(t, tt, "document-reader-confirm-"+theme, size)
				if err := tt.Click("取消生成朗读"); err != nil {
					t.Fatal(err)
				}

				// Choosing another sentence changes the reading state and progress,
				// while the header controls and text column stay where they were.
				if err := tt.Click(texts[2]); err != nil {
					t.Fatal(err)
				}
				if a.reader.current != 2 || storedSentence(t, a, id) != "s3" {
					t.Fatalf("click did not choose sentence 3: current=%d saved=%q", a.reader.current, storedSentence(t, a, id))
				}
				backAfter, afterOK := tt.AccessByRole(ui.RoleButton, "返回素材库")
				titleAfter, _ := tt.Find(titleText)
				columnAfter, _ := tt.Find(texts[1])
				if !afterOK || backAfter.Bounds != back.Bounds || titleAfter != title || columnAfter != wrapped {
					t.Fatalf("controls moved after selection: back %+v -> %+v, title %+v -> %+v, text %+v -> %+v",
						back.Bounds, backAfter.Bounds, title, titleAfter, wrapped, columnAfter)
				}
				if !tt.HasText("第 3 / 4 句") || !tt.Focused("文档正文") {
					t.Fatal("progress or focus was lost after selection")
				}
				if err := tt.Click("返回素材库"); err != nil || a.page != pageLibrary {
					t.Fatalf("back to library failed: %v, page=%d", err, a.page)
				}
			})
		}
	}
}

func readerButton(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok {
		t.Fatalf("button %q is missing", name)
	}
	return info.Bounds
}

func readerLongWAV(seconds int) []byte {
	var wav bytes.Buffer
	data := seconds * 16000
	wav.WriteString("RIFF")
	binary.Write(&wav, binary.LittleEndian, uint32(36+data))
	wav.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(8000), uint32(16000), uint16(2), uint16(16)} {
		binary.Write(&wav, binary.LittleEndian, v)
	}
	wav.WriteString("data")
	binary.Write(&wav, binary.LittleEndian, uint32(data))
	wav.Write(make([]byte, data))
	return wav.Bytes()
}

func readerFakeNarration(dir, id string, d document.Document) study.Episode {
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, id+".wav"), readerLongWAV(5), 0o600)
	segments := make([]study.Segment, len(d.Sentences))
	for i, s := range d.Sentences {
		segments[i] = study.Segment{ID: s.ID, Start: float64(i), End: float64(i + 1), Text: s.Text}
	}
	return study.Episode{
		ID: id, Title: d.Title, MediaPath: filepath.Join(dir, id+".wav"),
		Source: "文档 · 合成朗读", TranscriptVersion: "doc-" + id, Segments: segments,
	}
}

func TestDocumentReaderSpeechConfirmRetryAndPlay(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a, id := readerApp(t, "Speech lesson", []string{"A single sentence for narration."})
			a.prefs = defaultPreferences
			a.prefs.AutoTranslate = false
			a.prefs.NarrationVoice = "edge"
			calls := 0
			fail := true
			a.narration.narrate = func(_ context.Context, dir, id string, d document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
				calls++
				if fail {
					progress(0, len(d.Sentences))
					return study.Episode{}, errors.New("service unavailable")
				}
				progress(len(d.Sentences), len(d.Sentences))
				return readerFakeNarration(dir, id, d), nil
			}
			a.openDocument(id)
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.Frame()

			generate := readerButton(t, tt, "生成朗读")
			if generate.W != documentSpeechActionWidth || generate.H != heightLarge || !tt.HasText("合成音") {
				t.Fatalf("generate action is not stable: %+v, synthetic label=%v", generate, tt.HasText("合成音"))
			}
			back, _ := tt.AccessByRole(ui.RoleButton, "返回素材库")
			if generate.X+generate.W != back.Bounds.X+formContentWidth {
				t.Fatalf("action is not aligned with the reading column: action=%+v back=%+v", generate, back.Bounds)
			}

			// Opening the confirmation sends nothing; cancel sends nothing either.
			if err := tt.Click("生成朗读"); err != nil {
				t.Fatal(err)
			}
			if calls != 0 || !a.reader.speech.confirm ||
				!tt.HasText("Microsoft Edge 在线朗读会将本文全文逐句发送到在线语音服务，并生成合成音。") {
				t.Fatalf("confirmation did not wait for consent: calls=%d confirm=%v", calls, a.reader.speech.confirm)
			}
			confirm := readerButton(t, tt, "确认生成朗读")
			cancel := readerButton(t, tt, "取消生成朗读")
			if confirm.H != heightLarge || cancel.H != heightLarge {
				t.Fatalf("confirmation buttons have unstable height: confirm=%+v cancel=%+v", confirm, cancel)
			}
			if err := tt.Click("取消生成朗读"); err != nil {
				t.Fatal(err)
			}
			if calls != 0 || a.reader.speech.confirm || len(a.items) != 0 {
				t.Fatalf("cancel sent or kept a request: calls=%d speech=%+v items=%d", calls, a.reader.speech, len(a.items))
			}

			// Confirming starts the request; a failure offers retry at the same width.
			if err := tt.Click("生成朗读"); err != nil {
				t.Fatal(err)
			}
			if err := tt.Click("确认生成朗读"); err != nil {
				t.Fatal(err)
			}
			_, _, running, failure := a.narrationStatus(id)
			if calls != 1 || running || !strings.Contains(failure, "service unavailable") {
				t.Fatalf("failure state is wrong: calls=%d running=%v failure=%q", calls, running, failure)
			}
			retry := readerButton(t, tt, "重试生成朗读")
			choose := readerButton(t, tt, "更换朗读音色")
			if retry.H != heightLarge || choose.H != heightLarge || retry.Y != choose.Y ||
				choose.X+choose.W-retry.X != documentSpeechActionWidth || !tt.HasText("生成失败") || len(a.items) != 0 {
				t.Fatalf("failure actions are not aligned: retry=%+v choose=%+v items=%d", retry, choose, len(a.items))
			}

			// Retry succeeds and creates one item with the document ID.
			fail = false
			if err := tt.Click("重试生成朗读"); err != nil {
				t.Fatal(err)
			}
			if calls != 2 || len(a.items) != 1 || a.items[0].Episode.ID != id {
				t.Fatalf("retry did not store the narration: calls=%d items=%+v", calls, a.items)
			}
			item := a.items[0]
			if item.Episode.Title != "Speech lesson" ||
				len(item.Episode.Segments) != 1 || item.Episode.Segments[0].Text != "A single sentence for narration." {
				t.Fatalf("narration episode is wrong: %+v", item.Episode)
			}
			if _, err := os.Stat(item.Episode.MediaPath); err != nil {
				t.Fatalf("narration audio is missing: %v", err)
			}
			play := readerButton(t, tt, "播放朗读")
			if play.W != generate.W || play.H != heightLarge || !tt.HasText("合成音") {
				t.Fatalf("play action is not stable: %+v vs %+v", play, generate)
			}

			// Playing opens the narration episode on the study page.
			if err := tt.Click("播放朗读"); err != nil {
				t.Fatal(err)
			}
			if a.page != pageStudy || a.current != 0 || a.item() == nil || a.item().Episode.ID != id {
				t.Fatalf("play did not open the narration: page=%d current=%d item=%+v", a.page, a.current, a.item())
			}
			if a.err != "" {
				t.Fatalf("playing the narration reported an error: %q", a.err)
			}
			if a.player == nil || !a.player.Playing() || a.playWhenReady {
				t.Fatalf("playing the narration did not start playback: player=%v playing=%v ready=%v", a.player, a.player != nil && a.player.Playing(), a.playWhenReady)
			}
			if a.item().Session.Rate != narrationPlaybackRate {
				t.Fatalf("narration playback rate = %v, want %v", a.item().Session.Rate, narrationPlaybackRate)
			}
		})
	}
}

func TestDocumentReaderSpeechProgressCancelAndLeaveContinues(t *testing.T) {
	a, id := readerApp(t, "Cancel lesson", []string{"First line.", "Second line.", "Third line."})
	a.openDocument(id)
	doc := a.reader.doc
	canceled := false
	a.narration.entries = map[string]*narrationEntry{id: {doc: doc, title: doc.Title, total: 3, request: 1}}
	a.narration.order = []string{id}
	a.narration.entries[id].done = 1
	a.narration.running, a.narration.active, a.narration.activeRequest = true, id, 1
	a.narration.cancel = func() { canceled = true }
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()

	cancel := readerButton(t, tt, "取消生成朗读")
	if cancel.W != documentSpeechActionWidth || !tt.HasText("正在生成 1 / 3") {
		t.Fatalf("progress state is wrong: cancel=%+v status=%v", cancel, tt.HasText("正在生成 1 / 3"))
	}
	longStatus := "正在准备本地朗读模型与音色，请稍候片刻"
	a.narration.entries[id].status = longStatus
	tt.Frame()
	if r, ok := tt.Find(longStatus); !ok || r.W > documentSpeechActionWidth {
		t.Fatalf("long status was not clipped to the action width: %+v found=%v", r, ok)
	}
	if info, ok := tt.Access(longStatus); !ok || info.Description != longStatus {
		t.Fatalf("long status lost its tooltip: %+v found=%v", info, ok)
	}
	// Leaving the reader leaves the narration running in the background.
	if err := tt.Click("返回素材库"); err != nil {
		t.Fatal(err)
	}
	if canceled || a.page != pageLibrary {
		t.Fatalf("leaving stopped the narration: canceled=%v page=%d", canceled, a.page)
	}
	if _, _, running, failure := a.narrationStatus(id); !running || failure != "" {
		t.Fatalf("narration did not continue after leaving: running=%v failure=%q", running, failure)
	}
	a.openDocument(id)
	tt = ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if err := tt.Click("取消生成朗读"); err != nil {
		t.Fatal(err)
	}
	if !canceled || !tt.HasText("生成朗读") || len(a.items) != 0 {
		t.Fatalf("cancel did not return to the idle action: canceled=%v items=%d", canceled, len(a.items))
	}
	if _, _, running, failure := a.narrationStatus(id); running || failure != "" {
		t.Fatalf("cancelled narration still reported: running=%v failure=%q", running, failure)
	}
}

func readerInstallNarration(t *testing.T, a *app, ep study.Episode, session study.Session) {
	t.Helper()
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveSession(ep.ID, session); err != nil {
		t.Fatal(err)
	}
	items, err := a.store.List()
	if err != nil {
		t.Fatal(err)
	}
	currentID := ""
	if current := a.item(); current != nil {
		currentID = current.Episode.ID
	}
	a.current = -1
	a.items = items
	for i := range items {
		if items[i].Episode.ID == currentID {
			a.current = i
			break
		}
	}
	a.lastPersisted = ""
}

func TestDocumentReaderSpeechPlayLocatesSelectedSentenceFirst(t *testing.T) {
	a, id := readerApp(t, "First play", []string{"First line.", "Second line.", "Third line."})
	a.prefs = defaultPreferences
	a.prefs.AutoTranslate = false
	a.openDocument(id)
	doc := a.reader.doc
	otherMedia := filepath.Join(a.dataDir, "media", "other.wav")
	if err := os.MkdirAll(filepath.Dir(otherMedia), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(otherMedia, testWAV(), 0o600); err != nil {
		t.Fatal(err)
	}
	other := study.Episode{
		ID: "other", Title: "Other material", MediaPath: otherMedia, TranscriptVersion: "other-v1",
		Segments: []study.Segment{{ID: "o1", Start: 0, End: 1, Text: "Other."}},
	}
	if err := a.store.SaveEpisode(other); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveSession(other.ID, initialSession(other)); err != nil {
		t.Fatal(err)
	}
	ep := readerFakeNarration(filepath.Join(a.dataDir, "media"), id, doc)
	readerInstallNarration(t, a, ep, initialSession(ep))

	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if err := tt.Click(doc.Sentences[1].Text); err != nil {
		t.Fatal(err)
	}
	if a.reader.current != 1 {
		t.Fatalf("reading selection = %d, want 1", a.reader.current)
	}
	if err := tt.Click("播放朗读"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageStudy || a.item() == nil || a.item().Episode.ID != id {
		t.Fatalf("play selected the wrong material: page=%d item=%+v", a.page, a.item())
	}
	if a.segment().ID != "s2" || a.item().Session.SegmentID != "s2" || a.item().Session.Position != 1 {
		t.Fatalf("first play did not locate selected sentence: segment=%q session=%+v", a.segment().ID, a.item().Session)
	}
	if a.player == nil || !a.player.Playing() || a.playWhenReady {
		t.Fatalf("first play did not start playback: player=%v ready=%v", a.player, a.playWhenReady)
	}
}

func TestDocumentReaderSpeechPlayKeepsExistingSession(t *testing.T) {
	a, id := readerApp(t, "Resume narration", []string{"First line.", "Second line.", "Third line."})
	a.prefs = defaultPreferences
	a.prefs.AutoTranslate = false
	a.openDocument(id)
	doc := a.reader.doc
	ep := readerFakeNarration(filepath.Join(a.dataDir, "media"), id, doc)
	session := study.Session{
		SegmentID: "s2", Position: 1.25, Mode: study.Watch, Rate: 1, Opened: true,
		Drafts: map[string]string{"s2": "kept draft"},
	}
	readerInstallNarration(t, a, ep, session)

	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if err := tt.Click(doc.Sentences[2].Text); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("播放朗读"); err != nil {
		t.Fatal(err)
	}
	item := a.item()
	if a.page != pageStudy || item == nil || item.Episode.ID != id {
		t.Fatalf("play did not open the narration: page=%d item=%+v", a.page, item)
	}
	if item.Session.SegmentID != "s2" || item.Session.Position != 1.25 ||
		item.Session.Drafts["s2"] != "kept draft" || a.answer != "kept draft" || a.segment().ID != "s2" {
		t.Fatalf("existing session or draft was changed: session=%+v answer=%q segment=%q", item.Session, a.answer, a.segment().ID)
	}
	if a.player == nil || !a.player.Playing() || a.playWhenReady {
		t.Fatalf("resumed narration did not start playing: player=%v ready=%v", a.player, a.playWhenReady)
	}
}

func TestDocumentReaderSpeechMissingFileDoesNotPlay(t *testing.T) {
	a, id := readerApp(t, "Missing audio", []string{"Only line."})
	a.prefs = defaultPreferences
	a.prefs.AutoTranslate = false
	a.openDocument(id)
	doc := a.reader.doc
	ep := readerFakeNarration(filepath.Join(a.dataDir, "media"), id, doc)
	readerInstallNarration(t, a, ep, initialSession(ep))
	if err := os.Remove(ep.MediaPath); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if err := tt.Click("播放朗读"); err != nil {
		t.Fatal(err)
	}
	if a.player != nil || a.playWhenReady || a.media != mediaMissing {
		t.Fatalf("missing audio must not play: player=%v ready=%v media=%d", a.player, a.playWhenReady, a.media)
	}
	if a.item() == nil || a.item().Episode.ID != id {
		t.Fatalf("missing audio selected another material: %+v", a.item())
	}
}

func TestDocumentReaderSpeechRateLimitedHintAndRetry(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, dark := range []bool{false, true} {
			theme := "light"
			if dark {
				theme = "dark"
			}
			t.Run(fmt.Sprintf("%dx%d-%s", size[0], size[1], theme), func(t *testing.T) {
				a, id := readerApp(t, "Limited lesson", []string{"One sentence for the limited lesson."})
				a.prefs = defaultPreferences
				a.prefs.AutoTranslate = false
				a.prefs.NarrationVoice = "edge"
				calls := 0
				a.narration.narrate = func(_ context.Context, dir, id string, d document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
					calls++
					if calls == 1 {
						progress(0, len(d.Sentences))
						return study.Episode{}, speech.ErrEdgeRateLimited
					}
					return readerFakeNarration(dir, id, d), nil
				}
				a.openDocument(id)
				tt := ui.NewTester(a.view, size[0], size[1])
				tt.SetDark(dark)
				tt.Frame()

				generate := readerButton(t, tt, "生成朗读")
				if err := tt.Click("生成朗读"); err != nil {
					t.Fatal(err)
				}
				if err := tt.Click("确认生成朗读"); err != nil {
					t.Fatal(err)
				}
				retry := readerButton(t, tt, "重试生成朗读")
				choose := readerButton(t, tt, "更换朗读音色")
				if retry.H != heightLarge || choose.H != heightLarge || retry.Y != choose.Y ||
					choose.X+choose.W-retry.X != documentSpeechActionWidth {
					t.Fatalf("failure actions changed size: retry=%+v choose=%+v", retry, choose)
				}
				if !tt.HasText("请求受限，稍后重试") || tt.HasText("生成失败") {
					t.Fatalf("rate-limited hint is wrong: %v", tt.Texts())
				}
				info, ok := tt.Access("请求受限，稍后重试")
				if !ok || info.Description != speech.ErrEdgeRateLimited.Error() {
					t.Fatalf("rate-limited tooltip lost the failure: %+v found=%v", info, ok)
				}
				saveScreenshot(t, tt, "document-reader-limited-"+theme, size)

				if err := tt.Click("重试生成朗读"); err != nil {
					t.Fatal(err)
				}
				if calls != 2 || tt.HasText("请求受限，稍后重试") || tt.HasText("生成失败") {
					t.Fatalf("retry did not clear the rate-limited hint: calls=%d texts=%v", calls, tt.Texts())
				}
				play := readerButton(t, tt, "播放朗读")
				if play.W != generate.W || !tt.HasText("合成音") {
					t.Fatalf("retry did not restore the play action: %+v vs %+v", play, generate)
				}
			})
		}
	}
}

func TestDocumentReaderSpeechOfflineConfirmShowsKokoroAndEdgeDisclosure(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, dark := range []bool{false, true} {
			theme := "light"
			if dark {
				theme = "dark"
			}
			t.Run(fmt.Sprintf("%dx%d-%s", size[0], size[1], theme), func(t *testing.T) {
				a, id := readerApp(t, "Offline lesson", []string{"One sentence for offline reading."})
				a.prefs = defaultPreferences
				a.prefs.AutoTranslate = false
				calls := 0
				a.narration.narrate = func(_ context.Context, dir, id string, d document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
					calls++
					return readerFakeNarration(dir, id, d), nil
				}
				a.openDocument(id)
				tt := ui.NewTester(a.view, size[0], size[1])
				tt.SetDark(dark)
				tt.Frame()

				if err := tt.Click("生成朗读"); err != nil {
					t.Fatal(err)
				}
				offlineLabels := 0
				for _, text := range tt.Texts() {
					if strings.Contains(text, "离线") {
						offlineLabels++
					}
				}
				if calls != 0 || !a.reader.speech.confirm || offlineLabels != 1 ||
					tt.HasText("Microsoft Edge 在线朗读会将本文全文逐句发送到在线语音服务，并生成合成音。") {
					t.Fatalf("offline confirmation is wrong: calls=%d offlineLabels=%d texts=%v", calls, offlineLabels, tt.Texts())
				}
				if _, ok := tt.AccessByRole(ui.RoleMenuButton, "朗读音色"); !ok {
					t.Fatal("confirmation does not reuse the voice menu")
				}
				saveScreenshot(t, tt, "document-reader-confirm-offline-"+theme, size)

				// Switching to the online voice shows its disclosure before any request.
				if err := tt.Click("朗读音色"); err != nil {
					t.Fatal(err)
				}
				if err := tt.ChooseMenuItem(narrationVoiceLabel("edge")); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				offlineAfterSwitch := 0
				for _, text := range tt.Texts() {
					if strings.Contains(text, "离线") {
						offlineAfterSwitch++
					}
				}
				if a.prefs.NarrationVoice != "edge" || calls != 0 || offlineAfterSwitch != 0 ||
					!tt.HasText("Microsoft Edge 在线朗读会将本文全文逐句发送到在线语音服务，并生成合成音。") {
					t.Fatalf("edge disclosure did not replace offline status: voice=%q calls=%d offline=%d texts=%v", a.prefs.NarrationVoice, calls, offlineAfterSwitch, tt.Texts())
				}
				if err := tt.Click("取消生成朗读"); err != nil {
					t.Fatal(err)
				}
				if calls != 0 || a.reader.speech.confirm {
					t.Fatalf("cancelling sent a request: calls=%d confirm=%v", calls, a.reader.speech.confirm)
				}
			})
		}
	}
}

func TestDocumentReaderSpeechFailureChangeVoicePreservesLayoutAndRetry(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a, id := readerApp(t, "Failed speech lesson", []string{"First line for failure.", "Second line."})
			a.prefs = defaultPreferences
			a.prefs.AutoTranslate = false
			calls := 0
			a.narration.offline.ensureTool = func(_ context.Context, _ string, _ tools.Progress) (string, error) {
				calls++
				return "", errors.New("service unavailable")
			}
			a.narration.narrate = func(_ context.Context, dir, id string, d document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
				calls++
				if calls <= 2 {
					return study.Episode{}, errors.New("service unavailable")
				}
				return readerFakeNarration(dir, id, d), nil
			}
			a.openDocument(id)
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.Frame()
			titleBefore, ok := tt.Find("Failed speech lesson")
			if !ok {
				t.Fatal("title is missing")
			}
			sentenceBefore, ok := tt.Find("First line for failure.")
			if !ok {
				t.Fatal("sentence is missing")
			}
			generate := readerButton(t, tt, "生成朗读")
			if err := tt.Click("生成朗读"); err != nil {
				t.Fatal(err)
			}
			if err := tt.Click("确认生成朗读"); err != nil {
				t.Fatal(err)
			}
			if calls != 1 || !tt.HasText("生成失败") {
				t.Fatalf("first failure was not shown: calls=%d texts=%v", calls, tt.Texts())
			}
			retry := readerButton(t, tt, "重试生成朗读")
			choose := readerButton(t, tt, "更换朗读音色")
			if retry.H != heightLarge || choose.H != heightLarge || retry.Y != choose.Y ||
				choose.X+choose.W-retry.X != documentSpeechActionWidth ||
				choose.X+choose.W != generate.X+generate.W {
				t.Fatalf("failure actions are not one stable row: generate=%+v retry=%+v choose=%+v", generate, retry, choose)
			}
			titleFailed, _ := tt.Find("Failed speech lesson")
			sentenceFailed, _ := tt.Find("First line for failure.")
			if titleFailed != titleBefore || sentenceFailed != sentenceBefore {
				t.Fatalf("failure moved the page: title %+v -> %+v, sentence %+v -> %+v",
					titleBefore, titleFailed, sentenceBefore, sentenceFailed)
			}

			// Choosing a voice opens the dialog without dropping the failed task.
			if err := tt.Click("更换朗读音色"); err != nil {
				t.Fatal(err)
			}
			if !a.reader.speech.confirm {
				t.Fatal("choose did not open the confirmation")
			}
			if _, _, running, failure := a.narrationStatus(id); running || failure == "" {
				t.Fatalf("choose cleared the failed task: running=%v failure=%q", running, failure)
			}
			if err := tt.Click("朗读音色"); err != nil {
				t.Fatal(err)
			}
			if err := tt.ChooseMenuItem(narrationVoiceLabel("edge")); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.prefs.NarrationVoice != "edge" || calls != 1 ||
				!tt.HasText("Microsoft Edge 在线朗读会将本文全文逐句发送到在线语音服务，并生成合成音。") {
				t.Fatalf("edge choice was not disclosed before confirming: voice=%q calls=%d", a.prefs.NarrationVoice, calls)
			}

			// Cancelling keeps the failed task and its direct retry unchanged.
			if err := tt.Click("取消生成朗读"); err != nil {
				t.Fatal(err)
			}
			if a.reader.speech.confirm || calls != 1 {
				t.Fatalf("cancel did not close the dialog cleanly: confirm=%v calls=%d", a.reader.speech.confirm, calls)
			}
			if _, _, running, failure := a.narrationStatus(id); running || failure != "service unavailable" {
				t.Fatalf("cancel lost the failed task: running=%v failure=%q", running, failure)
			}
			if got := readerButton(t, tt, "重试生成朗读"); got != retry {
				t.Fatalf("retry moved after cancel: %+v -> %+v", retry, got)
			}
			if got := readerButton(t, tt, "更换朗读音色"); got != choose {
				t.Fatalf("choose moved after cancel: %+v -> %+v", choose, got)
			}
			titleAfterCancel, _ := tt.Find("Failed speech lesson")
			sentenceAfterCancel, _ := tt.Find("First line for failure.")
			if titleAfterCancel != titleBefore || sentenceAfterCancel != sentenceBefore {
				t.Fatalf("cancel moved the page: title %+v -> %+v, sentence %+v -> %+v",
					titleBefore, titleAfterCancel, sentenceBefore, sentenceAfterCancel)
			}

			// Direct retry keeps the failed task's original flow.
			if err := tt.Click("重试生成朗读"); err != nil {
				t.Fatal(err)
			}
			if calls != 2 {
				t.Fatalf("direct retry calls = %d, want 2", calls)
			}
			if _, _, running, failure := a.narrationStatus(id); running || failure == "" {
				t.Fatalf("direct retry did not end in a failure: running=%v failure=%q", running, failure)
			}

			// A new choice can now switch to Edge and regenerate after confirming.
			if err := tt.Click("更换朗读音色"); err != nil {
				t.Fatal(err)
			}
			if !tt.HasText("Microsoft Edge 在线朗读会将本文全文逐句发送到在线语音服务，并生成合成音。") || calls != 2 {
				t.Fatalf("edge confirmation is wrong before regenerate: calls=%d", calls)
			}
			if err := tt.Click("确认生成朗读"); err != nil {
				t.Fatal(err)
			}
			if calls != 3 || len(a.items) != 1 || a.items[0].Episode.ID != id {
				t.Fatalf("changing voice did not regenerate: calls=%d items=%+v", calls, a.items)
			}
			if a.prefs.NarrationVoice != "edge" || a.reader.speech.confirm {
				t.Fatalf("regenerated state is wrong: voice=%q confirm=%v", a.prefs.NarrationVoice, a.reader.speech.confirm)
			}
		})
	}
}
