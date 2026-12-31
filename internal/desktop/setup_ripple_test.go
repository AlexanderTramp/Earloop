package desktop

import (
	"image"
	"math"
	"testing"
	"time"
)

func TestFirstRunSetupRippleLoading(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.needsSetup = true
	a.detectingRegion = true
	a.closed = true

	tt := newTester(a, 1120, 760)
	if !tt.HasText("欢迎使用 Earloop") || !tt.HasText("正在准备…") {
		t.Fatalf("expected ripple loading texts, got screen missing them")
	}
	if tt.HasText("选择国内") || tt.HasText("选择国外") {
		t.Fatal("manual region cards should stay hidden while auto-detecting")
	}
	img1 := tt.Image()
	tt.Advance(450 * time.Millisecond)
	img2 := tt.Image()
	if img1.Bounds().Empty() || img2.Bounds().Empty() {
		t.Fatal("expected non-empty rendered frames")
	}
	if diffPixels(img1, img2) == 0 {
		t.Fatal("expected headphone and soundwave animation pixels to change as the clock advances")
	}
	tt.Advance(600 * time.Millisecond)
	saveScreenshot(t, tt, "setup-ripple", [2]int{1120, 760})

	// Once detection finishes, the setup text disappears immediately while the
	// underlying workspace becomes active.
	a.chooseRegion(regionChina)
	tt = newTester(a, 1120, 760)
	if tt.HasText("正在准备…") || tt.HasText("欢迎使用 Earloop") {
		t.Fatal("setup overlay must disappear once region is chosen")
	}
}

func TestSetupEasingCurves(t *testing.T) {
	period := setupBreathPeriod.Seconds()
	if got := setupBreathCurve(0); got != 0 {
		t.Fatalf("breath at 0 = %v, want 0", got)
	}
	if got := setupBreathCurve(period * 0.42); got != 1 {
		t.Fatalf("breath at hold = %v, want 1", got)
	}
	inhaleMid := setupBreathCurve(period * 0.19)
	exhaleMid := setupBreathCurve(period * 0.73)
	if math.Abs(inhaleMid-0.5) > 0.05 || math.Abs(exhaleMid-0.5) > 0.05 {
		t.Fatalf("unexpected breath midpoints: inhale=%v exhale=%v", inhaleMid, exhaleMid)
	}
	// At the same offset from the peak, exhale decays more slowly than inhale rises.
	if setupBreathCurve(period*0.28) >= setupBreathCurve(period*0.56) {
		t.Fatalf("expected longer/slower exhale than inhale: inhale=%v exhale=%v",
			setupBreathCurve(period*0.28), setupBreathCurve(period*0.56))
	}

	// Soundwave ripple boundaries and ease-out shape.
	r0, e0 := setupRippleMotion(0)
	r1, e1 := setupRippleMotion(1)
	if r0 != 0 || e0 != 0 || r1 != 1 || e1 != 0 {
		t.Fatalf("ripple boundaries = (%v,%v) (%v,%v)", r0, e0, r1, e1)
	}
	rMid, eMid := setupRippleMotion(0.35)
	if rMid <= 0.35 || eMid <= 0 {
		t.Fatalf("expected eased-out radius and visible envelope at 0.35, got r=%v e=%v", rMid, eMid)
	}

	// Full-screen reveal two-stage curve: anticipation then rapid outward spread.
	spA, scA, alA, shA := setupRevealMetrics(0.10)
	if spA != 0 || scA >= 1 || alA != 1 || shA <= 0 {
		t.Fatalf("anticipation phase = (spread=%v scale=%v alpha=%v shock=%v)", spA, scA, alA, shA)
	}
	spEarly, scEarly, alEarly, shEarly := setupRevealMetrics(0.24)
	spMid, scMid, alMid, shMid := setupRevealMetrics(0.48)
	spLate, scLate, alLate, _ := setupRevealMetrics(0.85)
	if spEarly <= 0 || spEarly >= spMid || spMid >= spLate || spLate >= 1 {
		t.Fatalf("reveal spread must increase monotonically: %v -> %v -> %v", spEarly, spMid, spLate)
	}
	if scEarly <= 0.92 || scMid <= scEarly || scLate <= scMid || alEarly <= 0 || alEarly >= 1 || alMid != 0 || alLate != 0 || shEarly <= 0 || shMid <= 0 {
		t.Fatalf("reveal headphone expansion/fade mismatch: early=(%v,%v,%v) mid=(%v,%v,%v) late=(%v,%v)",
			scEarly, alEarly, shEarly, scMid, alMid, shMid, scLate, alLate)
	}
	spEnd, _, alEnd, shEnd := setupRevealMetrics(1)
	if spEnd != 1 || alEnd != 0 || shEnd != 0 {
		t.Fatalf("reveal end = (spread=%v alpha=%v shock=%v)", spEnd, alEnd, shEnd)
	}
}

func TestSetupFullscreenHeadphoneReveal(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.needsSetup = true
	a.detectingRegion = true
	a.closed = true

	tt := newTester(a, 1120, 760)
	// Capture mid-boot frame (headband tracing) and settled headphone stage.
	tt.Advance(280 * time.Millisecond)
	saveScreenshot(t, tt, "setup-headphone-boot", [2]int{1120, 760})
	tt.Advance(setupIntroDur)
	if !tt.HasText("正在准备…") {
		t.Fatal("expected loading text after intro settles")
	}

	// Finish setup: triggers the full-screen circular soundwave reveal.
	a.chooseRegion(regionChina)
	if !a.setupReveal.active {
		t.Fatal("expected full-screen soundwave reveal to activate after setup")
	}
	tt.Frame()
	frameStart := tt.Image()

	// Advance into the active full-screen spread phase.
	tt.Advance(300 * time.Millisecond)
	frameMid := tt.Image()
	saveScreenshot(t, tt, "setup-headphone-reveal-mid", [2]int{1120, 760})
	if diffPixels(frameStart, frameMid) == 0 {
		t.Fatal("expected full-screen reveal frames to animate as the iris expands")
	}
	if !a.setupReveal.active {
		t.Fatal("expected reveal to still be active mid-transition")
	}

	tt.Advance(260 * time.Millisecond)
	saveScreenshot(t, tt, "setup-headphone-reveal-late", [2]int{1120, 760})

	// Advance past total duration: reveal finishes cleanly with no lingering state.
	tt.Advance(setupRevealDur)
	if a.setupReveal.active {
		t.Fatal("expected full-screen reveal to finish after setupRevealDur")
	}
	if tt.HasText("欢迎使用 Earloop") || tt.HasText("正在准备…") {
		t.Fatal("setup overlay should be fully dismissed after reveal completes")
	}
}

func TestSetupStageSwitchAndReduceMotion(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.needsSetup = true
	a.detectingRegion = true
	a.closed = true

	tt := newTester(a, 900, 620)
	tt.Advance(setupIntroDur)

	// Switch from loading stage to manual region cards.
	a.detectingRegion = false
	tt.Frame()
	tt.Advance(setupStageExitDur + setupStageEnterDur + 120*time.Millisecond)
	if !tt.HasText("选择国内") || !tt.HasText("选择国外") {
		t.Fatal("expected manual region cards after stage transition settles")
	}
	if tt.HasText("正在准备…") {
		t.Fatal("loading stage should be gone after exiting")
	}

	// Under ReduceMotion, finishing setup skips the full-screen burst cleanly.
	a.reduceMotion = true
	a.chooseRegion(regionGlobal)
	if a.setupReveal.active {
		t.Fatal("reduce motion must skip the full-screen reveal animation")
	}
	tt.Frame()
	if tt.HasText("欢迎使用 Earloop") || tt.HasText("选择国内") {
		t.Fatal("setup overlay must dismiss immediately under ReduceMotion")
	}
}

func diffPixels(img1, img2 *image.RGBA) int {
	diff := 0
	b := img1.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += 2 {
		for x := b.Min.X; x < b.Max.X; x += 2 {
			if img1.RGBAAt(x, y) != img2.RGBAAt(x, y) {
				diff++
			}
		}
	}
	return diff
}
