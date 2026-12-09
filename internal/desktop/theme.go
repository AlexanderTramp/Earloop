package desktop

import "github.com/egoist/mygo/ui"

// Design tokens. The app has one visual language: a white, grayscale
// interface in the manner of the Codex desktop app. Colour carries no
// meaning here; hierarchy comes from weight, size, fills and borders.
// The one exception is the grammar analysis (grammar_sentence.go), whose
// colours mark the roles of the words.
// Views use only these tokens, never literal sizes or colours.

// Colours: neutral grays only.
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
	accent       = classicSkin.accent
	accentHover  = classicSkin.accentHover
	accentActive = classicSkin.accentActive
	onAccent     = classicSkin.onAccent   // text on accent
	accentSoft   = classicSkin.accentSoft // fill of the selected entry
	branded      = classicSkin.branded    // the accent is a colour, not the ink
	shade        = classicSkin.shade      // shadows, see shadowOf
	line         = classicSkin.line       // hairlines and borders
	canvas       = classicSkin.canvas     // main area
	sidebarBg    = classicSkin.sidebarBg  // sidebar
	surface      = classicSkin.surface    // cards, inputs and list rows
	well         = classicSkin.well       // hover and selected fill
	pressed      = classicSkin.press
	veil         = ui.Hex("#FFFFFFF5") // covers a row while its episode is imported; setSkin sets it

	onInkMuted = ui.Hex("#A6A6A6") // fine print on ink
)

// Type scale. Body text is 13 px, as in Codex; each step has one job.
const (
	fontCaption float32 = 11 // timestamps, counters, fine print
	fontSmall   float32 = 12 // descriptions, field labels, buttons
	fontBody    float32 = 13 // default text, navigation, inputs
	fontTitle   float32 = 15 // card and list titles
	fontHeading float32 = 20 // page titles
	fontDisplay float32 = 28 // the sentence being studied
)

const lineHeight float32 = 1.5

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
	radiusCard    float32 = 12 // cards and the media stage
	heightControl float32 = 32
	heightLarge   float32 = 36 // primary calls to action
	sidebarWidth  float32 = 232
	railWidth     float32 = 64       // the sidebar folded into icons
	stageRatio    float32 = 16.0 / 9 // the video stage

	settingsNavWidth     float32 = 168 // category list on the settings page
	settingsContentWidth float32 = 720 // the settings form never gets wider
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
	t.Radius = radiusControl
	t.Spacing = space1
	t.FontSize = fontBody
	return t
}

// shadowOf is a shadow colour of the given opacity. Shadows take the hue of
// the paper rather than pure black, as they do in daylight.
func shadowOf(opacity float32) ui.Color { return withAlpha(shade, opacity) }

// panel is the one card surface: a white block with a quiet border.
func panel(c *ui.Context) ui.Element {
	return ui.Column(c).Padding(space4).Gap(space3).Background(surface).Border(1, line).Radius(radiusCard)
}

// listCard is one entry of a list of saved items (words, analysed sentences):
// a bordered card, so neighbouring entries read as separate things rather
// than as lines of one text. The caller fills it and spaces it (cardGrid).
func listCard(c *ui.Context, key string) ui.Element {
	return ui.Column(c.Key(key)).FillWidth().Padding(space4).Background(surface).Border(1, line).Radius(radiusCard)
}

// divider is a one pixel rule spanning the available width.
func divider(c *ui.Context) { ui.Box(c).FillWidth().Height(1).Background(line) }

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
