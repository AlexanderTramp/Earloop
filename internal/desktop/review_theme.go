package desktop

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// The review pages use the dark media card of the review layout (boards
// 32–37) on top of the active theme's canvas. These colours belong to that
// card alone; the canvas, accent, semantic colours and controls around it
// keep using the theme tokens.
type reviewTheme struct {
	media, mediaTile, text, muted, button, buttonHover, buttonPressed ui.Color
	accentOnMedia                                                     ui.Color
}

// reviewColours derives the media card's palette from the active skin. The
// card stays dark in both appearances, as the review layout specifies; the
// accent is lifted toward white only when the active skin's accent would be
// too dark to read on it (the grayscale theme).
func reviewColours() reviewTheme {
	t := reviewTheme{
		media:         detailMediaBg,
		mediaTile:     detailMediaTile,
		text:          detailMediaInk,
		muted:         detailMediaMuted,
		button:        detailMediaBtnBg,
		buttonHover:   detailMediaBtnHover,
		buttonPressed: detailMediaBtnPress,
	}
	t.accentOnMedia = accent
	if contrastRatio(accent, t.media) < 2.5 {
		t.accentOnMedia = mix(accent, detailMediaInk, .78)
	}
	return t
}

// Review type sizes, in the two window widths of the design: default and
// minimum. The rest of the app keeps the theme scale; these are the local
// sizes of the review task column.
type reviewType struct {
	title, example, word, body, instruction, count float32
}

func reviewSizes(c *ui.Context) reviewType {
	w, _ := c.Size()
	if w < 1280 {
		return reviewType{title: 26, example: 28, word: 42, body: 15, instruction: 14, count: 13}
	}
	return reviewType{title: 30, example: 32, word: 50, body: 15, instruction: 15, count: 13}
}

// reviewTracking is the local tracking of the review's display type: −2%
// on Latin headings and sentences, untouched where Han characters appear.
func reviewTracking(size float32, text string) float32 {
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			return 0
		}
	}
	return -size * .02
}

// reviewDisplayLineHeight is the line height of the review's display type.
const reviewDisplayLineHeight float32 = 1.32

// reviewAccentText is the accent as text on the canvas for an emphasis that
// keeps the theme's 4.5:1 reading target.
func reviewAccentText() ui.Color { return accentFg }

// isHanText reports whether s holds Han characters, used where a label is
// mixed with an English run in a span.
func isHanText(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0
}
