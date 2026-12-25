package desktop

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The record keeps its angle at a pause and goes on from there.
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
	for _, page := range []page{pageStudy} {
		t.Run(fmt.Sprint(page), func(t *testing.T) {
			a := docsApp(t)
			a.media = mediaUsable
			a.showStudy()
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
	dir := os.Getenv("EARLOOP_SCREENSHOT_DIR")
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
