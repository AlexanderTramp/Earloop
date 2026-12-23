package desktop

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"sync/atomic"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
	"earloop/internal/study"
)

// recognition is the state of the background speech recognition that goes on
// after an episode was opened with its first sentences.
type recognition struct {
	queue   []string
	running bool
	episode string
	cancel  context.CancelFunc
	// restart says the running piece was stopped to start again where the
	// learner is, not to end the recognition.
	restart bool
	// around is where the learner is in the media, in seconds as float bits,
	// read by the worker to fill the stretch they are in first.
	around atomic.Uint64
	// paused are the episodes whose recognition the learner stopped; it goes
	// on only when they say so.
	paused map[string]bool
}

// recognizing reports whether the rest of an episode is being recognised or
// waits for it.
func (a *app) recognizing(episodeID string) bool {
	if a.rec.running && a.rec.episode == episodeID {
		return true
	}
	for _, id := range a.rec.queue {
		if id == episodeID {
			return true
		}
	}
	return false
}

// resumeRecognition queues every episode whose transcript is unfinished, such
// as after the app was closed in the middle of recognition.
func (a *app) resumeRecognition() {
	for _, item := range a.items {
		if item.Episode.Pending != nil {
			a.queueRecognition(item.Episode.ID)
		}
	}
}

// queueRecognition adds an episode to the queue unless it is there already.
func (a *app) queueRecognition(episodeID string) {
	if a.recognizing(episodeID) {
		return
	}
	if item, ok := a.itemByID(episodeID); ok && source.IsHead(item.Episode.MediaPath) {
		// Only the start of the audio is here, so recognising on would
		// take its end for the end of the episode: fetch the rest first,
		// which queues recognition again.
		a.queueRest(episodeID, item.Episode.SourceURL, nil)
		return
	}
	opID := a.diagHookStart("sub", diagHookSourceSubtitle)
	a.diagHookRemember(opID, "subtitle:"+episodeID, episodeID)
	a.diagHookStep(opID, diagHookStageQueued, "waiting", "", "", "")
	a.rec.queue = append(a.rec.queue, episodeID)
	a.recognizeNext()
}

// recognizeNext starts the next queued episode when none is running.
func (a *app) recognizeNext() {
	for !a.rec.running && len(a.rec.queue) > 0 && !a.closed {
		id := a.rec.queue[0]
		a.rec.queue = a.rec.queue[1:]
		a.recognizeRest(id)
	}
}

// recognizeRest recognises what follows the sentences an episode has, piece by
// piece in the background. Each piece is stored as it arrives, so the learner
// can study the start while the rest is written, and a closed app loses at most
// the piece in progress. It works at the frontier, or where the learner has
// jumped to, and fills the stretches it skipped once the media is done.
func (a *app) recognizeRest(id string) {
	item, ok := a.itemByID(id)
	if !ok || item.Episode.Pending == nil || a.rec.paused[id] {
		return
	}
	media, origin := item.Episode.MediaPath, item.Episode.SubtitleSource
	pending := *item.Episode.Pending
	pending.Skipped = append([]study.Span(nil), pending.Skipped...)
	version := item.Episode.TranscriptVersion
	opID := a.diagTaskID("subtitle:" + id)
	if opID == "" {
		opID = a.diagHookStart("sub", diagHookSourceSubtitle)
		a.diagHookRemember(opID, "subtitle:"+id, id)
	}
	a.diagHookStep(opID, diagHookStageRecognize, "running", "", "", "")
	ctx, cancel := context.WithCancel(withPrefs(context.Background(), a.prefs))
	ctx = diagHookWithOp(ctx, opID)
	a.rec.running, a.rec.episode, a.rec.cancel, a.rec.restart = true, id, cancel, false
	a.clearFailure(failureKey{taskSubtitle, id})
	var err error
	a.background(func() {
		defer cancel()
		err = a.completeRecognition(ctx, id, version, media, origin, &pending)
	}, func() {
		restart := a.rec.restart
		a.rec.running, a.rec.cancel, a.rec.restart = false, nil, false
		current, exists := a.itemByID(id)
		if !exists || current.Episode.TranscriptVersion != version || current.Episode.MediaPath != media {
			if exists && current.Episode.Pending != nil {
				a.queueRecognition(id)
			}
			a.recognizeNext()
			return
		}
		switch {
		case restart && errors.Is(err, context.Canceled):
			a.diagHookStep(opID, diagHookStageCancelled, "cancelled", "", "", "")
			a.queueRecognition(id)
		case err != nil && !errors.Is(err, context.Canceled):
			a.failRecognition(id, err)
		case errors.Is(err, context.Canceled):
			if a.rec.paused[id] {
				a.diagHookStep(opID, diagHookStagePause, "ok", diagHookCodeSubPaused, "", "")
			} else {
				a.diagHookStep(opID, diagHookStageCancelled, "cancelled", "", "", "")
			}
		}
		a.recognizeNext()
	})
}

func (a *app) completeRecognition(ctx context.Context, id, version, media, origin string, pending *study.Pending) (err error) {
	started := time.Now()
	mediaName := filepath.Base(media)
	model := asrModelFor(a.prefsOf(ctx).Model, pending.Language)
	a.logPerformance(performanceLogEntry{Event: "transcription", Status: "resumed", Media: mediaName, Model: model,
		AudioSeconds: pending.Total, FromSeconds: pending.Done})
	defer func() {
		a.logPerformance(performanceLogEntry{Event: "transcription", Status: performanceStatus(err), Media: mediaName, Model: model,
			ElapsedMS: time.Since(started).Milliseconds(), AudioSeconds: pending.Total, Error: performanceError(err)})
	}()
	engine, _, err := a.speechEngineFor(ctx, func(string) {}, pending.Language, whisperXOrigin(origin))
	if err != nil {
		return err
	}
	for {
		span, more := pending.Next(math.Float64frombits(a.rec.around.Load()))
		if !more {
			return nil
		}
		from := span.From
		window := pieceSeconds(from)
		pieceStarted := time.Now()
		srt, timed, next, done, e := recognizeSentenceSegments(ctx, engine, media, from, window, func(string, int) {})
		a.logTranscriptionPiece(media, model, from, window, next, srt, done, time.Since(pieceStarted), e)
		if e != nil {
			return e
		}
		finished := pending.Advance(from, next, done)
		a.post(func() { a.applyRecognizedMedia(id, version, media, srt, timed, from, next, done) })
		if finished {
			return nil
		}
	}
}

// failRecognition keeps why the recognition of an episode stopped, where the
// learner can see it and try again.
func (a *app) failRecognition(id string, err error) {
	opID := a.diagTaskID("subtitle:" + id)
	if opID == "" {
		opID = a.diagHookStart("sub", diagHookSourceSubtitle)
		a.diagHookRemember(opID, "subtitle:"+id, id)
	}
	code, dep := diagHookErrorCode(err)
	if code != diagHookCodeSubCPU {
		code, dep = diagHookCodeSubFail, diagHookDepRecognize
	}
	a.diagHookStep(opID, diagHookFailureStage(code, dep), "failed", code, dep, "")
	a.diagHookRemember(opID, id, "subtitle:"+id)
	a.reportError(fmt.Sprintf("语音转写中断：%s", err.Error()))
	a.noteFailure(failureKey{taskSubtitle, id}, err.Error(), func() { a.queueRecognition(id) })
}

// itemByID finds an episode of the library.
func (a *app) itemByID(id string) (item library.Item, ok bool) {
	for _, item := range a.items {
		if item.Episode.ID == id {
			return item, true
		}
	}
	return library.Item{}, false
}

// applyRecognized stores a piece of the transcript that began at from, in the
// episode it was asked for and only while that transcript is the one it was
// made for. The piece joins in time order, and the episode's account of what
// is still missing moves on.
func (a *app) applyRecognized(id, version string, srt []byte, from, next float64, done bool) {
	a.applyRecognizedChunk(id, version, srt, nil, from, next, done)
}

func (a *app) applyRecognizedChunk(id, version string, srt []byte, timed []study.Segment, from, next float64, done bool) {
	a.applyRecognizedMedia(id, version, "", srt, timed, from, next, done)
}

func (a *app) applyRecognizedMedia(id, version, media string, srt []byte, timed []study.Segment, from, next float64, done bool) {
	if a.closed {
		return
	}
	for i := range a.items {
		ep := &a.items[i].Episode
		if ep.ID != id || ep.Pending == nil || ep.TranscriptVersion != version || media != "" && ep.MediaPath != media {
			continue
		}
		more, err := study.ParseChunk(srt, ep.TranscriptVersion, len(ep.Segments))
		if err != nil {
			a.failRecognition(id, err)
			return
		}
		study.AttachWords(more, timed)
		ep.Segments = study.MergeChunk(ep.Segments, more)
		if ep.Pending.Advance(from, next, done) {
			ep.Pending = nil
			a.clearFailure(failureKey{taskSubtitle, id})
			if opID := a.diagTaskID("subtitle:" + id); opID != "" {
				a.diagHookStep(opID, diagHookStageDone, "ok", "", "", "")
				a.diagHookRemember(opID, id, "subtitle:"+id)
			}
		}
		if i == a.current {
			a.invalidatePracticeUnits()
		}
		if err := a.store.SaveEpisode(*ep); err != nil {
			a.reportError("转写结果未保存：" + err.Error())
			return
		}
		if len(more) > 0 && (a.prefs.AutoTranslate || a.translating(id) || a.translationIntent(id) != "") {
			a.queueTranslation(id)
		}
		return
	}
}

// watchCoverage runs each frame on the study page: when the learner has gone
// past what is recognised, recognition goes to them first, and the stretch it
// leaves is filled in later. It needs the whole media.
func (a *app) watchCoverage() {
	item := a.item()
	if item == nil || a.player == nil || a.media != mediaUsable || item.Episode.Pending == nil {
		return
	}
	at := a.player.Position().Seconds()
	a.rec.around.Store(math.Float64bits(at))
	if source.IsHead(item.Episode.MediaPath) || a.rec.paused[item.Episode.ID] {
		return
	}
	if !item.Episode.Pending.Jump(at) {
		return
	}
	if err := a.store.SaveEpisode(item.Episode); err != nil {
		a.reportError("转写进度未保存：" + err.Error())
	}
	if a.rec.running && a.rec.episode == item.Episode.ID && a.rec.cancel != nil {
		a.rec.restart = true
		a.rec.cancel()
		return
	}
	a.queueRecognition(item.Episode.ID)
}

// stopRecognition ends the recognition of one episode, such as when it is
// deleted, and drops it from the queue.
func (a *app) stopRecognition(id string) {
	queue := a.rec.queue[:0]
	for _, queued := range a.rec.queue {
		if queued != id {
			queue = append(queue, queued)
		}
	}
	a.rec.queue = queue
	if a.rec.running && a.rec.episode == id && a.rec.cancel != nil {
		a.rec.cancel()
	}
}

// cancelRecognition stops the running recognition and empties the queue.
func (a *app) cancelRecognition() {
	a.rec.queue = nil
	if a.rec.cancel != nil {
		a.rec.cancel()
	}
}

// recognitionShortLabel is the name of the recognition button where room is
// short; recognitionLabel gives the full state.
func recognitionShortLabel(active bool) string {
	if active {
		return "转写中"
	}
	return "继续转写"
}

// recognitionLabel says how far the recognition of an episode has come, or ""
// when its transcript is complete.
func recognitionLabel(ep study.Episode, active bool) string {
	if ep.Pending == nil {
		return ""
	}
	label := "转写中 " + clock(ep.Pending.Done)
	if !active {
		label = "继续转写 " + clock(ep.Pending.Done)
	}
	if ep.Pending.Total > 0 {
		label += " / " + clock(ep.Pending.Total)
	}
	return label
}
