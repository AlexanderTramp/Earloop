package desktop

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Headless AVFoundation does not produce MP4 metadata without its native run
// loop. The real Video widget also supports Go decoders: these decoded picture
// fixtures exercise its Size, fitting and pixels through the production frame.
// TestFocusPageVideoToggleKeepsNativePlayer covers the complete MP4 page and
// all three exercise modes, including the pre-metadata landscape fallback.
func TestFocusPageVideoGeometry(t *testing.T) {
	for _, shape := range []struct {
		name string
		w, h int
	}{{"landscape", 256, 144}, {"portrait", 144, 256}, {"square", 256, 256}, {"ultrawide", 480, 120}} {
		t.Run(shape.name, func(t *testing.T) {
			picture := image.NewGray(image.Rect(0, 0, shape.w, shape.h))
			for y := range shape.h {
				for x := range shape.w {
					picture.SetGray(x, y, color.Gray{Y: uint8(60 + 40*(x/(shape.w/8)%2))})
				}
			}
			var encoded bytes.Buffer
			if err := png.Encode(&encoded, picture); err != nil {
				t.Fatal(err)
			}
			decoder, err := ui.NewAPNGDecoder(encoded.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			p, err := ui.NewVideoPlayer(decoder)
			if err != nil {
				t.Fatal(err)
			}
			p.Pause()
			t.Cleanup(p.Close)
			for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
				t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
					tt := ui.NewTester(func(c *ui.Context) {
						ui.Column(c).Fill().Center().Padding(space5).Children(func() {
							focusVideoFrame(c, p).Children(func() {
								ui.Video(c, p).Fill().Fit(ui.Contain).Label("视频画幅夹具")
							})
						})
					}, size[0], size[1])
					tt.Frame()
					r, ok := tt.Find("视频画幅夹具")
					if !ok || r.W <= 0 || r.H <= 0 {
						t.Fatal("decoded video not visible")
					}
					focusPageNear(t, "source aspect ratio", r.W, r.H*float32(shape.w)/float32(shape.h))
					focusPageNear(t, "video center", r.X+r.W/2, float32(size[0])/2)
					if r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0]) || r.H > float32(size[1])/2 {
						t.Fatalf("video overwhelms viewport: %+v", r)
					}
					if shape.name == "landscape" && r.H < 220 {
						t.Fatalf("landscape picture still too small: %+v", r)
					}
					pixel := tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))
					if pixel.R > 200 || pixel.G > 200 || pixel.B > 200 {
						t.Fatal("video box rendered without its decoded picture")
					}
					focusVideoScreenshot(t, tt, "frame-"+shape.name, size)
				})
			}
		})
	}
}

func focusVideoScreenshot(t *testing.T, tt *ui.Tester, scene string, size [2]int) {
	t.Helper()
	dir := os.Getenv("EARLOOP_FOCUS_VIDEO_SCREENSHOT_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%dx%d.png", scene, size[0], size[1])))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, tt.Image())
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("save screenshot: %v, close: %v", err, closeErr)
	}
}
