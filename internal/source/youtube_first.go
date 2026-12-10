package source

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"earloop/internal/subprocess"
)

// No call here passes --sleep-requests. yt-dlp's pause of 0.75 seconds before
// every request added about 4.5 of the 9.7 seconds spent reading one video; the
// app spaces its YouTube runs apart itself and stops after a refusal.

// subtitleArgs asks yt-dlp for the official English subtitles and the video's
// description, which it writes beside the media as <id>.info.json.
var subtitleArgs = []string{"--write-subs", "--sub-langs", "en.*,en", "--sub-format", "vtt/srt/ttml/best", "--write-info-json"}

// FetchAudioFirst is FetchVideo for a YouTube video, in the order a learner
// needs it: one yt-dlp run reads the video's details, gets its subtitles and
// downloads only the audio (a few megabytes), so that the lesson can begin
// while the picture, which is most of the bytes, is still to come.
// FetchPicture fetches that picture afterwards from the details this run
// saved. The result's MediaPath is the audio file.
func FetchAudioFirst(ctx context.Context, binary string, video Video, dir string, opts YouTubeOptions) (YouTubeResult, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return YouTubeResult{}, err
	}
	args := append([]string{"--no-playlist", "--newline", "--no-warnings", "--concurrent-fragments", "4", "-f", "ba[ext=m4a]"}, subtitleArgs...)
	args = append(args, "-o", filepath.Join(dir, video.ID+".%(ext)s"))
	if out, err := runYtDlp(ctx, binary, args, []string{"--", video.PageURL}, opts.Login, opts); err != nil {
		return YouTubeResult{}, failure(ctx, out, err, video)
	}
	return readResult(dir, video.ID, []string{".m4a"})
}

// FetchPicture downloads the video of a video whose audio FetchAudioFirst
// saved, as one mp4 (up to 720p, 30 frames a second: the 60 frame versions are
// three times the bytes for no gain in a lesson). The sound already saved is
// joined to the picture with ffmpeg, so it is not downloaded a second time; if
// that cannot be done the picture is fetched together with its own sound. It
// reuses the details FetchAudioFirst read; when those have expired or are
// gone, it asks YouTube again. opts.FFmpeg is required.
func FetchPicture(ctx context.Context, binary string, video Video, dir string, opts YouTubeOptions) (string, error) {
	if opts.FFmpeg == "" {
		return "", errors.New("没有 ffmpeg，无法合并视频和音频")
	}
	path := filepath.Join(dir, video.ID+".mp4")
	if _, err := os.Stat(infoPath(dir, video)); err == nil {
		if joined, err := fetchPictureOnly(ctx, binary, video, dir, opts); err == nil {
			return joined, nil
		} else if ctx.Err() != nil {
			return "", ctx.Err()
		} else if pictureStops(err) {
			return "", err
		}
		args := []string{"--no-playlist", "--newline", "--no-warnings", "--concurrent-fragments", "4",
			"--ffmpeg-location", opts.FFmpeg, "--merge-output-format", "mp4",
			"-f", "bv*[height<=720][fps<=30]" + h264 + "+ba[ext=m4a]/bv*[height<=720]" + h264 + "+ba[ext=m4a]/b[height<=720]" + h264 + "/b" + h264,
			"-o", filepath.Join(dir, video.ID+".%(ext)s"), "--load-info-json", infoPath(dir, video)}
		out, err := runYtDlp(ctx, binary, args, nil, opts.Login, opts)
		if err == nil {
			return checkPicture(path)
		}
		err = failure(ctx, out, err, video)
		if ctx.Err() != nil || pictureStops(err) {
			return "", err
		}
	}
	// The saved details may be too old for YouTube's links; ask again.
	res, err := FetchVideo(ctx, binary, video, dir, opts)
	if err != nil {
		return "", err
	}
	return checkPicture(res.MediaPath)
}

// fetchPictureOnly downloads the picture alone and joins it to the sound
// already saved as <id>.m4a, without converting either.
func fetchPictureOnly(ctx context.Context, binary string, video Video, dir string, opts YouTubeOptions) (string, error) {
	sound := filepath.Join(dir, video.ID+".m4a")
	if _, err := os.Stat(sound); err != nil {
		return "", err
	}
	args := []string{"--no-playlist", "--newline", "--no-warnings", "--concurrent-fragments", "4",
		"-f", "bv*[height<=720][fps<=30]" + h264 + "/bv*[height<=720]" + h264,
		"-o", filepath.Join(dir, video.ID+".picture.%(ext)s"), "--load-info-json", infoPath(dir, video)}
	out, err := runYtDlp(ctx, binary, args, nil, opts.Login, opts)
	if err != nil {
		return "", failure(ctx, out, err, video)
	}
	picture := filepath.Join(dir, video.ID+".picture.mp4")
	defer os.Remove(picture)
	if opts.Progress != nil {
		opts.Progress("正在合并视频和音频…")
	}
	joined := filepath.Join(dir, video.ID+".joining.mp4")
	defer os.Remove(joined)
	cmd := subprocess.CommandContext(ctx, opts.FFmpeg, "-y", "-v", "error", "-i", picture, "-i", sound,
		"-map", "0:v:0", "-map", "1:a:0", "-c", "copy", "-f", "mp4", joined)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("合并视频和音频失败：%s", strings.TrimSpace(string(out)))
	}
	final := filepath.Join(dir, video.ID+".mp4")
	if err := os.Rename(joined, final); err != nil {
		return "", err
	}
	return final, nil
}

// checkPicture accepts path as the result when it is an mp4 that exists.
func checkPicture(path string) (string, error) {
	if filepath.Ext(path) != ".mp4" {
		return "", errors.New("没有下载到可播放的视频")
	}
	if _, err := os.Stat(path); err != nil {
		return "", err
	}
	return path, nil
}

func infoPath(dir string, video Video) string { return filepath.Join(dir, video.ID+".info.json") }

// pictureStops reports an error another request cannot fix: this process
// cannot list the browser directory, or YouTube has asked for a sign-in.
// An anonymous retry that fails on an old info URL or a missing format is
// not one of these; FetchPicture asks for fresh details instead.
func pictureStops(err error) bool {
	var prepared *preparedLoginError
	if errors.As(err, &prepared) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "验证身份") || strings.Contains(msg, "Sign in to confirm")
}

// knownLoginFailure reports an error FetchVideo must not treat as a missing
// BBC page: a browser directory this process cannot list, or an anonymous
// retry that already ran.
func knownLoginFailure(err error) bool {
	var prepared *preparedLoginError
	var miss *browserMissError
	return errors.As(err, &prepared) || errors.As(err, &miss)
}

// failure turns a failed yt-dlp run into the error to report.
func failure(ctx context.Context, out string, err error, video Video) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var prepared *preparedLoginError
	if errors.As(err, &prepared) {
		return err
	}
	var miss *browserMissError
	if errors.As(err, &miss) {
		if miss.err != nil {
			return err
		}
		return &browserMissError{browser: miss.browser, err: ytDlpError(out, video.IsYouTube())}
	}
	if out == "" {
		return err
	}
	return ytDlpError(out, video.IsYouTube())
}
