package desktop

import (
	"context"
	"errors"
	"fmt"

	"github.com/egoist/mygo"

	"earloop/internal/assistant"
	"earloop/internal/providers"
	"earloop/internal/study"
	"earloop/internal/transcribe"
	"earloop/internal/translate"
)

// translateBatch is how many sentences go to the translator at once, away from
// where the learner is.
const translateBatch = 20

// Intents are what the learner asked for an episode, kept in the library so
// that a restart goes on with it.
const (
	// intentFull asks for the whole episode, including the sentences that
	// are still to be recognised.
	intentFull = "full"
	// intentPaused is a whole-episode request the learner stopped.
	intentPaused = "paused"
)

// translation is the state of the background translation of episodes.
type translation struct {
	queue    []string
	running  bool
	loading  bool
	episode  string
	done     int
	total    int
	cancel   context.CancelFunc
	provider string
	// again says the episode grew while it was being translated, so it needs
	// another pass once this one ends.
	again bool
	// paused are the episodes whose translation the learner stopped.
	paused map[string]bool
	// intents are the requests read from the library, by episode.
	intents map[string]string
	// replace are the episodes being translated again: their sentences keep
	// the old Chinese until the new one arrives.
	replace map[string]bool
	// cache holds what this session translated, by English line, so that a
	// repeated line is not asked again.
	cache map[string]string
	// sentences are the requests for one sentence, by its ID.
	sentences map[string]*sentenceTranslation
	// autoAsked are the episodes whose missing translation the preference
	// already asked for, so that it asks once.
	autoAsked map[string]bool
}

// sentenceTranslation is the request for one sentence's Chinese.
type sentenceTranslation struct {
	busy bool
	err  string
}

// needsTranslation reports whether a sentence still lacks its Chinese. A
// sentence that is already Chinese has nothing to translate.
func needsTranslation(s study.Segment) bool {
	return s.Translation == "" && s.Text != "" && !transcribe.HasHan(s.Text)
}

// untranslated counts the sentences of an episode that have no Chinese yet.
func untranslated(ep study.Episode) int {
	n := 0
	for _, s := range ep.Segments {
		if needsTranslation(s) {
			n++
		}
	}
	return n
}

// translatorFor picks the online model for subtitle translation. A missing
// or explicitly bypassed online model lets callers try the offline runtime.
func (a *app) translatorFor() (translate.Translator, string, error) {
	if a.prefersOfflineTranslation() {
		return nil, "", errors.New("当前无法使用离线翻译模型")
	}
	if a.fakeTranslator != nil {
		return a.fakeTranslator, "测试翻译", nil
	}
	provider, model, err := a.prov.settings.Resolve(providers.TaskTranslate)
	if err != nil {
		return nil, "", fmt.Errorf("请在「设置 → AI 服务」配置字幕翻译模型：%w", err)
	}
	llm := translate.LLM{
		Client: assistant.Client{Config: assistant.Config{BaseURL: provider.BaseURL, Model: model}, Key: a.providerKey(provider.ID)},
		OnUsage: func(u assistant.Usage) {
			a.post(func() { a.recordUsage(provider, model, providers.TaskTranslate, u.Prompt, u.Completion) })
		},
	}
	return llm, provider.Name + " · " + model, nil
}

// translationIntent is what the learner asked for an episode: "" for nothing,
// intentFull or intentPaused.
func (a *app) translationIntent(episodeID string) string {
	if intent, ok := a.tr.intents[episodeID]; ok {
		return intent
	}
	intent := ""
	if a.store != nil {
		intent, _ = a.store.Get("translate:" + episodeID)
	}
	if a.tr.intents == nil {
		a.tr.intents = map[string]string{}
	}
	a.tr.intents[episodeID] = intent
	return intent
}

// setTranslationIntent keeps what the learner asked for an episode.
func (a *app) setTranslationIntent(episodeID, intent string) {
	if a.tr.intents == nil {
		a.tr.intents = map[string]string{}
	}
	a.tr.intents[episodeID] = intent
	if a.store != nil {
		if err := a.store.Set("translate:"+episodeID, intent); err != nil {
			a.reportError("翻译请求未保存：" + err.Error())
		}
	}
}

// translateFull is the learner's request to translate a whole episode: it
// goes on with the sentences made later, and after a restart.
func (a *app) translateFull(episodeID string) {
	delete(a.tr.paused, episodeID)
	a.clearFailure(failureKey{taskTranslate, episodeID})
	a.setTranslationIntent(episodeID, intentFull)
	a.queueTranslation(episodeID)
}

// retranslate translates a whole episode again; each sentence keeps its old
// Chinese until the new one arrives.
func (a *app) retranslate(episodeID string) {
	if a.tr.replace == nil {
		a.tr.replace = map[string]bool{}
	}
	a.tr.replace[episodeID] = true
	a.translateFull(episodeID)
}

// pauseTranslation stops the translation of one episode and keeps it stopped
// until the learner goes on. The other episodes are not touched.
func (a *app) pauseTranslation(episodeID string) {
	if a.tr.paused == nil {
		a.tr.paused = map[string]bool{}
	}
	a.tr.paused[episodeID] = true
	if opID := a.diagTaskID("translate:" + episodeID); opID != "" {
		a.diagHookStep(opID, diagHookStagePause, "ok", "", "", "")
	}
	if a.translationIntent(episodeID) == intentFull {
		a.setTranslationIntent(episodeID, intentPaused)
	}
	queue := a.tr.queue[:0]
	for _, queued := range a.tr.queue {
		if queued != episodeID {
			queue = append(queue, queued)
		}
	}
	a.tr.queue = queue
	if a.tr.running && a.tr.episode == episodeID && a.tr.cancel != nil {
		a.tr.cancel()
	}
}

// resumeTranslation goes on with a translation the learner stopped.
func (a *app) resumeTranslation(episodeID string) {
	a.translateFull(episodeID)
}

// resumeTranslations queues the episodes whose whole-episode request is still
// open, such as after a restart.
func (a *app) resumeTranslations() {
	for _, item := range a.items {
		if a.translationIntent(item.Episode.ID) == intentFull && untranslated(item.Episode) > 0 {
			a.queueTranslation(item.Episode.ID)
		}
	}
}

// queueTranslation adds an episode to the translation queue unless it is
// there already, paused, or has no sentences left to translate.
func (a *app) queueTranslation(episodeID string) {
	if a.tr.paused[episodeID] {
		return
	}
	for _, queued := range a.tr.queue {
		if queued == episodeID {
			return
		}
	}
	if a.tr.running && a.tr.episode == episodeID {
		a.tr.again = true
		return
	}
	opID := a.diagHookStart("sub", diagHookSourceTranslate)
	a.diagHookRemember(opID, "translate:"+episodeID, episodeID)
	a.diagHookStep(opID, diagHookStageQueued, "waiting", "", "", "")
	a.tr.queue = append(a.tr.queue, episodeID)
	a.translateNext()
}

// translateNext starts the next queued episode when none is running.
func (a *app) translateNext() {
	for !a.tr.running && len(a.tr.queue) > 0 && !a.closed && !a.waitingForOfflineModel() {
		id := a.tr.queue[0]
		a.tr.queue = a.tr.queue[1:]
		a.translateEpisode(id)
	}
}

// currentFocus says where the learner is in the open episode, for the
// translation worker, which may run on another thread.
func (a *app) currentFocus() translationFocus {
	f := translationFocus{current: -1, roundFirst: -1, roundLast: -1, visibleFirst: -1, visibleLast: -1}
	item := a.item()
	if item == nil || a.page != pageStudy {
		return f
	}
	f.current = a.index()
	f.visibleFirst, f.visibleLast = max(0, f.current-3), f.current+nearbyLines+3
	if _, span, ok := a.activeRound(); ok {
		units := a.sentenceUnits()
		if span.first >= 0 && span.last < len(units) {
			f.roundFirst, f.roundLast = units[span.first].First, units[span.last].Last
		}
	}
	return f
}

// watchTranslation hands the learner's place to the translation worker, each
// frame, so that what it translates next follows the learner.
func (a *app) watchTranslation() {
	if a.tr.running {
		f := a.currentFocus()
		a.trFocus.Store(&f)
	}
}

// translateEpisode translates the sentences of one episode in the background
// and stores each batch as it arrives, so a closed app keeps what was done.
// The sentence the learner is on goes first, then the round, then the sentences
// after it; where the learner goes meanwhile changes what is next.
func (a *app) translateEpisode(id string) {
	item, ok := a.itemByID(id)
	if !ok {
		return
	}
	ep := item.Episode
	opID := a.diagTaskID("translate:" + id)
	if opID == "" {
		opID = a.diagHookStart("sub", diagHookSourceTranslate)
		a.diagHookRemember(opID, "translate:"+id, id)
	}
	replace := a.tr.replace[id]
	lines := translationLines(ep, replace)
	if len(lines) == 0 {
		delete(a.tr.replace, id)
		a.diagHookStep(opID, diagHookStageDone, "ok", "", "", "")
		return
	}
	translator, label, setupErr := a.translatorFor()
	var bundled translate.Bundled
	var useBundled bool
	if setupErr != nil {
		if resources, err := mygo.App.Path(mygo.PathResources); err == nil {
			if model, ok := a.offlineModelPath(); ok {
				bundled, useBundled = translate.FindBundled(resources, model)
			}
		}
		if !useBundled {
			message := a.offlineModelMissing(setupErr)
			a.diagHookStep(opID, "翻译失败", "failed", diagHookCodeTrFail, diagHookDepTranslate, "")
			a.diagHookRemember(opID, id, "translate:"+id)
			a.reportError(message)
			a.noteFailure(failureKey{taskTranslate, id}, message, func() { a.askOfflineModel(func() { a.translateFull(id) }) })
			return
		}
		label = "离线翻译"
	}
	a.clearFailure(failureKey{taskTranslate, id})
	a.diagHookStep(opID, diagHookStageTranslate, "running", "", "", "")
	ctx, cancel := context.WithCancel(diagHookWithOp(context.Background(), opID))
	a.tr.running, a.tr.loading, a.tr.episode, a.tr.done, a.tr.total, a.tr.cancel, a.tr.provider = true, useBundled, id, 0, len(lines), cancel, label
	version := ep.TranscriptVersion
	focus := a.currentFocus()
	a.trFocus.Store(&focus)
	known := a.tr.cache
	if known == nil {
		known = map[string]string{}
		a.tr.cache = known
	}
	// A translation asked for again must not be answered from what the
	// session translated before.
	local := map[string]string{}
	for k, v := range known {
		if !replace {
			local[k] = v
		}
	}
	var err error
	a.background(func() {
		defer cancel()
		batchSize := translateBatch
		if useBundled {
			var stop func()
			translator, stop, err = bundled.Start(ctx)
			if err != nil {
				return
			}
			defer stop()
			batchSize = 1
			a.post(func() { a.tr.loading = false })
		}
		done := make([]bool, len(lines))
		for left := len(lines); left > 0 && ctx.Err() == nil; {
			f := translationFocus{current: -1, roundFirst: -1, roundLast: -1, visibleFirst: -1, visibleLast: -1}
			if p := a.trFocus.Load(); p != nil {
				f = *p
			}
			positions := nextTranslations(lines, done, f, batchSize)
			if len(positions) == 0 {
				break
			}
			// A line already translated in this session, or repeated in the
			// batch, is not asked again.
			var ask []int
			var ids, texts []string
			for _, p := range positions {
				if text, ok := local[lines[p].text]; ok {
					ids, texts = append(ids, lines[p].id), append(texts, text)
					done[p] = true
					left--
					continue
				}
				ask = append(ask, p)
			}
			if len(ask) > 0 {
				unique, at := uniqueTexts(lines, ask)
				var out []string
				err = translate.Run(ctx, translator, unique, len(unique), func(start int, part []string) { out = append(out, part...) })
				if err != nil {
					return
				}
				for i, p := range ask {
					local[lines[p].text] = out[at[i]]
					ids, texts = append(ids, lines[p].id), append(texts, out[at[i]])
					done[p] = true
					left--
				}
			}
			a.post(func() {
				a.applyTranslationsAs(id, version, ids, texts, replace)
				a.tr.done += len(ids)
			})
		}
	}, func() {
		again := a.tr.again && err == nil
		a.tr.running, a.tr.loading, a.tr.cancel, a.tr.again = false, false, nil, false
		if a.tr.cache == nil {
			a.tr.cache = map[string]string{}
		}
		for text, translation := range local {
			if len(a.tr.cache) < 4000 {
				a.tr.cache[text] = translation
			}
		}
		switch {
		case err == nil:
			delete(a.tr.replace, id)
			a.diagHookStep(opID, diagHookStageDone, "ok", "", "", "")
		case errors.Is(err, context.Canceled):
			// Stopped by the learner or by the app closing; nothing failed.
			if a.tr.paused[id] {
				a.diagHookStep(opID, diagHookStagePause, "ok", "", "", "")
			} else {
				a.diagHookStep(opID, diagHookStageCancelled, "cancelled", "", "", "")
			}
		default:
			a.diagHookStep(opID, "翻译失败", "failed", diagHookCodeTrFail, diagHookDepTranslate, "")
			message := fmt.Sprintf("中文翻译中断（%s）：%s", label, err.Error())
			a.reportError(message)
			a.noteFailure(failureKey{taskTranslate, id}, err.Error(), func() { a.translateFull(id) })
		}
		a.diagHookRemember(opID, id, "translate:"+id)
		if again {
			a.queueTranslation(id)
		}
		a.translateNext()
	})
}

// applyTranslations stores translated sentences into the episode they were
// asked for. A sentence that already has Chinese, such as one from a bilingual
// subtitle file, is left as it is.
func (a *app) applyTranslations(episodeID, version string, ids, texts []string) {
	a.applyTranslationsAs(episodeID, version, ids, texts, false)
}

// applyTranslationsAs is applyTranslations; with replace, a sentence's old
// Chinese is put in the place of by the new.
func (a *app) applyTranslationsAs(episodeID, version string, ids, texts []string, replace bool) {
	for i := range a.items {
		ep := &a.items[i].Episode
		if ep.ID != episodeID || ep.TranscriptVersion != version {
			continue
		}
		byID := make(map[string]string, len(ids))
		for j, id := range ids {
			byID[id] = texts[j]
		}
		for j := range ep.Segments {
			if text, ok := byID[ep.Segments[j].ID]; ok && (replace || ep.Segments[j].Translation == "") {
				ep.Segments[j].Translation = text
				delete(a.tr.sentences, ep.Segments[j].ID)
			}
		}
		if i == a.current {
			a.invalidatePracticeUnits()
		}
		if err := a.store.SaveEpisode(*ep); err != nil {
			a.reportError("译文未保存：" + err.Error())
		}
		return
	}
}

// cancelTranslation stops the running translation and empties the queue.
func (a *app) cancelTranslation() {
	a.tr.queue = nil
	if a.tr.cancel != nil {
		a.tr.cancel()
	}
}

// translating reports whether episodeID is being translated or waits for it.
func (a *app) translating(episodeID string) bool {
	if a.tr.running && a.tr.episode == episodeID {
		return true
	}
	for _, id := range a.tr.queue {
		if id == episodeID {
			return true
		}
	}
	return false
}
