package source

import (
	"context"
	"os"
	"path/filepath"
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
