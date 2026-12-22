package desktop

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"

	"earloop/internal/source"
	"earloop/internal/study"
	"earloop/internal/transcribe"
	"github.com/egoist/mygo/ui"
)

// retranscribeLanguages are the choices of the retranscription dialog. Auto
// lets Whisper detect the language from the audio itself.
var retranscribeLanguages = []struct{ id, name string }{
	{transcribe.Auto, "自动识别"},
	{"en", "英语"},
	{"zh", "中文"},
}

// retranscribeState is the dialog and background job for writing an
// episode's subtitles again from its downloaded media.
type retranscribeState struct {
	open     bool
	language string
	job      *retranscribeJob
}

// retranscribeJob is one whole-episode recognition run. Its result stays here
// until the learner confirms it, so the current transcript is untouched while
// recognition runs, fails or is cancelled.
type retranscribeJob struct {
	cancel     context.CancelFunc
	cancelling bool
	cancelled  bool
	basis      *segmentationBasis
	media      string
	language   string
	origin     string
	running    bool
	status     string
	segments   []study.Segment
	mapping    map[string]string
	diagID     string
}

func retranscribeLanguageIndex(language string) int {
	for i, option := range retranscribeLanguages {
		if option.id == language {
			return i
		}
	}
	return 0
}

func (a *app) cancelRetranscription() {
	job := a.retr.job
	if job == nil {
		return
	}
	if job.running {
		job.cancelling = true
		job.cancelled = true
		job.status = "正在取消…"
	}
	if job.cancel != nil {
		job.cancel()
	}
}

// startRetranscription transcribes the episode's already downloaded media
// again on this machine. The running job is checked first so repeated clicks
// never start a second worker.
func (a *app) startRetranscription() {
	if a.retr.job != nil && a.retr.job.running {
		return
	}
	item := a.item()
	if item == nil {
		return
	}
	if a.retr.language == "" {
		a.retr.language = a.defaultRetranscribeLanguage()
	}
	basis, err := a.episodeSegmentationBasis()
	if err != nil {
		a.retr.job = &retranscribeJob{status: err.Error()}
		return
	}
	switch {
	case item.Episode.Pending != nil:
		a.retr.job = &retranscribeJob{basis: basis, status: "字幕仍在转写，请等转写完成后再重新转写。"}
		return
	case item.Episode.MediaPath == "":
		a.retr.job = &retranscribeJob{basis: basis, status: "没有可用的媒体文件。"}
		return
	}
	if _, err := os.Stat(item.Episode.MediaPath); err != nil {
		a.retr.job = &retranscribeJob{basis: basis, status: "没有可用的媒体文件。"}
		return
	}
	if a.player != nil && a.player.Playing() {
		a.player.Pause()
	}
	a.playWhenReady = false
	language := a.retr.language
	opID := a.diagHookStart("sub", diagHookSourceSubtitle)
	a.diagHookRemember(opID, "subtitle:"+item.Episode.ID, item.Episode.ID)
	ctx, cancel := context.WithCancel(withPrefs(context.Background(), a.prefs))
	ctx = diagHookWithOp(ctx, opID)
	job := &retranscribeJob{
		cancel: cancel, basis: basis, media: item.Episode.MediaPath, language: language,
		running: true, status: "正在准备语音识别…", diagID: opID,
	}
	a.retr.job = job
	tracker := &diagStageTracker{}
	report := a.progressReporter(func(text string) {
		tracker.step(a, opID, text)
		a.retranscriptionProgress(job, text)
	})
	var (
		segments []study.Segment
		mapping  map[string]string
		origin   string
		runErr   error
	)
	a.background(func() {
		segments, mapping, origin, runErr = a.retranscribeMedia(ctx, report, basis, job.media, language)
	}, func() {
		a.finishRetranscription(job, segments, mapping, origin, runErr)
	})
}

// retranscriptionProgress shows a running job's current stage, but never
// replaces a cancel or finished state with a late update.
func (a *app) retranscriptionProgress(job *retranscribeJob, text string) {
	if a.retr.job == job && job.running && !job.cancelling {
		job.status = text
	}
}

// finishRetranscription publishes one run's outcome, unless the dialog or
// episode moved on while it was working.
func (a *app) finishRetranscription(job *retranscribeJob, segments []study.Segment, mapping map[string]string, origin string, runErr error) {
	if job.cancel != nil {
		job.cancel()
		job.cancel = nil
	}
	if job.diagID != "" {
		switch {
		case job.cancelled || errors.Is(runErr, context.Canceled):
			a.diagHookStep(job.diagID, diagHookStageCancelled, "cancelled", "", "", "")
		case runErr != nil:
			code, dep := diagHookErrorCode(runErr)
			// The generic fallback is an ordinary recognition failure; retain
			// CPU and component-download classifications.
			if code == diagHookCodeDlFail {
				code, dep = diagHookCodeSubFail, diagHookDepRecognize
			}
			a.diagHookStep(job.diagID, diagHookFailureStage(code, dep), "failed", code, dep, "")
		case len(segments) == 0:
			a.diagHookStep(job.diagID, "识别失败", "failed", diagHookCodeSubFail, diagHookDepRecognize, "")
		default:
			a.diagHookStep(job.diagID, "已生成", "ok", "", "", "")
		}
	}
	if a.retr.job != job {
		return
	}
	job.running, job.cancelling = false, false
	switch {
	case job.cancelled || errors.Is(runErr, context.Canceled):
		job.segments, job.mapping, job.origin = nil, nil, ""
		job.status = "已取消，当前字幕保持不变。"
	case runErr != nil:
		job.segments, job.mapping, job.origin = nil, nil, ""
		job.status = "转写失败：" + runErr.Error()
	case !a.episodeSegmentationMatches(job.basis):
		job.segments, job.mapping, job.origin = nil, nil, ""
		job.status = "字幕已变化，请重新开始；当前字幕保持不变。"
	case len(segments) == 0:
		job.segments, job.mapping, job.origin = nil, nil, ""
		job.status = "没有识别出语音内容，当前字幕保持不变。"
	default:
		job.segments, job.mapping, job.origin = segments, mapping, origin
		job.status = fmt.Sprintf("已生成 %d 句，确认后替换当前 %d 句字幕。", len(segments), len(job.basis.source))
	}
}

// retranscribeMedia runs local Whisper over the whole media file, piece by
// piece, and returns the complete new transcript with old IDs mapped by time.
// It never downloads or imports media and has no access to the live item.
func (a *app) retranscribeMedia(ctx context.Context, report func(string), basis *segmentationBasis, media, language string) (segments []study.Segment, mapping map[string]string, origin string, err error) {
	engine, model, err := a.speechEngine(ctx, report, language)
	if err != nil {
		return nil, nil, "", err
	}
	origin = subtitleTranscript + "（Whisper " + model + "）"
	total := transcribe.Duration(ctx, engine.FFmpeg, media)
	var raw []byte
	var timed []study.Segment
	for from := 0.; ; {
		window := pieceSeconds(from)
		position := from
		progress := func(stage string, percent int) {
			if percent < 0 || total <= 0 {
				report(stage + "…")
				return
			}
			overall := int(math.Min(position+window*float64(percent)/100, total) / total * 100)
			report(fmt.Sprintf("%s %d%%（整集）", stage, overall))
		}
		srt, chunkTimed, next, done, err := recognizeSentenceSegments(ctx, engine, media, from, window, progress)
		if err != nil {
			return nil, nil, "", err
		}
		timed = append(timed, chunkTimed...)
		if len(srt) > 0 {
			if len(raw) > 0 && !strings.HasSuffix(string(raw), "\n\n") {
				raw = append(raw, '\n')
			}
			raw = append(raw, srt...)
		}
		if done {
			break
		}
		from = max(next, from+1)
	}
	if len(raw) == 0 {
		return nil, nil, "", errors.New("没有识别出语音内容")
	}
	version := "retranscribe-" + study.Digest([]byte(basis.episode + "|" + basis.version + "|" + language + "|" + study.Digest(raw)))[:16]
	parsed, err := study.ParseChunk(raw, version, 0)
	if err != nil {
		return nil, nil, "", err
	}
	for i := range parsed {
		parsed[i].Translation = ""
		parsed[i].SourceCues = nil
		parsed[i].Speaker = ""
	}
	study.AttachWords(parsed, timed)
	segments = study.MergeChunk(nil, parsed)
	if len(segments) == 0 {
		return nil, nil, "", errors.New("没有识别出语音内容")
	}
	return segments, mapSegmentsByTime(basis.source, segments), origin, nil
}

// mapSegmentsByTime maps each old sentence to the new sentence it overlaps
// most, or the nearest one when no time overlaps, so drafts, marks, records
// and reviews move with the learner's place in the audio.
func mapSegmentsByTime(old, next []study.Segment) map[string]string {
	mapping := make(map[string]string, len(old))
	for _, before := range old {
		best, bestOverlap, bestDistance := -1, -1.0, math.Inf(1)
		for j, after := range next {
			overlap := math.Min(before.End, after.End) - math.Max(before.Start, after.Start)
			if overlap < 0 {
				overlap = 0
			}
			distance := 0.0
			if overlap == 0 {
				switch {
				case before.End <= after.Start:
					distance = after.Start - before.End
				case after.End <= before.Start:
					distance = before.Start - after.End
				}
			}
			if best < 0 || overlap > bestOverlap || overlap == bestOverlap && distance < bestDistance {
				best, bestOverlap, bestDistance = j, overlap, distance
			}
		}
		if best >= 0 {
			mapping[before.ID] = next[best].ID
		}
	}
	return mapping
}

// applyRetranscription replaces the transcript only after the learner
// confirms a finished result. The old version and all learning state stay
// available through the usual transcript undo.
func (a *app) applyRetranscription() {
	job := a.retr.job
	if job == nil || job.running || len(job.segments) == 0 {
		return
	}
	if !a.episodeSegmentationMatches(job.basis) {
		job.status, job.segments, job.mapping = "字幕已变化，请重新开始；当前字幕保持不变。", nil, nil
		return
	}
	if !a.segmentationStopped() {
		job.status = "请先停止播放、跟读和录音，再应用新字幕。"
		return
	}
	item := a.item()
	id := job.basis.episode
	oldVersion := job.basis.version
	intent := a.translationIntent(id)
	message := fmt.Sprintf("已应用重新转写的字幕：%d 句 → %d 句，可在字幕面板撤销。", len(job.basis.source), len(job.segments))
	if !a.commitTranscriptRewriteAs(job.segments, job.mapping, message, job.origin) {
		job.status = a.segmentation.message
		return
	}
	newVersion := oldVersion
	if current := a.item(); current != nil && current.Episode.ID == id {
		newVersion = current.Episode.TranscriptVersion
	}
	for _, segment := range job.basis.source {
		delete(a.tr.sentences, sentenceRequestKey(id, oldVersion, segment.ID))
	}
	for _, segment := range job.segments {
		delete(a.tr.sentences, sentenceRequestKey(id, newVersion, segment.ID))
	}
	delete(a.tr.autoAsked, id)
	delete(a.tr.replace, id)
	a.clearFailure(failureKey{taskTranslate, id})
	a.loadGrammarNotes(item.Episode)
	if intent == intentFull {
		a.queueTranslation(id)
	}
	if job.diagID != "" {
		a.diagHookStep(job.diagID, diagHookStageDone, "ok", "", "", "")
	}
	a.retr.job = nil
	a.retr.open = false
	a.notice = message
}

func (a *app) defaultRetranscribeLanguage() string {
	if item := a.item(); item != nil {
		if _, ok := source.DouyinVideo(item.Episode.SourceURL); ok || item.Episode.Source == source.Douyin || strings.HasPrefix(item.Episode.Source, source.Douyin+" · ") {
			return "en"
		}
	}
	return transcribe.Auto
}

// retranscribeModal is the native dialog that starts, cancels and confirms a
// retranscription of the open episode.
func (a *app) retranscribeModal(c *ui.Context) {
	if !a.retr.open {
		return
	}
	if a.retr.language == "" {
		a.retr.language = a.defaultRetranscribeLanguage()
	}
	appDialog(c.Key("retranscribe"), &a.retr.open, func() {
		ui.Column(c).Width(560).Gap(space3).Children(func() {
			ui.Text(c, "重新转写字幕").FontSize(fontHeading).Bold()
			job := a.retr.job
			running := job != nil && job.running
			names := make([]string, len(retranscribeLanguages))
			for i, option := range retranscribeLanguages {
				names[i] = option.name
			}
			selected := retranscribeLanguageIndex(a.retr.language)
			if i := segmented(c, "retranscribe-language", names, selected); i >= 0 && !running && i != selected {
				a.retr.language = retranscribeLanguages[i].id
				a.retr.job = nil
			}
			job = a.retr.job
			running = job != nil && job.running
			if job != nil && job.status != "" {
				ui.Text(c, job.status).FillWidth().FontSize(fontBody).LineHeight(lineHeight)
			} else if item := a.item(); item != nil {
				caption(c, fmt.Sprintf("当前字幕 %d 句", len(item.Episode.Segments)))
			}
			ui.Row(c.Key("retranscribe-actions")).FillWidth().Wrap().Gap(space2).Justify(ui.End).Children(func() {
				switch {
				case running:
					label := "取消转写"
					if job.cancelling {
						label = "正在取消…"
					}
					if button(c, "retranscribe-cancel", label, "", secondaryButton).Height(heightLarge).Disabled(job.cancelling).Clicked() {
						a.cancelRetranscription()
					}
				case job != nil && len(job.segments) > 0:
					if button(c, "retranscribe-apply", "应用新字幕", "", primaryButton).Height(heightLarge).Disabled(!a.segmentationStopped()).Clicked() {
						a.applyRetranscription()
					}
					if button(c, "retranscribe-discard", "放弃结果", "", secondaryButton).Height(heightLarge).Clicked() {
						a.retr.job = nil
					}
				default:
					label := "开始转写"
					if job != nil && job.status != "" {
						label = "重试"
					}
					if button(c, "retranscribe-start", label, "", primaryButton).Height(heightLarge).Clicked() {
						a.startRetranscription()
					}
					if button(c, "retranscribe-close", "关闭", "", secondaryButton).Height(heightLarge).Clicked() {
						a.retr.open = false
					}
				}
			})
		})
	}).Label("重新转写字幕")
	if !a.retr.open {
		if job := a.retr.job; job != nil {
			if job.running {
				a.cancelRetranscription()
			}
			a.retr.job = nil
		}
	}
}
