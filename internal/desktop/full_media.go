package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
	"earloop/internal/tools"
	"earloop/internal/transcribe"
)

// startBytes is how much of a podcast episode is downloaded before its first
// minutes are recognised: some six minutes of ordinary podcast audio, and far
// more than the first piece of speech needs.
var startBytes int64 = 6 << 20

// startMinSeconds is how much audio the start has to hold for recognising from
// it to be safe: more than the first piece, so that the end of the start is
// never taken for the end of the episode.
var startMinSeconds = 150.0

type mediaTotalKey struct{}

// withMediaTotal tells recognition how long the whole media is, for a file of
// which only the start has arrived.
func withMediaTotal(ctx context.Context, seconds float64) context.Context {
	return context.WithValue(ctx, mediaTotalKey{}, seconds)
}

// mediaTotal is the length of media in seconds: what the job was told, or what
// ffmpeg says of the file.
func mediaTotal(ctx context.Context, ffmpeg, media string) float64 {
	if seconds, ok := ctx.Value(mediaTotalKey{}).(float64); ok && seconds > 0 {
		return seconds
	}
	return transcribe.Duration(ctx, ffmpeg, media)
}

// downloadStart downloads the start of an episode's audio. When that holds too
// little speech to recognise from safely, the rest is fetched at once and the
// file comes back whole (rest nil).
func (a *app) downloadStart(ctx context.Context, report func(string), item library.ShowItem) (path string, rest *source.Partial, err error) {
	started := time.Now()
	a.logPerformance(performanceLogEntry{Event: "download", Status: "started", Source: "podcast", Title: item.Title})
	report1 := downloadReporter(report, "正在下载音频开头")
	var received int64
	partial, err := source.DownloadHead(ctx, a.resolver.HTTP, item.AudioURL, filepath.Join(a.dataDir, "media"), startBytes, func(done, total int64) {
		received = done
		report1(done, total)
	})
	elapsed := time.Since(started)
	entry := performanceLogEntry{Event: "download", Status: performanceStatus(err), Source: "podcast", Title: item.Title,
		ElapsedMS: elapsed.Milliseconds(), Received: received, Error: performanceError(err)}
	if err == nil {
		entry.Media, entry.Bytes = filepath.Base(partial.Path), partial.Size
		if partial.Complete {
			if info, statErr := os.Stat(partial.Path); statErr == nil {
				entry.Bytes = info.Size()
			}
			entry.CacheHit = received == 0
		} else {
			entry.Status = "start_ready"
		}
		if !entry.CacheHit {
			entry.MBPerSecond = performanceMBPerSecond(entry.Bytes, elapsed)
		}
	}
	a.logPerformance(entry)
	if err != nil {
		return "", nil, err
	}
	if partial.Complete {
		return partial.Path, nil, nil
	}
	ffmpeg, err := a.ensureTool(ctx, report, tools.FFmpeg)
	if err != nil || transcribe.Duration(ctx, ffmpeg, partial.Path) < startMinSeconds {
		if ctx.Err() != nil {
			return "", nil, ctx.Err()
		}
		report("正在下载音频…")
		path, err = partial.Finish(ctx, a.resolver.HTTP, downloadReporter(report, "正在下载音频"))
		if err == nil {
			os.Remove(partial.Path)
		}
		return path, nil, err
	}
	return partial.Path, &partial, nil
}

// mediaTotalOf is how long a whole episode is, when only its start is here:
// what the feed says, else the start's length scaled up to the whole file.
func (a *app) mediaTotalOf(ctx context.Context, partial source.Partial, item library.ShowItem) float64 {
	if item.Duration > 0 {
		return item.Duration
	}
	ffmpeg, ok := a.toolbox().Find(tools.FFmpeg)
	if !ok {
		return 0
	}
	if seconds := transcribe.Duration(ctx, ffmpeg, partial.Path); seconds > 0 && partial.Size > 0 {
		return seconds * float64(partial.Total) / float64(partial.Size)
	}
	return 0
}

// queueRest downloads the rest of an episode that began as the start of its
// audio, in the background, and puts the whole file in the place of the start.
// Recognition of the episode goes on from there. partial is the start already
// downloaded, or nil to download the file again from rawURL, as after the app
// was closed in the middle of it.
func (a *app) queueRest(episodeID, rawURL string, partial *source.Partial) {
	if a.pictures.cancels == nil {
		a.pictures = pictureState{cancels: map[string]context.CancelFunc{}, status: map[string]string{}, ready: map[string]fingerprint{}}
	}
	if _, busy := a.pictures.cancels[episodeID]; busy {
		return
	}
	item, ok := a.itemByID(episodeID)
	if !ok {
		return
	}
	startPath := item.Episode.MediaPath
	diagID := a.diagHookStart("download", diagHookSourcePodcast)
	a.diagHookRemember(diagID, "media:"+episodeID, episodeID)
	a.diagHookStep(diagID, diagHookStageDownload, "running", "", "", "")
	ctx, cancel := context.WithCancel(a.diagDownloadContext(withPrefs(context.Background(), a.prefs), diagID))
	a.pictures.cancels[episodeID] = cancel
	a.clearFailure(failureKey{taskMedia, episodeID})
	a.pictures.status[episodeID] = "正在下载完整音频"
	tracker := &diagStageTracker{}
	report := a.progressReporter(func(text string) {
		if _, busy := a.pictures.cancels[episodeID]; busy {
			a.pictures.status[episodeID] = text
		}
		tracker.step(a, diagID, text)
	})
	var file fingerprint
	var err error
	a.background(func() {
		defer cancel()
		file, err = a.downloadRest(ctx, report, rawURL, partial)
	}, func() {
		delete(a.pictures.cancels, episodeID)
		delete(a.pictures.status, episodeID)
		switch {
		case err == nil:
			a.diagHookStep(diagID, diagHookStageDone, "ok", "", "", "")
			a.clearFailure(failureKey{taskMedia, episodeID})
			a.finishRest(episodeID, startPath, file)
		case errors.Is(err, context.Canceled):
			a.diagHookStep(diagID, diagHookStageCancelled, "cancelled", "", "", "")
		default:
			code, dep := diagHookErrorCode(err)
			a.diagHookStep(diagID, diagHookFailureStage(code, dep), "failed", code, dep, "")
			recordError(a.dataDir, "完整音频下载失败："+err.Error())
			a.notice = "完整音频没有下载成功，转写停在开头。" + err.Error()
			a.noteFailure(failureKey{taskMedia, episodeID}, "完整音频："+err.Error(), func() { a.queueRest(episodeID, rawURL, nil) })
		}
		a.diagHookRemember(diagID, episodeID, "media:"+episodeID)
	})
}

// downloadRest completes the download and measures the file. The saved start
// is tried first; when its link no longer serves the rest, the file is
// downloaded again from the original link.
func (a *app) downloadRest(ctx context.Context, report func(string), rawURL string, partial *source.Partial) (fingerprint, error) {
	started := time.Now()
	a.logPerformance(performanceLogEntry{Event: "download", Status: "rest_started", Source: "podcast", Media: filepath.Base(rawURL)})
	progress := downloadReporter(report, "正在下载完整音频")
	var path string
	var err error
	if partial != nil {
		path, err = partial.Finish(ctx, a.resolver.HTTP, progress)
	}
	if partial == nil || err != nil && ctx.Err() == nil {
		path, err = source.Download(ctx, a.resolver.HTTP, rawURL, filepath.Join(a.dataDir, "media"), progress)
	}
	if err != nil {
		return fingerprint{}, err
	}
	file, err := fingerprintOf(path)
	a.logPerformance(performanceLogEntry{Event: "download", Status: performanceStatus(err), Source: "podcast_rest", Media: filepath.Base(path),
		ElapsedMS: time.Since(started).Milliseconds(), Bytes: file.size, Error: performanceError(err)})
	return file, err
}

// finishRest puts the whole file in the place of the start. Recognition reads
// the new file from now on; the player is reopened on it as pictures are (see
// applyPictures), and the start is removed once nothing uses it.
func (a *app) finishRest(episodeID, startPath string, file fingerprint) {
	if err := a.relinkMedia(mediaRelink{episodeID, file}); err != nil {
		a.reportError("完整音频未保存：" + err.Error())
		return
	}
	if a.heads == nil {
		a.heads = map[string]string{}
	}
	a.heads[episodeID] = startPath
	a.pictures.ready[episodeID] = file
	a.applyPictures()
	if item, ok := a.itemByID(episodeID); ok && item.Episode.Pending != nil {
		a.queueRecognition(episodeID)
	}
}

// dropStartFiles removes the starts of audio that has been replaced by the
// whole file, once the player no longer reads from them.
func (a *app) dropStartFiles() {
	for id, path := range a.heads {
		if _, waiting := a.pictures.ready[id]; waiting {
			continue
		}
		delete(a.heads, id)
		if item, ok := a.itemByID(id); !ok || item.Episode.MediaPath != path {
			os.Remove(path)
		}
	}
}
