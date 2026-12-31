package desktop

import (
	"unicode"

	"github.com/egoist/mygo/ui"
)

// Subtitle highlights pair text and a wash derived from the active palette.
// The playing word keeps the theme's accent.
type subtitleColor struct{ fg, bg ui.Color }

// Theme colours.
var (
	// These are the classic skin; applySkin (skin.go) swaps them for the
	// rainbow theme.
	ink       = classicSkin.ink // primary text, selection outline, tooltips and notices
	inkHover  = classicSkin.inkHover
	inkActive = classicSkin.inkActive
	onInk     = classicSkin.onInk // text on ink
	muted     = classicSkin.muted // secondary text and icons

	// accent is the one brand colour, kept for what the learner can act on or
	// what is on: the main button, a switched-on or selected control, and
	// progress. Its states are the next steps of its scale. Never use it for
	// decoration or headings, so that colour always says "this is for you".
	accent         = classicSkin.accent
	accentHover    = classicSkin.accentHover
	accentActive   = classicSkin.accentActive
	onAccent       = classicSkin.onAccent   // text on accent
	accentSoft     = classicSkin.accentSoft // fill of the selected entry
	accentFg       = classicSkin.accent     // the accent as text: tuned to 4.5:1 on the grounds and on accentSoft
	branded        = classicSkin.branded    // the accent is a colour, not the ink
	shade          = classicSkin.shade      // shadows, see shadowOf
	line           = classicSkin.line       // hairlines and borders
	canvas         = classicSkin.canvas     // main area
	sidebarBg      = classicSkin.sidebarBg  // sidebar
	surface        = classicSkin.surface    // cards, inputs and list rows
	well           = classicSkin.well       // hover and selected fill
	pressed        = classicSkin.press
	wordMark       = subtitleColor{classicSkin.ink, classicSkin.press}
	expressionMark = subtitleColor{classicSkin.ink, classicSkin.line}
	veil           = ui.Hex("#FFFFFFF5") // covers a row while its episode is imported; setSkin sets it

	onInkMuted = ui.Hex("#A6A6A6") // fine print on ink

	// good and bad are the semantic colours, soft and quiet: good is right,
	// mastered, and a word missed last time and written right now; bad is a
	// mistake or a missed word. They colour text, a thin underline, a small
	// badge and the wash behind a word, never a large surface, a button,
	// progress or a selection, which keep the accent. A meaning always has
	// a second cue (an icon, a word, an underline), so colour is never alone.
	// goodSoft and badSoft are the washes behind a word. setSkin sets all
	// four for the appearance, whatever the palette.
	good, goodSoft = ui.Hex("#0F6B47"), ui.RGBA(15, 107, 71, .09)
	bad, badSoft   = ui.Hex("#A82E1C"), ui.RGBA(168, 46, 28, .08)
)

// Type scale. Body text is 13 px, as in Codex; each step has one job.
const (
	fontCaption float32 = 11 // timestamps, counters, fine print
	fontSmall   float32 = 12 // descriptions, field labels, buttons
	fontBody    float32 = 13 // default text, navigation, inputs
	fontReading float32 = 14 // English in the subtitle list and its vocabulary entries
	fontTitle   float32 = 15 // card and list titles
	fontHeading float32 = 20 // page titles
	fontDisplay float32 = 28 // the sentence being studied
)

const lineHeight float32 = 1.5

// Tracking of large type. Letters set big look loose, so the spacing of large
// Latin type is tightened by a share of its size, as SF Pro does for its larger
// optical sizes: 2% at fontHeading, growing to 4% at trackingFullSize, so that
// the eye reads a headline as one shape and not as single letters. Body and
// small type keep the font's own spacing.
const (
	trackingFrom     = fontHeading // the smallest size that is tightened
	trackingFullSize = 40          // the size from which the tightening stops growing
	trackingLeast    = 0.02
	trackingMost     = 0.04
)

// trackingFor is the letter spacing, in DIPs, of text set at size: negative for
// large Latin type, 0 for smaller type and for text with Han characters, which
// sit in boxes of their own and read worse tightened.
func trackingFor(size float32, text string) float32 {
	if size < trackingFrom {
		return 0
	}
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			return 0
		}
	}
	t := min((size-trackingFrom)/(trackingFullSize-trackingFrom), 1)
	return -size * (trackingLeast + t*(trackingMost-trackingLeast))
}

// Spacing scale on a 4 px grid.
const (
	space1 float32 = 4
	space2 float32 = 8
	space3 float32 = 12
	space4 float32 = 16
	space5 float32 = 24
)

// Shape and size.
const (
	radiusControl float32 = 8  // buttons, inputs, navigation rows
	radiusCard    float32 = 16 // cards and the media stage: the library card's padding (space2) plus its cover's radiusControl, so the two corners run parallel
	heightControl float32 = 32
	heightLarge   float32 = 36 // primary calls to action
	sidebarWidth  float32 = 232
	railWidth     float32 = 64       // the sidebar folded into icons
	stageRatio    float32 = 16.0 / 9 // the video stage

	formContentWidth float32 = 720 // a settings-style form never gets wider
)

// appTheme maps the tokens onto MyGo's themed controls (sliders, check boxes,
// text fields and focus rings), so built-in controls match custom ones.
func appTheme() *ui.Theme {
	t := ui.LightTheme()
	if appDark {
		t = ui.DarkTheme()
	}
	t.Background = canvas
	t.Surface = surface
	t.SurfaceHover = well
	t.SurfacePressed = pressed
	t.Border = line
	t.Text = ink
	t.TextMuted = muted
	t.Accent = accent
	t.AccentHover = accentHover
	t.AccentPressed = accentActive
	t.AccentText = onAccent
	t.InactiveAccent = accent
	t.Danger, t.Warning, t.Success = ink, ink, ink
	if appDark {
		t.Selection = withAlpha(accent, .3)
		t.Focus = withAlpha(accent, .55)
		t.Scrollbar = ui.RGBA(255, 255, 255, .26)
	} else {
		t.Selection = withAlpha(accent, .2)
		t.Focus = withAlpha(accent, .45)
		t.Scrollbar = ui.RGBA(0, 0, 0, .22)
	}
	// The translucent ring loses contrast on Earloop’s tinted selections.
	if accent == ui.Hex(earloopAccent) {
		t.Focus = accentText()
	}
	t.Radius = radiusControl
	t.Spacing = space1
	t.FontSize = fontBody
	if vibrantOn {
		// Tooltips wear the high-energy theme's deep violet instead of plain ink.
		if appDark {
			t.Inverse, t.InverseText = ui.Hex("#EDE9FE"), ui.Hex("#22153F")
		} else {
			t.Inverse, t.InverseText = ui.Hex("#2E1A55"), ui.Hex("#FFFFFF")
		}
		// Sleek translucent capsule scrollbar that harmonizes with the vibrant canvas.
		thumb := withAlpha(accent, .22)
		hover := withAlpha(vibrantGlow(), .52)
		active := withAlpha(vibrantGlow(), .80)
		if vibrantDefaultTheme {
			if appDark {
				thumb = withAlpha(ui.Hex("#C4B5FD"), .26)
			} else {
				thumb = withAlpha(vibrantViolet, .22)
			}
		}
		t.Scrollbar = thumb
		t.ScrollbarStyle = ui.ScrollbarStyle{
			TrackWidth: 11,
			ThumbWidth: 5,
			Radius:     999,
			MinLength:  32,
			Thumb:      thumb,
			Hover:      hover,
			Active:     active,
		}
	}
	return t
}

// shadowOf is a shadow colour of the given opacity. Shadows take the hue of
// the paper rather than pure black, as they do in daylight.
func shadowOf(opacity float32) ui.Color { return withAlpha(shade, opacity) }

// panel is the one card surface: a soft-shadowed block (see softCard).
func panel(c *ui.Context) ui.Element {
	return cardSurface(c).Gap(space3)
}

// listCard is one entry of a list of saved items (words, analysed sentences):
// a bordered card, so neighbouring entries read as separate things rather
// than as lines of one text. The caller fills it and spaces it (cardGrid).
func listCard(c *ui.Context, key string) ui.Element {
	return cardSurface(c.Key(key)).FillWidth()
}

// softCard gives an element the card face: in light a soft two-layer shadow
// and no border, so the card floats on the canvas instead of being fenced
// in; in dark, where a black shadow cannot be seen, a quiet rim border and
// the surface's step up in lightness do the same work.
func softCard(b ui.Element) ui.Element {
	if appDark {
		return b.Background(surface).Border(1, line)
	}
	if vibrantOn {
		return b.Background(surface).Border(1, vibrantLightBorder).Shadow(0, 10, 28, 0, withAlpha(ui.Hex("#4C1D95"), .07))
	}
	return b.Background(surface).Shadow(0, 1, 2, 0, shadowOf(.05)).Shadow(0, 8, 24, 0, shadowOf(.05))
}

func cardSurface(c *ui.Context) ui.Element {
	return softCard(ui.Column(c).Padding(space5).Radius(radiusCard))
}

// divider is a one pixel rule spanning the available width.
func divider(c *ui.Context) { ui.Box(c).FillWidth().Height(1).Background(line) }

// insetDivider is the rule between the rows of a card: it stops space4 short
// of both edges, aligned with the rows' text, so the card's corners stay
// clear of it. Page and toolbar rules keep divider, which spans the width.
func insetDivider(c *ui.Context) {
	ui.Column(c).FillWidth().Padding(0, space4).Children(func() {
		ui.Box(c).FillWidth().Height(1).Background(vibrantBorder())
	})
}

func caption(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(fontCaption).TextColor(muted)
}

func note(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).FontSize(fontSmall).LineHeight(lineHeight).TextColor(muted)
}

func title(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(fontTitle).Bold()
}

// timecode is the only place monospace type is used: aligned numerals.
func timecode(c *ui.Context, s string) ui.Element {
	return ui.Text(c, s).Font("monospace").FontSize(fontCaption).TextColor(muted).MaxLines(1)
}

// timecodeWidth is the room a monospace time of the given text needs. A
// fixed width would wrap "1:44:10", and one per label would make the seek
// bar jump as the digits change, so callers size every label by the longest.
func timecodeWidth(longest string) float32 {
	return float32(len(longest))*fontCaption*0.62 + space1
}

// The collection detail pages (a saved grammar analysis and the original-audio
// listen page) share one two-column stage: a dark media card on the left and
// a reading column on the right, below a quiet header. The colours of the dark
// card are fixed because media sits on them in every appearance; the rest of
// the page uses the active theme.
var (
	detailMediaTile     = ui.Hex("#2B2B2F")
	detailMediaBg       = ui.Hex("#232326")
	detailMediaInk      = ui.Hex("#FFFFFF")
	detailMediaMuted    = ui.Hex("#D5D5D7")
	detailMediaBtnBg    = ui.Hex("#39393D")
	detailMediaBtnHover = ui.Hex("#454549")
	detailMediaBtnPress = ui.Hex("#4B4B50")
)
