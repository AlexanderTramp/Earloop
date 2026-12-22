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
	freshRate := s.Rate == 0 || s.Rate == 1
	if isSynthesizedNarration(ep) {
		freshRate = s.Rate == 0 || s.Rate == narrationPlaybackRate || s.Rate == 1
	}
	if !freshRate {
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
		col := ui.Column(c.Key("document-speech")).Width(documentSpeechActionWidth).Shrink(0).AlignItems(ui.End).Gap(space1)
		if vibrantOn {
			col.FillWidth().AlignItems(ui.Stretch)
		}
		col.Children(body)
	}
	action := func(key, label, glyph string) ui.Element {
		if vibrantOn {
			return button(c, key, label, glyph, primaryButton).FillWidth().Height(44)
		}
		return button(c, key, label, glyph, secondaryButton).Width(documentSpeechActionWidth).Height(heightLarge)
	}
	if a.documentSpeechEpisodeIndex(r.id) >= 0 {
		column(func() {
			action("document-speech-play", "播放朗读", "play").OnClick(a.playDocumentSpeech)
			caption(c, "合成音").SingleLine().TextAlign(ui.End)
		})
		return
	}
	entry := a.narration.entries[r.id]
	done, total, running, failure := a.narrationStatus(r.id)
	actionHeight := float32(heightLarge)
	if vibrantOn {
		actionHeight = 44
	}
	switch {
	case running:
		column(func() {
			action("document-speech-cancel", "取消", "").Label("取消生成朗读").OnClick(func() { a.cancelNarration(r.id) })
			status := fmt.Sprintf("正在生成 %d / %d", done, total)
			if entry != nil && entry.status != "" {
				status = entry.status
			}
			caption(c, status).SingleLine().TextAlign(ui.End).Tooltip(status)
		})
	case failure != "":
		column(func() {
			ui.Row(c.Key("document-speech-failure-actions")).FillWidth().Gap(space1).Children(func() {
				button(c, "document-speech-retry", "重试", "", secondaryButton).
					Grow(1).Basis(0).Height(actionHeight).Label("重试生成朗读").OnClick(func() { a.retryNarration(r.id) })
				button(c, "document-speech-choose", "换音色", "", secondaryButton).
					Grow(1).Basis(0).Height(actionHeight).Label("更换朗读音色").OnClick(a.chooseDocumentSpeechVoice)
			})
			caption(c, "生成失败").SingleLine().TextAlign(ui.End).Tooltip(failure)
		})
	default:
		column(func() {
			action("document-speech-generate", "生成朗读", "wave").OnClick(func() { a.reader.speech.confirm = true })
			caption(c, "合成音").SingleLine().TextAlign(ui.End)
		})
	}
}

// chooseDocumentSpeechVoice opens the confirmation so the learner can choose
// another voice. It leaves the failed task in place: cancelling keeps the
// direct retry, while confirming supersedes the old request.
func (a *app) chooseDocumentSpeechVoice() {
	if a.reader.id == "" {
		return
	}
	a.reader.speech.confirm = true
}

func (a *app) documentSpeechModal(c *ui.Context) {
	s := &a.reader.speech
	if !s.confirm {
		return
	}
	appDialog(c.Key("document-speech-confirm"), &s.confirm, func() {
		ui.Column(c).Width(380).Gap(space4).Children(func() {
			ui.Text(c, "生成朗读").FontSize(fontHeading).Bold()
			ui.Row(c.Key("document-speech-voice-row")).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "音色").FontSize(fontBody).TextColor(muted)
				ui.Box(c).Grow(1)
				a.narrationVoiceMenu(c, "document-speech-voice")
			})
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
