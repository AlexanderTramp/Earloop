package desktop

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func solidPNG(t testing.TB, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 18))
	for y := range 18 {
		for x := range 32 {
			img.Set(x, y, color.Gray{shade + uint8(x)})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestThumbnailsAreFetchedOnceAndKeptOnDisk(t *testing.T) {
	dir := t.TempDir()
	fetched := map[string]int{}
	fake := func(url string) ([]byte, error) {
		fetched[url]++
		if url == "https://x/broken.png" {
			return []byte("not a picture"), nil
		}
		if url == "https://x/missing.png" {
			return nil, errors.New("HTTP 404")
		}
		return solidPNG(t, 40), nil
	}
	a := &app{dataDir: dir}
	a.thumbs.fetch = fake
	for range 3 {
		if a.thumbImage("https://x/a.png") == nil {
			t.Fatal("picture was not loaded")
		}
	}
	if fetched["https://x/a.png"] != 1 {
		t.Fatalf("one address must be fetched once, got %d", fetched["https://x/a.png"])
	}
	for _, bad := range []string{"https://x/broken.png", "https://x/missing.png"} {
		for range 3 {
			if a.thumbImage(bad) != nil {
				t.Fatalf("%s must not produce a picture", bad)
			}
		}
		if fetched[bad] != 1 {
			t.Fatalf("a failed address must not be retried every frame: %d", fetched[bad])
		}
	}
	if a.thumbImage("") != nil {
		t.Fatal("no address, no picture")
	}
	// A new run reads the picture from disk without the network.
	b := &app{dataDir: dir}
	b.thumbs.fetch = func(string) ([]byte, error) { t.Fatal("must come from the disk cache"); return nil, nil }
	if b.thumbImage("https://x/a.png") == nil {
		t.Fatal("picture was not cached on disk")
	}
	if b.thumbFile("https://x/broken.png") == "" {
		t.Fatal("expected a cache path")
	}
}

func TestFailedThumbnailRetriesAfterCooldown(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	calls := 0
	fail := true
	a := &app{dataDir: t.TempDir()}
	a.thumbs.now = func() time.Time { return now }
	a.thumbs.fetch = func(string) ([]byte, error) {
		calls++
		if fail {
			return nil, errors.New("temporary failure")
		}
		return solidPNG(t, 80), nil
	}
	if a.thumbImage("https://x/flaky.png") != nil || calls != 1 {
		t.Fatalf("first fetch: calls=%d", calls)
	}
	now = now.Add(10 * time.Second)
	if a.thumbImage("https://x/flaky.png") != nil || calls != 1 {
		t.Fatalf("must not retry during cooldown: calls=%d", calls)
	}
	now = now.Add(thumbRetryCooldown)
	fail = false
	if a.thumbImage("https://x/flaky.png") == nil || calls != 2 {
		t.Fatalf("must retry and succeed after cooldown: calls=%d", calls)
	}
}

func TestItemThumbFallsBackToVideoThenCover(t *testing.T) {
	show := &library.Show{Cover: "https://x/cover.jpg"}
	cases := []struct {
		item library.ShowItem
		want string
	}{
		{library.ShowItem{Thumb: "https://x/own.jpg", AudioURL: "https://youtu.be/abcdefghijk"}, "https://x/own.jpg"},
		{library.ShowItem{AudioURL: "https://www.youtube.com/watch?v=abcdefghijk"}, "https://i.ytimg.com/vi/abcdefghijk/mqdefault.jpg"},
		{library.ShowItem{AudioURL: "https://x/a.mp3"}, "https://x/cover.jpg"},
	}
	for _, c := range cases {
		if got := itemThumb(show, c.item); got != c.want {
			t.Errorf("%+v: got %q, want %q", c.item, got, c.want)
		}
	}
	if itemThumb(nil, library.ShowItem{AudioURL: "https://x/a.mp3"}) != "" {
		t.Fatal("no show, no cover")
	}
}

func TestEpisodeCoverPrefersTheVideoThenAFrameThenTheShowCover(t *testing.T) {
	a := &app{imported: map[string]library.RecentItem{}}
	a.shows = []library.Show{{ID: "s", Cover: "https://x/show.jpg"}}
	cases := []struct {
		name  string
		media string
		item  *library.ShowItem
		want  string
	}{
		{"a YouTube video has its thumbnail", "/m/a.mp4", &library.ShowItem{AudioURL: "https://www.youtube.com/watch?v=abcdefghijk"}, "https://i.ytimg.com/vi/abcdefghijk/mqdefault.jpg"},
		{"a listing's own picture comes first", "/m/a.mp3", &library.ShowItem{Thumb: "https://x/own.jpg", AudioURL: "https://x/a.mp3"}, "https://x/own.jpg"},
		{"a video without a picture gives a frame", "/m/a.mp4", &library.ShowItem{AudioURL: "https://x/a.mp4"}, framePrefix + "/m/a.mp4"},
		{"audio shows the cover of its show", "/m/a.mp3", &library.ShowItem{AudioURL: "https://x/a.mp3"}, "https://x/show.jpg"},
		{"a video file of the user's own gives a frame", "/m/own.mov", nil, framePrefix + "/m/own.mov"},
		{"an audio file of the user's own has no cover", "/m/own.mp3", nil, ""},
	}
	for _, tc := range cases {
		ep := study.Episode{ID: tc.name, MediaPath: tc.media}
		if tc.item != nil {
			a.imported[ep.ID] = library.RecentItem{ShowID: "s", Item: *tc.item}
		}
		if got := a.episodeThumb(ep); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestVideoFrameIsCutOutOfARealVideo(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	video := filepath.Join(t.TempDir(), "clip.mp4")
	if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "testsrc=duration=1:size=320x180:rate=10", "-pix_fmt", "yuv420p", video).CombinedOutput(); err != nil {
		t.Skipf("cannot make a test video: %v %s", err, out)
	}
	data, err := videoFrame(ffmpeg, video)
	if err != nil {
		t.Fatalf("a video shorter than the skip must still give its first frame: %v", err)
	}
	if _, err := ui.DecodeBitmapScaled(data, thumbMaxSide); err != nil {
		t.Fatalf("the frame must be a picture the app can show: %v", err)
	}
	if _, err := videoFrame(ffmpeg, filepath.Join(t.TempDir(), "missing.mp4")); err == nil {
		t.Fatal("a missing video has no frame")
	}
}
