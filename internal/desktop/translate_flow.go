package desktop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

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

// translationBackground and translationPost run the episode worker and post
// its updates to the UI. Tests replace them to reproduce a real window, where
// updates run after the worker returns.
var (
	translationBackground = func(a *app, work, done func()) { a.background(work, done) }
	translationPost       = func(a *app, fn func()) { a.post(fn) }
)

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
	// the old Chinese until the new one arrives. The value is the request
	// generation, so an older run cannot clear a newer request.
	replace map[string]int
	// cache holds what this session translated, keyed by the full input scope
	// (episode, transcript version, line, context, terms, model and prompt),
	// so only equivalent inputs are reused.
	cache map[string]string
	// sentences are the requests for one sentence, keyed by episode,
	// transcript version and segment ID.
	sentences map[string]*sentenceTranslation
	// retranslations keep the old Chinese of a sentence translated again from
	// its own menu, so that the latest one can be undone.
	retranslations map[string]*sentenceRetranslation
	// autoAsked are the episodes whose missing translation the preference
	// already asked for, so that it asks once.
	autoAsked map[string]bool
	// run identifies the active episode worker so late posts from an old run
	// cannot write or clear state of a newer one.
	run uint64
}

// sentenceTranslation is the request for one sentence's Chinese.
type sentenceTranslation struct {
	busy        bool
	err         string
	retranslate bool
	previous    string
	cancel      context.CancelFunc
}

// sentenceRetranslation is what one successful sentence replacement can undo.
type sentenceRetranslation struct {
	previous string
	result   string
	text     string
	cacheKey string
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

// translationEngine is a resolved translation model. label is for the
// performance log and never carries an endpoint; identity is the cache scope and
// includes the service, endpoint and model rather than only the display name.
type translationEngine struct {
	translator translate.Translator
	label      string
	identity   string
}

// translatorFor picks the online model for subtitle translation. A missing
// or explicitly bypassed online model lets callers try the offline runtime.
func (a *app) translatorFor() (translate.Translator, string, error) {
	engine, err := a.translationEngine(nil)
	return engine.translator, engine.label, err
}

// translationEngine resolves the model with a callback that hears every
// request's token usage on the worker, including rejected replies.
func (a *app) translationEngine(onTokens func(prompt, completion int)) (translationEngine, error) {
	if a.prefersOfflineTranslation() {
		return translationEngine{}, errors.New("当前无法使用离线翻译模型")
	}
	if a.fakeTranslator != nil {
		return translationEngine{translator: a.fakeTranslator, label: "测试翻译", identity: "测试翻译"}, nil
	}
	provider, model, err := a.prov.settings.Resolve(providers.TaskTranslate)
	if err != nil {
		return translationEngine{}, fmt.Errorf("请在「设置 → AI 与模型」配置字幕翻译模型：%w", err)
	}
	llm := translate.LLM{
		Client:  assistant.Client{Config: assistant.Config{BaseURL: provider.BaseURL, Model: model}, Key: a.providerKey(provider.ID)},
		Context: translationContextEnabled(),
		OnUsage: func(u assistant.Usage) {
			if onTokens != nil {
				onTokens(u.Prompt, u.Completion)
			}
			a.post(func() { a.recordUsage(provider, model, providers.TaskTranslate, u.Prompt, u.Completion) })
		},
	}
	name := provider.Name
	if name == "" || strings.Contains(name, "://") {
		name = provider.ID
	}
	endpoint := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	return translationEngine{
		translator: llm,
		label:      name + " · " + model,
		identity:   provider.ID + "\x00" + endpoint + "\x00" + model,
	}, nil
}

// paidTranslationConfigured reports whether a whole-episode request would go
// to a configured online service and be paid for by the request.
func (a *app) paidTranslationConfigured() bool {
	if a.prefersOfflineTranslation() || a.fakeTranslator != nil {
		return false
	}
	_, _, err := a.prov.settings.Resolve(providers.TaskTranslate)
	return err == nil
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
	if item := a.item(); item != nil && a.concealsPracticeAnswer() {
		return
	}
	delete(a.tr.paused, episodeID)
	a.clearFailure(failureKey{taskTranslate, episodeID})
	a.setTranslationIntent(episodeID, intentFull)
	a.queueTranslation(episodeID)
}

// retranslate translates a whole episode again; each sentence keeps its old
// Chinese until the new one arrives.
func (a *app) retranslate(episodeID string) {
	if item := a.item(); item != nil && a.concealsPracticeAnswer() {
		return
	}
	a.invalidateSentenceRequests(episodeID)
	if a.tr.replace == nil {
		a.tr.replace = map[string]int{}
	}
	a.tr.replace[episodeID]++
	a.translateFull(episodeID)
}

// invalidateSentenceRequests drops the single-sentence work and undo history
// of an episode, cancelling any request still running, for a new transcript
// version, a deletion or a whole-episode re-translation.
func (a *app) invalidateSentenceRequests(episodeID string) {
	prefix := episodeID + "\x00"
	for key, request := range a.tr.sentences {
		if strings.HasPrefix(key, prefix) {
			if request.cancel != nil {
				request.cancel()
			}
			delete(a.tr.sentences, key)
		}
	}
	for key := range a.tr.retranslations {
		if strings.HasPrefix(key, prefix) {
			delete(a.tr.retranslations, key)
		}
	}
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

// translationAllowed reports whether an episode may still start a translation
// now: a whole-episode request is required before a paid online service is
// used, and that is checked again just before the work begins because the
// provider can change while the episode waits in the queue.
func (a *app) translationAllowed(episodeID string) bool {
	return !a.paidTranslationConfigured() || a.translationIntent(episodeID) == intentFull
}

// queueTranslation adds an episode to the translation queue unless it is
// there already, paused, or has no sentences left to translate.
func (a *app) queueTranslation(episodeID string) {
	if a.tr.paused[episodeID] {
		return
	}
	if !a.translationAllowed(episodeID) {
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
	if !a.translationAllowed(id) {
		if opID := a.diagTaskID("translate:" + id); opID != "" {
			a.diagHookStep(opID, diagHookStageCancelled, "cancelled", "", "", "")
			a.diagHookRemember(opID, id, "translate:"+id)
		}
		return
	}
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
	replaceToken := a.tr.replace[id]
	replace := replaceToken > 0
	lines := translationLines(ep, replace)
	if len(lines) == 0 {
		if a.tr.replace[id] == replaceToken {
			delete(a.tr.replace, id)
		}
		a.diagHookStep(opID, diagHookStageDone, "ok", "", "", "")
		return
	}
	// Take every piece of mutable episode state the worker may read before it
	// starts: recognition and resegmentation can replace Segments or Pending
	// while the translation runs.
	snapshot := snapshotEpisode(ep)
	version := ep.TranscriptVersion
	var used translationUsage
	engine, setupErr := a.translationEngine(used.add)
	translator, label, modelID := engine.translator, engine.label, engine.identity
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
		label, modelID = "离线翻译", "离线翻译"
	}
	contextEnabled := !useBundled && translationContextEnabled()
	var terms []string
	if contextEnabled {
		terms = episodeTerms(ep)
	}
	inputs := make([]translationInput, len(lines))
	for i, line := range lines {
		inputs[i] = translationInputForSnapshot(snapshot, line, modelID, contextEnabled, terms)
		inputs[i].position = i
	}
	a.clearFailure(failureKey{taskTranslate, id})
	a.diagHookStep(opID, diagHookStageTranslate, "running", "", "", "")
	ctx, cancel := context.WithCancel(diagHookWithOp(context.Background(), opID))
	a.tr.run++
	run := a.tr.run
	a.tr.running, a.tr.loading, a.tr.episode, a.tr.done, a.tr.total, a.tr.cancel, a.tr.provider = true, useBundled, id, 0, len(lines), cancel, label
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
	if !replace {
		for k, v := range known {
			local[k] = v
		}
	}
	var err error
	translationBackground(a, func() {
		batchSize := translateBatch
		if useBundled {
			var stop func()
			translator, stop, err = bundled.Start(ctx)
			if err != nil {
				return
			}
			defer stop()
			batchSize = 1
			translationPost(a, func() {
				if a.tr.run == run {
					a.tr.loading = false
				}
			})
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
			// An equivalent input already translated in this session is not
			// asked again; different contexts or relevant terms are different
			// inputs.
			var ask []translationInput
			var ids, texts []string
			for _, p := range positions {
				in := inputs[p]
				if text, ok := local[in.key]; ok {
					ids, texts = append(ids, lines[p].id), append(texts, text)
					done[p] = true
					left--
					continue
				}
				ask = append(ask, in)
			}
			if len(ask) > 0 {
				unique := make([]translate.Item, 0, len(ask))
				uniqueInputs := make([]translationInput, 0, len(ask))
				at := make([]int, 0, len(ask))
				byKey := map[string]int{}
				for _, in := range ask {
					i, ok := byKey[in.key]
					if !ok {
						i = len(unique)
						byKey[in.key] = i
						unique = append(unique, in.item)
						uniqueInputs = append(uniqueInputs, in)
					}
					at = append(at, i)
				}
				out := make([]string, len(unique))
				started := time.Now()
				stats, runErr := translate.RunItems(ctx, translator, unique, uniqueInputTerms(uniqueInputs), len(unique), func(start int, part []string) {
					copy(out[start:], part)
				})
				if runErr == nil && ctx.Err() != nil {
					runErr = ctx.Err()
				}
				promptTokens, completionTokens := used.take()
				a.logPerformance(performanceLogEntry{
					Event: "translation", Status: performanceStatus(runErr), Model: label,
					Sentences: len(unique), ElapsedMS: time.Since(started).Milliseconds(),
					Retries: stats.Retries, PromptTokens: promptTokens, CompletionTokens: completionTokens,
					Context: contextEnabled,
				})
				if runErr != nil {
					err = runErr
					return
				}
				for i, in := range ask {
					text := out[at[i]]
					local[in.key] = text
					ids, texts = append(ids, lines[in.position].id), append(texts, text)
					done[in.position] = true
					left--
				}
			}
			translationPost(a, func() {
				if a.tr.run != run || ctx.Err() != nil || a.tr.paused[id] || !a.episodeVersionCurrent(id, version) {
					return
				}
				a.applyTranslationsAs(id, version, ids, texts, replace)
				a.tr.done += len(ids)
			})
		}
	}, func() {
		// Cancel after judging the result: a normal finish leaves ctx alive
		// until every batch update queued before this callback has run, while
		// an active cancellation is still visible here as context.Canceled.
		defer cancel()
		if a.tr.run != run {
			return
		}
		if ctx.Err() != nil {
			err = context.Canceled
		}
		current := a.episodeVersionCurrent(id, version)
		again := a.tr.again && current
		a.tr.running, a.tr.loading, a.tr.cancel, a.tr.again = false, false, nil, false
		if err == nil && current {
			if a.tr.cache == nil {
				a.tr.cache = map[string]string{}
			}
			for key, translation := range local {
				if len(a.tr.cache) < 4000 {
					a.tr.cache[key] = translation
				}
			}
		}
		switch {
		case err == nil:
			if a.tr.replace[id] == replaceToken {
				delete(a.tr.replace, id)
			}
			if current {
				a.diagHookStep(opID, diagHookStageDone, "ok", "", "", "")
			} else {
				a.diagHookStep(opID, diagHookStageCancelled, "cancelled", "", "", "")
			}
		case errors.Is(err, context.Canceled):
			// Stopped by the learner or by the app closing; nothing failed,
			// and a pending replace request is kept for the next pass.
			if a.tr.paused[id] {
				a.diagHookStep(opID, diagHookStagePause, "ok", "", "", "")
			} else {
				a.diagHookStep(opID, diagHookStageCancelled, "cancelled", "", "", "")
			}
		default:
			if !current {
				a.diagHookStep(opID, diagHookStageCancelled, "cancelled", "", "", "")
			} else {
				code, dep := diagHookCodeTrFail, diagHookDepTranslate
				if !useBundled {
					if c, d := diagAIErrorCode(err); c != "" && c != diagAICodeFail {
						code, dep = c, d
					}
				}
				a.diagHookStep(opID, "翻译失败", "failed", code, dep, "")
				a.reportAIError(fmt.Sprintf("中文翻译中断（%s）：", label), err)
				a.noteFailure(failureKey{taskTranslate, id}, err.Error(), func() { a.translateFull(id) })
			}
		}
		a.diagHookRemember(opID, id, "translate:"+id)
		if again {
			a.queueTranslation(id)
		}
		a.translateNext()
	})
}

// episodeVersionCurrent reports whether the episode still has this transcript
// version, so a late worker cannot add cache entries for an old or deleted
// transcript.
func (a *app) episodeVersionCurrent(id, version string) bool {
	for i := range a.items {
		if a.items[i].Episode.ID == id {
			return a.items[i].Episode.TranscriptVersion == version
		}
	}
	return false
}

// translationTargetCurrent reports whether a sentence still exists with the
// same text in the same episode and transcript version, so a late single-line
// result is stored only for what it was asked about.
func (a *app) translationTargetCurrent(id, version, segmentID, text string) bool {
	for i := range a.items {
		ep := &a.items[i].Episode
		if ep.ID != id {
			continue
		}
		if ep.TranscriptVersion != version {
			return false
		}
		for _, s := range ep.Segments {
			if s.ID == segmentID {
				return s.Text == text
			}
		}
		return false
	}
	return false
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
	if len(ids) != len(texts) {
		return
	}
	for i := range a.items {
		ep := &a.items[i].Episode
		if ep.ID != episodeID || ep.TranscriptVersion != version {
			continue
		}
		byID := make(map[string]string, len(ids))
		for j, id := range ids {
			text := strings.TrimSpace(texts[j])
			if text != "" {
				byID[id] = text
			}
		}
		for j := range ep.Segments {
			if text, ok := byID[ep.Segments[j].ID]; ok && (replace || ep.Segments[j].Translation == "") {
				ep.Segments[j].Translation = text
				delete(a.tr.sentences, sentenceRequestKey(episodeID, version, ep.Segments[j].ID))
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
