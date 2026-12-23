package desktop

import (
	"context"
	"encoding/json"
	"errors"

	"earloop/internal/library"
	"earloop/internal/source"
	"earloop/internal/study"
	"earloop/internal/tools"
	"earloop/internal/transcribe"
)

// wordAlignState tracks silent background word-level timestamp alignment for
// episodes that came with official sentence-only subtitles (no Segment.Words).
// It keeps the official text and punctuation untouched and only fills Words.
type wordAlignState struct {
	running bool
	episode string
	cancel  context.CancelFunc
	// tried remembers transcript versions already attempted in this session so
	// an episode that fails to align is not retried on every frame.
	tried map[string]bool
	// runner overrides episodeWords in tests.
	runner func(ctx context.Context, store *library.Store, ep study.Episode) ([]study.TimedWord, error)
}

func wordAlignKey(ep study.Episode) string {
	return ep.ID + "|" + ep.TranscriptVersion
}

// needsWordAlignment reports whether ep is a finished English episode with
// playable media whose segments still lack word-level timestamps.
func needsWordAlignment(ep study.Episode) bool {
	if ep.ID == "" || ep.Pending != nil || ep.MediaPath == "" || source.IsHead(ep.MediaPath) || !isEnglish(ep) || len(ep.Segments) == 0 {
		return false
	}
	for _, s := range ep.Segments {
		if len(s.Words) == 0 && len(study.SpokenWordSpans(s.Text)) > 0 {
			return true
		}
	}
	return false
}

// canAlignSilently reports whether all local tools needed for word alignment
// are already installed, so silent alignment never triggers an unexpected
// component download prompt.
func (a *app) canAlignSilently() bool {
	if a.wordAlign.runner != nil {
		return true
	}
	model := asrModelFor(a.prefs.Model, "en")
	if transcribe.FindWhisperX() != "" {
		// The background aligner never triggers extra WhisperX model
		// downloads: it runs only after this model's models were approved.
		return a.whisperXApprovedFor(model, "en")
	}
	box := a.toolbox()
	if _, ok := box.Find(tools.CrispASR); !ok {
		return false
	}
	if _, ok := box.Find("model:" + model); !ok {
		return false
	}
	_, ok := box.Find(tools.FFmpeg)
	return ok
}

// watchWordAlignment runs on the study page and quietly queues word-level
// alignment for the current episode when it uses official sentence-only
// subtitles and Whisper is already available locally.
func (a *app) watchWordAlignment() {
	if a.closed || a.wordAlign.running || a.rec.running {
		return
	}
	item := a.item()
	if item == nil {
		return
	}
	ep := item.Episode
	if !needsWordAlignment(ep) {
		return
	}
	key := wordAlignKey(ep)
	if a.wordAlign.tried[key] {
		return
	}
	// If word timestamps are already cached from an earlier pass, apply them
	// even without checking for the Whisper binary.
	if a.applyCachedWordAlignment(ep) {
		return
	}
	if !a.canAlignSilently() {
		return
	}
	a.queueWordAlignment(ep)
}

func (a *app) applyCachedWordAlignment(ep study.Episode) bool {
	if a.store == nil {
		return false
	}
	cached, _ := a.store.AIResult(speechWordsKey(ep))
	if cached == "" {
		return false
	}
	var heard []study.TimedWord
	if json.Unmarshal([]byte(cached), &heard) != nil || len(heard) == 0 {
		return false
	}
	a.markWordAlignTried(wordAlignKey(ep))
	a.applyWordAlignment(ep.ID, ep.TranscriptVersion, heard)
	return true
}

func (a *app) markWordAlignTried(key string) {
	if a.wordAlign.tried == nil {
		a.wordAlign.tried = map[string]bool{}
	}
	a.wordAlign.tried[key] = true
}

func (a *app) queueWordAlignment(ep study.Episode) {
	if a.closed || a.wordAlign.running {
		return
	}
	key := wordAlignKey(ep)
	a.markWordAlignTried(key)
	ctx, cancel := context.WithCancel(withPrefs(context.Background(), a.prefs))
	a.wordAlign.running = true
	a.wordAlign.episode = ep.ID
	a.wordAlign.cancel = cancel
	store := a.store
	runner := a.wordAlign.runner
	if runner == nil {
		runner = func(ctx context.Context, store *library.Store, ep study.Episode) ([]study.TimedWord, error) {
			return a.episodeWords(ctx, store, ep, func(string) {})
		}
	}
	var heard []study.TimedWord
	var err error
	a.background(func() {
		defer cancel()
		heard, err = runner(ctx, store, ep)
	}, func() {
		a.wordAlign.running = false
		a.wordAlign.episode = ""
		a.wordAlign.cancel = nil
		if err != nil || len(heard) == 0 || errors.Is(err, context.Canceled) {
			return
		}
		a.applyWordAlignment(ep.ID, ep.TranscriptVersion, heard)
	})
}

func (a *app) applyWordAlignment(id, version string, heard []study.TimedWord) {
	if a.closed || len(heard) == 0 {
		return
	}
	for i := range a.items {
		ep := &a.items[i].Episode
		if ep.ID != id || ep.TranscriptVersion != version || ep.Pending != nil {
			continue
		}
		filled, err := study.AlignWordsOntoSegments(ep.Segments, heard)
		if err != nil || filled == 0 {
			return
		}
		if a.store != nil {
			_ = a.store.SaveEpisode(*ep)
		}
		return
	}
}
