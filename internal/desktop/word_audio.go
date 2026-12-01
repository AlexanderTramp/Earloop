package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"

	"earloop/internal/playback"
	"earloop/internal/speech"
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
		audio.cancel()
		a.lookup.audio = nil
	}
}

func (a *app) startWordAudio(id string, sentence bool, play func(context.Context, func()) error) {
	a.startAudio(id, sentence, true, play)
}

// startPhraseAudio plays a phrase without touching the episode: the video or
// audio that is playing goes on, unlike the word book, where a word is heard
// instead of the sentence.
func (a *app) startPhraseAudio(id string, play func(context.Context, func()) error) {
	a.startAudio(id, false, false, play)
}

// startAudio plays one word, phrase or sentence. play calls started when the
// audio actually begins; until then the button shows a spinner instead of a
// stop control.
func (a *app) startAudio(id string, sentence, pause bool, play func(context.Context, func()) error) {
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
	ctx, cancel := context.WithCancel(context.Background())
	audio := &wordAudio{id: id, sentence: sentence, page: a.page, loading: true, cancel: cancel}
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
		if a.lookup.audio != audio {
			return
		}
		a.lookup.audio = nil
		if err != nil && !errors.Is(err, context.Canceled) {
			a.reportError("播放失败：" + err.Error())
		}
	})
}

func speakWithEdge(ctx context.Context, text string, started func()) error {
	data, err := speech.EdgeMP3(ctx, text)
	if err != nil {
		return fmt.Errorf("Edge 在线朗读失败：%w", err)
	}
	if started != nil {
		started()
	}
	return playback.PlayAudio(ctx, bytes.NewReader(data))
}

func (a *app) canSpeak() bool {
	return a.speak != nil || a.prefs.EdgeSpeech && a.edgeSpeak != nil
}

func (a *app) reviewVoice() func(context.Context, string, func()) error {
	online, local := a.edgeSpeak, a.speak
	if online == nil || !a.prefs.EdgeSpeech {
		if local == nil {
			return nil
		}
		return func(ctx context.Context, text string, started func()) error {
			if started != nil {
				started()
			}
			return local(ctx, text)
		}
	}
	return func(ctx context.Context, text string, started func()) error {
		err := online(ctx, text, started)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil || local == nil {
			return err
		}
		if started != nil {
			started()
		}
		if localErr := local(ctx, text); localErr != nil {
			return errors.Join(err, localErr)
		}
		return nil
	}
}

func (a *app) speakWord(id, text string) {
	if voice := a.reviewVoice(); voice != nil {
		a.startWordAudio(id, false, func(ctx context.Context, started func()) error {
			return voice(ctx, text, started)
		})
	}
}

// speakWordOver reads a word book entry over the episode instead of in place
// of it: the word is heard, the episode goes on.
func (a *app) speakWordOver(id, text string) {
	if voice := a.reviewVoice(); voice != nil {
		a.startAudio(id, false, false, func(ctx context.Context, started func()) error {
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
	a.startAudio(word.ID, true, false, func(ctx context.Context, started func()) error {
		return a.playEpisodeClip(ctx, episode, start, end, word.Sentence, voice, started)
	})
}

// playEpisodeClip plays one sentence of an episode on its own, falling back to
// voice when the media or its timestamps are gone. It never touches the player
// that is playing now; the caller decides whether the episode pauses.
func (a *app) playEpisodeClip(ctx context.Context, episode study.Episode, start, end float64, text string, voice func(context.Context, string, func()) error, started func()) error {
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
	return playback.PlayAudioClip(ctx, ffmpeg, episode.MediaPath, seconds(start), seconds(end), started)
}
