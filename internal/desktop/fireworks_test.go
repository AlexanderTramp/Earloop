package desktop

import (
	"bytes"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func fireworksPixels(tt *ui.Tester) []byte {
	return append([]byte(nil), tt.Image().Pix...)
}

func TestShadowFireworksPlaysAndSettles(t *testing.T) {
	var start time.Time
	tt := ui.NewTester(func(c *ui.Context) { shadowFireworks(c, start) }, 1340, 900)
	tt.Frame()
	blank := fireworksPixels(tt)
	start = tt.Now()
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	playing := fireworksPixels(tt)
	if bytes.Equal(blank, playing) {
		t.Fatal("fireworks painted nothing while they should play")
	}
	focusVideoScreenshot(t, tt, "shadow-fireworks", [2]int{1340, 900})
	tt.Advance(220 * time.Millisecond)
	focusVideoScreenshot(t, tt, "shadow-fireworks-full", [2]int{1340, 900})
	tt.Advance(3 * time.Second)
	if tt.FramePending() {
		t.Fatal("fireworks kept asking for frames after they ended")
	}
	if !bytes.Equal(blank, fireworksPixels(tt)) {
		t.Fatal("fireworks were left on screen after they ended")
	}
}

func TestShadowFireworksStayStillWithReducedMotion(t *testing.T) {
	var start time.Time
	tt := ui.NewTester(func(c *ui.Context) { shadowFireworks(c, start) }, 480, 300)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	blank := fireworksPixels(tt)
	start = tt.Now()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if bytes.Equal(blank, fireworksPixels(tt)) {
		t.Fatal("reduced-motion celebration painted nothing")
	}
	tt.Advance(3 * time.Second)
	if tt.FramePending() {
		t.Fatal("reduced-motion celebration did not settle")
	}
}

func TestHighShadowScoreCelebrates(t *testing.T) {
	if celebrated(study.Speech{Accuracy: 89, Completeness: 100}) || celebrated(study.Speech{Accuracy: 100, Completeness: 89}) {
		t.Fatal("a result below 90 must not celebrate")
	}
	if !celebrated(study.Speech{Accuracy: 90, Completeness: 90}) {
		t.Fatal("a result at 90 must celebrate")
	}
	a := shadowTestApp(t)
	a.beginRecording()
	a.finishRecording()
	if a.shadow.stage != shadowDone || a.celebration.IsZero() {
		t.Fatalf("high-scoring recording did not celebrate: stage %v, celebration %v, speech %+v", a.shadow.stage, a.celebration, a.shadow.speech)
	}
}

func TestHighDictationScoreCelebrates(t *testing.T) {
	high := focusTransportApp(t)
	high.exitFocus()
	high.setMode(study.Dictation)
	high.answer = high.segment().Text
	high.gradeAnswer()
	if high.celebration.IsZero() {
		t.Fatal("a perfect dictation did not celebrate")
	}

	low := focusTransportApp(t)
	low.exitFocus()
	low.setMode(study.Dictation)
	low.answer = "wrong words entirely"
	low.gradeAnswer()
	if !low.celebration.IsZero() {
		t.Fatal("a poor dictation celebrated")
	}
}

func TestShadowStepsShareTheActionRow(t *testing.T) {
	a := focusTransportApp(t)
	a.exitFocus()
	a.setMode(study.Shadow)
	tt := ui.NewTester(a.view, 1120, 760)
	step, stepOK := tt.Find("听原句")
	action, actionOK := tt.Find("跟读本句")
	if !stepOK || !actionOK || action.X <= step.X+step.W || action.Y >= step.Y+step.H || action.Y+action.H <= step.Y {
		t.Fatalf("the steps and the main action must share one row: step %+v, action %+v", step, action)
	}
}
