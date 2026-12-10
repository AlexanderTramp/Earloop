package desktop

import (
	"math"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// The supporting hues. The brand accent carries the main action and what is
// selected; four supporting hues give each area of the app a colour of its
// own, so that a learner finds their way by colour as well as by name:
//
//	sky      watching and listening, 资料 (material)
//	teal     发现 (discover)
//	amber    speaking, 订阅 (subscriptions)
//	magenta  dictation and review
//
// A palette defines them once per appearance (see skinOf); views read the
// current frame's set through tintOfRole and never hold a literal colour.
// A hue is always paired with a word, a shape or an icon, so that the
// grayscale theme, whose hues are all gray, keeps every distinction.

// tint is one supporting hue, tuned for its jobs.
type tint struct {
	// fg is for text, icons and thin rules: at least 4.5:1 on the canvas, the
	// surface, the sidebar and its own wash.
	fg ui.Color
	// wash is a light fill behind fg: a chip, a card head, a band.
	wash ui.Color
	// bar is for fills that carry no text: progress, a thin rule, a dot. At
	// least 3:1 on the canvas.
	bar ui.Color
}

// The roles of the supporting hues, as indices of a roleSet.
const (
	roleSky = iota
	roleTeal
	roleAmber
	roleMagenta
	roleCount
)

// What each area wears.
const (
	roleWatch     = roleSky
	roleSpeak     = roleAmber
	roleDictate   = roleMagenta
	roleReview    = roleMagenta
	roleMaterial  = roleSky
	roleDiscover  = roleTeal
	roleSubscribe = roleAmber
)

// roleSet holds the four supporting hues of a skin.
type roleSet [roleCount]tint

// roles are the supporting hues of the current frame; setSkin sets them.
var roles roleSet

// hueTargets are the Oklab hue angles (degrees) each role looks for among the
// colours of a palette.
var hueTargets = [roleCount]float64{250, 190, 65, 350}

const (
	washLight, washDark = .14, .22 // how much hue a wash holds
	roleTextContrast    = 4.5
	roleBarContrast     = 3.0
)

// oklab is a colour in Oklab, where the Euclidean distance is the perceived one.
func oklab(c ui.Color) (l, a, b float64) {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= .04045 {
			return x / 12.92
		}
		return math.Pow((x+.055)/1.055, 2.4)
	}
	r, g, bl := lin(c.R), lin(c.G), lin(c.B)
	lm := math.Cbrt(.4122214708*r + .5363325363*g + .0514459929*bl)
	m := math.Cbrt(.2119034982*r + .6806995451*g + .1073969566*bl)
	s := math.Cbrt(.0883024619*r + .2817188376*g + .6299787005*bl)
	return .2104542553*lm + .7936177850*m - .0040720468*s, 1.9779984951*lm - 2.4285922050*m + .4505937099*s, .0259040371*lm + .7827717662*m - .8086757660*s
}

func oklabHue(c ui.Color) float64 {
	_, a, b := oklab(c)
	h := math.Atan2(b, a) * 180 / math.Pi
	if h < 0 {
		h += 360
	}
	return h
}

func hueDistance(a, b float64) float64 {
	d := math.Abs(a - b)
	return math.Min(d, 360-d)
}

// pickHues gives each role the unused colour nearest its hue. With fewer
// colours than roles the nearest ones repeat.
func pickHues(colors []ui.Color) [roleCount]ui.Color {
	var out [roleCount]ui.Color
	used := make([]bool, len(colors))
	for role := range out {
		best, bestDistance := -1, 1e9
		for i, c := range colors {
			if used[i] {
				continue
			}
			if d := hueDistance(oklabHue(c), hueTargets[role]); d < bestDistance {
				best, bestDistance = i, d
			}
		}
		if best < 0 { // every colour is taken: start over
			for i := range used {
				used[i] = false
			}
			best, bestDistance = 0, 1e9
			for i, c := range colors {
				if d := hueDistance(oklabHue(c), hueTargets[role]); d < bestDistance {
					best, bestDistance = i, d
				}
			}
		}
		used[best] = true
		out[role] = colors[best]
	}
	return out
}

// isDarkSkin says that a skin's ground is dark.
func isDarkSkin(s skin) bool { return relativeLuminance(s.canvas) < .2 }

// rolesFrom tunes four hues for the grounds of s.
func rolesFrom(s skin, hues [roleCount]ui.Color) roleSet {
	dark := isDarkSkin(s)
	target, amount := black, washLight
	if dark {
		target, amount = white, washDark
	}
	var set roleSet
	for i, hue := range hues {
		wash := mix(s.canvas, hue, amount)
		fg := tuned(toRGB(hue), target, roleTextContrast, s.canvas, s.surface, s.sidebarBg, s.well, wash)
		bar := tuned(toRGB(hue), target, roleBarContrast, s.canvas)
		set[i] = tint{fg: fg, wash: wash, bar: bar}
	}
	return set
}

// grayRoles is the set of the grayscale: every hue is the same gray, so that
// the interface keeps its hierarchy without colour.
func grayRoles(s skin) roleSet {
	var set roleSet
	for i := range set {
		set[i] = tint{fg: s.ink, wash: s.well, bar: s.muted}
	}
	return set
}

// withGrayRoles returns s with the roles of the grayscale.
func withGrayRoles(s skin) skin {
	s.roles = grayRoles(s)
	return s
}

// roleOf is the tint of a role in the current frame.
func roleOf(role int) tint { return roles[role] }

// modeRole is the hue of a study mode.
func modeRole(mode study.Mode) int {
	switch mode {
	case study.Shadow:
		return roleSpeak
	case study.Dictation:
		return roleDictate
	}
	return roleWatch
}
