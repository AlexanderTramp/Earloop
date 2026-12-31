package desktop

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	setupAmbientRings                 = 3
	setupSideArcWaves                 = 3
	setupAmbientPeriod                = 3600 * time.Millisecond
	setupSideWavePeriod               = 2400 * time.Millisecond
	setupBreathPeriod                 = 4600 * time.Millisecond
	setupMinDisplay                   = 2200 * time.Millisecond
	setupRevealDur                    = 840 * time.Millisecond
	setupRevealFrame                  = 16 * time.Millisecond
	setupRevealAnticipateFrac         = 0.16
	setupRevealFeather        float32 = 0.09
)

// setupRevealState tracks the full-screen headphone soundwave expansion that
// unveils the workspace once first-run setup finishes.
type setupRevealState struct {
	active bool
	start  time.Time
}

// Timing and easing spec for the first-run headphone sequence and full-screen
// radial soundwave reveal.
var (
	setupOverlayEnterDur = 460 * time.Millisecond
	setupStageEnterDur   = 400 * time.Millisecond
	setupStageExitDur    = 220 * time.Millisecond
	setupIntroDur        = 960 * time.Millisecond
	setupTextEnterDur    = 460 * time.Millisecond
	setupTitleDelay      = 160 * time.Millisecond
	setupSubtitleDelay   = 260 * time.Millisecond

	// setupEaseEnter settles smoothly with exponential deceleration and zero overshoot.
	setupEaseEnter = ui.CubicBezier(0.16, 1, 0.3, 1)
	// setupEaseStage eases transitions between the loading view and manual region cards.
	setupEaseStage = ui.CubicBezier(0.22, 1, 0.36, 1)
	// setupEaseExit swiftly dissolves outgoing stages.
	setupEaseExit = ui.CubicBezier(0.4, 0, 0.2, 1)
	// setupAnticipateEase gently pulls the headphone inward before bursting open.
	setupAnticipateEase = ui.CubicBezier(0.4, 0, 0.6, 1)
	// setupRevealSpreadEase starts smoothly from the headphone core, surges
	// powerfully across the viewport, and glides cleanly past the corners.
	setupRevealSpreadEase = ui.CubicBezier(0.32, 0.04, 0.16, 1)
	// setupHeadbandEase traces the headband arch symmetrically from its crown.
	setupHeadbandEase = ui.CubicBezier(0.22, 1, 0.36, 1)
	// setupCupEase draws the earcups inward into resting alignment.
	setupCupEase = ui.CubicBezier(0.16, 1, 0.3, 1)

	setupOverlayEnterTransition = ui.ElementTransition{
		Duration: setupOverlayEnterDur,
		Ease:     setupEaseEnter,
		Enter:    &ui.Motion{Opacity: 0},
	}

	setupStageTransition = ui.ElementTransition{
		Duration:     setupStageEnterDur,
		Ease:         setupEaseStage,
		ExitDuration: setupStageExitDur,
		ExitEase:     setupEaseExit,
		AfterExits:   true,
		Enter:        &ui.Motion{Opacity: 0, Y: 10, Scale: 0.985},
		Exit:         &ui.Motion{Opacity: 0, Y: -8, Scale: 0.99},
	}

	setupTitleTransition = ui.ElementTransition{
		Animation: &ui.Animation{Duration: setupTextEnterDur, Delay: setupTitleDelay, Ease: setupEaseEnter},
		Enter:     &ui.Motion{Opacity: 0, Y: 8},
	}

	setupSubtitleTransition = ui.ElementTransition{
		Animation: &ui.Animation{Duration: setupTextEnterDur, Delay: setupSubtitleDelay, Ease: setupEaseEnter},
		Enter:     &ui.Motion{Opacity: 0, Y: 6},
	}

	// setupBootFrames drives the one-shot headphone assembly choreography.
	setupBootFrames = []ui.Keyframe{
		{At: 0, Value: 0},
		{At: setupIntroDur, Value: 1},
	}
)

// setupBreathCurve maps elapsed seconds to an asymmetric breathing curve in
// [0, 1]: gentle inhale (0..0.38), brief tranquil hold (0.38..0.46), and
// slower settling exhale (0.46..1.00).
func setupBreathCurve(nowSec float64) float64 {
	period := setupBreathPeriod.Seconds()
	p := math.Mod(nowSec/period, 1)
	if p < 0 {
		p += 1
	}
	const (
		inhaleEnd = 0.38
		holdEnd   = 0.46
	)
	switch {
	case p < inhaleEnd:
		return setupSmoothSineInOut(p / inhaleEnd)
	case p < holdEnd:
		return 1
	default:
		u := (p - holdEnd) / (1 - holdEnd)
		return 1 - setupSmoothSineInOut(u)
	}
}

// setupSmoothSineInOut is a C1-continuous sine ease-in-out on [0, 1].
func setupSmoothSineInOut(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return 0.5 - 0.5*math.Cos(math.Pi*t)
}

// setupSmoothstep removes linear corners on short fade ramps.
func setupSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		return 1
	}
	t := (x - edge0) / (edge1 - edge0)
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3 - 2*t)
}

// setupSegmentProgress maps global progress p in [0, 1] into a clamped local
// segment [start, end].
func setupSegmentProgress(p, start, end float64) float32 {
	if end <= start {
		return 1
	}
	u := (p - start) / (end - start)
	if u <= 0 {
		return 0
	}
	if u >= 1 {
		return 1
	}
	return float32(u)
}

// setupRippleMotion returns the eased expansion factor and opacity envelope for
// a soundwave ripple at normalized phase t in [0, 1].
func setupRippleMotion(t float64) (radiusT, alphaEnv float64) {
	if t <= 0 {
		return 0, 0
	}
	if t >= 1 {
		return 1, 0
	}
	inv := 1 - t
	// Quartic ease-out: responsive push from the headphone, long serene decay.
	radiusT = 1 - inv*inv*inv*inv
	fadeIn := setupSmoothstep(0, 0.14, t)
	fadeOut := math.Pow(inv, 2.2)
	alphaEnv = fadeIn * fadeOut
	return radiusT, alphaEnv
}

// setupRevealMetrics evaluates the two-stage full-screen reveal curve at
// normalized progress p in [0, 1]:
//   - Anticipation [0..setupRevealAnticipateFrac]: headphone gathers inward;
//     curtain stays closed (spread == 0).
//   - Full-screen burst [setupRevealAnticipateFrac..1]: circular iris mask and
//     headphone shockwave expand rapidly across the entire window.
func setupRevealMetrics(p float64) (spread, headphoneScale, headphoneAlpha, shockAlpha float32) {
	if p <= 0 {
		return 0, 1, 1, 0
	}
	if p >= 1 {
		return 1, 1.44, 0, 0
	}
	if p < setupRevealAnticipateFrac {
		u := setupAnticipateEase(float32(p / setupRevealAnticipateFrac))
		return 0, 1 - 0.08*u, 1, 0.35 * u
	}
	t := float32((p - setupRevealAnticipateFrac) / (1 - setupRevealAnticipateFrac))
	spread = setupRevealSpreadEase(t)
	headphoneScale = 0.92 + 0.42*spread
	// Dissolve the headphone early as the iris clears the centre so it never
	// lingers over the newly revealed workspace content.
	fadeT := setupSmoothstep(0.0, 0.24, float64(t))
	headphoneAlpha = float32(1 - fadeT)
	shockIn := setupSmoothstep(0.0, 0.07, float64(t))
	shockOut := 1 - setupSmoothstep(0.48, 1.0, float64(t))
	shockAlpha = float32(shockIn * shockOut)
	return spread, headphoneScale, headphoneAlpha, shockAlpha
}

func setupHeadphoneOrigin(width, height float32) (cx, cy, scale float32) {
	cx = width / 2
	// Keep the headphone visually centred above the welcome typography.
	scale = min(1.08, max(0.72, min(width/900, height/680)))
	cy = height/2 - 44*scale
	if cy < 110*scale {
		cy = height * 0.40
	}
	return cx, cy, scale
}

func setupThemeColors() (primaryCol, secondaryCol ui.Color) {
	primaryCol = accent
	secondaryCol = mix(accent, ui.Hex("#6D28D9"), 0.55)
	if vibrantOn && vibrantDefaultTheme {
		primaryCol = vibrantRose
		secondaryCol = vibrantViolet
	}
	return primaryCol, secondaryCol
}

// regionChoices are the answers to "where are you?", in the order they are
// offered, with the sentence that says what each one subscribes to.
var regionChoices = []struct{ id, name string }{
	{regionChina, "国内"},
	{regionGlobal, "国外"},
}

// setupOverlay renders the first-run headphone onboarding experience and, upon
// completion, plays a full-screen radial soundwave transition that unveils the
// live workspace beneath it.
func (a *app) setupOverlay(c *ui.Context) {
	if a.needsSetup {
		a.setupShown = true
		reduceMotion := c.Preferences().ReduceMotion
		ui.Overlay(c, func() {
			root := ui.Box(c.Key("setup")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Background(canvas).Transition(setupOverlayEnterTransition)
			if vibrantOn && vibrantDefaultTheme && !appDark {
				root.LinearGradient(vibrantCanvasGrad())
			}
			root.Children(func() {
				if a.detectingRegion {
					a.setupLoadingView(c, reduceMotion)
					return
				}
				ui.Box(c.Key("setup-card-wrap")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Center().Transition(setupStageTransition).Children(func() {
					ui.Column(c.Key("setup-card")).Width(560).Gap(space4).Children(func() {
						ui.Row(c).Gap(space3).AlignItems(ui.Center).Children(func() {
							ui.Box(c.Key("setup-card-badge")).Size(44, 44).Center().Draw(func(p *ui.Painter, r ui.Rect) {
								primaryCol, secondaryCol := setupThemeColors()
								paintSetupHeadphone(p, r.X+r.W/2, r.Y+r.H/2, 0.30, 1, 1, 0.55, 0.4, 1, primaryCol, secondaryCol, false)
							})
							ui.Text(c, "欢迎使用 Earloop").FontSize(fontDisplay).Bold()
						})
						note(c, "你在哪里使用？")
						for i, choice := range regionChoices {
							a.regionCard(c, choice.id, choice.name, i)
						}
					})
				})
			})
		})
		return
	}

	if a.setupReveal.active {
		a.setupRevealOverlay(c)
	}
}

func (a *app) setupLoadingView(c *ui.Context, reduceMotion bool) {
	width, height := c.Size()
	_, cy, scale := setupHeadphoneOrigin(width, height)
	textTop := cy + 114*scale

	stage := ui.Box(c.Key("setup-loading")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Transition(setupStageTransition)
	intro := float64(1)
	if !reduceMotion {
		intro = float64(stage.Keyframes("setup-boot", setupBootFrames, ui.KeyframeOptions{}))
	}
	stage.Draw(func(p *ui.Painter, r ui.Rect) {
		paintSetupFullscreenStage(p, r, intro, reduceMotion)
	}).Children(func() {
		ui.Column(c.Key("setup-loading-text")).Absolute().Left(0).Right(0).Top(textTop).AlignItems(ui.Center).Gap(space2).Children(func() {
			ui.Box(c.Key("setup-title")).Transition(setupTitleTransition).Children(func() {
				ui.Text(c, "欢迎使用 Earloop").FontSize(fontDisplay).Bold()
			})
			ui.Box(c.Key("setup-subtitle")).Transition(setupSubtitleTransition).Children(func() {
				note(c, "正在准备…")
			})
		})
	})
}

// setupRevealOverlay plays the full-screen circular soundwave expansion from
// the headphone centre: a radial iris mask opens the curtain to reveal the real
// workspace underneath while concentric headphone soundwave shock rings sweep
// across the viewport.
func (a *app) setupRevealOverlay(c *ui.Context) {
	r := &a.setupReveal
	if c.Preferences().ReduceMotion {
		*r = setupRevealState{}
		return
	}
	if r.start.IsZero() {
		r.start = c.Now()
	}
	elapsed := c.Now().Sub(r.start)
	if elapsed >= setupRevealDur {
		*r = setupRevealState{}
		return
	}
	c.After(setupRevealFrame)

	width, height := c.Size()
	if width <= 0 || height <= 0 {
		return
	}
	cx, cy, baseScale := setupHeadphoneOrigin(width, height)
	progress := float64(elapsed.Seconds() / setupRevealDur.Seconds())
	spread, hpScale, hpAlpha, shockAlpha := setupRevealMetrics(progress)
	reach := farthestCorner(cx, cy, width, height)
	holeRadius := reach * (1 + setupRevealFeather) * spread

	ui.Overlay(c, func() {
		// 1. Curtain layer punctured from the headphone centre by a growing radial mask.
		curtain := ui.Box(c.Key("setup-reveal-curtain")).Absolute().Left(0).Right(0).Top(0).Bottom(0).
			Background(canvas).IgnoreInput(true).AccessHidden(true)
		if vibrantOn && vibrantDefaultTheme && !appDark {
			curtain.LinearGradient(vibrantCanvasGrad())
		}
		if holeRadius > 0.5 {
			black := ui.RGB(0, 0, 0)
			hole := ui.RadialGradient{
				Center: ui.Point{X: cx / width, Y: cy / height},
				Radius: holeRadius,
				Stops: []ui.GradientStop{
					{Color: ui.Transparent, At: max(0, 1-setupRevealFeather)},
					{Color: black, At: 1},
				},
			}
			curtain.Masks(ui.Mask{Image: hole})
		}
		curtain.Draw(func(p *ui.Painter, rect ui.Rect) {
			primaryCol, secondaryCol := setupThemeColors()
			paintSetupBackdropGlow(p, rect, cx, cy, baseScale, 0.65, 1-spread*0.6, primaryCol, secondaryCol)
		})

		// 2. Unmasked acoustic shockwave front and dissolving headphone silhouette.
		ui.Box(c.Key("setup-reveal-wave")).Absolute().Left(0).Right(0).Top(0).Bottom(0).
			IgnoreInput(true).AccessHidden(true).Draw(func(p *ui.Painter, rect ui.Rect) {
			primaryCol, secondaryCol := setupThemeColors()
			now := float64(p.Now().UnixNano()) / 1e9
			paintSetupRevealWave(p, cx, cy, reach, baseScale, spread, hpScale, hpAlpha, shockAlpha, now, primaryCol, secondaryCol)
		})
	})
}

func paintSetupFullscreenStage(p *ui.Painter, r ui.Rect, intro float64, reduceMotion bool) {
	cx, cy, scale := setupHeadphoneOrigin(r.W, r.H)
	now := float64(p.Now().UnixNano()) / 1e9
	breath := 0.55
	if reduceMotion {
		now = 0.75
	} else {
		breath = setupBreathCurve(now)
	}

	primaryCol, secondaryCol := setupThemeColors()
	bandT := float32(1)
	cupT := float32(1)
	waveAlpha := float32(1)
	if !reduceMotion {
		bandT = setupHeadbandEase(setupSegmentProgress(intro, 0.0, 0.52))
		cupT = setupCupEase(setupSegmentProgress(intro, 0.18, 0.74))
		waveAlpha = float32(setupSmoothstep(0.32, 0.96, intro))
	}
	glowAlpha := float32(setupSmoothstep(0.0, 0.75, intro))

	// 1. Subtle ambient radial glow centred behind the headphone.
	paintSetupBackdropGlow(p, r, cx, cy, scale, float32(breath), glowAlpha, primaryCol, secondaryCol)

	// 2. Full-screen concentric soundwave ripples sweeping out to the farthest corners.
	reach := farthestCorner(cx, cy, r.W, r.H)
	minRingR := 66 * scale
	period := setupAmbientPeriod.Seconds()
	for i := range setupAmbientRings {
		var t float64
		if reduceMotion {
			t = float64(i+1) / float64(setupAmbientRings+1)
		} else {
			phase := math.Mod(now/period+float64(i)/float64(setupAmbientRings), 1)
			if phase < 0 {
				phase += 1
			}
			t = phase
		}
		radT, env := setupRippleMotion(t)
		radius := minRingR + (reach-minRingR)*float32(radT)
		ring := ui.Rect{X: cx - radius, Y: cy - radius, W: radius * 2, H: radius * 2}
		col := mix(primaryCol, secondaryCol, t)
		strokeW := float32(1.4 - 0.5*t)
		p.Stroke(ring, withAlpha(col, float32(0.18*env)*waveAlpha), radius, strokeW)
	}

	// 3. Directional soundwave arcs radiating horizontally from the left and right earcups.
	paintHeadphoneSideWaves(p, cx, cy+22*scale, scale, now, waveAlpha, primaryCol, secondaryCol, reduceMotion)

	// 4. Studio headphone illustration with subtle breathing float.
	floatY := float32(0)
	if !reduceMotion {
		floatY = float32((breath*2 - 1) * -3.5 * float64(scale))
	}
	paintSetupHeadphone(p, cx, cy+floatY, scale, bandT, cupT, breath, now, 1, primaryCol, secondaryCol, reduceMotion)

	if !reduceMotion {
		p.AnimationFrame()
	}
}

func paintSetupBackdropGlow(p *ui.Painter, r ui.Rect, cx, cy, scale, breath, alpha float32, primaryCol, secondaryCol ui.Color) {
	if alpha <= 0.005 {
		return
	}
	// Layered soft concentric aura steps avoid any hard circular disc edge.
	const rings = 6
	maxR := (250 + 26*breath) * scale
	for i := rings; i >= 1; i-- {
		frac := float32(i) / rings
		rad := maxR * frac
		col := mix(primaryCol, secondaryCol, float64(frac)*0.75)
		stepAlpha := (0.014 + 0.008*breath) * (1.25 - frac*0.6) * alpha
		p.Fill(
			ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2},
			withAlpha(col, stepAlpha),
			rad,
		)
	}
	_ = r
}

func paintSetupRevealWave(p *ui.Painter, cx, cy, reach, baseScale, spread, hpScale, hpAlpha, shockAlpha float32, now float64, primaryCol, secondaryCol ui.Color) {
	// Anticipation energy core before the full-screen burst launches.
	if spread <= 0.01 && shockAlpha > 0.005 {
		pulseR := (62 + 16*shockAlpha) * baseScale
		ring := ui.Rect{X: cx - pulseR, Y: cy - pulseR, W: pulseR * 2, H: pulseR * 2}
		p.Stroke(ring, withAlpha(primaryCol, 0.44*shockAlpha), pulseR, 2.2*baseScale)
	}

	// Expanding full-screen soundwave shock rings riding the circular iris edge.
	if spread > 0 && shockAlpha > 0.005 {
		leadR := max(reach*(1+setupRevealFeather)*spread, 1)
		// Soft luminous halo behind the primary soundwave edge.
		haloW := max(16*baseScale*(1-0.55*spread), 2)
		p.Stroke(
			ui.Rect{X: cx - leadR, Y: cy - leadR, W: leadR * 2, H: leadR * 2},
			withAlpha(primaryCol, 0.14*shockAlpha),
			leadR,
			haloW,
		)
		// Crisp primary acoustic wave crest.
		crestW := max(3.2*baseScale*(1-0.45*spread), 1.2)
		p.Stroke(
			ui.Rect{X: cx - leadR, Y: cy - leadR, W: leadR * 2, H: leadR * 2},
			withAlpha(mix(primaryCol, secondaryCol, float64(spread)*0.65), 0.58*shockAlpha),
			leadR,
			crestW,
		)

		// Trailing echo wave slightly behind the main curtain edge.
		echoSpread := max(0, spread-0.075)
		if echoSpread > 0 {
			echoR := reach * (1 + setupRevealFeather) * echoSpread
			p.Stroke(
				ui.Rect{X: cx - echoR, Y: cy - echoR, W: echoR * 2, H: echoR * 2},
				withAlpha(secondaryCol, 0.34*shockAlpha),
				echoR,
				max(1.6*baseScale*(1-0.4*spread), 0.9),
			)
		}

		// Bilateral earcup soundwave arcs riding just inside the full-screen front.
		sweepR := max(leadR*0.92, 72*baseScale)
		paintArcPair(p, cx, cy, sweepR, 0.52, max(2.6*baseScale*(1-0.4*spread), 1.0), withAlpha(primaryCol, 0.44*shockAlpha))
	}

	// Headphone silhouette expanding and dissolving swiftly as the iris opens.
	if hpAlpha > 0.01 {
		paintSetupHeadphone(p, cx, cy, baseScale*hpScale, 1, 1, 0.72, now, hpAlpha, primaryCol, secondaryCol, false)
	}
}

// paintHeadphoneSideWaves draws symmetric curved soundwaves emanating from the
// left and right earcups.
func paintHeadphoneSideWaves(p *ui.Painter, cx, cy, s float32, now float64, alpha float32, primaryCol, secondaryCol ui.Color, reduceMotion bool) {
	if alpha <= 0.01 {
		return
	}
	period := setupSideWavePeriod.Seconds()
	minR := 66 * s
	maxR := 124 * s
	for i := range setupSideArcWaves {
		var t float64
		if reduceMotion {
			t = float64(i+1) / float64(setupSideArcWaves+1)
		} else {
			phase := math.Mod(now/period+float64(i)/float64(setupSideArcWaves), 1)
			if phase < 0 {
				phase += 1
			}
			t = phase
		}
		radT, env := setupRippleMotion(t)
		rad := minR + (maxR-minR)*float32(radT)
		col := mix(primaryCol, secondaryCol, t*0.85)
		paintArcPair(p, cx, cy, rad, 0.56, 1.8*s, withAlpha(col, float32(0.46*env)*alpha))
	}
}

// paintArcPair draws mirrored left and right circular arcs of angular half-span
// halfAngle (in radians) around (cx, cy).
func paintArcPair(p *ui.Painter, cx, cy, radius float32, halfAngle float64, strokeW float32, col ui.Color) {
	const steps = 20
	for _, dir := range [2]float64{-1, 1} {
		var arc ui.Path
		arc.Cap(ui.RoundCap)
		base := 0.0
		if dir < 0 {
			base = math.Pi
		}
		for k := 0; k <= steps; k++ {
			a := base - halfAngle + (2*halfAngle*float64(k))/steps
			x := cx + radius*float32(math.Cos(a))
			y := cy + radius*float32(math.Sin(a))
			if k == 0 {
				arc.MoveTo(x, y)
			} else {
				arc.LineTo(x, y)
			}
		}
		p.StrokePath(&arc, strokeW, col)
	}
}

// paintSetupHeadphone paints the Earloop studio headphone motif centred at
// (cx, cy) with scale s. bandT in [0, 1] trims the headband from its crown;
// cupT in [0, 1] brings the earcups gently into place.
func paintSetupHeadphone(p *ui.Painter, cx, cy, s, bandT, cupT float32, breath, now float64, alpha float32, primaryCol, secondaryCol ui.Color, reduceMotion bool) {
	if alpha <= 0.01 {
		return
	}
	breathExpand := float32((breath*2 - 1) * 1.4)

	// 1. Soft inner acoustic halo behind the earcups.
	haloR := (54 + 4*float32(breath)) * s
	p.Fill(
		ui.Rect{X: cx - haloR, Y: cy + 8*s - haloR, W: haloR * 2, H: haloR * 2},
		withAlpha(primaryCol, 0.09*alpha*cupT),
		haloR,
	)

	// 2. Main streamlined headband arch traced symmetrically from its crown.
	if bandT > 0.005 {
		var arch ui.Path
		arch.Cap(ui.RoundCap).Join(ui.RoundJoin)
		arch.MoveTo(cx-54*s, cy+8*s)
		arch.CubeTo(cx-56*s, cy-54*s, cx-24*s, cy-68*s, cx, cy-68*s)
		arch.CubeTo(cx+24*s, cy-68*s, cx+56*s, cy-54*s, cx+54*s, cy+8*s)
		arch.Trim(0.5-0.5*bandT, 0.5+0.5*bandT)

		bandGrad := ui.LinearGradient{
			From:  withAlpha(primaryCol, 0.94*alpha),
			To:    withAlpha(secondaryCol, 0.94*alpha),
			Angle: 90,
		}
		p.StrokePathGradient(&arch, 6.2*s, bandGrad)

		// Soft crown highlight along the top curve.
		var sheen ui.Path
		sheen.Cap(ui.RoundCap)
		sheen.MoveTo(cx-34*s, cy-53*s)
		sheen.QuadTo(cx, cy-67*s, cx+34*s, cy-53*s)
		sheen.Trim(0.5-0.5*bandT, 0.5+0.5*bandT)
		p.StrokePath(&sheen, 1.5*s, withAlpha(ui.RGB(255, 255, 255), 0.36*alpha))

		// Soft inner cushion arc under the crown.
		var cushion ui.Path
		cushion.Cap(ui.RoundCap)
		cushion.MoveTo(cx-31*s, cy-46*s)
		cushion.QuadTo(cx, cy-60*s, cx+31*s, cy-46*s)
		cushion.Trim(0.5-0.5*bandT, 0.5+0.5*bandT)
		p.StrokePath(&cushion, 3.0*s, withAlpha(mix(primaryCol, secondaryCol, 0.5), 0.30*alpha))
	}

	// 3. Yoke arms, pivots, outer shells, and soft inner ear cushions.
	if cupT > 0.01 {
		cupAlpha := alpha * cupT
		slide := (1 - cupT) * 14 * s
		for _, side := range [2]float32{-1, 1} {
			col := primaryCol
			if side > 0 {
				col = mix(primaryCol, secondaryCol, 0.65)
			}

			// Hinge arm connecting headband tip to earcup.
			var arm ui.Path
			arm.Cap(ui.RoundCap)
			arm.MoveTo(cx+side*(53.5*s+slide*0.4), cy+7*s)
			arm.LineTo(cx+side*(49*s+slide*0.85+breathExpand*s*0.5), cy+16*s)
			p.StrokePath(&arm, 3.4*s, withAlpha(col, 0.78*cupAlpha))

			// Pivot dot.
			pivotR := 3.2 * s
			px := cx + side*(53*s+slide*0.45)
			py := cy + 8*s
			p.Fill(ui.Rect{X: px - pivotR, Y: py - pivotR, W: pivotR * 2, H: pivotR * 2}, withAlpha(col, 0.90*cupAlpha), pivotR)

			// Outer earcup shell.
			shellW := 16.5 * s
			shellH := 44 * s
			shellCX := cx + side*(47.5*s+slide+breathExpand*s)
			shellCY := cy + 26*s
			shellRect := ui.Rect{X: shellCX - shellW/2, Y: shellCY - shellH/2, W: shellW, H: shellH}
			p.FillGradient(shellRect, ui.LinearGradient{
				From:  withAlpha(col, 0.92*cupAlpha),
				To:    withAlpha(mix(col, secondaryCol, 0.35), 0.78*cupAlpha),
				Angle: 180,
			}, shellW/2)
			p.Stroke(shellRect, withAlpha(ui.RGB(255, 255, 255), 0.24*cupAlpha), shellW/2, 1.0*s)

			// Subtle acoustic vent accent line on the outer face of each shell.
			ventW := 2.2 * s
			ventH := (16 + 3*float32(breath)) * s
			ventX := shellCX + side*(2.4*s) - ventW/2
			p.Fill(ui.Rect{X: ventX, Y: shellCY - ventH/2, W: ventW, H: ventH}, withAlpha(ui.RGB(255, 255, 255), 0.44*cupAlpha), ventW/2)

			// Soft inner earpad cushion facing inward.
			padW := 12.5 * s
			padH := 48 * s
			padCX := shellCX - side*(11.2*s)
			padRect := ui.Rect{X: padCX - padW/2, Y: shellCY - padH/2, W: padW, H: padH}
			p.Fill(padRect, withAlpha(col, 0.24*cupAlpha), padW/2)
			p.Stroke(padRect, withAlpha(col, 0.56*cupAlpha), padW/2, 1.35*s)
		}

		// 4. Five-bar live acoustic EQ centred between the earcups.
		eqOffsets := [5]float32{-16, -8, 0, 8, 16}
		eqBases := [5]float32{11, 20, 28, 20, 11}
		eqPhases := [5]float64{0.0, 0.9, 1.8, 2.7, 3.6}
		barW := 3.6 * s
		eqCenterY := cy + 26*s
		for i := range eqOffsets {
			wave := 0.5
			if !reduceMotion {
				wave = 0.5 + 0.5*math.Sin(now*3.1+eqPhases[i])
			}
			barH := (eqBases[i]*0.68 + eqBases[i]*0.42*float32(wave) + 3.5*float32(breath)) * s * cupT
			bx := cx + eqOffsets[i]*s - barW/2
			by := eqCenterY - barH/2
			t := float64(i) / 4.0
			col := mix(primaryCol, secondaryCol, t)
			p.Fill(ui.Rect{X: bx, Y: by, W: barW, H: barH}, withAlpha(col, 0.88*cupAlpha), barW/2)
		}
	}
}

// regionCard is one answer of the setup: what it subscribes to, and the button
// that picks it.
func (a *app) regionCard(c *ui.Context, id, name string, index int) {
	cardTransition := ui.ElementTransition{
		Animation: &ui.Animation{
			Duration: setupTextEnterDur,
			Delay:    time.Duration(index) * 70 * time.Millisecond,
			Ease:     setupEaseEnter,
		},
		Enter: &ui.Motion{Opacity: 0, Y: 10},
	}
	panel(c.Key("region-" + id)).FillWidth().Transition(cardTransition).Children(func() {
		title(c, name)
		note(c, "推荐节目："+recommendedNames(defaultShowsOf(id)))
		if button(c, "region-pick-"+id, "选择"+name, "check", primaryButton).Clicked() {
			a.chooseRegion(id)
		}
	})
}

func recommendedNames(shows []recommendation) string {
	names := make([]string, len(shows))
	for i, show := range shows {
		names[i] = show.Name
	}
	return strings.Join(names, "、")
}
