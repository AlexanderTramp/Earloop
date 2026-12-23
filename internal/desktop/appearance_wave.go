package desktop

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// The appearance switch is a ripple. The interface takes its new colours at
// once; for a moment a second copy of the window, still in the old colours,
// lies over it with a hole that grows from the control that was clicked, so
// the new interface spreads out over the old one. The copy takes no input, and
// shows a plain well where a native video would be, since a video can be in
// one place only.
const (
	waveDuration = 720 * time.Millisecond
	waveFeather  = .08 // fraction of the radius over which the rim fades
	waveFrame    = 16 * time.Millisecond
)

// ghostBuild says that the old copy of the window is being built.
var ghostBuild bool

// ghostListState gives a list in the old copy of the window a state of its
// own: the live page is built in the same frame, and MyGo refuses two Lists
// sharing one ListState.
func ghostListState(state *ui.ListState) *ui.ListState {
	if ghostBuild {
		return nil
	}
	return state
}

// videoPicture is the picture of a native video that fills its parent; in the
// old copy of the window it is an empty well instead.
func videoPicture(c *ui.Context, picture *ui.VideoPlayer, label string) ui.Element {
	if ghostBuild {
		return ui.Box(c).Fill().Background(well)
	}
	return ui.Video(c, picture).Fill().Fit(ui.Contain).Label(label)
}

// appearanceWave is the state of a ripple in flight.
type appearanceWave struct {
	active  bool
	was     skin      // the colours the window is changing from
	wasDark bool      // and whether they were dark
	x, y    float32   // where the ripple starts, in window DIPs
	start   time.Time // the frame it began, zero until it is first drawn
}

// currentSkin is the colour tokens in use.
func currentSkin() skin {
	return skin{ink, inkHover, inkActive, onInk, muted, line, canvas, sidebarBg, surface, well, pressed, accent, accentHover, accentActive, onAccent, accentSoft, shade, branded, wordMark, expressionMark}
}

// chooseAppearance sets the appearance preference. When it changes how the
// interface looks, the change spreads from (x, y); under reduced motion, or
// when nothing would change, it applies without a ripple.
func (a *app) chooseAppearance(to string, x, y float32) {
	if a.wave.active {
		return
	}
	was, wasDark := currentSkin(), a.dark
	a.prefs.Appearance = to
	a.savePreferences()
	if a.darkAppearance(a.systemDark) == wasDark || a.reduceMotion {
		return
	}
	a.wave = appearanceWave{active: true, was: was, wasDark: wasDark, x: x, y: y}
}

// appearanceChoice is the mode the picker shows.
func (a *app) appearanceChoice() string { return a.prefs.Appearance }

// appearanceWaveOverlay lays the old copy of the window over the new one, with
// a hole that grows with the ripple.
func (a *app) appearanceWaveOverlay(c *ui.Context) {
	w := &a.wave
	if !w.active {
		return
	}
	if w.start.IsZero() {
		w.start = c.Now()
	}
	elapsed := c.Now().Sub(w.start)
	if elapsed >= waveDuration {
		*w = appearanceWave{}
		return
	}
	c.After(waveFrame)

	width, height := c.Size()
	reach := farthestCorner(w.x, w.y, width, height)
	spread := easeInOutCubic(float32(elapsed.Seconds() / waveDuration.Seconds()))
	radius := max(reach*(1+waveFeather)*spread, 1)
	black := ui.RGB(0, 0, 0)
	hole := ui.RadialGradient{
		Center: ui.Point{X: w.x / width, Y: w.y / height},
		Radius: radius,
		Stops:  []ui.GradientStop{{Color: ui.Transparent, At: 1 - waveFeather}, {Color: black, At: 1}},
	}
	ui.Overlay(c, func() {
		defer captureSkin()()
		setSkin(w.was, w.wasDark)
		ghostBuild = true
		defer func() { ghostBuild = false }()
		ui.Themed(c.Key("appearance-wave"), appTheme()).Absolute().Left(0).Right(0).Top(0).Bottom(0).IgnoreInput(true).AccessHidden(true).
			Masks(ui.Mask{Image: hole}).Children(func() { a.windowBody(c) })
	})
}

// farthestCorner is the distance from (x, y) to the corner of a width by height
// window that is farthest from it: the radius that covers the window.
func farthestCorner(x, y, width, height float32) float32 {
	dx, dy := max(x, width-x), max(y, height-y)
	return float32(math.Hypot(float64(dx), float64(dy)))
}

// easeInOutCubic maps progress 0..1 to a curve that starts and ends slowly.
func easeInOutCubic(t float32) float32 {
	t = min(max(t, 0), 1)
	if t < .5 {
		return 4 * t * t * t
	}
	return 1 - float32(math.Pow(float64(-2*t+2), 3))/2
}
