package desktop

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLimitChromaKeepsLightnessAndHue(t *testing.T) {
	vivid := ui.Hex("#FF2121")
	got := limitChroma(vivid, .05)
	before, after := toOKLCH(vivid), toOKLCH(got)
	if after.c > .055 || math.Abs(after.l-before.l) > .01 || math.Abs(after.h-before.h) > 3 {
		t.Fatalf("muted %+v to %+v", before, after)
	}
	muted := ui.Hex("#6E6A62")
	if limitChroma(muted, .05) != muted {
		t.Fatal("a colour under the limit must not change")
	}
}

// Every skin must stay clear of the habits of generated interfaces: coloured
// blue-violet inks, cool-tinted grays, neon text and tinted washes.
func TestNoThemeLooksMachineMade(t *testing.T) {
	const slack = .003 // 8-bit rounding
	check := func(name string, s skin, inkMax, groundMax func(hue float64) float64) {
		for token, c := range map[string]ui.Color{"ink": s.ink, "inkHover": s.inkHover, "inkActive": s.inkActive, "muted": s.muted} {
			if o := toOKLCH(c); o.c > inkMax(o.h)+slack {
				t.Errorf("%s: %s chroma %.3f at hue %.0f is above %.3f", name, token, o.c, o.h, inkMax(o.h))
			}
		}
		for token, c := range map[string]ui.Color{"canvas": s.canvas, "surface": s.surface, "sidebar": s.sidebarBg, "well": s.well, "press": s.press, "line": s.line} {
			if o := toOKLCH(c); o.c > groundMax(o.h)+slack {
				t.Errorf("%s: %s chroma %.3f at hue %.0f is above %.3f", name, token, o.c, o.h, groundMax(o.h))
			}
		}
	}
	// The limits are written out here, not read from palettes.go, so loosening
	// them there fails this test. Hue 220–340 is the blue-to-violet band.
	cool := func(h float64) bool { return h >= 220 && h <= 340 }
	paletteInk := func(h float64) float64 {
		if cool(h) {
			return .03
		}
		return .12
	}
	paletteGround := func(h float64) float64 {
		if cool(h) {
			return .004
		}
		return .035
	}
	for _, theme := range colorThemes[1:] {
		check(theme.name+" light", theme.light, paletteInk, paletteGround)
		check(theme.name+" dark", theme.dark, paletteInk, paletteGround)
	}
	neutral := func(float64) float64 { return .01 }
	check("黑白灰 light", classicSkin, neutral, neutral)
	check("黑白灰 dark", classicDarkSkin, neutral, neutral)
	check("彩虹", rainbowSkin, neutral, neutral)
}
