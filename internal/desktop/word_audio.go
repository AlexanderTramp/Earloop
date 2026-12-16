package desktop

import (
	"context"
	"errors"
	"os"

	"earloop/internal/playback"
	"earloop/internal/study"
	"earloop/internal/tools"
	"earloop/internal/wordbook"
)

type wordAudio struct {
	id       string
	sentence bool
	page     page
	// loading is true while the voice or clip is prepared, before it plays.
	loading bool
	cancel  context.CancelFunc
	trace   *diagSpeechTrace
}

// wordAudioState is the loading and playing state of one audio button.
func (a *app) wordAudioState(id string, sentence bool) (loading, playing bool) {
	audio := a.lookup.audio
	if audio == nil || audio.id != id || audio.sentence != sentence || audio.page != a.page {
		return false, false
	}
	return audio.loading, !audio.loading
}

func (a *app) playingWordAudio(id string, sentence bool) bool {
	_, playing := a.wordAudioState(id, sentence)
	return playing
}

func (a *app) loadingWordAudio(id string, sentence bool) bool {
	loading, _ := a.wordAudioState(id, sentence)
	return loading
}

func (a *app) stopWordAudio() {
	if audio := a.lookup.audio; audio != nil {
		audio.trace.stop()
		audio.cancel()
		a.lookup.audio = nil
	}
}

func (a *app) startWordAudio(id string, sentence bool, play func(context.Context, func()) error) {
	a.startAudioSource(id, sentence, true, diagSpeechSourceWord, play)
}

// startPhraseAudio plays a phrase without touching the episode: the video or
// audio that is playing goes on, unlike the word book, where a word is heard
// instead of the sentence.
func (a *app) startPhraseAudio(id string, play func(context.Context, func()) error) {
	a.startAudioSource(id, false, false, diagSpeechSourcePhrase, play)
}

// startAudio plays one word, phrase or sentence. play calls started when the
// audio actually begins; until then the button shows a spinner instead of a
// stop control.
func (a *app) startAudio(id string, sentence, pause bool, play func(context.Context, func()) error) {
	a.startAudioSource(id, sentence, pause, "", play)
}

// startAudioSource starts one word, phrase or sentence attempt. A known source
// opens a play operation in the local diagnostic journal; direct callers
// outside these three paths keep no diagnostic record.
func (a *app) startAudioSource(id string, sentence, pause bool, source string, play func(context.Context, func()) error) {
	if a.playingWordAudio(id, sentence) || a.loadingWordAudio(id, sentence) {
		a.stopWordAudio()
		return
	}
	a.stopWordAudio()
	if pause {
		a.playWhenReady = false
		if a.player != nil {
			a.player.Pause()
		}
	}
	var trace *diagSpeechTrace
	if source != "" {
		trace = newDiagSpeechTrace(a, a.diagHookStart("play", source))
	}
	ctx, cancel := context.WithCancel(diagSpeechWithTrace(context.Background(), trace))
	audio := &wordAudio{id: id, sentence: sentence, page: a.page, loading: true, cancel: cancel, trace: trace}
	a.lookup.audio = audio
	var err error
	a.background(func() {
		defer cancel()
		err = play(ctx, func() {
			a.post(func() {
				if a.lookup.audio == audio {
					audio.loading = false
				}
			})
		})
	}, func() {
		trace.finish(err)
		if a.lookup.audio != audio {
			return
		}
		a.lookup.audio = nil
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, errComponentDeferred) {
			a.reportError("播放失败：" + err.Error())
		}
	})
}

func (a *app) canSpeak() bool { return a.shortSpeech != nil || a.speak != nil }

func (a *app) reviewVoice() func(context.Context, string, func()) error {
	return a.speechPlayer(false)
}

func (a *app) speechPlayer(word bool) func(context.Context, string, func()) error {
	if a.shortSpeech != nil {
		var synth synthSound
		if word {
			synth = a.wordSynth(false)
		} else {
			synth = a.shortSynth(false)
		}
		return func(ctx context.Context, text string, started func()) error {
			sound, err := synth(ctx, text)
			if err != nil {
				return err
			}
			return playback.PlaySound(diagSpeechWithProgress(ctx), sound, diagSpeechPlayStarted(ctx, started))
		}
	}
	if local := a.speak; local != nil {
		return func(ctx context.Context, text string, started func()) error {
			diagSpeechTraceFrom(ctx).noteLocalCall()
			if started != nil {
				started()
			}
			return local(ctx, text)
		}
	}
	return nil
}

func (a *app) speakWord(id, text string) {
	if voice := a.speechPlayer(true); voice != nil {
		a.startAudioSource(id, false, true, diagSpeechSourceWord, func(ctx context.Context, started func()) error {
			return voice(ctx, text, started)
		})
	}
}

// speakWordOver reads a word book entry over the episode instead of in place
// of it: the word is heard, the episode goes on.
func (a *app) speakWordOver(id, text string) {
	if voice := a.speechPlayer(true); voice != nil {
		a.startAudioSource(id, false, false, diagSpeechSourceWord, func(ctx context.Context, started func()) error {
			return voice(ctx, text, started)
		})
	}
}

// speakPhrase reads a grammar phrase over the episode instead of in place of
// it: playback keeps its position and goes on.
func (a *app) speakPhrase(id, text string) {
	if voice := a.reviewVoice(); voice != nil {
		a.startPhraseAudio(id, func(ctx context.Context, started func()) error {
			return voice(ctx, text, started)
		})
	}
}

// playSavedSentenceOver plays a word book sentence over the episode instead of
// in place of it: playback keeps its position and goes on.
func (a *app) playSavedSentenceOver(word wordbook.Word, index int) {
	a.playSavedSentenceAudio(word, index)
}

func (a *app) playSavedSentenceAudio(word wordbook.Word, index int) {
	var episode study.Episode
	if index >= 0 {
		episode = a.items[index].Episode
	}
	start, end := word.Start, word.End
	if end <= start {
		for _, segment := range episode.Segments {
			if segment.Start == start && segment.Text == word.Sentence {
				end = segment.End
				break
			}
		}
	}
	voice := a.reviewVoice()
	a.startAudioSource(word.ID, true, false, diagSpeechSourceSentence, func(ctx context.Context, started func()) error {
		return a.playEpisodeClip(ctx, episode, start, end, word.Sentence, voice, started)
	})
}

// playEpisodeClip plays one sentence of an episode on its own, falling back to
// voice when the media or its timestamps are gone. It never touches the player
// that is playing now; the caller decides whether the episode pauses.
func (a *app) playEpisodeClip(ctx context.Context, episode study.Episode, start, end float64, text string, voice func(context.Context, string, func()) error, started func()) error {
	trace := diagSpeechTraceFrom(ctx)
	trace.noteClipPhase()
	info, err := os.Stat(episode.MediaPath)
	if err != nil || info.IsDir() || start < 0 || end <= start ||
		episode.MediaModified != 0 && (info.Size() != episode.MediaSize || info.ModTime().UnixNano() != episode.MediaModified) {
		if voice != nil {
			return voice(ctx, text, started)
		}
		return errors.New("原声文件或句子时间不可用")
	}
	ffmpeg, err := a.ensureTool(ctx, func(string) {}, tools.FFmpeg)
	if err != nil {
		return err
	}
	trace.noteOriginalClip()
	return playback.PlayAudioClip(diagSpeechWithProgress(ctx), ffmpeg, episode.MediaPath, seconds(start), seconds(end), diagSpeechPlayStarted(ctx, started))
}
