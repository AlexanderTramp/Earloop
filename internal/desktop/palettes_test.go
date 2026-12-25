package desktop

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The greyscale test: with the colour taken away the hierarchy still reads.
// Text, the accent and the secondary text each hold their contrast on the
// grounds, and the secondary grounds differ from the canvas.
func TestEveryPaletteKeepsItsHierarchyInGreyscale(t *testing.T) {
	for _, theme := range colorThemes {
		for name, s := range map[string]skin{theme.name + " light": theme.light, theme.name + " dark": theme.dark} {
			for what, pair := range map[string][3]any{
				"ink on canvas":      {s.ink, s.canvas, 7.0},
				"muted on sidebar":   {s.muted, s.sidebarBg, 4.5},
				"muted on well":      {s.muted, s.well, 4.5},
				"muted on selected":  {s.muted, s.accentSoft, 4.5},
				"ink on selected":    {s.ink, s.accentSoft, 7.0},
				"accent on canvas":   {s.accent, s.canvas, 2.0}, // a shape, never text: the text on it is onAccent
				"onAccent on accent": {s.onAccent, s.accent, 3.0},
				"onAccent on hover":  {s.onAccent, s.accentHover, 3.0},
				"onAccent on press":  {s.onAccent, s.accentActive, 3.0},
			} {
				if got := contrastRatio(pair[0].(ui.Color), pair[1].(ui.Color)); got < pair[2].(float64) {
					t.Errorf("%s: %s contrast %.2f < %.1f", name, what, got, pair[2])
				}
			}
			if contrastRatio(s.muted, s.canvas) >= contrastRatio(s.ink, s.canvas) {
				t.Errorf("%s: secondary text must be quieter than text", name)
			}
			if contrastRatio(s.well, s.canvas) < 1.02 || contrastRatio(s.sidebarBg, s.canvas) < 1.02 {
				t.Errorf("%s: the secondary grounds must differ from the canvas", name)
			}
		}
	}
}

// A colour theme is its accent: no two palettes may share one, or the picker
// offers the same colour twice.
func TestEveryPaletteHasAnAccentOfItsOwn(t *testing.T) {
	const minimum = .05
	themes := colorThemes[1:]
	for i, a := range themes {
		if !a.light.branded || !a.dark.branded {
			t.Errorf("%s: a palette's accent must be branded", a.name)
		}
		la, aa, ba := oklab(a.light.accent)
		for _, b := range themes[i+1:] {
			lb, ab, bb := oklab(b.light.accent)
			if d := math.Sqrt((la-lb)*(la-lb) + (aa-ab)*(aa-ab) + (ba-bb)*(ba-bb)); d < minimum {
				t.Errorf("%s and %s have the same accent (distance %.3f)", a.name, b.name, d)
			}
		}
	}
}

// The brand has to be seen: a palette's accent holds real chroma, not a tint
// of grey, except where the palette is a deliberately dark ink.
func TestEveryBrandIsAColourNotAGrey(t *testing.T) {
	for _, theme := range colorThemes[1:] {
		for name, s := range map[string]skin{theme.name + " light": theme.light, theme.name + " dark": theme.dark} {
			_, a, b := oklab(s.accent)
			if c := math.Hypot(a, b); c < .05 {
				t.Errorf("%s: accent chroma %.3f is a grey", name, c)
			}
		}
	}
}

// A preference file of an older version may name a palette that no longer
// exists; it gets the default theme.
func TestAnOldPaletteIdFallsBackToTheDefault(t *testing.T) {
	for _, dark := range []bool{false, true} {
		if themeSkin("zhusha", dark) != themeSkin("", dark) {
			t.Errorf("dark=%v: an unknown palette must be the default", dark)
		}
	}
}

func TestSubtitleColorsFollowPalette(t *testing.T) {
	defer captureSkin()()
	check := func(name string, s skin, dark bool) {
		t.Helper()
		setSkin(s, dark)
		if wordMark.bg == expressionMark.bg || wordMark.bg == accentSoft || expressionMark.bg == accentSoft {
			t.Errorf("%s dark=%v: highlight fills must be distinct from each other and playback", name, dark)
		}
		for _, mark := range []subtitleColor{wordMark, expressionMark} {
			for _, bg := range []ui.Color{mark.bg, well} {
				if ratio := contrastRatio(mark.fg, bg); ratio < textContrast {
					t.Errorf("%s dark=%v: highlight contrast %.2f", name, dark, ratio)
				}
			}
			if name == themeClassic && (mark.bg.R != mark.bg.G || mark.bg.G != mark.bg.B) {
				t.Errorf("grayscale highlight has a hue: %v", mark)
			}
		}
	}
	for _, theme := range colorThemes {
		check(theme.id, theme.light, false)
		check(theme.id, theme.dark, true)
	}
	check("rainbow", rainbowSubtitleSkins.light, false)
	check("rainbow", rainbowSubtitleSkins.dark, true)
}
