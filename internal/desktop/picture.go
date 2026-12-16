package desktop

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"earloop/internal/playback"
	"earloop/internal/source"
	"earloop/internal/study"
	"earloop/internal/tools"
	"earloop/internal/transcribe"
)

// pictureState is the video pictures being fetched after their episodes began
// as sound alone.
type pictureState struct {
	// cancels stop a download, such as when its episode is deleted.
	cancels map[string]context.CancelFunc
	// status is the progress text of each download, for the audio stage.
	status map[string]string
	// ready are finished videos waiting to take the place of an episode's
	// sound; the episode being heard is not switched in the middle of playing.
	ready map[string]fingerprint
}

// pictureOwed reports the video to fetch a picture of, when ep is a YouTube
// video that was downloaded as sound alone.
func pictureOwed(ep study.Episode, video source.Video) *source.Video {
	if video.IsYouTube() && strings.EqualFold(filepath.Ext(ep.MediaPath), ".m4a") {
		return &video
	}
	return nil
}

// videoOwed reports the video an episode should have, when its page is a
// video's and its media came as sound alone: a YouTube video fetched sound
// first, or a publisher's video page that could not be reached when the
// episode was imported.
func (a *app) videoOwed(ep study.Episode) (source.Video, bool) {
	if episodeHasVideo(ep) {
		return source.Video{}, false
	}
	return source.VideoOf(ep.SourceURL)
}

// retryPicture fetches the video of the episode on the stage again.
func (a *app) retryPicture() {
	if item := a.item(); item != nil {
		if video, owed := a.videoOwed(item.Episode); owed {
			a.queuePicture(item.Episode.ID, video)
		}
	}
}

// queuePicture downloads the video of an episode in the background and, once
// whole, puts it in place of the sound the episode began with.
func (a *app) queuePicture(episodeID string, video source.Video) {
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
	episode := item.Episode
	diagID := a.diagHookStart("download", diagHookSourceVideo)
	a.diagHookRemember(diagID, "media:"+episodeID, episodeID)
	a.diagHookStep(diagID, diagHookStagePrepare, "running", "", "", "")
	ctx, cancel := context.WithCancel(diagHookWithOp(withPrefs(context.Background(), a.prefs), diagID))
	a.pictures.cancels[episodeID] = cancel
	a.clearFailure(failureKey{taskMedia, episodeID})
	a.pictures.status[episodeID] = "正在准备视频画面"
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
		file, err = a.downloadPicture(ctx, report, video, episode)
	}, func() {
		delete(a.pictures.cancels, episodeID)
		delete(a.pictures.status, episodeID)
		switch {
		case err == nil:
			a.diagHookStep(diagID, diagHookStageDone, "ok", "", "", "")
			a.clearFailure(failureKey{taskMedia, episodeID})
			a.pictures.ready[episodeID] = file
			a.applyPictures()
		case errors.Is(err, context.Canceled):
			a.diagHookStep(diagID, diagHookStageCancelled, "cancelled", "", "", "")
		default:
			code, dep := diagHookErrorCode(err)
			a.diagHookStep(diagID, diagHookFailureStage(code, dep), "failed", code, dep, "")
			recordError(a.dataDir, "视频画面下载失败："+err.Error())
			a.notice = "视频画面没有下载成功，仍可听音频。" + err.Error()
			a.noteFailure(failureKey{taskMedia, episodeID}, "视频画面（仍可听音频）："+err.Error(), func() { a.queuePicture(episodeID, video) })
		}
		a.diagHookRemember(diagID, episodeID, "media:"+episodeID)
	})
}

// downloadPicture fetches the video whose sound ep already has, and measures
// the file.
func (a *app) downloadPicture(ctx context.Context, report func(string), video source.Video, ep study.Episode) (file fingerprint, err error) {
	started := time.Now()
	a.logPerformance(performanceLogEntry{Event: "picture", Status: "started", Source: "youtube", Media: video.ID})
	defer func() {
		entry := performanceLogEntry{Event: "picture", Status: performanceStatus(err), Source: "youtube", Media: video.ID,
			ElapsedMS: time.Since(started).Milliseconds(), Error: performanceError(err)}
		if err == nil {
			entry.Bytes = file.size
			entry.MBPerSecond = performanceMBPerSecond(file.size, time.Since(started))
		}
		a.logPerformance(entry)
	}()
	if !video.IsYouTube() {
		return a.downloadPageVideo(ctx, report, video, ep)
	}
	// With the details the sound's download read, only the media servers are
	// asked, not YouTube's pages; the pause between YouTube requests (5 s) is
	// then waited for nothing.
	if _, statErr := os.Stat(filepath.Join(a.dataDir, "media", video.ID+".info.json")); statErr != nil {
		var finish func(error) error
		if finish, err = a.beginYouTubeRequest(ctx, report); err != nil {
			return fingerprint{}, err
		}
		defer func() { err = finish(err) }()
	}
	ytdlp, err := a.ensureTool(ctx, report, tools.YtDlp)
	if err != nil {
		return fingerprint{}, err
	}
	ffmpeg, err := a.ensureTool(ctx, report, tools.FFmpeg)
	if err != nil {
		return fingerprint{}, err
	}
	jsRuntime, err := a.youtubeRuntime(ctx, report, video)
	if err != nil {
		return fingerprint{}, err
	}
	login, cleanup := a.youtubeCredentials(a.prefsOf(ctx))
	defer cleanup()
	path, err := source.FetchPicture(ctx, ytdlp, video, filepath.Join(a.dataDir, "media"), source.YouTubeOptions{Login: login, FFmpeg: ffmpeg, JSRuntime: jsRuntime, Progress: report, Trace: a.ytDlpTrace("youtube", video.ID, started)})
	if err != nil {
		return fingerprint{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return fingerprint{}, err
	}
	return fingerprint{path: path, size: info.Size(), modified: info.ModTime().UnixNano()}, nil
}

// pictureLengthSlack is how far a publisher's video may differ in length from
// the sound the episode was transcribed from and still carry its subtitles.
const pictureLengthSlack = 3.0

// downloadPageVideo fetches the video of a publisher's page. The page's video
// is not known to be the sound the episode was transcribed from, so it takes
// that sound's place only when both run for the same time: the subtitles stay
// aligned with the picture.
func (a *app) downloadPageVideo(ctx context.Context, report func(string), video source.Video, ep study.Episode) (fingerprint, error) {
	got, err := a.download(ctx, report, video, false)
	if err != nil {
		return fingerprint{}, err
	}
	ffmpeg, err := a.ensureTool(ctx, report, tools.FFmpeg)
	if err != nil {
		return fingerprint{}, err
	}
	have, now := transcribe.Duration(ctx, ffmpeg, ep.MediaPath), transcribe.Duration(ctx, ffmpeg, got.MediaPath)
	if have > 0 && now > 0 && math.Abs(have-now) > pictureLengthSlack {
		_ = os.Remove(got.MediaPath)
		return fingerprint{}, fmt.Errorf("页面里的视频长 %.0f 秒，与已有音频（%.0f 秒）对不上，没有替换，以免字幕错位", now, have)
	}
	info, err := os.Stat(got.MediaPath)
	if err != nil {
		return fingerprint{}, err
	}
	return fingerprint{path: got.MediaPath, size: info.Size(), modified: info.ModTime().UnixNano()}, nil
}

// applyPictures puts each finished video in place of its episode's sound. The
// episode being heard keeps playing: its player is reopened on the video at
// the same moment (see swapPlayingMedia).
func (a *app) applyPictures() {
	for id, file := range a.pictures.ready {
		i := a.indexOf(id)
		if i < 0 {
			delete(a.pictures.ready, id)
			continue
		}
		playing := i == a.current && !a.segmentationStopped()
		if playing && !a.canSwapWhilePlaying() {
			continue
		}
		delete(a.pictures.ready, id)
		if err := a.relinkMedia(mediaRelink{id, file}); err != nil {
			a.reportError("视频画面未保存：" + err.Error())
			continue
		}
		switch {
		case playing:
			a.swapPlayingMedia()
		case i == a.current:
			a.selectEpisode(i)
		}
	}
}

// indexOf is the place of an episode in the library, or -1.
func (a *app) indexOf(id string) int {
	for i := range a.items {
		if a.items[i].Episode.ID == id {
			return i
		}
	}
	return -1
}

// stopPicture ends the download of an episode's picture, such as when the
// episode is deleted.
func (a *app) stopPicture(id string) {
	if cancel := a.pictures.cancels[id]; cancel != nil {
		cancel()
	}
	delete(a.pictures.ready, id)
}

// canSwapWhilePlaying reports whether the open player can be reopened on the
// video without disturbing something else that is tied to it: a recording,
// a shadowing replay or a word's audio.
func (a *app) canSwapWhilePlaying() bool {
	return a.player != nil && a.player.Ready() &&
		(a.shadow.stage == shadowIdle || a.shadow.stage == shadowDone) &&
		a.shadow.rec == nil && a.shadow.play == nil && a.lookup.audio == nil
}

// swapPlayingMedia reopens the player of the current episode on its (just
// relinked) media, and carries on from the same moment, playing if it was
// playing. Everything else on the page stays as it is.
func (a *app) swapPlayingMedia() {
	item := a.item()
	if item == nil {
		return
	}
	position := a.player.Position().Seconds()
	if a.pendingSeek != nil {
		position = *a.pendingSeek
	}
	wasPlaying := a.player.Playing() || a.playWhenReady
	a.player.Close()
	a.player = nil
	player, err := playback.Open(item.Episode.MediaPath)
	if err != nil {
		a.reportError("视频画面打开失败：" + err.Error())
		a.openMedia(item)
		return
	}
	a.attachPlayer(player, item)
	a.pendingSeek = &position
	a.seekSettles = time.Now().Add(180 * time.Millisecond)
	a.playWhenReady = wasPlaying
}
