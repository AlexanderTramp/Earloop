package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"earloop/internal/library"
	"earloop/internal/study"
	"earloop/internal/transcribe"
	"github.com/egoist/mygo/ui"
)

// speechResegment is the whole-episode correction that listens to the audio:
// Whisper times every word, and the transcript is cut into sentences where the
// speaker really stopped. It runs on this machine and sends nothing anywhere.
type speechResegment struct {
	cancel context.CancelFunc
	// basis is the transcript the recognition was started against.
	basis *segmentationBasis
	// status is the progress while running, then the outcome.
	status   string
	running  bool
	segments []study.Segment
	mapping  map[string]string
}

// speechWordsKey names the cached word timing of one media file and subtitle
// layout, so a second correction (or an undo followed by a redo) does not
// listen again, and changing the transcript re-aligns its speech spans.
func speechWordsKey(ep study.Episode) string {
	return "speech-words:v2:" + study.Digest([]byte(fmt.Sprintf("%s|%d|%d|%s", ep.ID, ep.MediaSize, ep.MediaModified, ep.TranscriptVersion)))
}

const (
	// speechGapSeconds is the minimum subtitle-free gap (such as intro music
	// or a long break) that splits word alignment into separate audio spans.
	speechGapSeconds = 1.5
	// speechPadSeconds adds breathing room around each speech span without
	// overlapping a neighbour.
	speechPadSeconds = 0.2
)

// cancelSpeechResegment stops a running recognition and forgets its result.
func (a *app) cancelSpeechResegment() {
	if job := a.segmentation.speech; job != nil && job.cancel != nil {
		job.cancel()
	}
	a.segmentation.speech = nil
}

// startSpeechResegment recognises the episode's audio word by word off the UI
// thread, rebuilds the sentences from it, and leaves a preview to apply.
func (a *app) startSpeechResegment() {
	a.cancelSpeechResegment()
	s := &a.segmentation
	basis, err := a.episodeSegmentationBasis()
	item := a.item()
	switch {
	case err != nil:
		s.speech = &speechResegment{status: err.Error()}
		return
	case item.Episode.Pending != nil:
		s.speech = &speechResegment{status: "字幕仍在转写，请等转写完成后再按语音断句。"}
		return
	case item.Episode.MediaPath == "":
		s.speech = &speechResegment{status: "没有可用的音频文件。"}
		return
	}
	ctx, cancel := context.WithCancel(withPrefs(context.Background(), a.prefs))
	job := &speechResegment{cancel: cancel, basis: basis, running: true, status: "正在准备语音识别…"}
	s.speech = job
	episode, store := item.Episode, a.store
	report := a.progressReporter(func(text string) {
		if a.segmentation.speech == job {
			job.status = text
		}
	})
	var (
		segments []study.Segment
		mapping  map[string]string
		runErr   error
	)
	a.background(func() {
		var heard []study.TimedWord
		if heard, runErr = a.episodeWords(ctx, store, episode, report); runErr == nil {
			segments, mapping, runErr = study.ResegmentByWords(basis.source, heard)
		}
	}, func() {
		if a.segmentation.speech != job {
			return
		}
		cancel()
		job.running = false
		switch {
		case errors.Is(runErr, context.Canceled):
			a.segmentation.speech = nil
		case runErr != nil:
			job.status = "未更改字幕：" + runErr.Error()
		case !a.episodeSegmentationMatches(basis):
			job.status = "字幕已变化，请重新开始；当前字幕保持不变。"
		case slicesEqualSegments(segments, basis.source):
			job.status = "按语音断句的结果与当前相同，无需更改。"
		default:
			job.segments, job.mapping = segments, mapping
			job.status = fmt.Sprintf("预览已准备好：当前 %d 句 → %d 句，尚未应用。", len(basis.source), len(segments))
		}
	})
}

// episodeWords is the episode's speech word by word with the time each word
// was said at, from the cache or from listening to the whole audio.
func (a *app) episodeWords(ctx context.Context, store *library.Store, ep study.Episode, report func(string)) ([]study.TimedWord, error) {
	key := speechWordsKey(ep)
	if store != nil {
		if cached, _ := store.AIResult(key); cached != "" {
			var words []study.TimedWord
			if json.Unmarshal([]byte(cached), &words) == nil && len(words) > 0 {
				return words, nil
			}
		}
	}
	engine, _, err := a.speechEngine(ctx, report, "en")
	if err != nil {
		return nil, err
	}
	engine.Words = true
	spans := study.SpeechSpans(ep.Segments, speechGapSeconds, speechPadSeconds)
	var words []study.TimedWord
	if len(spans) > 0 {
		var totalDur float64
		for _, sp := range spans {
			totalDur += sp.End - sp.Start
		}
		var doneDur float64
		for _, sp := range spans {
			spanLen := sp.End - sp.Start
			if spanLen <= 0 {
				continue
			}
			for from := sp.Start; from < sp.End-0.05; {
				remaining := sp.End - from
				window := min(remaining, laterPieceSeconds)
				exact := remaining <= laterPieceSeconds
				progressBase := doneDur + (from - sp.Start)
				progress := func(stage string, percent int) {
					if percent < 0 || totalDur <= 0 {
						report(stage + "…")
						return
					}
					overall := int(min(progressBase+window*float64(percent)/100, totalDur) / totalDur * 100)
					report(fmt.Sprintf("%s %d%%（整集）", stage, overall))
				}
				var (
					srt  []byte
					next float64
					done bool
					err  error
				)
				if exact {
					srt, next, done, err = engine.StepExact(ctx, ep.MediaPath, from, window, progress)
				} else {
					srt, next, done, err = engine.Step(ctx, ep.MediaPath, from, window, progress)
				}
				if err != nil {
					return nil, err
				}
				if len(srt) > 0 {
					cues, err := study.ParseChunk(srt, "words", 0)
					if err != nil {
						return nil, err
					}
					for _, cue := range cues {
						words = append(words, study.TimedWord{Text: strings.TrimSpace(cue.Text), Start: cue.Start, End: cue.End})
					}
				}
				if exact || done {
					break
				}
				from = max(next, from+1)
			}
			doneDur += spanLen
		}
	} else {
		total := transcribe.Duration(ctx, engine.FFmpeg, ep.MediaPath)
		for from := 0.; ; {
			position := from
			progress := func(stage string, percent int) {
				if percent < 0 || total <= 0 {
					report(stage + "…")
					return
				}
				overall := int(min(position+laterPieceSeconds*float64(percent)/100, total) / total * 100)
				report(fmt.Sprintf("%s %d%%（整集）", stage, overall))
			}
			srt, next, done, err := engine.Step(ctx, ep.MediaPath, from, laterPieceSeconds, progress)
			if err != nil {
				return nil, err
			}
			if len(srt) > 0 {
				cues, err := study.ParseChunk(srt, "words", 0)
				if err != nil {
					return nil, err
				}
				for _, cue := range cues {
					words = append(words, study.TimedWord{Text: strings.TrimSpace(cue.Text), Start: cue.Start, End: cue.End})
				}
			}
			if done {
				break
			}
			from = max(next, from+1)
		}
	}
	if len(words) == 0 {
		return nil, errors.New("没有识别出语音内容")
	}
	if store != nil && ctx.Err() == nil {
		if data, err := json.Marshal(words); err == nil {
			_ = store.SaveAIResult(key, string(data))
		}
	}
	return words, nil
}

// applySpeechResegment writes the previewed sentences as a new transcript
// version, carrying the learning state over, with the same undo as AI
// correction.
func (a *app) applySpeechResegment() {
	s := &a.segmentation
	job := s.speech
	if job == nil || len(job.segments) == 0 {
		return
	}
	if !a.episodeSegmentationMatches(job.basis) {
		job.status, job.segments = "字幕已变化，请重新开始；当前字幕保持不变。", nil
		return
	}
	if !a.segmentationStopped() {
		job.status = "请先停止播放、跟读和录音，再应用字幕纠正。"
		return
	}
	if a.commitTranscriptRewrite(job.segments, job.mapping, "已按语音重新断句；原始字幕保留为上一版本，可撤销。") {
		job.status, job.segments, s.message = s.message, nil, ""
		return
	}
	job.status = s.message
}

// speechResegmentSection is the offline correction at the top of the
// whole-episode dialog.
func (a *app) speechResegmentSection(c *ui.Context) {
	job := a.segmentation.speech
	ui.Column(c.Key("speech-resegment")).FillWidth().Gap(space2).Children(func() {
		ui.Text(c, "按语音重新断句").FontSize(fontTitle).Bold()
		if job != nil && job.status != "" {
			ui.Text(c, job.status).FillWidth().FontSize(fontBody).LineHeight(lineHeight)
		}
		ui.Row(c.Key("speech-actions")).FillWidth().Wrap().Gap(space2).Children(func() {
			switch {
			case job != nil && job.running:
				if button(c, "speech-cancel", "取消识别", "", secondaryButton).Height(heightLarge).Clicked() {
					a.cancelSpeechResegment()
					a.segmentation.speech = &speechResegment{status: "已取消，当前字幕保持不变。"}
				}
			case job != nil && len(job.segments) > 0:
				if button(c, "speech-apply", "应用语音断句", "", primaryButton).Height(heightLarge).Disabled(!a.segmentationStopped()).Clicked() {
					a.applySpeechResegment()
				}
				if button(c, "speech-redo", "重新识别", "", secondaryButton).Height(heightLarge).Clicked() {
					a.startSpeechResegment()
				}
			default:
				label := "开始语音断句"
				if job != nil {
					label = "重试"
				}
				if button(c, "speech-start", label, "", primaryButton).Height(heightLarge).Clicked() {
					a.startSpeechResegment()
				}
			}
		})
	})
}
