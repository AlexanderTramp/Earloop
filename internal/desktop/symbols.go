package desktop

import (
	"fmt"
	"math"
	"strings"

	"earloop/internal/progress"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// The rank symbols are the one place the grayscale interface has colour: a
// star, a moon, a sun and the Golden Loop are only worth having if they shine.
// They are drawn in their own colours, with a gradient and a highlight.
var (
	starGold  = ui.Hex("#F5A300")
	moonBlue  = ui.Hex("#5581C1")
	sunOrange = ui.Hex("#FF8A00")
	loopGold  = ui.Hex("#C98A00")
)

// symbolKind is a drawing of the rank symbols.
type symbolKind string

const (
	symbolStar symbolKind = "star"
	symbolMoon symbolKind = "moon"
	symbolSun  symbolKind = "sun"
	symbolLoop symbolKind = "loop"
)

// symbolStyle is how a symbol is painted.
type symbolStyle int

const (
	styleColor symbolStyle = iota // its own colours
	styleOff                      // gray, for what is not earned yet
	styleInk                      // one colour, the text's, for small marks
)

// palette is the paint of a symbol. Fill is a gradient (or the text colour for
// ink), Edge outlines it, Accent is the small detail and Shine the highlight.
type palette struct{ top, bottom, edge, accent, shine string }

var palettes = map[symbolKind]palette{
	symbolStar: {"#FFE27A", "#F5A300", "#E08A00", "#FFFFFF", "#FFFFFF"},
	symbolMoon: {"#B4D8FF", "#4C78F0", "#3A5FD0", "#FFC83D", "#FFFFFF"},
	symbolSun:  {"#FFD66B", "#FF8A00", "#EE7600", "#FFA630", "#FFFFFF"},
	symbolLoop: {"#FFE27A", "#C98A00", "#B07600", "#FFFFFF", "#FFFFFF"},
}

var offPalette = palette{"#EEEEEE", "#D0D0D0", "#C0C0C0", "#C8C8C8", "#FFFFFF"}

// symbolShapes draw the symbols in a 24×24 box. {F} paints the body, {E} its
// edge, {A} the detail and {H} the highlight.
var symbolShapes = map[symbolKind]string{
	symbolStar: `<path d="M12 3 14.7 8.5 20.8 9.3 16.4 13.6 17.5 19.7 12 16.8 6.5 19.7 7.6 13.6 3.2 9.3 9.3 8.5Z" fill="{F}" stroke="{E}" stroke-width="1.3" stroke-linejoin="round"/>` +
		`<path d="M9.4 9.6 11 6.2" stroke="{H}" stroke-opacity=".7" stroke-width="1.3" stroke-linecap="round" fill="none"/>`,
	symbolMoon: `<path d="M20.4 14.6A8.9 8.9 0 1 1 9.4 3.6 7.3 7.3 0 0 0 20.4 14.6Z" fill="{F}" stroke="{E}" stroke-width="1.2" stroke-linejoin="round"/>` +
		`<path d="M6.4 9.4A6 6 0 0 1 9 6.2" stroke="{H}" stroke-opacity=".7" stroke-width="1.3" stroke-linecap="round" fill="none"/>` +
		`<path d="M18.8 2.2l1 2.3 2.3 1-2.3 1-1 2.3-1-2.3-2.3-1 2.3-1z" fill="{A}"/>`,
	symbolSun: `<path d="M12 2.4v2.4M12 19.2v2.4M2.4 12h2.4M19.2 12h2.4M5.2 5.2l1.7 1.7M17.1 17.1l1.7 1.7M5.2 18.8l1.7-1.7M17.1 6.9l1.7-1.7" stroke="{A}" stroke-width="2" stroke-linecap="round"/>` +
		`<circle cx="12" cy="12" r="5.2" fill="{F}" stroke="{E}" stroke-width="1"/>` +
		`<path d="M9.2 10.6A3.2 3.2 0 0 1 11 9" stroke="{H}" stroke-opacity=".75" stroke-width="1.3" stroke-linecap="round" fill="none"/>`,
	symbolLoop: `<circle cx="12" cy="12" r="9" fill="none" stroke="{F}" stroke-width="2.6"/>` +
		`<path d="M7.6 11v2M10 9v6M12 7.4v9.2M14 9v6M16.4 11v2" stroke="{F}" stroke-width="1.8" stroke-linecap="round"/>` +
		`<path d="M5.6 7.2A8 8 0 0 1 9 4.6" stroke="{H}" stroke-opacity=".8" stroke-width="1.2" stroke-linecap="round" fill="none"/>`,
}

var symbolCache = map[string]*ui.SVG{}

// symbolIcon draws a rank symbol.
func symbolIcon(c *ui.Context, kind symbolKind, style symbolStyle, size float32) ui.Element {
	if style == styleInk {
		return ui.Icon(c, drawing(kind, style)).Size(size, size).TextColor(ink)
	}
	return ui.Image(c, drawing(kind, style)).Size(size, size)
}

// drawing parses a symbol once per style. It is used on the UI thread only.
func drawing(kind symbolKind, style symbolStyle) *ui.SVG {
	key := fmt.Sprintf("%s/%d", kind, style)
	if svg, ok := symbolCache[key]; ok {
		return svg
	}
	pal := palettes[kind]
	if style == styleOff {
		pal = offPalette
	}
	paint, defs := "url(#g)", fmt.Sprintf(`<defs><linearGradient id="g" gradientUnits="userSpaceOnUse" x1="0" y1="2" x2="0" y2="22"><stop offset="0" stop-color="%s"/><stop offset="1" stop-color="%s"/></linearGradient></defs>`, pal.top, pal.bottom)
	edge, accent, shine := pal.edge, pal.accent, pal.shine
	if style == styleInk {
		paint, defs, edge, accent, shine = "currentColor", "", "currentColor", "currentColor", "none"
	}
	body := strings.NewReplacer("{F}", paint, "{E}", edge, "{A}", accent, "{H}", shine).Replace(symbolShapes[kind])
	svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">` + defs + body + `</svg>`))
	symbolCache[key] = svg
	return svg
}

// rankSymbols lists the symbols a total of stars is written with, the greatest
// first, as many as each is worth: 21 stars are a sun, a moon and a star.
func rankSymbols(total int) []symbolKind {
	r := progress.RankOf(total)
	var kinds []symbolKind
	for _, part := range []struct {
		kind symbolKind
		n    int
	}{{symbolLoop, r.Loops}, {symbolSun, r.Suns}, {symbolMoon, r.Moons}, {symbolStar, r.Stars}} {
		for range part.n {
			kinds = append(kinds, part.kind)
		}
	}
	return kinds
}

// rankRow draws a total of stars as its symbols, or says there are none yet.
func rankRow(c *ui.Context, total int, size float32) {
	kinds := rankSymbols(total)
	if len(kinds) == 0 {
		caption(c, "还没有星星")
		return
	}
	for _, kind := range kinds {
		symbolIcon(c, kind, styleColor, size)
	}
}

// episodeStars are the three stars of an episode, one per ability in the order
// they unlock; the ones not earned are gray.
func episodeStars(c *ui.Context, key string, earned progress.Earned, size float32) {
	ui.Row(c.Key(key)).Gap(2).AlignItems(ui.Center).Children(func() {
		for _, mode := range progress.Abilities {
			style := styleOff
			if earned[mode] {
				style = styleColor
			}
			symbolIcon(c, symbolStar, style, size).Tooltip(starTip(mode, earned[mode]))
		}
	})
}

// starTip says what a star of an episode is for and whether it was earned.
func starTip(mode study.Mode, earned bool) string {
	if earned {
		return modeName(mode) + "：已获得"
	}
	return modeName(mode) + "：未获得"
}

// ringSize is the width of the progress ring, whose stroke is a tenth of it.
const ringSize float32 = 64

var ringCache = map[int]*ui.SVG{}

// progressRing is a ring filled clockwise from the top to a fraction in [0, 1],
// with the percentage in its middle.
func progressRing(c *ui.Context, fraction float64) {
	percent := int(math.Floor(min(max(fraction, 0), 1) * 100))
	ui.Box(c).Size(ringSize, ringSize).Center().Children(func() {
		ui.Icon(c, ringDrawing(100)).Size(ringSize, ringSize).Absolute().Left(0).Top(0).TextColor(well)
		if percent > 0 {
			ui.Icon(c, ringDrawing(percent)).Size(ringSize, ringSize).Absolute().Left(0).Top(0).TextColor(starGold)
		}
		ui.Text(c, fmt.Sprintf("%d%%", percent)).FontSize(fontBody).Bold()
	})
}

// ringDrawing draws the arc of a whole percent, once.
func ringDrawing(percent int) *ui.SVG {
	if svg, ok := ringCache[percent]; ok {
		return svg
	}
	const center, radius = 32.0, 27.0
	body := `<circle cx="32" cy="32" r="27"/>`
	if percent < 100 {
		angle := 2 * math.Pi * float64(percent) / 100
		x, y := center+radius*math.Sin(angle), center-radius*math.Cos(angle)
		large := 0
		if percent > 50 {
			large = 1
		}
		body = fmt.Sprintf(`<path d="M32 5 A27 27 0 %d 1 %.2f %.2f"/>`, large, x, y)
	}
	svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" fill="none" stroke="currentColor" stroke-width="6" stroke-linecap="round">` + body + `</svg>`))
	ringCache[percent] = svg
	return svg
}
