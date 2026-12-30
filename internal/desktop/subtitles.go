package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"earloop/internal/source"
	"earloop/internal/study"
	"earloop/internal/tools"
	"earloop/internal/transcribe"
)

// Labels for where an episode's subtitles came from.
const (
	subtitleOfficial   = "官方字幕"
	subtitleLocalFile  = "本地字幕文件"
	subtitleEmbedded   = "视频内嵌字幕"
	subtitleChosen     = "手动选择的字幕"
	subtitleHardOCR    = "画面硬字幕"
	subtitleTranscript = "自动转写"
)

var videoExts = map[string]bool{".mp4": true, ".m4v": true, ".mov": true, ".mkv": true, ".webm": true}

// subtitles is a transcript together with where it came from.
type subtitles struct {
	data       []byte
	origin     string
	recognized bool
	// pending is set when data is only the start of a transcript that speech
	// recognition goes on writing.
	pending *study.Pending
	// timed carries word-timed segments produced by speech recognition so
	// word-level timestamps can be attached once segment IDs are assigned.
	timed []study.Segment
	// translations maps English subtitle text to pre-extracted Chinese lines
	// (e.g. from bilingual burned-in subtitles).
	translations map[string]string
	// highlights maps English subtitle text to color-emphasized words/phrases
	// detected from burned-in video subtitles.
	highlights map[string][]string
}

// ensureTool returns the path of a helper program or model, downloading it
// the first time. Progress is reported as "正在下载 …".
func (a *app) ensureTool(ctx context.Context, report func(string), name string) (string, error) {
	return a.ensureToolMode(ctx, report, name, false)
}

func (a *app) ensureToolMode(ctx context.Context, report func(string), name string, fallback bool) (string, error) {
	label := name
	switch name {
	case tools.YtDlp:
		label = "视频下载组件"
	case tools.Bun:
		label = "视频下载所需的脚本引擎"
	case tools.RapidOCR:
		label = "画面字幕识别组件"
	case tools.RapidOCRDet, tools.RapidOCRRec, tools.RapidOCRCls, tools.RapidOCRKeys:
		label = "画面字幕识别模型"
	}
	if id, ok := strings.CutPrefix(name, "model:"); ok {
		label = "语音识别模型 " + id
	}
	var source string
	progress := downloadReporter(func(text string) { report(strings.TrimSpace(text + " " + source)) }, "正在下载 "+label)
	return a.ensureToolProgressMode(ctx, name, func(stage string, done, total int64) {
		if done < 0 {
			report(stage)
			return
		}
		if strings.HasPrefix(stage, "下载源：") {
			source = stage
		}
		progress(done, total)
	}, fallback)
}

// Serialize installs because concurrent jobs share the same tools folder. The
// two local speech assets use their own cancellable gate so a long Kokoro
// download neither holds toolMu nor blocks other tools; both still share one
// gate and are checked again after it is acquired.
func (a *app) ensureToolProgress(ctx context.Context, name string, progress tools.Progress) (string, error) {
	return a.ensureToolProgressMode(ctx, name, progress, false)
}

func (a *app) ensureToolProgressMode(ctx context.Context, name string, progress tools.Progress, fallback bool) (string, error) {
	if name == tools.KokoroModel || name == tools.SherpaRuntime {
		release, err := a.acquireNarrationInstall(ctx)
		if err != nil {
			return "", err
		}
		defer release()
	} else {
		a.toolMu.Lock()
		defer a.toolMu.Unlock()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	manager := a.toolbox()
	if fallback {
		manager.SwitchToLegacyCrispASR()
	}
	if path, installed := manager.Find(name); installed {
		return path, nil
	}
	callerID := diagHookOpOf(ctx)
	dep := diagHookDependency(name)
	compID := a.diagHookStart("download", diagHookSourceShared)
	a.diagHookRemember(compID, "component:"+name, "components")
	parent := ""
	if callerID != "" && callerID != compID {
		parent = callerID
	}
	a.diagHookStep(compID, diagHookStageDownload, "running", "", dep, parent)
	if callerID != "" && callerID != compID {
		a.diagHookStep(callerID, diagHookStageWaitTool, "waiting", "", dep, "")
	}
	inner := progress
	tracker := &diagStageTracker{}
	wrapped := func(label string, done, total int64) {
		stage := diagHookStageDownload
		if strings.Contains(label, "解压") || strings.Contains(label, "校验") || strings.Contains(label, "测速") {
			stage = diagHookStageProcess
		}
		tracker.set(a, compID, stage, "running")
		if inner != nil {
			inner(label, done, total)
		}
	}
	started := time.Now()
	a.logPerformance(performanceLogEntry{Event: "tool_install", Status: "started", Title: name})
	path, err := manager.Ensure(ctx, name, wrapped)
	switch {
	case err == nil:
		a.diagHookStep(compID, diagHookStageDone, "ok", "", "", "")
		if callerID != "" && callerID != compID {
			a.diagHookStep(callerID, diagHookStagePrepare, "running", "", "", "")
		}
	case errors.Is(err, context.Canceled):
		a.diagHookStep(compID, diagHookStageCancelled, "cancelled", "", "", "")
	default:
		a.diagHookStep(compID, "下载失败", "failed", diagHookCodeDlComp, dep, "")
		if callerID != "" && callerID != compID {
			a.diagHookStep(callerID, diagHookStageWaitTool, "failed", diagHookCodeDlComp, dep, "")
		}
	}
	entry := performanceLogEntry{Event: "tool_install", Status: performanceStatus(err), Title: name,
		ElapsedMS: time.Since(started).Milliseconds(), Error: performanceError(err)}
	if err == nil {
		entry.Media = filepath.Base(path)
		if info, statErr := os.Stat(path); statErr == nil {
			entry.Bytes = info.Size()
		}
	}
	a.logPerformance(entry)
	return path, err
}

// findSubtitles gets a transcript for media that came without one. It tries,
// in order: a text subtitle track inside a video, speech recognition (when
// switched on), and finally asking the user for a file when allowDialog is set.
// language is the spoken language code, or transcribe.Auto to detect it from
// the audio. The error explains why nothing worked.
func (a *app) findSubtitles(ctx context.Context, report func(string), media, title, language string, allowDialog bool) (subtitles, error) {
	var reason error
	if videoExts[strings.ToLower(filepath.Ext(media))] {
		if found, err := a.embeddedSubtitles(ctx, report, media); err == nil {
			return found, nil
		} else if ctx.Err() != nil {
			return subtitles{}, ctx.Err()
		}
	}
	if a.prefsOf(ctx).Transcribe {
		found, err := a.recognizeSpeech(ctx, report, media, language)
		if err == nil {
			return found, nil
		}
		if ctx.Err() != nil {
			return subtitles{}, ctx.Err()
		}
		reason = fmt.Errorf("自动转写失败（%w）", err)
	} else {
		reason = errors.New("没有字幕，且自动转写未开启")
	}
	if !allowDialog {
		return subtitles{}, reason
	}
	recordError(a.dataDir, fmt.Sprintf("《%s》字幕获取失败：%s", title, reason))
	path, err := a.askSubtitle(fmt.Sprintf("「%s」%s，请选择字幕文件", title, reason))
	if err != nil {
		// Keep the failed fallback's cause when the file dialog is dismissed.
		// A bare errNoSelection would hide the tool or recognition failure.
		return subtitles{}, fmt.Errorf("%w；选择字幕未完成：%w", reason, err)
	}
	data, err := readSubtitleFile(path)
	if err != nil {
		return subtitles{}, err
	}
	return subtitles{data: data, origin: subtitleChosen}, nil
}

func (a *app) embeddedSubtitles(ctx context.Context, report func(string), media string) (subtitles, error) {
	ffmpeg, err := a.ensureTool(ctx, report, tools.FFmpeg)
	if err != nil {
		return subtitles{}, err
	}
	report("正在检查视频内嵌字幕…")
	data, err := transcribe.Embedded(ctx, ffmpeg, media)
	if err != nil {
		return subtitles{}, err
	}
	if _, _, err = study.ParseSubtitles(data); err != nil {
		return subtitles{}, err
	}
	return subtitles{data: data, origin: subtitleEmbedded}, nil
}

// Recognition works through media piece by piece: a short first piece, so the
// episode can be opened as soon as it is done, then longer ones.
const (
	firstPieceSeconds = 90
	laterPieceSeconds = 300
)

// pieceSeconds is the length of the piece that starts at from.
func pieceSeconds(from float64) float64 {
	if from <= 0 {
		return firstPieceSeconds
	}
	return laterPieceSeconds
}

// speechEngine readies the programs and the model that recognise a language,
// downloading what is missing. The model is the one chosen in the settings of
// the job in ctx, or its multilingual counterpart for languages other than
// English; model names it.
func (a *app) speechEngine(ctx context.Context, report func(string), language string) (engine transcribe.Engine, model string, err error) {
	return a.speechEngineFor(ctx, report, language, false)
}

// speechEngineFor is speechEngine with the option to require WhisperX, used
// when carrying on a transcript that already began with it so an availability
// change can never quietly switch engines mid-episode.
func (a *app) speechEngineFor(ctx context.Context, report func(string), language string, requireWhisperX bool) (engine transcribe.Engine, model string, err error) {
	if language == "" {
		language = "en"
	}
	prefs := a.prefsOf(ctx)
	model = asrModelFor(prefs.Model, language)
	engine = transcribe.Engine{Language: language}
	if prefs.Region == regionChina {
		engine.HFEndpoint = "https://hf-mirror.com"
	}
	if language == "zh" {
		// Without a hint Whisper may answer in Traditional characters.
		engine.Prompt = "以下是普通话的句子。"
	}
	python := transcribe.FindWhisperX()
	if python == "" && requireWhisperX {
		return engine, model, errors.New("WhisperX 已不可用，无法继续转写")
	}
	if python != "" {
		if err = a.consentWhisperX(ctx, report, model, language); err != nil {
			return engine, model, err
		}
		engine.WhisperX, engine.Model = python, model
		engine.FFmpeg, err = a.ensureTool(ctx, report, tools.FFmpeg)
		return engine, model, err
	}
	if err = a.consent(ctx, report, tools.CrispASR, "model:"+model); err != nil {
		return engine, model, err
	}
	for _, step := range []struct {
		name string
		path *string
	}{{tools.FFmpeg, &engine.FFmpeg}, {tools.CrispASR, &engine.CrispASR}, {"model:" + model, &engine.Model}} {
		path, err := a.ensureTool(ctx, report, step.name)
		if err != nil {
			return engine, model, err
		}
		*step.path = path
	}
	if a.toolbox().CanFallbackCrispASR() {
		engine.SetCrispASRFallback(func(ctx context.Context, _ func(string, int)) (string, error) {
			return a.ensureToolMode(ctx, report, tools.CrispASR, true)
		})
	}
	return engine, model, nil
}

func speechSubtitleOrigin(engine transcribe.Engine, model string) string {
	name := "Whisper"
	if engine.WhisperX != "" {
		name = "WhisperX"
	}
	return subtitleTranscript + "（" + name + " " + model + "）"
}

// recognizeSpeech transcribes the start of media in the given language: pieces
// are recognised until one has speech in it. If the media goes on after that,
// the result says so (pending), and recognizeRest carries on from there.
func (a *app) recognizeSpeech(ctx context.Context, report func(string), media, language string) (found subtitles, err error) {
	started := time.Now()
	model := asrModelFor(a.prefsOf(ctx).Model, language)
	mediaName := filepath.Base(media)
	a.logPerformance(performanceLogEntry{Event: "transcription", Status: "started", Media: mediaName, Model: model})
	var lastNext float64
	defer func() {
		status := performanceStatus(err)
		if err == nil {
			status = "first_ready"
		}
		entry := performanceLogEntry{Event: "transcription", Status: status, Media: mediaName, Model: model,
			ElapsedMS: time.Since(started).Milliseconds(), Sentences: performanceSentenceCount(found.data),
			AudioSeconds: lastNext, Pending: found.pending != nil, Error: performanceError(err)}
		if found.pending != nil {
			entry.AudioSeconds = found.pending.Total
		}
		a.logPerformance(entry)
	}()
	engine, model, err := a.speechEngine(ctx, report, language)
	if err != nil {
		return subtitles{}, err
	}
	a.logPerformance(performanceLogEntry{Event: "transcription", Status: "engine_ready", Media: mediaName, Model: model,
		ElapsedMS: time.Since(started).Milliseconds()})
	progress := func(stage string, percent int) {
		switch stage {
		case "正在转换音频":
			stage = "正在准备音频"
		case "正在转写":
			stage = "正在生成字幕"
		}
		if percent >= 0 {
			report(fmt.Sprintf("%s %d%%", stage, percent))
		} else {
			report(stage + "…")
		}
	}
	origin := speechSubtitleOrigin(engine, model)
	for from := 0.; ; {
		window := pieceSeconds(from)
		pieceStarted := time.Now()
		srt, timed, next, done, err := recognizeSentenceSegments(ctx, engine, media, from, window, progress)
		a.logTranscriptionPiece(media, model, from, window, next, srt, done, time.Since(pieceStarted), err)
		if err != nil {
			return subtitles{}, err
		}
		lastNext = next
		if len(srt) > 0 {
			found = subtitles{data: srt, origin: origin, recognized: true, timed: timed}
			if !done {
				found.pending = &study.Pending{Done: next, Total: mediaTotal(ctx, engine.FFmpeg, media), Language: language}
			}
			return found, nil
		}
		if done {
			return subtitles{}, errors.New("没有识别出语音内容")
		}
		from = next
	}
}

// fetchVideo downloads one video with yt-dlp, keeping the app's copy of
// yt-dlp current, and finds subtitles for it: the official ones when the site
// has them, otherwise the usual fallbacks.
func (a *app) fetchVideo(ctx context.Context, report func(string), video source.Video, allowDialog bool) (ep study.Episode, err error) {
	started := time.Now()
	kind := "video"
	if video.IsYouTube() {
		kind = "youtube"
	}
	a.logPerformance(performanceLogEntry{Event: "prepare", Status: "started", Source: kind, Media: video.ID})
	defer func() {
		entry := performanceLogEntry{Event: "prepare", Status: performanceStatus(err), Source: kind, Media: video.ID,
			ElapsedMS: time.Since(started).Milliseconds(), Error: performanceError(err)}
		if err == nil {
			entry.Title = ep.Title
			entry.Media, entry.Sentences = filepath.Base(ep.MediaPath), len(ep.Segments)
			entry.TranscriptSource, entry.Pending = ep.SubtitleSource, ep.Pending != nil
		}
		a.logPerformance(entry)
	}()
	downloaded, err := a.download(ctx, report, video, video.IsYouTube())
	if err != nil {
		return study.Episode{}, err
	}
	var found subtitles
	if downloaded.SubtitlePath != "" {
		data, err := readSubtitleFile(downloaded.SubtitlePath)
		if err != nil {
			return study.Episode{}, err
		}
		found = subtitles{data: data, origin: subtitleOfficial}
	} else if video.IsDouyin() {
		// Layer 2: extract burned-in subtitles via cross-platform RapidOCR.
		if hard, ocrErr := a.extractHardSubtitles(ctx, report, downloaded.MediaPath); ocrErr == nil {
			found = hard
		} else if ctx.Err() != nil {
			return study.Episode{}, ctx.Err()
		} else {
			// Layer 3: fall back to English Whisper transcription.
			if found, err = a.findSubtitles(ctx, report, downloaded.MediaPath, downloaded.Title, videoTranscribeLanguage(video), allowDialog); err != nil {
				return study.Episode{}, err
			}
		}
	} else if found, err = a.findSubtitles(ctx, report, downloaded.MediaPath, downloaded.Title, videoTranscribeLanguage(video), allowDialog); err != nil {
		return study.Episode{}, err
	}
	ep, err = a.episodeWith(downloaded.MediaPath, downloaded.Title, video.Origin, found)
	ep.SourceURL = video.PageURL
	return ep, err
}

// videoTranscribeLanguage picks the default Whisper language for a video
// download. Douyin English clips commonly open with a short Chinese intro that
// steers auto-detection into Chinese mode and drops the English dialogue.
func videoTranscribeLanguage(video source.Video) string {
	if video.IsDouyin() {
		return "en"
	}
	return transcribe.Auto
}

// downloadVideo saves a video and its official subtitles with yt-dlp.
func (a *app) downloadVideo(ctx context.Context, report func(string), video source.Video) (source.YouTubeResult, error) {
	return a.download(ctx, report, video, false)
}

// download is downloadVideo, or, with audioFirst, a download of a YouTube
// video's sound and subtitles alone, so that studying can start before the
// picture has arrived; downloadPicture fetches the picture afterwards. Without
// ffmpeg to join them later, the whole video is downloaded at once.
func (a *app) download(ctx context.Context, report func(string), video source.Video, audioFirst bool) (result source.YouTubeResult, downloadErr error) {
	started := time.Now()
	kind := "video"
	if video.IsYouTube() {
		kind = "youtube"
	}
	a.logPerformance(performanceLogEntry{Event: "download", Status: "started", Source: kind, Media: video.ID})
	defer func() {
		elapsed := time.Since(started)
		entry := performanceLogEntry{Event: "download", Status: performanceStatus(downloadErr), Source: kind, Media: video.ID,
			ElapsedMS: elapsed.Milliseconds(), Error: performanceError(downloadErr)}
		if downloadErr == nil {
			entry.Title = result.Title
			entry.Media = filepath.Base(result.MediaPath)
			if info, err := os.Stat(result.MediaPath); err == nil {
				entry.Bytes = info.Size()
				entry.MBPerSecond = performanceMBPerSecond(entry.Bytes, elapsed)
			}
			if result.SubtitlePath != "" {
				if info, err := os.Stat(result.SubtitlePath); err == nil {
					entry.SubtitleBytes = info.Size()
				}
			}
		}
		a.logPerformance(entry)
	}()
	if video.IsBilibili() {
		if a.bili == nil {
			return result, errBiliLogin
		}
		var stop func()
		ctx, stop = a.bili.job(ctx)
		defer stop()
	}
	if video.IsDouyin() {
		if a.douyin == nil {
			return result, source.ErrDouyinLogin
		}
		var stop func()
		ctx, stop = a.douyin.job(ctx)
		defer stop()
		return a.douyinDownloadViaWebView(ctx, report, video)
	}
	if video.IsYouTube() {
		finish, err := a.beginYouTubeRequest(ctx, report)
		if err != nil {
			return source.YouTubeResult{}, err
		}
		defer func() { downloadErr = finish(downloadErr) }()
	}
	ytdlp, err := a.ensureTool(ctx, report, tools.YtDlp)
	if err != nil {
		return source.YouTubeResult{}, err
	}
	if a.toolbox().YtDlpUpdateDue() {
		report("正在更新视频下载组件…")
		// An outdated copy still works for a while, so a failed update
		// should not block the import.
		_ = a.toolbox().UpdateYtDlp(ctx)
	}
	// ffmpeg joins the video and audio streams these sites serve apart.
	// Without it, a single file that already has sound is used.
	ffmpeg, err := a.ensureTool(ctx, report, tools.FFmpeg)
	if err != nil {
		ffmpeg = ""
	}
	jsRuntime, err := a.youtubeRuntime(ctx, report, video)
	if err != nil {
		return source.YouTubeResult{}, err
	}
	report("正在获取视频和字幕…")
	var login source.YouTubeLogin
	if video.IsBilibili() {
		var cleanup func()
		login, cleanup, err = a.biliCredentials(ctx, report)
		if err != nil {
			return result, err
		}
		defer cleanup()
	}
	if video.IsDouyin() {
		var cleanup func()
		login, cleanup, err = a.douyinCredentials(ctx, report)
		if err != nil {
			return result, err
		}
		defer cleanup()
	}
	if video.IsYouTube() {
		var cleanup func()
		login, cleanup = a.youtubeCredentials(a.prefsOf(ctx))
		defer cleanup()
	}
	a.logPerformance(performanceLogEntry{Event: "download_stage", Status: "extracting", Source: kind, Media: video.ID,
		ElapsedMS: time.Since(started).Milliseconds()})
	lastStage := ""
	fetch := source.FetchVideo
	if audioFirst && ffmpeg != "" {
		fetch = source.FetchAudioFirst
	}
	return fetch(ctx, ytdlp, video, filepath.Join(a.dataDir, "media"), source.YouTubeOptions{
		Login: login, FFmpeg: ffmpeg, JSRuntime: jsRuntime,
		Trace: func() func(string) {
			log, show := a.ytDlpTrace(kind, video.ID, started), extractionReporter(report)
			return func(line string) { log(line); show(line) }
		}(),
		Progress: func(text string) {
			report(text)
			stage := performanceDownloadStage(text)
			if stage != "" && stage != lastStage {
				lastStage = stage
				a.logPerformance(performanceLogEntry{Event: "download_stage", Status: stage, Source: kind, Media: video.ID,
					ElapsedMS: time.Since(started).Milliseconds()})
			}
		},
	})
}

// episodeWith builds an episode from media and the subtitles found for it.
func (a *app) episodeWith(media, title, origin string, found subtitles) (study.Episode, error) {
	ep, err := newEpisode(media, found.data)
	if err != nil {
		return study.Episode{}, err
	}
	if found.pending != nil {
		// The sentences are the first of many: give them the version the rest
		// will have too.
		ep.Pending, ep.TranscriptVersion = found.pending, study.RecognizedVersion(ep.ID)
		if ep.Segments, err = study.ParseChunk(found.data, ep.TranscriptVersion, 0); err != nil {
			return study.Episode{}, err
		}
	}
	study.AttachWords(ep.Segments, found.timed)
	if !found.recognized && found.origin != subtitleHardOCR {
		group, versionKey := subtitleGrouping(origin, found.origin, ep.Segments)
		if grouped := group(ep.Segments); len(grouped) != len(ep.Segments) {
			ep.Segments = grouped
			ep.TranscriptVersion = study.Digest([]byte(versionKey + ep.TranscriptVersion))
		}
	}
	if len(found.translations) > 0 || len(found.highlights) > 0 {
		for i := range ep.Segments {
			if zh := found.translations[ep.Segments[i].Text]; zh != "" {
				ep.Segments[i].Translation = zh
			}
			if hl := found.highlights[ep.Segments[i].Text]; len(hl) > 0 {
				ep.Segments[i].Highlights = hl
			}
		}
	}
	if title != "" {
		ep.Title = title
	}
	ep.Source, ep.SubtitleSource = origin, found.origin
	return ep, nil
}

// subtitleGrouping picks how the cues of a subtitle file are joined into
// practice units, and the key that marks the resulting transcript version.
// Transcripts with reliable sentence punctuation (including BBC official
// captions and well-punctuated captions from any source) are joined back into
// whole sentences; unpunctuated captions are joined only on clear evidence.
func subtitleGrouping(origin, subtitleOrigin string, segments []study.Segment) (group func([]study.Segment) []study.Segment, versionKey string) {
	if (source.IsBBC(origin) && subtitleOrigin == subtitleOfficial) || study.HasReliablePunctuation(segments) {
		return study.GroupSentences, "subtitle-sentences-v1|"
	}
	return study.GroupSubtitles, "subtitle-groups-v1|"
}

// asrModelFor returns the Whisper model used for any spoken language.
// Multilingual small / large-v3-turbo handle both English and other languages,
// avoiding downloading separate English-only duplicates.
func asrModelFor(model, language string) string {
	return normalizeASRModel(model)
}
