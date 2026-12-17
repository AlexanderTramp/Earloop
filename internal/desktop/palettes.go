package desktop

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// colorPalette is a classic colour scheme: the grounds, the text and the one
// accent of each appearance, and the scheme's other colours, used in the
// theme picker and for subtitle highlights. Every ground and the text
// come from one hand-tuned ramp, so a palette is coordinated by construction;
// the rest of a skin (hover and press fills, hairlines, muted text, shadows) is
// derived from them by mixing, never invented.
type colorPalette struct {
	id, name                     string
	light, dark                  tones
	others                       []string // the scheme's other colours in picker order
	wordSwatch, expressionSwatch int      // indices in others
}

// tones are the colours a scheme fixes in one appearance (hex). An empty
// surface is derived: a white wash of the canvas in light, the sidebar in dark.
type tones struct {
	canvas, sidebar, surface, ink, accent string
}

// earloopAccent is the default theme's one brand colour: a deep rose dark
// enough for white button labels in both appearances. The grounds stay
// neutral, so the rose appears only where it carries the main action, the
// selection and progress.
const earloopAccent = "#CD406A"

// colorPalettes are the colour themes after the grayscale, in the order
// settings shows them. The first is the default.
var colorPalettes = []colorPalette{
	{
		id: themeDefault, name: "Earloop",
		wordSwatch: 2, expressionSwatch: 1,
		light:  tones{canvas: "#FAFAFA", sidebar: "#F4F4F5", surface: "#FFFFFF", ink: "#27272A", accent: earloopAccent},
		dark:   tones{canvas: "#131314", sidebar: "#1B1B1D", surface: "#232326", ink: "#F4F4F5", accent: earloopAccent},
		others: []string{"#1C8CA8", "#269D69", "#CC7A0A", "#7058BE"},
	},
	{
		id: "gruvbox", name: "Gruvbox",
		wordSwatch: 1, expressionSwatch: 5,
		light:  tones{canvas: "#FBF1C7", sidebar: "#EBDBB2", surface: "#F9F5D7", ink: "#3C3836", accent: "#79740E"},
		dark:   tones{canvas: "#282828", sidebar: "#32302F", surface: "#3C3836", ink: "#EBDBB2", accent: "#79740E"},
		others: []string{"#CC241D", "#D65D0E", "#D79921", "#98971A", "#689D6A", "#458588", "#B16286"},
	},
	{
		id: "solarized", name: "Solarized",
		wordSwatch: 0, expressionSwatch: 5,
		light:  tones{canvas: "#FDF6E3", sidebar: "#EEE8D5", ink: "#073642", accent: "#268BD2"},
		dark:   tones{canvas: "#002B36", sidebar: "#073642", ink: "#EEE8D5", accent: "#268BD2"},
		others: []string{"#B58900", "#CB4B16", "#DC322F", "#D33682", "#6C71C4", "#2AA198", "#859900"},
	},
	{
		id: "nord", name: "Nord",
		wordSwatch: 4, expressionSwatch: 5,
		light:  tones{canvas: "#ECEFF4", sidebar: "#E5E9F0", ink: "#2E3440", accent: "#5E81AC"},
		dark:   tones{canvas: "#2E3440", sidebar: "#3B4252", ink: "#ECEFF4", accent: "#5E81AC"},
		others: []string{"#8FBCBB", "#88C0D0", "#BF616A", "#D08770", "#EBCB8B", "#A3BE8C", "#B48EAD"},
	},
	{
		id: "catppuccin", name: "Catppuccin",
		wordSwatch: 2, expressionSwatch: 4,
		light:  tones{canvas: "#EFF1F5", sidebar: "#E6E9EF", ink: "#4C4F69", accent: "#8839EF"},
		dark:   tones{canvas: "#1E1E2E", sidebar: "#181825", surface: "#313244", ink: "#CDD6F4", accent: "#8839EF"},
		others: []string{"#D20F39", "#FE640B", "#DF8E1D", "#40A02B", "#179299", "#1E66F5", "#EA76CB"},
	},
	{
		id: "rose-pine", name: "Rosé Pine",
		wordSwatch: 1, expressionSwatch: 4,
		light:  tones{canvas: "#FAF4ED", sidebar: "#F2E9E1", surface: "#FFFAF3", ink: "#575279", accent: "#286983"},
		dark:   tones{canvas: "#191724", sidebar: "#1F1D2E", surface: "#26233A", ink: "#E0DEF4", accent: "#31748F"},
		others: []string{"#B4637A", "#EA9D34", "#D7827E", "#56949F", "#907AA9"},
	},
}

// rgb is a colour in 0–255 channels, for mixing.
type rgb struct{ r, g, b float64 }

func toRGB(c ui.Color) rgb { return rgb{float64(c.R), float64(c.G), float64(c.B)} }

func (c rgb) color() ui.Color {
	clamp := func(v float64) uint8 { return uint8(math.Round(math.Min(math.Max(v, 0), 255))) }
	return ui.RGBA(clamp(c.r), clamp(c.g), clamp(c.b), 1)
}

// mixRGB blends a toward b by t (0 is a, 1 is b).
func mixRGB(a, b rgb, t float64) rgb {
	return rgb{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}

// mix is mixRGB on colours.
func mix(a, b ui.Color, t float64) ui.Color { return mixRGB(toRGB(a), toRGB(b), t).color() }

var (
	white = rgb{255, 255, 255}
	black = rgb{0, 0, 0}
)

func relativeLuminance(c ui.Color) float64 {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= .03928 {
			return x / 12.92
		}
		return math.Pow((x+.055)/1.055, 2.4)
	}
	return .2126*lin(c.R) + .7152*lin(c.G) + .0722*lin(c.B)
}

// contrastRatio is the WCAG contrast of two colours, from 1 to 21.
func contrastRatio(a, b ui.Color) float64 {
	x, y := relativeLuminance(a), relativeLuminance(b)
	if x < y {
		x, y = y, x
	}
	return (x + .05) / (y + .05)
}

// tuned moves c toward target until it reads on every background with at
// least the given contrast, keeping the hue as long as it can.
func tuned(c, target rgb, min float64, backgrounds ...ui.Color) ui.Color {
	for t := 0.0; t <= 1; t += .02 {
		got := mixRGB(c, target, t).color()
		ok := true
		for _, bg := range backgrounds {
			if contrastRatio(got, bg) < min {
				ok = false
			}
		}
		if ok {
			return got
		}
	}
	return target.color()
}

// onAccentText is the text on every coloured ground: white, in both
// appearances, since dark text on a colour looks heavy and dull.
var onAccentText = ui.Hex("#FFFFFF")

// How a scheme becomes a skin:
//
//   - The scheme fixes the canvas, the sidebar, the text and the accent. The
//     accent is the one strong colour: the main action, what is on or selected,
//     and progress.
//   - Text is nudged, if the scheme's own is quieter than the app allows, to
//     7:1 on the grounds and the selected fill, and the muted text to 5:1.
//   - Hover and press fills and hairlines are the sidebar mixed toward the text;
//     the accent's states are the accent mixed toward black, so white text
//     stays readable on them. The selected fill is the accent washed into the
//     canvas.
const (
	stateHover, statePress     = .12, .22 // the accent mixed toward black
	accentSoftLight            = .14      // how much accent the selected fill holds, in light
	accentSoftDark             = .22      // ... and in dark, where a wash needs more to be seen
	wellLight, pressLight      = .04, .09 // the sidebar mixed toward the text, in light
	lineLight                  = .12
	wellDark, pressDark        = .06, .11 // ... and in dark
	lineDark                   = .14
	inkContrast, mutedContrast = 7.0, 5.0
)

// skinOf is the skin of a palette in one appearance.
func (p colorPalette) skinOf(dark bool) skin {
	s := p.baseSkin(dark)
	return s.withSubtitleColors(ui.Hex(p.others[p.wordSwatch]), ui.Hex(p.others[p.expressionSwatch]), dark)
}

// Derive both washes from the current palette. Keep the swatch hue as
// far as the text contrast allows, including when hover replaces the wash.
func (s skin) withSubtitleColors(word, expression ui.Color, dark bool) skin {
	amount := accentSoftLight
	if dark {
		amount = accentSoftDark
	}
	marker := func(swatch ui.Color) subtitleColor {
		bg := mix(s.canvas, swatch, amount)
		fg := tuned(toRGB(swatch), toRGB(s.ink), textContrast, bg, s.well)
		return subtitleColor{fg, bg}
	}
	s.wordMark, s.expressionMark = marker(word), marker(expression)
	return s
}

func (p colorPalette) baseSkin(dark bool) skin {
	t := p.light
	if dark {
		t = p.dark
	}
	canvas, sidebar, accent := ui.Hex(t.canvas), ui.Hex(t.sidebar), ui.Hex(t.accent)
	s := skin{
		canvas: canvas, sidebarBg: sidebar, accent: accent, onAccent: onAccentText, branded: true,
		accentHover:  mix(accent, black.color(), stateHover),
		accentActive: mix(accent, black.color(), statePress),
	}
	if dark {
		s.surface = sidebar
		if t.surface != "" {
			s.surface = ui.Hex(t.surface)
		}
		s.accentSoft = mix(canvas, accent, accentSoftDark)
		s.ink = tuned(toRGB(ui.Hex(t.ink)), white, inkContrast, canvas, s.surface, s.accentSoft)
		s.inkHover, s.inkActive = mix(s.ink, canvas, .16), mix(s.ink, canvas, .30)
		s.onInk = canvas
		s.well, s.press, s.line = mix(sidebar, s.ink, wellDark), mix(sidebar, s.ink, pressDark), mix(sidebar, s.ink, lineDark)
		s.muted = tuned(mixRGB(toRGB(s.ink), toRGB(canvas), .38), white, mutedContrast, canvas, sidebar, s.well, s.press, s.accentSoft)
		s.shade = mix(canvas, black.color(), .6)
		return s
	}
	s.surface = mix(canvas, white.color(), .5)
	if t.surface != "" {
		s.surface = ui.Hex(t.surface)
	}
	amount := accentSoftLight
	if p.id == themeDefault {
		amount = .10 // Earloop keeps its selection wash quiet on the neutral ground.
	}
	s.accentSoft = mix(canvas, accent, amount)
	s.ink = tuned(toRGB(ui.Hex(t.ink)), black, inkContrast, canvas, s.surface, s.accentSoft)
	s.inkHover, s.inkActive = mix(s.ink, white.color(), .18), mix(s.ink, white.color(), .32)
	s.onInk = s.surface
	s.well, s.press, s.line = mix(sidebar, s.ink, wellLight), mix(sidebar, s.ink, pressLight), mix(sidebar, s.ink, lineLight)
	s.muted = tuned(mixRGB(toRGB(s.ink), toRGB(canvas), .4), black, mutedContrast, canvas, sidebar, s.well, s.press, s.accentSoft)
	s.shade = mix(s.ink, black.color(), .5)
	return s
}

// textContrast is the least contrast a colour used as text must hold on the
// grounds it sits on.
const textContrast = 4.5

// oklab is a colour in Oklab, where the Euclidean distance is the perceived
// one. The palette tests measure accent distances and chroma in it.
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

// colors is the other colours of the scheme.
func (p colorPalette) colors() []ui.Color {
	out := make([]ui.Color, len(p.others))
	for i, hex := range p.others {
		out[i] = ui.Hex(hex)
	}
	return out
}
