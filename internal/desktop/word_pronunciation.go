package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"earloop/internal/playback"
	"earloop/internal/speech"
	"earloop/internal/tools"
	"github.com/egoist/mygo/audio"
)

// Keep one interactive Kokoro instance warm across clicks. A document has
// its own worker so a long narration never holds the interactive lock.
type shortSpeech struct {
	mu     sync.Mutex
	engine *narrationEngine
	sid    int
	closed bool
}

func (s *shortSpeech) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.engine != nil {
		s.engine.close()
		s.engine = nil
	}
}

type synthSound func(context.Context, string) (*audio.Sound, error)

// Snapshot the voice on the UI thread. Synthesis and disk I/O run in workers.
func (a *app) shortSynth(preload bool) synthSound {
	prefs, hooks, s := a.prefs, a.narration.offline, a.shortSpeech
	sid := narrationVoiceID(prefs.NarrationVoice)
	return func(ctx context.Context, text string) (*audio.Sound, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.closed || ctx.Err() != nil {
			return nil, context.Canceled
		}
		trace := diagSpeechTraceFrom(ctx)
		trace.noteSynthStart()
		if s.engine == nil || s.sid != sid {
			ctx = withPrefs(ctx, prefs)
			if hooks.ensureTool == nil {
				if preload {
					if _, ok := a.toolbox().Find(tools.KokoroModel); !ok {
						return nil, errComponentDeferred
					}
				}
				if err := a.consent(ctx, func(string) {}, tools.KokoroModel); err != nil {
					return nil, err
				}
			}
			if s.engine != nil {
				s.engine.close()
				s.engine = nil
			}
			engine, err := a.openNarrationEngine(ctx, hooks, sid, func(string) {})
			if err != nil {
				return nil, err
			}
			s.engine, s.sid = engine, sid
		}
		var samples []float32
		for _, chunk := range speech.SplitOfflineSpeechText(text) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			pcm, err := s.engine.synthesize(ctx, chunk, sid)
			if err != nil {
				return nil, err
			}
			if len(pcm) == 0 {
				return nil, errors.New("离线朗读没有生成音频")
			}
			for _, sample := range pcm {
				samples = append(samples, float32(sample)/32768)
			}
		}
		sound := audio.NewSound(24000, 1, samples)
		trace.noteSynthDone()
		return sound, nil
	}
}

const wordAudioFolder = "word-audio"

func (a *app) wordSynth(preload bool) synthSound {
	info := a.wordSynthInfo(preload)
	return func(ctx context.Context, word string) (*audio.Sound, error) {
		sound, cached, err := info(ctx, word)
		if cached {
			diagSpeechTraceFrom(ctx).noteCache()
		}
		return sound, err
	}
}

// wordSynthInfo also reports whether the sound came from the local cache, so
// a prepared pronunciation keeps its provenance when the learner hears it.
func (a *app) wordSynthInfo(preload bool) func(context.Context, string) (*audio.Sound, bool, error) {
	dir, voice, synth := filepath.Join(a.dataDir, wordAudioFolder), narrationVoiceChoice(a.prefs.NarrationVoice), a.shortSynth(preload)
	return func(ctx context.Context, word string) (*audio.Sound, bool, error) {
		path := filepath.Join(dir, speech.OfflinePartKey(voice, word)+".wav")
		if data, err := os.ReadFile(path); err == nil {
			if sound, err := audio.DecodeSound(data); err == nil && sound.Duration() > 0 {
				return sound, true, nil
			}
		}
		sound, err := synth(ctx, word)
		if err != nil {
			return nil, false, err
		}
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		// Failure to persist a pronunciation must not prevent hearing it.
		savePronunciation(ctx, path, sound)
		return sound, false, nil
	}
}

func savePronunciation(ctx context.Context, path string, sound *audio.Sound) {
	dir := filepath.Dir(path)
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	f, err := os.CreateTemp(dir, ".word-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	err = sound.WriteWAV(f)
	if f.Close() == nil && err == nil && ctx.Err() == nil {
		_ = os.Rename(f.Name(), path)
	}
}

type wordPronunciation struct {
	cancel      context.CancelFunc
	ready       chan struct{}
	sound       *audio.Sound // published by closing ready
	cached      bool
	synthesized bool
}

func (r *wordRound) releasePronunciation() {
	if r.pronunciation != nil {
		r.pronunciation.cancel()
		r.pronunciation = nil
	}
}

// The question and its result share one preparation, even for an early click.
func (a *app) preparePronunciation(r *wordRound) {
	if a.shortSpeech == nil || r.finished() {
		return
	}
	word, info := r.id(), a.wordSynthInfo(true)
	ctx, cancel := context.WithCancel(context.Background())
	p := &wordPronunciation{cancel: cancel, ready: make(chan struct{})}
	r.pronunciation = p
	a.background(func() {
		defer close(p.ready)
		defer cancel()
		// Do not prompt for downloads until the learner actually asks to listen.
		sound, cached, _ := info(ctx, word)
		p.sound = sound
		p.cached = sound != nil && cached
		p.synthesized = sound != nil && !cached
	}, func() {})
}

func (a *app) playReviewWord(r *wordRound) {
	word, p := r.id(), r.pronunciation
	if p == nil {
		a.speakWordOver(word, word)
		return
	}
	retry := a.wordSynth(false)
	a.startAudioSource(word, false, false, diagSpeechSourceWord, func(ctx context.Context, started func()) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-p.ready:
		}
		trace := diagSpeechTraceFrom(ctx)
		sound := p.sound
		if sound != nil {
			trace.notePrepared(p.cached)
		} else {
			var err error
			sound, err = retry(ctx, word)
			if err != nil {
				return err
			}
		}
		return playback.PlaySound(diagSpeechWithProgress(ctx), sound, diagSpeechPlayStarted(ctx, started))
	})
}
