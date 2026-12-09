package desktop

import (
	"image/color"
	"math"
	"testing"
	"time"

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
			if share := float64(accent) / float64(all); share > .10 || share == 0 {
				t.Errorf("%q %s: the accent is %.1f%% of the page, want 0–10%%", id, mode, 100*share)
			}
			if share := float64(neutral) / float64(all); share < .60 {
				t.Errorf("%q %s: the neutrals are %.0f%% of the page, want at least 60%%", id, mode, 100*share)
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
	for _, id := range []string{"gruvbox", "solarized", "rose-pine"} {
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
				if strong < 2000 || soft < 4000 {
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
