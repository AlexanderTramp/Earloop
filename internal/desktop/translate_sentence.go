package desktop

import (
	"context"
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"earloop/internal/study"
	"earloop/internal/translate"
)

// translationLineHeight is the height of the line under the English one: the
// Chinese, or the state that stands in its place with its 28 DIP buttons, so
// that the English does not move when the Chinese arrives.
const translationLineHeight float32 = 28

// translationState is how the Chinese of one sentence stands.
type translationState int

const (
	// translationNone: there is nothing to translate, or the sentence has
	// its Chinese.
	translationNone translationState = iota
	// translationWanted: nobody has asked for it.
	translationWanted
	// translationWaiting: an episode translation is queued.
	translationWaiting
	// translationBusy: it is being translated.
	translationBusy
	// translationFailed: the request failed and can be tried again.
	translationFailed
	// translationStopped: the learner stopped the episode's translation.
	translationStopped
)

// sentenceState is where the Chinese of a sentence of the open episode stands.
func (a *app) sentenceState(s study.Segment) translationState {
	if !needsTranslation(s) {
		return translationNone
	}
	id := a.item().Episode.ID
	if request := a.tr.sentences[s.ID]; request != nil {
		if request.busy {
			return translationBusy
		}
		return translationFailed
	}
	switch {
	case a.tr.paused[id]:
		return translationStopped
	case a.tr.running && a.tr.episode == id:
		return translationBusy
	case a.translating(id):
		return translationWaiting
	case a.failureOf(failureKey{taskTranslate, id}) != nil:
		return translationFailed
	}
	return translationWanted
}

// translationLabel is the name of a state, as the sentence shows it.
func translationLabel(state translationState) string {
	switch state {
	case translationWaiting:
		return "等待翻译"
	case translationBusy:
		return "翻译中…"
	case translationFailed:
		return "翻译失败"
	case translationStopped:
		return "翻译已暂停"
	}
	return "暂无译文"
}

// translateSentence translates one sentence of the open episode now, without
// the rest of the episode. It does nothing while an answer is being kept from
// the learner.
func (a *app) translateSentence(segmentID string) {
	item := a.item()
	if item == nil || a.concealsPracticeAnswer() {
		return
	}
	i := blockIndexIn(item.Episode.Segments, segmentID)
	if i < 0 || !needsTranslation(item.Episode.Segments[i]) {
		return
	}
	if request := a.tr.sentences[segmentID]; request != nil && request.busy {
		return
	}
	text, episodeID, version := item.Episode.Segments[i].Text, item.Episode.ID, item.Episode.TranscriptVersion
	if cached, ok := a.tr.cache[text]; ok {
		a.applyTranslations(episodeID, version, []string{segmentID}, []string{cached})
		return
	}
	translator, _, setupErr := a.translatorFor()
	var bundled translate.Bundled
	if setupErr != nil {
		var found bool
		if resources, err := mygo.App.Path(mygo.PathResources); err == nil {
			if model, ok := a.offlineModelPath(); ok {
				bundled, found = translate.FindBundled(resources, model)
			}
		}
		if !found {
			a.askOfflineModel(func() { a.translateSentence(segmentID) })
			return
		}
	}
	if a.tr.sentences == nil {
		a.tr.sentences = map[string]*sentenceTranslation{}
	}
	request := &sentenceTranslation{busy: true}
	a.tr.sentences[segmentID] = request
	ctx, cancel := context.WithCancel(context.Background())
	var out []string
	var err error
	a.background(func() {
		defer cancel()
		if setupErr != nil {
			var stop func()
			if translator, stop, err = bundled.Start(ctx); err != nil {
				return
			}
			defer stop()
		}
		out, err = translator.Translate(ctx, []string{text})
	}, func() {
		request.busy = false
		switch {
		case err != nil:
			request.err = err.Error()
		case len(out) != 1:
			request.err = "译文数量与原句不一致"
		default:
			if a.tr.cache == nil {
				a.tr.cache = map[string]string{}
			}
			a.tr.cache[text] = out[0]
			a.applyTranslations(episodeID, version, []string{segmentID}, out)
			if a.tr.sentences[segmentID] == request {
				delete(a.tr.sentences, segmentID)
			}
		}
	})
}

// retrySentence asks again for a sentence whose translation failed.
func (a *app) retrySentence(segmentID string) {
	delete(a.tr.sentences, segmentID)
	if item := a.item(); item != nil {
		if a.failureOf(failureKey{taskTranslate, item.Episode.ID}) != nil {
			a.translateFull(item.Episode.ID)
			return
		}
	}
	a.translateSentence(segmentID)
}

// watchTranslationNeed asks for an episode's translation when the learner has
// chosen to see it, the sentence they are on has none, the preference says to
// translate by itself, and the translation costs nothing: the offline model.
// A configured AI service is paid for by the request, and without the
// preference nothing is asked either: the sentence offers 翻译本句 and
// 翻译全文 instead, so that a whole episode is never sent by accident.
func (a *app) watchTranslationNeed() {
	item := a.item()
	if item == nil || a.page != pageStudy || !a.prefs.AutoTranslate || a.hasTranslationProvider() || a.concealsPracticeAnswer() {
		return
	}
	if a.subtitleView != 0 && a.subtitleView != 2 {
		return
	}
	if _, ok := a.offlineModelPath(); !ok {
		return
	}
	id := item.Episode.ID
	if a.tr.autoAsked[id] || a.tr.paused[id] || a.translating(id) || a.failureOf(failureKey{taskTranslate, id}) != nil {
		return
	}
	if s := a.segment(); needsTranslation(s) {
		if a.tr.autoAsked == nil {
			a.tr.autoAsked = map[string]bool{}
		}
		a.tr.autoAsked[id] = true
		a.queueTranslation(id)
	}
}

// translationLine is the line under the English one while the sentence has no
// Chinese yet: where the translation stands, and what can be done about it.
// Its height does not change when the Chinese arrives and replaces it.
func (a *app) translationStateLine(c *ui.Context, s study.Segment) {
	state := a.sentenceState(s)
	box := ui.Box(c.Key(fmt.Sprintf("translation-state-%s-%d", s.ID, state))).FillWidth().MinHeight(translationLineHeight).Transition(practiceSwap)
	box.Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Justify(ui.Center).Wrap().Children(func() {
			caption(c, translationLabel(state)).SingleLine()
			switch state {
			case translationWanted:
				button(c, "translate-sentence", "翻译本句", "", groupedButton).Height(28).OnClick(func() { a.translateSentence(s.ID) })
				button(c, "translate-all", "翻译全文", "", groupedButton).Height(28).OnClick(func() { a.askTranslateFull() })
			case translationFailed:
				button(c, "translate-retry", "重试", "refresh", groupedButton).Height(28).OnClick(func() { a.retrySentence(s.ID) })
			case translationStopped:
				button(c, "translate-resume", "继续", "", groupedButton).Height(28).OnClick(func() { a.resumeTranslation(a.item().Episode.ID) })
			}
		})
	})
}

// askTranslateFull is the learner's choice of translating the whole open
// episode.
func (a *app) askTranslateFull() {
	item := a.item()
	if item == nil {
		return
	}
	if _, _, err := a.translatorFor(); err != nil {
		if _, ok := a.offlineModelPath(); !ok {
			a.askOfflineModel(func() { a.translateFull(item.Episode.ID) })
			return
		}
	}
	a.translateFull(item.Episode.ID)
}

// translationMenu adds what can be done about the translation of the open
// episode to the subtitle display menu: where it stands and its actions.
func (a *app) translationMenu(m *ui.Menu) {
	item := a.item()
	ep := item.Episode
	left := untranslated(ep)
	failure := a.failureOf(failureKey{taskTranslate, ep.ID})
	m.Separator()
	switch {
	case a.tr.running && a.tr.episode == ep.ID:
		m.Item(fmt.Sprintf("翻译中 · %d / %d 句", a.tr.done, a.tr.total)).Disabled(true)
		if m.Item("暂停翻译").Chosen() {
			a.pauseTranslation(ep.ID)
		}
	case a.translating(ep.ID):
		m.Item("等待翻译").Disabled(true)
		if m.Item("暂停翻译").Chosen() {
			a.pauseTranslation(ep.ID)
		}
	case a.tr.paused[ep.ID]:
		if m.Item("继续翻译").Subtitle(fmt.Sprintf("还有 %d 句", left)).Chosen() {
			a.resumeTranslation(ep.ID)
		}
	case failure != nil:
		if m.Item("重试翻译").Subtitle(failure.message).Chosen() {
			a.translateFull(ep.ID)
		}
	case left > 0:
		if needsTranslation(a.segment()) && m.Item("翻译本句").Chosen() {
			a.translateSentence(a.segment().ID)
		}
		if m.Item("翻译全文").Subtitle(fmt.Sprintf("%d 句", left)).Chosen() {
			a.askTranslateFull()
		}
	}
	if left == 0 && ep.Pending == nil && !a.translating(ep.ID) {
		m.Submenu("重新翻译全文", func(sub *ui.Menu) {
			if sub.Item("确认重新翻译").Subtitle("完成前保留原有译文").Chosen() {
				a.retranslate(ep.ID)
			}
		})
	}
}
