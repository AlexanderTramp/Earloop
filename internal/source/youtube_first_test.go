package source

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeYtDlp writes what yt-dlp would for each kind of call and records every
// call's arguments, one line per call.
func fakeYtDlp(t *testing.T, dir string) (script, calls string) {
	t.Helper()
	calls = filepath.Join(t.TempDir(), "calls")
	script = filepath.Join(t.TempDir(), "yt-dlp")
	body := `#!/bin/sh
echo "$*" >> ` + calls + `
case "$*" in
*picture.%\(ext\)s*) printf picture > "` + dir + `/dQw4w9WgXcQ.picture.mp4";;
*merge-output-format*) printf video > "` + dir + `/dQw4w9WgXcQ.mp4";;
*ba\[ext=m4a\]*)
  printf audio > "` + dir + `/dQw4w9WgXcQ.m4a"
  printf '{"title":"Fake Title"}' > "` + dir + `/dQw4w9WgXcQ.info.json"
  printf '1\n00:00:00,000 --> 00:00:01,000\nHi\n' > "` + dir + `/dQw4w9WgXcQ.en.vtt";;
*) printf audio > "` + dir + `/dQw4w9WgXcQ.m4a";;
esac
`
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	return script, calls
}

// fakeFFmpeg writes its last argument, as ffmpeg writes the file it is told to.
func fakeFFmpeg(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ffmpeg")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nfor last; do :; done\nprintf joined > \"$last\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

// The lesson's audio and subtitles come from one run; the picture is a
// separate download that reuses the details that run saved.
func TestAudioFirstIsOneRunAndThePictureReusesItsDetails(t *testing.T) {
	dir := t.TempDir()
	script, calls := fakeYtDlp(t, dir)
	video := YouTubeVideo("dQw4w9WgXcQ")
	ffmpeg := fakeFFmpeg(t)
	res, err := FetchAudioFirst(context.Background(), script, video, dir, YouTubeOptions{FFmpeg: ffmpeg})
	if err != nil {
		t.Fatal(err)
	}
	if res.Title != "Fake Title" || filepath.Base(res.MediaPath) != "dQw4w9WgXcQ.m4a" || filepath.Base(res.SubtitlePath) != "dQw4w9WgXcQ.en.vtt" {
		t.Fatalf("bad result: %+v", res)
	}
	log, _ := os.ReadFile(calls)
	lines := strings.Split(strings.TrimSpace(string(log)), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "v=dQw4w9WgXcQ") || !strings.Contains(lines[0], "-f ba[ext=m4a]") ||
		!strings.Contains(lines[0], "--write-info-json") || strings.Contains(lines[0], "--skip-download") || strings.Contains(lines[0], "--load-info-json") {
		t.Fatalf("one call reads the video, takes its subtitles and downloads only the sound:\n%s", log)
	}

	path, err := FetchPicture(context.Background(), script, video, dir, YouTubeOptions{FFmpeg: ffmpeg})
	if err != nil || filepath.Base(path) != "dQw4w9WgXcQ.mp4" {
		t.Fatalf("picture: %q, %v", path, err)
	}
	log, _ = os.ReadFile(calls)
	lines = strings.Split(strings.TrimSpace(string(log)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[1], "--load-info-json") || strings.Contains(lines[1], "v=dQw4w9WgXcQ") {
		t.Fatalf("the picture must not read the video again:\n%s", log)
	}
	if !strings.Contains(lines[1], "[fps<=30]") || strings.Contains(lines[1], "+ba") || strings.Contains(lines[1], "merge-output-format") {
		t.Fatalf("the picture comes alone, at 30 frames a second, as the sound is already here:\n%s", lines[1])
	}
	if data, _ := os.ReadFile(path); string(data) != "joined" {
		t.Fatalf("the picture must be joined to the saved sound by ffmpeg: %q", data)
	}
	for _, left := range []string{"dQw4w9WgXcQ.picture.mp4", "dQw4w9WgXcQ.joining.mp4"} {
		if _, err := os.Stat(filepath.Join(dir, left)); err == nil {
			t.Fatalf("%s is left behind", left)
		}
	}
}

func TestPictureAsksAgainWhenTheSavedDetailsAreGone(t *testing.T) {
	dir := t.TempDir()
	script, calls := fakeYtDlp(t, dir)
	video := YouTubeVideo("dQw4w9WgXcQ")
	path, err := FetchPicture(context.Background(), script, video, dir, YouTubeOptions{FFmpeg: fakeFFmpeg(t)})
	if err != nil || filepath.Base(path) != "dQw4w9WgXcQ.mp4" {
		t.Fatalf("picture: %q, %v", path, err)
	}
	if log, _ := os.ReadFile(calls); !strings.Contains(string(log), "v=dQw4w9WgXcQ") || strings.Contains(string(log), "--load-info-json") {
		t.Fatalf("without details it asks YouTube:\n%s", log)
	}
	if _, err = FetchPicture(context.Background(), script, video, dir, YouTubeOptions{}); err == nil {
		t.Fatal("a picture cannot be merged without ffmpeg")
	}
}

func savedPictureDetails(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "dQw4w9WgXcQ.info.json"), []byte(`{"title":"Saved"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dQw4w9WgXcQ.m4a"), []byte("audio"), 0600); err != nil {
		t.Fatal(err)
	}
}

// TestPictureAsksAgainWhenTheSavedDetailsFail records an anonymous retry that
// cannot use the old info URL, then the fresh request that replaces it.
func TestPictureAsksAgainWhenTheSavedDetailsFail(t *testing.T) {
	dir := t.TempDir()
	savedPictureDetails(t, dir)
	calls := filepath.Join(t.TempDir(), "calls")
	script := filepath.Join(t.TempDir(), "yt-dlp")
	body := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$*" >> %q
case "$*" in
*cookies-from-browser*)
  echo 'ERROR: could not find chrome cookies database in "/no/such/chrome"' >&2
  exit 1 ;;
esac
case "$*" in
*load-info-json*)
  echo 'ERROR: [youtube] x: Requested format is not available. Use --list-formats for a list of available formats' >&2
  exit 1 ;;
esac
printf fresh > %q
`, calls, filepath.Join(dir, "dQw4w9WgXcQ.mp4"))
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	path, err := FetchPicture(context.Background(), script, YouTubeVideo("dQw4w9WgXcQ"), dir, YouTubeOptions{
		FFmpeg: fakeFFmpeg(t), Login: YouTubeLogin{Browser: "chrome"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "fresh" {
		t.Fatalf("the fresh download must replace the expired details: %q", data)
	}
	lines := callLines(t, calls)
	if len(lines) < 2 || !strings.Contains(lines[len(lines)-1], "v=dQw4w9WgXcQ") || strings.Contains(lines[len(lines)-1], "--load-info-json") {
		t.Fatalf("the last call must read the video again:\n%v", lines)
	}
	if !strings.Contains(strings.Join(lines[:len(lines)-1], "\n"), "--load-info-json") {
		t.Fatalf("the saved details must be tried before asking again:\n%v", lines)
	}
}

func TestPictureKeepsTheRateLimitWhenFreshDetailsAlsoFail(t *testing.T) {
	dir := t.TempDir()
	savedPictureDetails(t, dir)
	calls := filepath.Join(t.TempDir(), "calls")
	script := filepath.Join(t.TempDir(), "yt-dlp")
	body := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$*" >> %q
case "$*" in
*cookies-from-browser*)
  echo 'ERROR: could not find chrome cookies database in "/no/such/chrome"' >&2
  exit 1 ;;
esac
echo 'ERROR: [youtube] x: Requested format is not available. Use --list-formats for a list of available formats' >&2
exit 1
`, calls)
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	_, err := FetchPicture(context.Background(), script, YouTubeVideo("dQw4w9WgXcQ"), dir, YouTubeOptions{
		FFmpeg: fakeFFmpeg(t), Login: YouTubeLogin{Browser: "chrome"},
	})
	if err == nil || !errors.Is(err, ErrYouTubeRateLimited) {
		t.Fatalf("the fresh failure must stay a rate limit: %v", err)
	}
	if !strings.HasPrefix(err.Error(), "未找到 Chrome 登录数据，已尝试未登录下载") {
		t.Fatalf("the browser reason must lead: %q", err.Error())
	}
	lines := callLines(t, calls)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "--load-info-json") || !strings.Contains(joined, "v=dQw4w9WgXcQ") {
		t.Fatalf("expired details must be followed by a fresh request:\n%s", joined)
	}
}

func TestPictureStopsWhenSignInCannotBeRecovered(t *testing.T) {
	dir := t.TempDir()
	savedPictureDetails(t, dir)
	calls := filepath.Join(t.TempDir(), "calls")
	script := filepath.Join(t.TempDir(), "yt-dlp")
	body := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$*" >> %q
case "$*" in
*cookies-from-browser*)
  echo 'ERROR: could not find chrome cookies database in "/no/such/chrome"' >&2
  exit 1 ;;
esac
echo 'ERROR: [youtube] x: Sign in to confirm you are not a bot' >&2
exit 1
`, calls)
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	_, err := FetchPicture(context.Background(), script, YouTubeVideo("dQw4w9WgXcQ"), dir, YouTubeOptions{
		FFmpeg: fakeFFmpeg(t), Login: YouTubeLogin{Browser: "chrome"},
	})
	if err == nil || !strings.Contains(err.Error(), "验证身份") || !strings.HasPrefix(err.Error(), "未找到 Chrome 登录数据，已尝试未登录下载") {
		t.Fatalf("the sign-in must stop the picture: %v", err)
	}
	if errors.Is(err, ErrYouTubeRateLimited) {
		t.Fatalf("a sign-in is not a rate limit: %v", err)
	}
	lines := callLines(t, calls)
	if len(lines) != 2 || strings.Contains(strings.Join(lines, "\n"), "v=dQw4w9WgXcQ") {
		t.Fatalf("a sign-in must not ask for the video again:\n%v", lines)
	}
}

func TestPictureStopsWhenBrowserDataIsDenied(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("denying the download is the macOS files permission")
	}
	home := t.TempDir()
	def := filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "Default")
	if err := os.MkdirAll(def, 0700); err != nil {
		t.Fatal(err)
	}
	lockDir(t, def)
	withHome(t, home)
	dir := t.TempDir()
	savedPictureDetails(t, dir)
	script, calls := writeRunner(t, "echo 'ERROR: could not find chrome cookies database in \"/do/not/follow\"' >&2\nexit 1\n")
	_, err := FetchPicture(context.Background(), script, YouTubeVideo("dQw4w9WgXcQ"), dir, YouTubeOptions{
		FFmpeg: fakeFFmpeg(t), Login: YouTubeLogin{Browser: "chrome"},
	})
	if err == nil || !IsBrowserAccessGuide(err.Error()) {
		t.Fatalf("a denied profile must stop the picture: %v", err)
	}
	lines := callLines(t, calls)
	if len(lines) != 1 || strings.Contains(lines[0], "v=dQw4w9WgXcQ") {
		t.Fatalf("a denial must not ask for the video again:\n%v", lines)
	}
}
