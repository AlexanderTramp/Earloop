package desktop

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The record keeps its angle at a pause and goes on from there.
// The tester's window takes whole pixels.
const vinylBoxW, vinylBoxH = 198, 243

func TestVinylSpinHoldsItsAngleWhenPaused(t *testing.T) {
	start := time.Unix(1000, 0)
	var v vinylSpin
	if v.at(start) != 0 {
		t.Fatal("a record that never played has not turned")
	}
	v.set(start, true, true)
	quarter := start.Add(vinylTurn / 4)
	if got := v.at(quarter); got < 89.9 || got > 90.1 {
		t.Fatalf("a quarter turn is 90 degrees: %v", got)
	}
	v.set(quarter, false, true)
	if got := v.at(quarter.Add(time.Hour)); got < 89.9 || got > 90.1 {
		t.Fatalf("a paused record must stay at 90 degrees: %v", got)
	}
	v.set(quarter.Add(time.Hour), true, true)
	if got := v.at(quarter.Add(time.Hour + vinylTurn/4)); got < 179.9 || got > 180.1 {
		t.Fatalf("playing again must continue from 90 degrees: %v", got)
	}
}

// An audio episode's stage is the record alone: it turns while playing, stops
// when paused and comes back as the episode's cover is shown or hidden.
func TestAudioStageRecordTurnsWithPlayback(t *testing.T) {
	for _, page := range []page{pageStudy, pageFocus} {
		t.Run(fmt.Sprint(page), func(t *testing.T) {
			a := docsApp(t)
			a.media = mediaUsable
			if page == pageStudy {
				a.showStudy()
			} else {
				a.enterFocus()
				a.focus.Video = true
			}
			tt := newTester(a, 1340, 900)
			tt.Frame()
			for a.player != nil && !a.player.Ready() {
				time.Sleep(10 * time.Millisecond)
				tt.Frame()
			}
			if !a.vinylStage() {
				t.Fatal("an audio episode must show the record")
			}
			if a.vinyl.spinning {
				t.Fatal("a paused episode's record must be still")
			}
			vinylScreenshot(t, tt, fmt.Sprintf("vinyl-%d-paused", page))
			a.player.Play()
			tt.Frame()
			tt.Advance(time.Second)
			if !a.vinyl.spinning || !tt.FramePending() {
				t.Fatal("a playing episode's record must turn and ask for frames")
			}
			vinylScreenshot(t, tt, fmt.Sprintf("vinyl-%d-playing", page))
			a.player.Pause()
			tt.Frame()
			tt.Advance(time.Second)
			if a.vinyl.spinning {
				t.Fatal("pausing must stop the record")
			}
		})
	}
}

// A cover becomes the label, and turns with the record.
func TestVinylCoverTurnsWithTheRecord(t *testing.T) {
	cover := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			if x < 32 {
				cover.Set(x, y, color.RGBA{R: 255, A: 255})
			} else {
				cover.Set(x, y, color.RGBA{B: 255, A: 255})
			}
		}
	}
	bmp := ui.NewBitmap(cover)
	render := func(angle, arm float32) image.Image {
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Size(vinylWidth, vinylHeight).Draw(func(p *ui.Painter, r ui.Rect) { paintVinyl(p, r, bmp, angle, arm) })
		}, vinylBoxW, vinylBoxH)
		tt.Frame()
		return tt.Image()
	}
	center, _ := vinylCenter(ui.Rect{W: vinylWidth, H: vinylHeight})
	labelSide := vinylSize * vinylLabel
	off := labelSide / 4
	// The label's left half is red at rest and, a half turn later, blue.
	at := func(angle float32) (left, right color.Color) {
		img := render(angle, vinylArmUp)
		return img.At(int(center.X-off), int(center.Y)), img.At(int(center.X+off), int(center.Y))
	}
	isRed := func(c color.Color) bool { r, _, b, _ := c.RGBA(); return r > b*2 }
	left, right := at(0)
	if !isRed(left) || isRed(right) {
		t.Fatalf("at rest the label's left is red: %v %v", left, right)
	}
	left, right = at(180)
	if isRed(left) || !isRed(right) {
		t.Fatalf("after a half turn the label's left is blue: %v %v", left, right)
	}
}

// The tonearm rests on the record at play and swings off it at a pause.
func TestVinylTonearmLiftsOffTheRecord(t *testing.T) {
	_, pivot := vinylCenter(ui.Rect{W: vinylWidth, H: vinylHeight})
	// Where the head is when lifted: beside the record, clear of its halo.
	x, y := int(pivot.X+vinylSize*0.483), int(pivot.Y+vinylSize*0.178)
	dark := func(arm float32) bool {
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Size(vinylWidth, vinylHeight).Draw(func(p *ui.Painter, r ui.Rect) { paintVinyl(p, r, nil, 0, arm) })
		}, vinylBoxW, vinylBoxH)
		tt.Frame()
		r, g, b, _ := tt.Image().At(x, y).RGBA()
		return r+g+b < 3*0x8000
	}
	if !dark(vinylArmUp) || dark(0) {
		t.Fatal("the lifted arm's head must be at the side, and the lowered arm must have left it")
	}
}

// The arm swings between its two poses and stops there.
func TestVinylArmSwingsAndSettles(t *testing.T) {
	start := time.Unix(1000, 0)
	var v vinylSpin
	v.set(start, false, true)
	if v.armAt(start) != vinylArmUp || v.armMoving(start) {
		t.Fatal("a paused record has its arm lifted")
	}
	v.set(start, true, true)
	mid := start.Add(vinylSwing / 2)
	if got := v.armAt(mid); got <= vinylArmUp || got >= 0 || !v.armMoving(mid) {
		t.Fatalf("the arm must be on its way half-way through the swing: %v", got)
	}
	end := start.Add(vinylSwing)
	if v.armAt(end) != 0 || v.armMoving(end) {
		t.Fatal("the arm must rest on the record when the swing ends")
	}
	v.set(end, true, false)
	v.set(end, false, false)
	if v.armAt(end) != vinylArmUp || v.armMoving(end) {
		t.Fatal("with less motion the arm jumps")
	}
}

// vinylScreenshot saves the tester's frame when a screenshot directory is set.
func vinylScreenshot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("EARLOOP_FOCUS_VIDEO_SCREENSHOT_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
