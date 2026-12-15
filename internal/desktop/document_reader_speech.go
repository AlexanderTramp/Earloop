package desktop

import (
	"fmt"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// documentSpeechActionWidth keeps the reading page's narration action the same
// width in every state, so the title column and list never move.
const documentSpeechActionWidth float32 = 132

// documentSpeechState is only the reading page's confirmation dialog state.
// The narration itself lives in a.narration and continues while the page is
// left.
type documentSpeechState struct {
	confirm bool
}

func (a *app) documentSpeechEpisodeIndex(id string) int {
	if id == "" {
		return -1
	}
	for i := range a.items {
		if a.items[i].Episode.ID == id {
			return i
		}
	}
	return -1
}

// documentSpeechFreshSession reports whether the narration episode has not
// been practised yet, so the first click can start at the selected reading
// sentence while an existing session keeps its progress and drafts.
func documentSpeechFreshSession(s study.Session, ep study.Episode) bool {
	if s.Opened || len(s.Drafts) > 0 || len(s.FillAttempts) > 0 || len(s.WordAttempts) > 0 ||
		s.Rounds > 0 || s.Finishes > 0 || s.Round != nil || s.Loop {
		return false
	}
	if s.Mode != "" && s.Mode != study.Watch {
		return false
	}
	if s.Rate != 0 && s.Rate != 1 {
		return false
	}
	if len(ep.Segments) == 0 {
		return true
	}
	first := ep.Segments[0]
	if s.SegmentID != "" && s.SegmentID != first.ID {
		return false
	}
	return s.Position <= first.Start+1e-6
}

// playDocumentSpeech opens the generated narration as an episode and starts
// playback. The first time it locates the sentence selected in the reader by
// its stable ID; an existing practice session keeps its place and drafts.
func (a *app) playDocumentSpeech() {
	r := &a.reader
	index := a.documentSpeechEpisodeIndex(r.id)
	if index < 0 || index >= len(a.items) {
		return
	}
	id := r.id
	episode := a.items[index].Episode
	fresh := documentSpeechFreshSession(a.items[index].Session, episode)
	targetID := ""
	if r.current >= 0 && r.current < len(r.doc.Sentences) {
		targetID = r.doc.Sentences[r.current].ID
	}
	segment := -1
	if fresh && targetID != "" {
		for i := range episode.Segments {
			if episode.Segments[i].ID == targetID {
				segment = i
				break
			}
		}
	}
	a.selectEpisode(index)
	if a.current != index || a.item() == nil || a.item().Episode.ID != id {
		return
	}
	a.showStudy()
	if a.media != mediaUsable || a.player == nil {
		a.playWhenReady = false
		return
	}
	if fresh && segment >= 0 {
		a.seek(segment, true)
		return
	}
	a.playWhenReady = true
}

// documentSpeechAction is the one narration action in the title area. Its
// states share one width: generate, generating with cancel, retry, and play
// the generated synthetic narration.
func (a *app) documentSpeechAction(c *ui.Context) {
	r := &a.reader
	column := func(body func()) {
		ui.Column(c.Key("document-speech")).Width(documentSpeechActionWidth).Shrink(0).AlignItems(ui.End).Gap(space1).Children(body)
	}
	if a.documentSpeechEpisodeIndex(r.id) >= 0 {
		column(func() {
			button(c, "document-speech-play", "播放朗读", "play", secondaryButton).
				Width(documentSpeechActionWidth).Height(heightLarge).OnClick(a.playDocumentSpeech)
			caption(c, "合成音").SingleLine().TextAlign(ui.End)
		})
		return
	}
	done, total, running, failure := a.narrationStatus(r.id)
	switch {
	case running:
		column(func() {
			button(c, "document-speech-cancel", "取消", "", secondaryButton).
				Width(documentSpeechActionWidth).Height(heightLarge).Label("取消生成朗读").OnClick(func() { a.cancelNarration(r.id) })
			caption(c, fmt.Sprintf("正在生成 %d / %d", done, total)).SingleLine().TextAlign(ui.End)
		})
	case failure != "":
		column(func() {
			button(c, "document-speech-retry", "重试", "refresh", secondaryButton).
				Width(documentSpeechActionWidth).Height(heightLarge).Label("重试生成朗读").OnClick(func() { a.retryNarration(r.id) })
			text := "生成失败"
			if entry := a.narration.entries[r.id]; entry != nil && entry.rateLimited {
				text = "请求受限，稍后重试"
			}
			caption(c, text).SingleLine().TextAlign(ui.End).Tooltip(failure)
		})
	default:
		column(func() {
			button(c, "document-speech-generate", "生成朗读", "wave", secondaryButton).
				Width(documentSpeechActionWidth).Height(heightLarge).OnClick(func() { a.reader.speech.confirm = true })
			caption(c, "合成音").SingleLine().TextAlign(ui.End)
		})
	}
}

// documentSpeechModal discloses that Edge online speech receives the whole
// document sentence by sentence. Nothing is sent until the learner confirms.
func (a *app) documentSpeechModal(c *ui.Context) {
	s := &a.reader.speech
	if !s.confirm {
		return
	}
	ui.Modal(c.Key("document-speech-confirm"), &s.confirm, func() {
		ui.Column(c).Width(380).Gap(space4).Children(func() {
			ui.Text(c, "生成朗读").FontSize(fontHeading).Bold()
			ui.Text(c, "Microsoft Edge 在线朗读会将本文全文逐句发送到在线语音服务，并生成合成音。").FillWidth().FontSize(fontBody).LineHeight(lineHeight)
			ui.Row(c).Gap(space2).Justify(ui.End).Children(func() {
				button(c, "document-speech-confirm-cancel", "取消", "", secondaryButton).Height(heightLarge).
					Label("取消生成朗读").OnClick(func() { s.confirm = false })
				button(c, "document-speech-confirm-generate", "生成朗读", "", primaryButton).Height(heightLarge).
					Label("确认生成朗读").AutoFocus().OnClick(func() {
					s.confirm = false
					a.startNarration(a.reader.id, a.reader.doc)
				})
			})
		})
	}).Label("生成朗读")
}
