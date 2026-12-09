package desktop

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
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
// the piece in progress.
func (a *app) recognizeRest(id string) {
	item, ok := a.itemByID(id)
	if !ok || item.Episode.Pending == nil {
		return
	}
	pending, media := *item.Episode.Pending, item.Episode.MediaPath
	ctx, cancel := context.WithCancel(withPrefs(context.Background(), a.prefs))
	a.rec.running, a.rec.episode, a.rec.cancel = true, id, cancel
	var err error
	a.background(func() {
		defer cancel()
		started := time.Now()
		mediaName := filepath.Base(media)
		model := asrModelFor(a.prefsOf(ctx).Model, pending.Language)
		a.logPerformance(performanceLogEntry{Event: "transcription", Status: "resumed", Media: mediaName, Model: model,
			AudioSeconds: pending.Total, FromSeconds: pending.Done})
		defer func() {
			a.logPerformance(performanceLogEntry{Event: "transcription", Status: performanceStatus(err), Media: mediaName, Model: model,
				ElapsedMS: time.Since(started).Milliseconds(), AudioSeconds: pending.Total, Error: performanceError(err)})
		}()
		engine, _, e := a.speechEngine(ctx, func(string) {}, pending.Language)
		if e != nil {
			err = e
			return
		}
		for from, done := pending.Done, false; !done && err == nil; {
			var srt []byte
			var next float64
			window := pieceSeconds(from)
			pieceStarted := time.Now()
			srt, next, done, err = recognizeSentences(ctx, engine, media, from, window, func(string, int) {})
			a.logTranscriptionPiece(media, model, from, window, next, srt, done, time.Since(pieceStarted), err)
			if err != nil {
				return
			}
			from = next
			last := done
			a.post(func() { a.appendRecognized(id, srt, next, last) })
		}
	}, func() {
		a.rec.running, a.rec.cancel = false, nil
		if err != nil && !errors.Is(err, context.Canceled) {
			a.reportError(fmt.Sprintf("语音转写中断：%s", err.Error()))
		}
		a.recognizeNext()
	})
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

// appendRecognized adds a recognised piece to the end of its episode and
// stores it. next is where recognition reached; done says the media ended.
func (a *app) appendRecognized(id string, srt []byte, next float64, done bool) {
	if a.closed {
		return
	}
	for i := range a.items {
		ep := &a.items[i].Episode
		if ep.ID != id || ep.Pending == nil {
			continue
		}
		more, err := study.ParseChunk(srt, ep.TranscriptVersion, len(ep.Segments))
		if err != nil {
			a.reportError("语音转写失败：" + err.Error())
			return
		}
		ep.Segments = append(ep.Segments, more...)
		if done {
			ep.Pending = nil
		} else {
			ep.Pending.Done = next
		}
		if err := a.store.SaveEpisode(*ep); err != nil {
			a.reportError("转写结果未保存：" + err.Error())
			return
		}
		if len(more) > 0 && (a.prefs.AutoTranslate || a.translating(id)) {
			a.queueTranslation(id)
		}
		return
	}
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
