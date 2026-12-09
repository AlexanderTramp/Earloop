package desktop

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// colorPalette is a colour theme described by two seed colours. Its light and
// dark skins are derived from them (lightSkin, darkSkin), so a palette is one
// line and every one keeps text readable in both appearances.
type colorPalette struct {
	id, name string
	primary  string // the pigment of ink: primary buttons, selection, progress
	tint     string // the paper: grounds, sidebar and fills are washed with it
}

// colorPalettes are the colour themes after the grayscale, in the order
// settings shows them. The first group is the app's own; the rest follow the
// scenes of https://chinesecoloratlas.com/zh-Hans/palettes. Each is named after
// its main traditional colour (the scene survives only in its id) and seeded by
// that colour and a supporting colour that tints the paper.
var colorPalettes = []colorPalette{
	{"guofeng", "国风", "#2B4C54", "#D9C9A0"},
	{"yanyu", "烟雨", "#2F4D6B", "#A9C7D8"},
	{"zhusha", "朱砂", "#8C3B2E", "#E0B8A6"},
	{"songbai", "松柏", "#3F5B3A", "#B5C99A"},
	{"ouhe", "藕荷", "#5B4670", "#C9AACF"},
	{"chase", "茶色", "#6B4A2F", "#D4B98A"},

	{"guochao-brand", "朱金", "#ff4c00", "#eacd76"},
	{"song-dynasty", "天水碧", "#5aa4ae", "#c0ebd7"},
	{"chinese-wedding", "红藕", "#ff2121", "#e4c6d0"},
	{"tea-culture", "竹青", "#789262", "#9e8368"},
	{"ink-wash-web", "墨朱", "#ff4c00", "#758a99"},
	{"ming-palace", "赤青", "#ff4c00", "#7bcfa6"},
	{"spring-festival", "大红", "#ff2121", "#ffb3a7"},
	{"mid-autumn", "月白", "#d6ecf0", "#f0c239"},
	{"ancient-illustration", "胭脂", "#9d2933", "#ecd452"},
	{"dunhuang-silk-road", "砂绿", "#5f7955", "#955539"},
	{"blue-white-porcelain", "孔雀蓝", "#4994c4", "#c0ebd7"},
	{"literati-study", "玄青", "#3d3b4f", "#789262"},
	{"beauty-cosmetics", "桃红", "#9d2933", "#f47983"},
	{"premium-jewelry", "真紫", "#80515f", "#d8a7ad"},
	{"wellness-spa", "艾绿", "#a4e2c6", "#a4e2c6"},
	{"museum-exhibition", "元青", "#2c3139", "#cd8061"},
	{"saas-dashboard", "青冥", "#2A3A44", "#C9BFA8"},
	{"children-education", "桃夭", "#f6bec8", "#fff143"},
	{"autumn-editorial", "秋香", "#bf9c46", "#955539"},
	{"fragrance-candle", "雪青", "#e4c6d0", "#b0a4e3"},
	{"architecture-interior", "铜绿", "#549688", "#9a6655"},
}

// rgb is a colour in linear 0–255 channels, for mixing.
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

// What makes a palette look machine-made, and the limits that remove it.
// Generated interfaces share three habits, so every derived skin is held to
// limits on the chroma of its colours (see oklab.go):
//
//   - Blue-to-violet inks and cool-tinted grays (Tailwind's indigo, violet and
//     slate): a hue in [coolHueMin, coolHueMax] keeps almost no chroma, so ink
//     stays a near-black and grounds stay neutral.
//   - Neon accents: pure sRGB reds and oranges used as text are held to
//     inkChromaMax, the chroma of a pigment rather than of a screen.
//   - Tinted grounds, pastel and highlighter washes behind the content: grounds
//     are held to groundChromaMax, the chroma of paper.
//
// A palette keeps its identity in the hue of its ink and the warmth of its
// paper, not in how strongly they are coloured.
const (
	coolHueMin, coolHueMax = 220, 340 // OKLCH hue band of blue, indigo and violet

	inkChromaMax     = .12  // text and primary buttons, outside the cool band
	inkChromaCool    = .03  // the same, inside it
	groundChromaMax  = .035 // sidebar, wells, lines and hover fills, outside the cool band
	groundChromaCool = .004 // the same, inside it
)

func isCool(hue float64) bool { return hue >= coolHueMin && hue <= coolHueMax }

// limitInk mutes an ink colour (text, a primary button) to the limits above.
func limitInk(c ui.Color) ui.Color {
	if isCool(toOKLCH(c).h) {
		return limitChroma(c, inkChromaCool)
	}
	return limitChroma(c, inkChromaMax)
}

// limitGround mutes a ground colour (a wash of paper) to the limits above.
func limitGround(c ui.Color) ui.Color {
	if isCool(toOKLCH(c).h) {
		return limitChroma(c, groundChromaCool)
	}
	return limitChroma(c, groundChromaMax)
}

// tunedInk is tuned, muted by limitInk, and tuned again in case muting cost
// contrast; the second pass changes nothing when the first one still holds.
func tunedInk(c, target rgb, min float64, backgrounds ...ui.Color) ui.Color {
	ink := limitInk(tuned(c, target, min, backgrounds...))
	return tuned(toRGB(ink), target, min, backgrounds...)
}

// lightSkin washes white paper with the tint and inks it with the primary,
// darkened until it holds 7:1 on the canvas.
func lightSkin(primary, tint rgb) skin {
	paper := func(t float64) ui.Color { return limitGround(mixRGB(white, tint, t).color()) }
	s := skin{
		canvas: paper(.08), surface: paper(.03), sidebarBg: paper(.25), well: paper(.28), press: paper(.38), line: paper(.38),
	}
	s.ink = tunedInk(primary, black, 7, s.canvas, s.well)
	s.inkHover = mixRGB(toRGB(s.ink), white, .18).color()
	s.inkActive = mixRGB(toRGB(s.ink), white, .32).color()
	s.onInk = mixRGB(white, primary, .05).color()
	s.muted = tuned(mixRGB(toRGB(s.ink), toRGB(s.canvas), .4), black, 5, s.canvas, s.sidebarBg, s.well, s.press)
	return s
}

// darkSkin washes near-black with the tint; the primary, lightened until it
// holds 9:1, becomes the text and the primary buttons.
func darkSkin(primary, tint rgb) skin {
	night := func(t float64) ui.Color { return limitGround(mixRGB(rgb{10, 10, 10}, tint, t).color()) }
	s := skin{
		canvas: night(.08), surface: night(.11), sidebarBg: night(.12), well: night(.17), press: night(.22), line: night(.21),
	}
	s.ink = tunedInk(primary, white, 9, s.canvas, s.well)
	s.inkHover = mixRGB(toRGB(s.ink), toRGB(s.canvas), .16).color()
	s.inkActive = mixRGB(toRGB(s.ink), toRGB(s.canvas), .30).color()
	s.onInk = tuned(mixRGB(black, tint, .1), black, 7, s.ink)
	s.muted = tuned(mixRGB(toRGB(s.ink), toRGB(s.canvas), .38), white, 5, s.canvas, s.sidebarBg, s.well, s.press)
	return s
}

// skinOf is the skin of a colorPalette in one appearance.
func (p colorPalette) skinOf(dark bool) skin {
	primary, tint := toRGB(ui.Hex(p.primary)), toRGB(ui.Hex(p.tint))
	if dark {
		return darkSkin(primary, tint)
	}
	return lightSkin(primary, tint)
}
