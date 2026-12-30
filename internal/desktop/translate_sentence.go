package desktop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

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

// sentenceRequestKey isolates single-sentence requests by episode, transcript
// version and segment ID, so equal segment IDs in different episodes or
// versions do not share busy or failure state.
func sentenceRequestKey(episodeID, version, segmentID string) string {
	return episodeID + "\x00" + version + "\x00" + segmentID
}

// sentenceState is where the Chinese of a sentence of the open episode stands.
func (a *app) sentenceState(s study.Segment) translationState {
	item := a.item()
	if item == nil {
		return translationNone
	}
	id := item.Episode.ID
	if request := a.tr.sentences[sentenceRequestKey(id, item.Episode.TranscriptVersion, s.ID)]; request != nil && (request.retranslate || needsTranslation(s)) {
		if request.busy {
			return translationBusy
		}
		return translationFailed
	}
	if !needsTranslation(s) {
		return translationNone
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
	a.translateSentenceAs(segmentID, false)
}

// retranslateSentence translates one sentence that already has Chinese again,
// from the sentence's own menu. It bypasses the cache and keeps the old
// Chinese readable until the new one arrives.
func (a *app) retranslateSentence(segmentID string) {
	a.translateSentenceAs(segmentID, true)
}

// sentenceShown reports whether the open episode still shows this sentence's
// row to the learner, so a correction or callback only acts on visible text.
func (a *app) sentenceShown(segmentID string) bool {
	item := a.item()
	if item == nil {
		return false
	}
	i := blockIndexIn(item.Episode.Segments, segmentID)
	if i < 0 {
		return false
	}
	return a.listTextShown(i, item.Episode.Segments[i].ID == a.segment().ID)
}

// canRetranslateSentence reports whether the sentence offers 重新翻译本句: it
// has Chinese to replace, its English can be translated, and its row shows.
func (a *app) canRetranslateSentence(segmentID string) bool {
	item := a.item()
	if item == nil {
		return false
	}
	i := blockIndexIn(item.Episode.Segments, segmentID)
	if i < 0 || !a.listTextShown(i, item.Episode.Segments[i].ID == a.segment().ID) {
		return false
	}
	s := item.Episode.Segments[i]
	return s.Translation != "" && needsTranslationAgain(s)
}

// sentenceRetranslation looks up the undo of the open sentence's last
// re-translation, while the Chinese it produced is still shown.
func (a *app) sentenceRetranslation(segmentID string) *sentenceRetranslation {
	item := a.item()
	if item == nil {
		return nil
	}
	i := blockIndexIn(item.Episode.Segments, segmentID)
	if i < 0 || !a.listTextShown(i, item.Episode.Segments[i].ID == a.segment().ID) {
		return nil
	}
	record := a.tr.retranslations[sentenceRequestKey(item.Episode.ID, item.Episode.TranscriptVersion, segmentID)]
	if record == nil || item.Episode.Segments[i].Text != record.text || item.Episode.Segments[i].Translation != record.result {
		return nil
	}
	return record
}

// saveSegmentTranslation stores one sentence's new Chinese before the open
// episode changes in memory. A save failure leaves the shown line untouched.
func (a *app) saveSegmentTranslation(episodeID, version, segmentID, translation string) error {
	for i := range a.items {
		ep := &a.items[i].Episode
		if ep.ID != episodeID || ep.TranscriptVersion != version {
			continue
		}
		j := blockIndexIn(ep.Segments, segmentID)
		if j < 0 {
			return fmt.Errorf("句子不存在")
		}
		if ep.Segments[j].Translation == translation {
			return nil
		}
		updated := *ep
		updated.Segments = append([]study.Segment(nil), ep.Segments...)
		updated.Segments[j].Translation = translation
		if a.store != nil {
			if err := a.store.SaveEpisode(updated); err != nil {
				return err
			}
		}
		*ep = updated
		if i == a.current {
			a.invalidatePracticeUnits()
		}
		return nil
	}
	return fmt.Errorf("句子不存在")
}

// undoRetranslateSentence puts the old Chinese back after storing it, and
// rejects any request still running for this sentence.
func (a *app) undoRetranslateSentence(segmentID string) {
	item := a.item()
	if item == nil || !a.sentenceShown(segmentID) {
		return
	}
	ep := item.Episode
	key := sentenceRequestKey(ep.ID, ep.TranscriptVersion, segmentID)
	if request := a.tr.sentences[key]; request != nil && request.retranslate {
		if request.cancel != nil {
			request.cancel()
		}
		delete(a.tr.sentences, key)
	}
	record := a.sentenceRetranslation(segmentID)
	if record == nil {
		return
	}
	if err := a.saveSegmentTranslation(ep.ID, ep.TranscriptVersion, segmentID, record.previous); err != nil {
		a.reportError("译文未保存：" + err.Error())
		return
	}
	delete(a.tr.retranslations, key)
	if record.cacheKey != "" {
		delete(a.tr.cache, record.cacheKey)
	}
}

// sentenceTargetOnPage reports whether the open episode still shows this
// exact English line, so a callback continues only where it began.
func (a *app) sentenceTargetOnPage(episodeID, version, segmentID, text string) bool {
	item := a.item()
	if item == nil || item.Episode.ID != episodeID || item.Episode.TranscriptVersion != version {
		return false
	}
	i := blockIndexIn(item.Episode.Segments, segmentID)
	return i >= 0 && item.Episode.Segments[i].Text == text &&
		a.listTextShown(i, item.Episode.Segments[i].ID == a.segment().ID)
}

// sentenceHidden reports whether the open episode is the target and keeps this
// sentence's row hidden from the learner.
func (a *app) sentenceHidden(episodeID, version, segmentID string) bool {
	item := a.item()
	if item == nil || item.Episode.ID != episodeID || item.Episode.TranscriptVersion != version {
		return false
	}
	i := blockIndexIn(item.Episode.Segments, segmentID)
	return i < 0 || !a.listTextShown(i, item.Episode.Segments[i].ID == a.segment().ID)
}

// cancelPendingSentence drops a single-sentence request when the offline model
// was refused or failed to download, leaving any earlier undo valid.
func (a *app) cancelPendingSentence(key string, request *sentenceTranslation) {
	if a.tr.sentences[key] == request {
		delete(a.tr.sentences, key)
	}
}

// resumeOfflineRetranslation continues a re-translation whose offline model
// was still being fetched, only while the same sentence and request remain.
func (a *app) resumeOfflineRetranslation(segmentID, episodeID, version, text, key string, request *sentenceTranslation) {
	if a.tr.sentences[key] != request {
		return
	}
	delete(a.tr.sentences, key)
	ok := !a.hasTranslationProvider() &&
		a.tr.replace[episodeID] == 0 && !a.translating(episodeID) &&
		a.sentenceTargetOnPage(episodeID, version, segmentID, text)
	if !ok {
		return
	}
	a.translateSentenceAs(segmentID, true)
}

func (a *app) translateSentenceAs(segmentID string, again bool) {
	item := a.item()
	if item == nil || a.concealsPracticeAnswer() {
		return
	}
	i := blockIndexIn(item.Episode.Segments, segmentID)
	if i < 0 {
		return
	}
	ep := item.Episode
	seg := ep.Segments[i]
	if again {
		if !a.listTextShown(i, seg.ID == a.segment().ID) ||
			seg.Translation == "" || !needsTranslationAgain(seg) ||
			a.translating(ep.ID) || a.tr.replace[ep.ID] > 0 {
			return
		}
	} else if !needsTranslation(seg) {
		return
	}
	text, episodeID, version := seg.Text, ep.ID, ep.TranscriptVersion
	key := sentenceRequestKey(episodeID, version, segmentID)
	if request := a.tr.sentences[key]; request != nil && request.busy {
		return
	}
	snapshot := snapshotEpisode(ep)
	line := translationLine{index: i, id: segmentID, text: text}
	var used translationUsage
	engine, setupErr := a.translationEngine(used.add)
	translator, label, modelID := engine.translator, engine.label, engine.identity
	var bundled translate.Bundled
	var useBundled bool
	if setupErr != nil {
		var found bool
		if resources, err := mygo.App.Path(mygo.PathResources); err == nil {
			if model, ok := a.offlineModelPath(); ok {
				bundled, found = translate.FindBundled(resources, model)
			}
		}
		if !found {
			if again {
				if _, ok := a.offlineModelPath(); ok {
					a.reportError("离线翻译模型无法加载。")
					return
				}
				if !a.offlineRuntime() {
					a.askOfflineModel(func() {})
					return
				}
				in := translationInputForSnapshot(snapshot, line, "离线翻译", false, nil)
				delete(a.tr.cache, in.key)
				if a.tr.sentences == nil {
					a.tr.sentences = map[string]*sentenceTranslation{}
				}
				request := &sentenceTranslation{busy: true, retranslate: true, previous: seg.Translation}
				a.tr.sentences[key] = request
				a.askOfflineModelAs(
					func() { a.resumeOfflineRetranslation(segmentID, episodeID, version, text, key, request) },
					func() { a.cancelPendingSentence(key, request) },
				)
				return
			}
			in := translationInputForSnapshot(snapshot, line, "离线翻译", false, nil)
			if cached, ok := a.tr.cache[in.key]; ok {
				a.applyTranslations(episodeID, version, []string{segmentID}, []string{cached})
				return
			}
			a.askOfflineModel(func() {
				if a.hasTranslationProvider() || !a.sentenceTargetOnPage(episodeID, version, segmentID, text) {
					return
				}
				a.translateSentence(segmentID)
			})
			return
		}
		label, modelID, useBundled = "离线翻译", "离线翻译", true
	}
	contextEnabled := !useBundled && translationContextEnabled()
	var terms []string
	if contextEnabled {
		terms = episodeTerms(ep)
	}
	in := translationInputForSnapshot(snapshot, line, modelID, contextEnabled, terms)
	if !again {
		if cached, ok := a.tr.cache[in.key]; ok {
			a.applyTranslations(episodeID, version, []string{segmentID}, []string{cached})
			return
		}
	}
	if again {
		delete(a.tr.cache, in.key)
	}
	if a.tr.sentences == nil {
		a.tr.sentences = map[string]*sentenceTranslation{}
	}
	request := &sentenceTranslation{busy: true, retranslate: again, previous: seg.Translation}
	a.tr.sentences[key] = request
	ctx, cancel := context.WithCancel(context.Background())
	request.cancel = cancel
	var out []string
	var err error
	opID := a.diagHookStart("sub", diagAISourceTranslate)
	a.diagHookStep(opID, diagHookStageTranslate, "running", "", "", "")
	a.background(func() {
		defer cancel()
		if setupErr != nil {
			var stop func()
			if translator, stop, err = bundled.Start(ctx); err != nil {
				return
			}
			defer stop()
		}
		got := make([]string, 1)
		var stats translate.RunStats
		started := time.Now()
		stats, err = translate.RunItems(ctx, translator, []translate.Item{in.item}, in.terms, 1, func(start int, part []string) {
			copy(got[start:], part)
		})
		promptTokens, completionTokens := used.take()
		a.logPerformance(performanceLogEntry{
			Event: "translation", Status: performanceStatus(err), Model: label,
			Sentences: 1, ElapsedMS: time.Since(started).Milliseconds(),
			Retries: stats.Retries, PromptTokens: promptTokens, CompletionTokens: completionTokens,
			Context: contextEnabled,
		})
		if err == nil {
			out = got
		}
	}, func() {
		request.busy = false
		request.cancel = nil
		stale := !a.translationTargetCurrent(episodeID, version, segmentID, text) || a.tr.sentences[key] != request
		if again && a.sentenceHidden(episodeID, version, segmentID) {
			stale = true
		}
		if stale {
			a.diagHookStep(opID, diagHookStageCancelled, "cancelled", "", "", "")
			if a.tr.sentences[key] == request {
				delete(a.tr.sentences, key)
			}
			return
		}
		switch {
		case errors.Is(err, context.Canceled):
			a.diagHookStep(opID, diagHookStageCancelled, "cancelled", "", "", "")
			request.err = err.Error()
		case err != nil:
			code, dep := diagHookCodeTrFail, diagHookDepTranslate
			if !useBundled {
				code, dep = diagAIErrorCode(err)
			}
			a.diagHookStep(opID, "翻译失败", "failed", code, dep, "")
			recordError(a.dataDir, fmt.Sprintf("单句翻译失败（%s）：%s", label, formatAIErrorForLog(err)))
			request.err = err.Error()
		case len(out) != 1 || strings.TrimSpace(out[0]) == "":
			a.diagHookStep(opID, diagAIStageEmpty, "failed", diagAICodeEmpty, diagHookDepAI, "")
			recordError(a.dataDir, fmt.Sprintf("单句翻译失败（%s）：模型返回了空译文", label))
			request.err = "模型返回了空译文"
		default:
			a.diagHookStep(opID, diagHookStageDone, "ok", "", "", "")
			if !again {
				if a.tr.cache == nil {
					a.tr.cache = map[string]string{}
				}
				if len(a.tr.cache) < 4000 {
					a.tr.cache[in.key] = out[0]
				}
				a.applyTranslations(episodeID, version, []string{segmentID}, out)
				delete(a.tr.sentences, key)
				break
			}
			translated := strings.TrimSpace(out[0])
			if translated == request.previous {
				delete(a.tr.sentences, key)
				break
			}
			if saveErr := a.saveSegmentTranslation(episodeID, version, segmentID, translated); saveErr != nil {
				request.err = "译文未保存：" + saveErr.Error()
				a.reportError(request.err)
				break
			}
			if a.tr.retranslations == nil {
				a.tr.retranslations = map[string]*sentenceRetranslation{}
			}
			a.tr.retranslations[key] = &sentenceRetranslation{
				previous: request.previous, result: translated, text: text, cacheKey: in.key,
			}
			delete(a.tr.sentences, key)
		}
	})
}

// retrySentence asks again for a sentence whose translation failed.
func (a *app) retrySentence(segmentID string) {
	if item := a.item(); item != nil {
		key := sentenceRequestKey(item.Episode.ID, item.Episode.TranscriptVersion, segmentID)
		if request := a.tr.sentences[key]; request != nil && request.retranslate {
			a.retranslateSentence(segmentID)
			return
		}
		delete(a.tr.sentences, key)
		if a.failureOf(failureKey{taskTranslate, item.Episode.ID}) != nil {
			a.translateFull(item.Episode.ID)
			return
		}
	}
	a.translateSentence(segmentID)
}

// watchTranslationNeed asks for an episode's translation when the learner is
// viewing subtitles (including 原文, so toggling to 双语 is instant), the
// sentence they are on has none, the preference says to translate by itself,
// and the translation costs nothing: the offline model.
// A configured AI service is paid for by the request, and without the
// preference nothing is asked either: the sentence offers 翻译本句 and
// 翻译全文 instead, so that a whole episode is never sent by accident.
func (a *app) watchTranslationNeed() {
	item := a.item()
	if item == nil || a.page != pageStudy || !a.prefs.AutoTranslate || a.hasTranslationProvider() || a.concealsPracticeAnswer() {
		return
	}
	if a.subtitleView == subtitleHidden {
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
	if item == nil || a.concealsPracticeAnswer() {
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
	if item == nil || a.concealsPracticeAnswer() {
		return
	}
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
