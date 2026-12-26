package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"earloop/internal/netx"
	"earloop/internal/subprocess"
)

// YouTubeVideoID returns the video id of a YouTube link, or "" for anything
// else. Subscribed YouTube shows store their videos as watch links.
func YouTubeVideoID(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."); host != "youtube.com" && host != "youtu.be" {
		return ""
	}
	return YouTubeID(u)
}

var ErrYouTubeRateLimited = errors.New("YouTube 暂时限制了请求")

// ytDlpError turns yt-dlp's output into a message the user can act on. A
// throttled YouTube session first loses the video's links (403 while
// downloading), then its formats ("Requested format is not available"), and
// only then says so; all of them are reported as a rate limit so that the app
// stops asking instead of making it worse.
func ytDlpError(output string, youtube bool) error {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	last := lines[len(lines)-1]
	lower := strings.ToLower(output)
	if youtube && (strings.Contains(lower, "rate-limited by youtube") ||
		strings.Contains(lower, "this content isn't available, try again later") ||
		strings.Contains(lower, "requested format is not available") ||
		strings.Contains(lower, "http error 403") ||
		strings.Contains(strings.ToLower(last), "http error 429")) {
		return fmt.Errorf("%w：%s", ErrYouTubeRateLimited, last)
	}
	if strings.Contains(output, "Sign in to confirm") {
		return errors.New("YouTube 要求验证身份。请在「设置 → 转写与工具 → YouTube 登录状态」点「在应用内登录 YouTube」后重试")
	}
	return fmt.Errorf("下载失败：%s", last)
}

// YouTubeOptions are the optional parts of FetchVideo.
type YouTubeOptions struct {
	// Login is the YouTube sign-in yt-dlp may use.
	Login YouTubeLogin
	// FFmpeg is the path of ffmpeg, which lets yt-dlp merge video and audio.
	FFmpeg string
	// JSRuntime is the path of bun, which yt-dlp needs to solve the script
	// YouTube sends before it lists a video's formats. Without it YouTube
	// answers "Requested format is not available".
	JSRuntime string
	// Progress hears download speed, ETA and post-processing stages.
	Progress func(string)
	// Trace hears every other line yt-dlp prints, such as each request it
	// makes, to show where the time before a download goes.
	Trace func(string)
}

// progressWriter keeps yt-dlp's output for error messages and reports the
// percent of each "[download]" line it prints.
type progressWriter struct {
	report func(string)
	trace  func(string)
	buf    strings.Builder
	line   strings.Builder
	stream string
}

var downloadPercent = regexp.MustCompile(`^\[download\]\s+(\d+(?:\.\d+)?)%`)
var downloadSpeed = regexp.MustCompile(`\bat\s+(\S+/s)(?:\s+ETA\s+(\S+))?`)

func (w *progressWriter) Write(p []byte) (int, error) {
	w.buf.Write(p)
	for _, b := range p {
		if b != '\n' && b != '\r' {
			w.line.WriteByte(b)
			continue
		}
		w.read(w.line.String())
		w.line.Reset()
	}
	return len(p), nil
}

func (w *progressWriter) String() string { return w.buf.String() }

func (w *progressWriter) read(line string) {
	if dest, ok := strings.CutPrefix(line, "[download] Destination: "); ok {
		w.stream = "视频"
		if strings.EqualFold(filepath.Ext(dest), ".m4a") {
			w.stream = "音频"
		}
		return
	}
	if w.trace != nil && !strings.HasPrefix(line, "[download]") && strings.TrimSpace(line) != "" {
		w.trace(line)
	}
	if w.report == nil {
		return
	}
	if m := downloadPercent.FindStringSubmatch(line); m != nil {
		stream := w.stream
		if stream == "" {
			stream = "视频"
		}
		text := fmt.Sprintf("正在下载%s %s%%", stream, m[1])
		if speed := downloadSpeed.FindStringSubmatch(line); speed != nil {
			text += " · " + speed[1]
			if speed[2] != "" {
				text += " · 剩余 " + speed[2]
			}
		}
		w.report(text)
	} else if strings.HasPrefix(line, "[Merger]") {
		w.report("正在合并视频和音频…")
	} else if strings.HasPrefix(line, "[Fixup") {
		w.report("正在整理媒体文件…")
	}
}

// YouTubeLogin is the YouTube sign-in handed to yt-dlp. CookieFile, a
// Netscape cookie file, wins over Browser, whose cookies yt-dlp reads itself.
// The zero value downloads without signing in.
type YouTubeLogin struct {
	CookieFile string
	Browser    string
}

// YouTubeResult is what yt-dlp saved for one video. SubtitlePath is empty
// when the video has no official English subtitles.
type YouTubeResult struct {
	Title, MediaPath, SubtitlePath string
}

// h264 limits a format to the one video stream the system player can decode.
const h264 = "[vcodec^=avc1][ext=mp4]"

// FetchVideo downloads the audio and official English subtitles of a single
// video into dir. Automatic captions are skipped: their rolling cues are
// unsuitable for sentence practice. The video is kept so the study page can
// show it: up to 720p, merged with its audio when ffmpeg is given, otherwise
// the best single file that already has sound, or just the audio when the
// site offers neither. opts.Login hands yt-dlp the YouTube sign-in that
// YouTube sometimes demands before it serves a video.
func FetchVideo(ctx context.Context, binary string, video Video, dir string, opts YouTubeOptions) (YouTubeResult, error) {
	if video.IsBilibili() && opts.Login.CookieFile == "" {
		return YouTubeResult{}, errors.New("请先登录哔哩哔哩")
	}
	videoID := video.ID
	login, ffmpeg := opts.Login, opts.FFmpeg
	if err := os.MkdirAll(dir, 0700); err != nil {
		return YouTubeResult{}, err
	}
	// Only H.264 video: YouTube's AV1 and VP9 streams are also mp4 or webm,
	// but the system player cannot decode them, which fails as "media could
	// not be loaded". Audio alone is the fallback when there is no H.264.
	format := "b[height<=720]" + h264 + "/b" + h264 + "/bestaudio[ext=m4a]"
	args := []string{"--no-playlist", "--newline", "--no-warnings", "--concurrent-fragments", "4"}
	if ffmpeg != "" {
		format = "bv*[height<=720]" + h264 + "+ba[ext=m4a]/" + format
		args = append(args, "--ffmpeg-location", ffmpeg, "--merge-output-format", "mp4")
	}
	if video.IsBilibili() {
		args = append(args, "--ignore-config")
		format = strings.TrimSuffix(format, "/bestaudio[ext=m4a]")
	}
	args = append(args, "-f", format,
		"--write-subs", "--sub-langs", "en.*,en", "--sub-format", "vtt/srt/ttml/best",
		"--write-info-json", "-o", filepath.Join(dir, videoID+".%(ext)s"))
	out, err := runYtDlp(ctx, binary, args, []string{"--", video.PageURL}, login, opts)
	if err != nil {
		if ctx.Err() == nil && !knownLoginFailure(err) && isBBCMissingPage(video, out) {
			return fetchBBCStreams(ctx, binary, video, dir, args, opts)
		}
		return YouTubeResult{}, failure(ctx, out, err, video)
	}
	return readResult(dir, videoID, []string{".mp4", ".m4a"})
}

// readResult finds what yt-dlp saved for videoID in dir: the first of media
// extensions that exists, the shortest-named English subtitles and the title.
func readResult(dir, videoID string, media []string) (YouTubeResult, error) {
	result := YouTubeResult{Title: videoID}
	for _, ext := range media {
		if _, err := os.Stat(filepath.Join(dir, videoID+ext)); err == nil {
			result.MediaPath = filepath.Join(dir, videoID+ext)
			break
		}
	}
	if result.MediaPath == "" {
		return YouTubeResult{}, errors.New("没有下载到可播放的音频文件")
	}
	var subs []string
	for _, ext := range []string{".vtt", ".srt", ".ttml"} {
		found, _ := filepath.Glob(filepath.Join(dir, videoID+".en*"+ext))
		subs = append(subs, found...)
	}
	sort.Slice(subs, func(i, j int) bool { return len(subs[i]) < len(subs[j]) })
	if len(subs) > 0 {
		result.SubtitlePath = subs[0]
	}
	if data, err := os.ReadFile(filepath.Join(dir, videoID+".info.json")); err == nil {
		var info struct {
			Title string `json:"title"`
		}
		if json.Unmarshal(data, &info) == nil && strings.TrimSpace(info.Title) != "" {
			result.Title = strings.TrimSpace(info.Title)
		}
	}
	return result, nil
}

// runYtDlp runs yt-dlp with args, the sign-in and then target, and returns what it printed.
// The browser argument is passed through unchanged. When yt-dlp's own error
// says that browser's cookie database is missing, a supported directory this
// process cannot list is reported. A database that is not there is retried
// once without a sign-in. Success returns that run. Failure returns its output
// and a browserMissError so the caller can keep both reasons.
func runYtDlp(ctx context.Context, binary string, args, target []string, login YouTubeLogin, opts YouTubeOptions) (string, error) {
	run := func(login YouTubeLogin) (string, error) {
		a := append([]string(nil), args...)
		if opts.JSRuntime != "" {
			a = append(a, "--js-runtimes", "bun:"+opts.JSRuntime)
		}
		switch {
		case login.CookieFile != "":
			a = append(a, "--cookies", login.CookieFile)
		case login.Browser != "":
			a = append(a, "--cookies-from-browser", login.Browser)
		}
		a = append(a, target...)
		cmd := subprocess.CommandContext(ctx, binary, a...)
		cmd.Env = netx.ProxyEnv(os.Environ())
		// The downloader can launch helpers that inherit its output pipes.
		cmd.WaitDelay = 250 * time.Millisecond
		cancelDownloadProcessTree(cmd)
		out := &progressWriter{report: opts.Progress, trace: opts.Trace}
		cmd.Stdout, cmd.Stderr = out, out
		err := cmd.Run()
		return out.String(), err
	}
	out, err := run(login)
	if err != nil && ctx.Err() == nil && login.CookieFile == "" && login.Browser != "" && missingCookieStore(out, login.Browser) {
		if cookieAccessDenied(login.Browser) {
			return "", deniedBrowserCookies(login.Browser)
		}
		out, err = run(YouTubeLogin{})
		if err != nil && ctx.Err() == nil {
			return out, &browserMissError{browser: login.Browser}
		}
	}
	return out, err
}

// missingCookieStore reports whether one line is yt-dlp's own
// "could not find <browser> cookies database" error for browser.
// A mention anywhere else in the output does not count, and the path
// written after the phrase is not used.
func missingCookieStore(output, browser string) bool {
	browser = strings.ToLower(strings.TrimSpace(browser))
	if browser == "" || strings.ContainsAny(browser, " \t\"'\\/") {
		return false
	}
	needle := "could not find " + browser + " cookies database"
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "ERROR:"))
		if line == needle || strings.HasPrefix(line, needle+" ") {
			return true
		}
	}
	return false
}
