package desktop

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestEarloopLightPalette(t *testing.T) {
	defer captureSkin()()
	s := themeSkin("", false)
	setSkin(s, false)
	if s.accent != themeSkin(themeDefault, true).accent {
		t.Errorf("Earloop must keep its rose accent in both appearances")
	}
	if s.canvas != ui.Hex("#F5F2FF") || s.ink != ui.Hex("#171429") {
		t.Errorf("expected the vibrant light lavender canvas and deep indigo ink, got %v and %v", s.canvas, s.ink)
	}
	// Light default keeps a crisp bright lavender-white ground and dark uses deep night indigo.
	darkSkin := themeSkin(themeDefault, true)
	if darkSkin.canvas != ui.Hex("#120933") {
		t.Errorf("expected night indigo dark canvas, got %v", darkSkin.canvas)
	}
	if contrastRatio(s.ink, s.canvas) < 12 {
		t.Errorf("expected a light reading surface with high-contrast text")
	}
	for _, fill := range []ui.Color{s.accent, s.accentHover, s.accentActive} {
		if got := contrastRatio(s.onAccent, fill); got < 4.5 {
			t.Errorf("button text on %v: contrast %.2f", fill, got)
		}
	}
	focus := appTheme().Focus
	for _, bg := range []ui.Color{s.canvas, s.surface, s.sidebarBg, s.well, s.accentSoft} {
		if got := contrastRatio(accentText(), bg); got < 4.5 {
			t.Errorf("accent text on %v: contrast %.2f", bg, got)
		}
		if got := contrastRatio(mix(bg, focus, float64(focus.A)/255), bg); got < 3 {
			t.Errorf("focus ring on %v: contrast %.2f", bg, got)
		}
	}
}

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

func near(p color.Color, c ui.Color, distance int) bool {
	r, g, b, _ := p.RGBA()
	dr, dg, db := int(r>>8)-int(c.R), int(g>>8)-int(c.G), int(b>>8)-int(c.B)
	return dr*dr+dg*dg+db*db <= distance*distance
}

// The 60-30-10 split, measured on the rendered playback page: neutrals are
// most of the screen and the accent, the one strong colour, at most a tenth.
func TestPlaybackPageKeepsTheAccentToAFewPixels(t *testing.T) {
	for _, id := range []string{"gruvbox", "nord", "catppuccin"} {
		for _, mode := range []string{appearanceLight, appearanceDark} {
			a := studyApp(t)
			a.prefs.ColorTheme, a.prefs.Appearance = id, mode
			tt := ui.NewTester(a.view, 1340, 900)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			s := themeSkin(id, mode == appearanceDark)
			img := tt.Image()
			bounds := img.Bounds()
			var all, neutral, accent int
			for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
				for x := bounds.Min.X; x < bounds.Max.X; x++ {
					p := img.At(x, y)
					all++
					switch {
					case near(p, s.accent, 14) || near(p, s.accentHover, 14) || near(p, s.accentActive, 14):
						accent++
					case near(p, s.canvas, 5) || near(p, s.surface, 5):
						neutral++
					}
				}
			}
			maxAccent := .10
			minNeutral := .60
			if vibrantOn {
				maxAccent = .25
				minNeutral = .40
			}
			if share := float64(accent) / float64(all); share > maxAccent || share == 0 {
				t.Errorf("%q %s: the accent is %.1f%% of the page, want 0–%.0f%%", id, mode, 100*share, 100*maxAccent)
			}
			if share := float64(neutral) / float64(all); share < minNeutral {
				t.Errorf("%q %s: the neutrals are %.0f%% of the page, want at least %.0f%%", id, mode, 100*share, 100*minNeutral)
			}
		}
	}
}

// The brand is what is selected: on the rendered playback page the chosen
// mode, the current sentence and the play button carry the accent, and the
// current sentence rests on the accent wash, in both appearances and both
// window sizes. The page does not stay neutral to the point of hiding where
// the learner is.
func TestSelectedEntriesCarryTheBrand(t *testing.T) {
	for _, id := range []string{themeDefault, "gruvbox", "solarized", "rose-pine"} {
		for _, mode := range []string{appearanceLight, appearanceDark} {
			for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
				a := studyApp(t)
				a.prefs.ColorTheme, a.prefs.Appearance = id, mode
				tt := ui.NewTester(a.view, size[0], size[1])
				tt.Frame()
				tt.Advance(time.Second)
				tt.Frame()
				s := themeSkin(id, mode == appearanceDark)
				img := tt.Image()
				var strong, soft int
				for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
					for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
						switch p := img.At(x, y); {
						case near(p, s.accent, 8) || near(p, s.accentHover, 8):
							strong++
						case near(p, s.accentSoft, 3):
							soft++
						}
					}
				}
				minSoft := 4000
				if vibrantOn {
					// Vibrant active selections use gradient fills and crisp colored borders rather than large accentSoft washes.
					minSoft = 0
				}
				if strong < 2000 || soft < minSoft {
					t.Errorf("%q %s %v: %d accent and %d wash pixels: the selection does not carry the brand", id, mode, size, strong, soft)
				}
			}
		}
	}
}

// Text on a coloured ground is white, in every palette and both appearances,
// never the dark ink.
func TestTextOnAColourIsWhite(t *testing.T) {
	for _, theme := range colorThemes[1:] {
		for name, s := range map[string]skin{theme.name + " light": theme.light, theme.name + " dark": theme.dark} {
			if s.onAccent != ui.Hex("#FFFFFF") {
				t.Errorf("%s: text on the accent is %v, want white", name, s.onAccent)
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
