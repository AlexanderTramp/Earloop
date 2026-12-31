package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"earloop/internal/library"
	"earloop/internal/netx"
	"earloop/internal/source"
	"earloop/internal/subprocess"
	"earloop/internal/tools"
	"github.com/egoist/mygo/ui"
)

const (
	thumbMaxSide       = 256              // pictures are decoded at most this large
	bannerMaxSide      = 2560             // a channel banner, shown across the whole page
	thumbMaxBytes      = 4 << 20          // and downloaded at most this large
	thumbWorkers       = 4                // pictures fetched at the same time
	thumbRetryCooldown = 30 * time.Second // failed pictures retry after this pause
)

// thumbFade brings a picture in from nothing as it arrives, in place of the
// tile that stood in for it.
var thumbFade = ui.ElementTransition{Duration: 240 * time.Millisecond, Enter: &ui.Motion{}}

// thumbCache keeps the pictures shown in lists. Each address is fetched once,
// kept on disk under the data directory, and decoded small. Everything here
// is touched on the UI thread only; fetching runs in the background.
type thumbCache struct {
	images    map[string]*ui.Bitmap
	requested map[string]bool      // fetch in flight or succeeded
	failed    map[string]time.Time // last failure time; eligible to retry after cooldown
	slots     chan struct{}
	// tail is closed when the last picture asked for in order has been
	// loaded, or has failed: the next one waits for it.
	tail chan struct{}
	// fetch downloads a picture; nil means over HTTP. Tests replace it.
	fetch func(url string) ([]byte, error)
	// now returns the current time for failure cooldowns. Tests may replace it.
	now func() time.Time
}

func (t *thumbCache) clock() time.Time {
	if t.now != nil {
		return t.now()
	}
	return time.Now()
}

// thumbClient reaches picture hosts even where their DNS names are poisoned.
var thumbClient = withTimeout(netx.NewClient(), 15*time.Second)

func withTimeout(c *http.Client, d time.Duration) *http.Client { c.Timeout = d; return c }

func downloadThumb(url string) ([]byte, error) {
	candidates := source.NCECandidateURLs(url)
	if len(candidates) == 1 && candidates[0] == url {
		candidates = source.VOALLEThumbCandidateURLs(url)
	}
	var lastErr error
	for _, candidate := range candidates {
		resp, err := thumbClient.Get(candidate)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, thumbMaxBytes))
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		return data, nil
	}
	return nil, lastErr
}

// framePrefix marks a "picture address" that is a frame of a local video.
const framePrefix = "frame:"

// fetchThumb gets the picture at an address: a frame of a video file for
// frame: addresses, otherwise a download.
func (a *app) fetchThumb(url string) ([]byte, error) {
	if file, ok := strings.CutPrefix(url, coverPrefix); ok {
		return a.readCoverFile(file)
	}
	if media, ok := strings.CutPrefix(url, framePrefix); ok {
		ffmpeg, found := a.toolbox().Find(tools.FFmpeg)
		if !found {
			return nil, errors.New("没有 ffmpeg，无法截取视频封面")
		}
		return videoFrame(ffmpeg, media)
	}
	return downloadThumb(url)
}

// videoFrame cuts one picture out of a video, a few seconds in to skip a
// black opening, or the very first frame of a shorter video.
func videoFrame(ffmpeg, media string) ([]byte, error) {
	for _, at := range []string{"3", "0"} {
		out, err := subprocess.CommandContext(context.Background(), ffmpeg, "-v", "error", "-ss", at, "-i", media, "-frames:v", "1",
			"-vf", fmt.Sprintf("scale=%d:-2", thumbMaxSide), "-f", "image2", "-c:v", "mjpeg", "pipe:1").Output()
		if err == nil && len(out) > 0 {
			return out, nil
		}
	}
	return nil, errors.New("无法从视频截取画面")
}

func (a *app) thumbFile(url string) string {
	if a.dataDir == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(url))
	return filepath.Join(a.dataDir, "thumbs", hex.EncodeToString(sum[:8]))
}

// thumbImage returns the decoded picture for url, or nil while it is being
// fetched. The first call for an address starts the fetch.
func (a *app) thumbImage(url string) *ui.Bitmap { return a.thumbImageAt(url, thumbMaxSide) }

// thumbImageAt is thumbImage decoded at most maxSide pixels on its longest
// side: a channel banner is shown a thousand pixels wide, far above the size a
// list picture needs.
func (a *app) thumbImageAt(url string, maxSide int) *ui.Bitmap {
	return a.requestThumb(url, maxSide, false)
}

// orderedThumbImage is thumbImage for a page of pictures that should come in
// one by one, in the order they are first asked for (the order they are laid
// out in), rather than a few at a time in whatever order they finish.
func (a *app) orderedThumbImage(url string) *ui.Bitmap {
	return a.requestThumb(url, thumbMaxSide, true)
}

func (a *app) requestThumb(url string, maxSide int, ordered bool) *ui.Bitmap {
	if url == "" {
		return nil
	}
	t := &a.thumbs
	if t.images == nil {
		t.images = map[string]*ui.Bitmap{}
		t.requested = map[string]bool{}
		t.failed = map[string]time.Time{}
		t.slots = make(chan struct{}, thumbWorkers)
	}
	if t.failed == nil {
		t.failed = map[string]time.Time{}
	}
	if bmp := t.images[url]; bmp != nil {
		return bmp
	}
	if t.requested[url] {
		return nil
	}
	if failedAt, ok := t.failed[url]; ok && t.clock().Sub(failedAt) < thumbRetryCooldown {
		return nil
	}
	delete(t.failed, url)
	t.requested[url] = true
	var before, done chan struct{}
	if ordered {
		before, done = t.tail, make(chan struct{})
		t.tail = done
	}
	var bmp *ui.Bitmap
	a.background(func() {
		if before != nil {
			<-before
		}
		if done != nil {
			defer close(done)
		}
		t.slots <- struct{}{}
		defer func() { <-t.slots }()
		bmp = a.loadThumb(url, maxSide)
	}, func() {
		if bmp != nil {
			delete(t.failed, url)
			t.images[url] = bmp
		} else {
			delete(t.requested, url)
			t.failed[url] = t.clock()
		}
	})
	return t.images[url]
}

// loadThumb reads a picture from the disk cache or the network and decodes
// it. A picture that cannot be decoded is not kept.
func (a *app) loadThumb(url string, maxSide int) *ui.Bitmap {
	file := a.thumbFile(url)
	if file != "" {
		if data, err := os.ReadFile(file); err == nil {
			if bmp, err := ui.DecodeBitmapScaled(data, maxSide); err == nil {
				return bmp
			}
		}
	}
	fetch := a.thumbs.fetch
	if fetch == nil {
		fetch = a.fetchThumb
	}
	data, err := fetch(url)
	if err != nil {
		return nil
	}
	bmp, err := ui.DecodeBitmapScaled(data, maxSide)
	if err != nil {
		return nil
	}
	if file != "" && os.MkdirAll(filepath.Dir(file), 0o700) == nil {
		_ = os.WriteFile(file, data, 0o600)
	}
	return bmp
}

// thumb draws the picture at url in a w by h frame, cropped to fill it; a
// neutral tile with icon stands in until the picture arrives or when there
// is none.
func (a *app) thumb(c *ui.Context, url, iconName string, w, h float32) {
	a.framedThumb(c, url, iconName, w, h, radiusControl)
}

// fillThumb draws the picture at url covering the full bounds of its parent
// box, falling back to a centered icon while loading.
func (a *app) fillThumb(c *ui.Context, url, iconName string) {
	if bmp := a.thumbImage(url); bmp != nil {
		ui.Image(c, bmp).Fill().Fit(ui.Cover)
		return
	}
	ui.Icon(c, icons[iconName]).Size(24, 24).TextColor(muted)
}

// coverThumb is the picture at url across the full width of its parent, 16:9
// and cropped to fill; a neutral tile with an icon stands in until it arrives.
// length, when given, is laid over its foot.
func (a *app) coverThumb(c *ui.Context, url, iconName, length string) {
	frame := ui.Box(c).FillWidth().AspectRatio(stageRatio).Radius(radiusControl).Background(well).Clip().Center()
	if bmp := a.thumbImage(url); bmp != nil {
		frame.Children(func() {
			ui.Image(c, bmp).Fill().Fit(ui.Cover)
			durationBadge(c, length)
		})
		return
	}
	frame.Children(func() {
		ui.Icon(c, icons[iconName]).Size(24, 24).TextColor(muted)
		durationBadge(c, length)
	})
}

// avatar is a show's picture cut to a circle.
func (a *app) avatar(c *ui.Context, url, iconName string, size float32) {
	a.framedThumb(c, url, iconName, size, size, size/2)
}

func (a *app) framedThumb(c *ui.Context, url, iconName string, w, h, radius float32) {
	frame := ui.Box(c).Size(w, h).Radius(radius).Background(well).Clip().Center()
	if bmp := a.thumbImage(url); bmp != nil {
		frame.Children(func() { ui.Image(c, bmp).Fill().Fit(ui.Cover) })
		return
	}
	frame.Children(func() { ui.Icon(c, icons[iconName]).Size(16, 16).TextColor(muted) })
}

// videoCover is the picture an episode listing carries of itself: its own,
// or the thumbnail YouTube keeps of a video. It is empty for a listing that
// has neither.
func videoCover(item library.ShowItem) string {
	if item.Thumb != "" {
		return item.Thumb
	}
	if id := source.YouTubeVideoID(item.AudioURL); id != "" {
		return "https://i.ytimg.com/vi/" + id + "/mqdefault.jpg"
	}
	return ""
}

// itemThumb is the picture of a listed episode: its own, else the video's
// YouTube picture, else the show's cover.
func itemThumb(show *library.Show, item library.ShowItem) string {
	if cover := videoCover(item); cover != "" {
		return cover
	}
	if show != nil {
		return show.Cover
	}
	return ""
}
