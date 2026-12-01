package desktop

import (
	"earloop/internal/progress"
	"github.com/egoist/mygo/ui"
)

// skin is a set of the colour tokens of theme.go. The classic skin is the
// grayscale interface; the rainbow skin is the prize for the greatest level.
type skin struct {
	ink, inkHover, inkActive, onInk, muted        ui.Color
	line, canvas, sidebarBg, surface, well, press ui.Color
}

// Keep large surfaces white; reserve light gray for the sidebar and interaction
// states so the interface stays bright without losing its visual hierarchy.
var classicSkin = skin{
	ink: ui.Hex("#0D0D0D"), inkHover: ui.Hex("#333333"), inkActive: ui.Hex("#4D4D4D"), onInk: ui.Hex("#FFFFFF"), muted: ui.Hex("#6B6B6B"),
	line: ui.Hex("#E5E5E5"), canvas: ui.Hex("#FFFFFF"), sidebarBg: ui.Hex("#F4F4F4"), surface: ui.Hex("#FFFFFF"), well: ui.Hex("#F5F5F5"), press: ui.Hex("#EBEBEB"),
}

// rainbowSkin keeps the grounds white and the text neutral, so that colour is
// carried by what is on them: the top edge, primary buttons, the selected entry
// of the sidebar, the page titles, progress bars and the calendar wear the
// colours of the rainbow.
var rainbowSkin = skin{
	ink: ui.Hex("#1C1C28"), inkHover: ui.Hex("#3A3A4E"), inkActive: ui.Hex("#55556E"), onInk: ui.Hex("#FFFFFF"), muted: ui.Hex("#6B6B7B"),
	line: ui.Hex("#E5E5E5"), canvas: ui.Hex("#FFFFFF"), sidebarBg: ui.Hex("#FAFAFA"), surface: ui.Hex("#FFFFFF"), well: ui.Hex("#F5F5F5"), press: ui.Hex("#EBEBEB"),
}

// classicDarkSkin is the grayscale in the dark appearance.
var classicDarkSkin = skin{
	ink: ui.Hex("#F2F2F2"), inkHover: ui.Hex("#D9D9D9"), inkActive: ui.Hex("#BFBFBF"), onInk: ui.Hex("#0D0D0D"), muted: ui.Hex("#A3A3A3"),
	line: ui.Hex("#333333"), canvas: ui.Hex("#141414"), sidebarBg: ui.Hex("#1B1B1B"), surface: ui.Hex("#1B1B1B"), well: ui.Hex("#242424"), press: ui.Hex("#2E2E2E"),
}

// Ids of two colour themes: the grayscale, and the one a learner who has not
// chosen gets (青冥, a calm blue that suits a study tool).
const (
	themeClassic = "classic"
	themeDefault = "saas-dashboard"
)

// themeID is the id of the colour theme in use: the chosen one, else the default.
func (a *app) themeID() string {
	if a.prefs.ColorTheme == "" {
		return themeDefault
	}
	return a.prefs.ColorTheme
}

// themeChoice is one entry of the colour theme picker.
type themeChoice struct {
	id, name string
	light    skin
	dark     skin
}

// colorThemes lists the themes a learner may pick in settings, in order: the
// grayscale, then every palette.
var colorThemes = func() []themeChoice {
	choices := []themeChoice{{themeClassic, "黑白灰", classicSkin, classicDarkSkin}}
	for _, p := range colorPalettes {
		choices = append(choices, themeChoice{p.id, p.name, p.skinOf(false), p.skinOf(true)})
	}
	return choices
}()

// themeSkin is the skin of a theme id in one appearance; an empty id is the
// default theme and an unknown one (an old preference file) the grayscale.
func themeSkin(id string, dark bool) skin {
	if id == "" {
		id = themeDefault
	}
	for _, theme := range colorThemes {
		if theme.id == id {
			if dark {
				return theme.dark
			}
			return theme.light
		}
	}
	if dark {
		return classicDarkSkin
	}
	return classicSkin
}

// captureSkin returns a function that puts the current colour tokens back, for
// code that borrows another skin for a moment.
func captureSkin() (restore func()) {
	was := skin{ink, inkHover, inkActive, onInk, muted, line, canvas, sidebarBg, surface, well, pressed}
	dark := appDark
	return func() { setSkin(was, dark) }
}

// appDark says that the interface is dark this frame; appTheme reads it.
var appDark bool

// rainbowOn says that the rainbow skin is in use this frame.
var rainbowOn bool

// rainbowColors are the colours of the rainbow, strong enough to show as a bar.
var rainbowColors = []ui.Color{
	ui.Hex("#F03E3E"), ui.Hex("#FD7E14"), ui.Hex("#FAB005"), ui.Hex("#2FB344"),
	ui.Hex("#15AABF"), ui.Hex("#339AF0"), ui.Hex("#9C5DF0"),
}

// rainbowPastels are the same colours, light enough to sit behind text.
var rainbowPastels = []ui.Color{
	ui.Hex("#FFD3D3"), ui.Hex("#FFE0C2"), ui.Hex("#FFF0B3"), ui.Hex("#CDF2D3"),
	ui.Hex("#C5EEF4"), ui.Hex("#CFE6FD"), ui.Hex("#E3D3FB"),
}

// rainbowGradient is the rainbow as a gradient along the given angle (degrees,
// 90 runs left to right).
func rainbowGradient(angle float32) ui.LinearGradient {
	stops := make([]ui.GradientStop, len(rainbowColors))
	for i, color := range rainbowColors {
		stops[i] = ui.GradientStop{Color: color, At: float32(i) / float32(len(rainbowColors)-1)}
	}
	return ui.LinearGradient{Angle: angle, Stops: stops}
}

// rainbowUnlocked says that the learner has won the rainbow theme: the Golden
// Loop and the theme come together.
func (a *app) rainbowUnlocked() bool { return a.totalStars() >= progress.LoopLevel }

// rainbowActive says that the interface wears the rainbow theme: it is won, and
// the learner has not hidden it.
func (a *app) rainbowActive() bool { return a.prefs.RainbowTheme && a.rainbowUnlocked() }

// Values of the preference "appearance": follow the system, or force one.
const (
	appearanceSystem = ""
	appearanceLight  = "light"
	appearanceDark   = "dark"
)

// darkAppearance says whether the interface is dark, given whether the system
// is: the learner may follow the system or force either appearance.
func (a *app) darkAppearance(systemDark bool) bool {
	switch a.prefs.Appearance {
	case appearanceLight:
		return false
	case appearanceDark:
		return true
	}
	return systemDark
}

// applySkin sets the colour tokens for this frame. The rainbow theme has only a
// light ground, so in the dark appearance it keeps its accents on the gray one.
func (a *app) applySkin(systemDark bool) {
	dark := a.darkAppearance(systemDark)
	a.dark, a.systemDark = dark, systemDark
	rainbowOn = a.rainbowActive()
	s := themeSkin(a.themeID(), dark)
	if rainbowOn {
		s = rainbowSkin
		if dark {
			s = classicDarkSkin
		}
	}
	setSkin(s, dark)
}

// setSkin makes s the colour tokens, with the fixed colours that depend only on
// the appearance (the veil over a busy row, fine print on ink, the grammar
// roles and the calendar fills).
func setSkin(s skin, dark bool) {
	appDark = dark
	ink, inkHover, inkActive, onInk, muted = s.ink, s.inkHover, s.inkActive, s.onInk, s.muted
	line, canvas, sidebarBg, surface, well, pressed = s.line, s.canvas, s.sidebarBg, s.surface, s.well, s.press
	if dark {
		veil, onInkMuted = withAlpha(s.canvas, .96), ui.Hex("#5C5C5C")
		grammarGreen, grammarBlue, grammarRed = ui.Hex("#4FC48D"), ui.Hex("#86A5FF"), ui.Hex("#FF8470")
		grammarSlate = ui.Hex("#94A3B8")
		grammarTints = []ui.Color{ui.RGBA(79, 196, 141, .10), ui.RGBA(79, 196, 141, .14), ui.RGBA(79, 196, 141, .18)}
		grammarOpener = ui.RGBA(79, 196, 141, .28)
		dayFew, daySome = ui.Hex("#4A3F1A"), ui.Hex("#7A5F12")
		return
	}
	veil, onInkMuted = withAlpha(s.canvas, .96), ui.Hex("#A6A6A6")
	grammarGreen, grammarBlue, grammarRed = ui.Hex("#177A53"), ui.Hex("#2A57C4"), ui.Hex("#C43D27")
	grammarSlate = ui.Hex("#64748B")
	grammarTints = []ui.Color{ui.RGBA(23, 122, 83, .08), ui.RGBA(23, 122, 83, .11), ui.RGBA(23, 122, 83, .13)}
	grammarOpener = ui.RGBA(23, 122, 83, .2)
	dayFew, daySome = ui.Hex("#FFF1C2"), ui.Hex("#FFDD7A")
}

// setRainbowTheme shows or hides the rainbow theme and remembers the choice.
func (a *app) setRainbowTheme(on bool) {
	a.prefs.RainbowTheme = on
	a.savePreferences()
}

// tintOf is the fill of a selected or hovered entry: gray, or in the rainbow
// theme the colour of the rainbow its key falls on, so each entry keeps its own.
func tintOf(key string) ui.Color {
	if !rainbowOn {
		return well
	}
	var n uint32
	for _, r := range key {
		n = n*31 + uint32(r)
	}
	return rainbowPastels[int(n%uint32(len(rainbowPastels)))]
}

// rainbowRule is the short bar under a page title in the rainbow theme.
func rainbowRule(c *ui.Context) {
	if rainbowOn {
		ui.Box(c).Size(56, 3).Radius(2).LinearGradient(rainbowGradient(90))
	}
}

// rainbowEdge marks the selected entry of a list in the rainbow theme: a bar
// down its left side when vertical, else a rule under it.
func rainbowEdge(c *ui.Context, vertical bool) {
	if !rainbowOn {
		return
	}
	if vertical {
		ui.Box(c).Width(3).Absolute().Left(0).Top(space2).Bottom(space2).Radius(2).LinearGradient(rainbowGradient(180))
		return
	}
	ui.Box(c).Height(3).Absolute().Left(space3).Right(space3).Bottom(0).Radius(2).LinearGradient(rainbowGradient(90))
}

// appearanceSetting picks between following the system and a fixed appearance.
func (a *app) appearanceSetting(c *ui.Context) {
	modes := []struct{ id, name string }{{appearanceSystem, "跟随系统"}, {appearanceLight, "浅色"}, {appearanceDark, "深色"}}
	names := make([]string, len(modes))
	selected := 0
	for i, mode := range modes {
		names[i] = mode.name
		if mode.id == a.appearanceChoice() {
			selected = i
		}
	}
	settingBlock(c, "外观模式", "跟随系统时，浅色和深色随 macOS、Windows 的设置自动切换。切换时以水波纹从按钮处扩散。", func() {
		track := segmentedChoice(c.Key("appearance-mode"), "外观模式", &selected, names, 288, fontBody)
		track.OnChange(func() {
			b := track.Bounds()
			a.chooseAppearance(modes[selected].id, b.X+b.W*(float32(selected)+.5)/float32(len(modes)), b.Y+b.H/2)
		})
	})
}

// colorThemeSetting is the settings row that picks the colour theme: a wrapped
// grid of chips, each showing its ink, paper and sidebar in the current
// appearance.
func (a *app) colorThemeSetting(c *ui.Context) {
	hint := "黑白灰之外，其余配色取自中国传统色配色库，浅色和深色各有一套。"
	if a.rainbowActive() {
		hint += "彩虹主题开启时优先显示彩虹。"
	}
	settingBlock(c, "配色", hint, func() {
		ui.Row(c.Key("color-themes")).FillWidth().Wrap().Gap(space2).Children(func() {
			for _, theme := range colorThemes {
				a.themeChip(c, theme)
			}
		})
	})
}

// themeChip is one entry of the colour theme picker.
func (a *app) themeChip(c *ui.Context, theme themeChoice) {
	s := theme.light
	if a.dark {
		s = theme.dark
	}
	chosen := a.themeID() == theme.id
	chip := ui.ButtonBase(c.Key("theme-"+theme.id)).Label(theme.name).Width(148).Height(heightLarge+space1).Padding(0, space3).Gap(space2).Radius(radiusControl).Border(1, line).Background(canvas).TextColor(ink).FontSize(fontSmall)
	if chosen {
		chip.Border(2, ink).Background(well)
	} else if chip.Hovered() {
		chip.Background(well)
	}
	chip.Children(func() {
		ui.Row(c).Gap(2).Children(func() {
			for _, swatch := range []ui.Color{s.ink, s.canvas, s.sidebarBg} {
				ui.Box(c).Size(12, 12).Radius(6).Background(swatch).Border(1, s.line)
			}
		})
		ui.Text(c, theme.name).SingleLine()
	})
	if chip.Clicked() {
		a.prefs.ColorTheme = theme.id
		a.savePreferences()
	}
}
