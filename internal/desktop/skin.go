package desktop

import (
	"earloop/internal/progress"
	"github.com/egoist/mygo/ui"
)

// skin is a set of the colour tokens of theme.go, named by their job. The
// classic skin is the grayscale interface; the rainbow skin is the prize for
// the greatest level.
//
// A palette follows the 60-30-10 split: about 60% neutral (canvas, surface,
// ink and muted text), 30% secondary (sidebarBg, well, press, line) and 10%
// accent (accent and its states, for the main action, what is on or selected,
// and progress). The neutrals carry a trace of the palette's paper hue.
type skin struct {
	ink, inkHover, inkActive, onInk, muted        ui.Color
	line, canvas, sidebarBg, surface, well, press ui.Color
	accent, accentHover, accentActive, onAccent   ui.Color
	accentSoft                                    ui.Color // the fill of what is selected: the accent washed into the canvas
	shade                                         ui.Color // the colour of shadows, before their opacity
	branded                                       bool     // the accent is a colour of its own, not the ink
	wordMark, expressionMark                      subtitleColor
}

// Keep large surfaces white; reserve light gray for the sidebar and interaction
// states so the interface stays bright without losing its visual hierarchy.
var classicSkin = skin{
	ink: ui.Hex("#0D0D0D"), inkHover: ui.Hex("#333333"), inkActive: ui.Hex("#4D4D4D"), onInk: ui.Hex("#FFFFFF"), muted: ui.Hex("#6B6B6B"),
	line: ui.Hex("#E5E5E5"), canvas: ui.Hex("#FFFFFF"), sidebarBg: ui.Hex("#F4F4F4"), surface: ui.Hex("#FFFFFF"), well: ui.Hex("#F5F5F5"), press: ui.Hex("#EBEBEB"),
	accent: ui.Hex("#0D0D0D"), accentHover: ui.Hex("#333333"), accentActive: ui.Hex("#4D4D4D"), onAccent: ui.Hex("#FFFFFF"), accentSoft: ui.Hex("#F5F5F5"), shade: ui.Hex("#000000"),
}

// rainbowSkin keeps the grounds white and the text neutral, so that colour is
// carried by what is on them: the top edge, primary buttons, the selected entry
// of the sidebar, the page titles and progress bars wear the colours of the
// rainbow.
var rainbowSkin = skin{
	ink: ui.Hex("#1F1E1C"), inkHover: ui.Hex("#3B3A37"), inkActive: ui.Hex("#55534F"), onInk: ui.Hex("#FFFFFF"), muted: ui.Hex("#6B6963"),
	line: ui.Hex("#E5E5E5"), canvas: ui.Hex("#FFFFFF"), sidebarBg: ui.Hex("#FAFAFA"), surface: ui.Hex("#FFFFFF"), well: ui.Hex("#F5F5F5"), press: ui.Hex("#EBEBEB"),
	accent: ui.Hex("#1F1E1C"), accentHover: ui.Hex("#3B3A37"), accentActive: ui.Hex("#55534F"), onAccent: ui.Hex("#FFFFFF"), accentSoft: ui.Hex("#F5F5F5"), shade: ui.Hex("#000000"),
}

// classicDarkSkin is the grayscale in the dark appearance.
var classicDarkSkin = skin{
	ink: ui.Hex("#F2F2F2"), inkHover: ui.Hex("#D9D9D9"), inkActive: ui.Hex("#BFBFBF"), onInk: ui.Hex("#0D0D0D"), muted: ui.Hex("#A3A3A3"),
	line: ui.Hex("#333333"), canvas: ui.Hex("#141414"), sidebarBg: ui.Hex("#1B1B1B"), surface: ui.Hex("#1B1B1B"), well: ui.Hex("#242424"), press: ui.Hex("#2E2E2E"),
	accent: ui.Hex("#F2F2F2"), accentHover: ui.Hex("#D9D9D9"), accentActive: ui.Hex("#BFBFBF"), onAccent: ui.Hex("#0D0D0D"), accentSoft: ui.Hex("#242424"), shade: ui.Hex("#000000"),
}

// Ids of two colour themes: the grayscale, which a learner chooses, and the
// one a learner who has not chosen gets, Earloop's own colourful scheme.
const (
	themeClassic = "classic"
	themeDefault = "earloop"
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
	choices := []themeChoice{{id: themeClassic, name: "经典灰阶", light: classicSkin, dark: classicDarkSkin}}
	for _, p := range colorPalettes {
		choices = append(choices, themeChoice{p.id, p.name, p.skinOf(false), p.skinOf(true)})
	}
	return choices
}()

// themeSkin is the skin of a theme id in one appearance; an empty id is the
// default theme and an unknown one (a preference file of an older version) the
// default too.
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
	return themeSkin(themeDefault, dark)
}

// captureSkin returns a function that puts the current colour tokens back, for
// code that borrows another skin for a moment.
func captureSkin() (restore func()) {
	was, dark := currentSkin(), appDark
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

var rainbowSubtitleSkins = themeChoice{
	light: rainbowSkin.withSubtitleColors(rainbowColors[2], rainbowColors[3], false),
	dark:  classicDarkSkin.withSubtitleColors(rainbowColors[2], rainbowColors[3], true),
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
	vibrantOn = !rainbowOn
	vibrantDefaultTheme = a.themeID() == themeDefault
	s := themeSkin(a.themeID(), dark)
	if rainbowOn {
		s = rainbowSubtitleSkins.light
		if dark {
			s = rainbowSubtitleSkins.dark
		}
	}
	setSkin(s, dark)
}

// setSkin makes s the colour tokens, with the fixed colours that depend only on
// the appearance (the veil over a busy row, fine print on ink, the grammar
// colours and the calendar fills).
func setSkin(s skin, dark bool) {
	appDark = dark
	wordMark, expressionMark = s.wordMark, s.expressionMark
	if wordMark.bg.A == 0 {
		// The grayscale palette distinguishes the marks by depth.
		wordMark, expressionMark = subtitleColor{s.ink, s.press}, subtitleColor{s.ink, s.line}
	}
	ink, inkHover, inkActive, onInk, muted = s.ink, s.inkHover, s.inkActive, s.onInk, s.muted
	line, canvas, sidebarBg, surface, well, pressed = s.line, s.canvas, s.sidebarBg, s.surface, s.well, s.press
	accent, accentHover, accentActive, onAccent, accentSoft, shade, branded = s.accent, s.accentHover, s.accentActive, s.onAccent, s.accentSoft, s.shade, s.branded
	accentFg = tuned(toRGB(s.accent), toRGB(s.ink), textContrast, s.canvas, s.sidebarBg, s.surface, s.accentSoft, s.well)
	if dark {
		veil, onInkMuted = withAlpha(s.canvas, .96), ui.Hex("#5C5C5C")
		grammarGreen, grammarBlue, grammarRed = ui.Hex("#4FC48D"), ui.Hex("#95B6E7"), ui.Hex("#FF8470")
		grammarSlate = ui.Hex("#A8A39A")
		grammarSubject = ui.Hex("#8FB4F0")
		grammarPredicate = ui.Hex("#FF8B7A")
		grammarObject = ui.Hex("#5FD48A")
		grammarObjectWash = ui.RGBA(95, 212, 138, .26)
		grammarClausePurple = ui.Hex("#C7A6F5")
		grammarClauseOrange = ui.Hex("#FFB36B")
		grammarTints = []ui.Color{ui.RGBA(79, 196, 141, .10), ui.RGBA(79, 196, 141, .14), ui.RGBA(79, 196, 141, .18)}
		grammarOpener = ui.RGBA(79, 196, 141, .28)
		dayFew, daySome = ui.Hex("#4A3F1A"), ui.Hex("#7A5F12")
		good, goodSoft = ui.Hex("#74DCAC"), ui.RGBA(116, 220, 172, .10)
		bad, badSoft = ui.Hex("#FFB2A3"), ui.RGBA(255, 178, 163, .10)
		return
	}
	veil, onInkMuted = withAlpha(s.canvas, .96), ui.Hex("#A6A6A6")
	grammarGreen, grammarBlue, grammarRed = ui.Hex("#177A53"), ui.Hex("#315A97"), ui.Hex("#C43D27")
	grammarSlate = ui.Hex("#6E6A62")
	grammarSubject = ui.Hex("#2E5FA8")
	grammarPredicate = ui.Hex("#C43D27")
	grammarObject = ui.Hex("#1F8A4C")
	grammarObjectWash = ui.RGBA(52, 168, 98, .24)
	grammarClausePurple = ui.Hex("#7A4DB3")
	grammarClauseOrange = ui.Hex("#C46A12")
	grammarTints = []ui.Color{ui.RGBA(23, 122, 83, .08), ui.RGBA(23, 122, 83, .11), ui.RGBA(23, 122, 83, .13)}
	grammarOpener = ui.RGBA(23, 122, 83, .2)
	dayFew, daySome = ui.Hex("#FFF1C2"), ui.Hex("#FFDD7A")
	good, goodSoft = ui.Hex("#0F6B47"), ui.RGBA(15, 107, 71, .09)
	bad, badSoft = ui.Hex("#A82E1C"), ui.RGBA(168, 46, 28, .08)
}

// setRainbowTheme shows or hides the rainbow theme and remembers the choice.
func (a *app) setRainbowTheme(on bool) {
	a.prefs.RainbowTheme = on
	a.savePreferences()
}

// tintOf is the fill of a selected entry: the accent washed into the canvas, or
// gray in the grayscale, or in the rainbow theme the colour of the rainbow its
// key falls on, so each entry keeps its own.
func tintOf(key string) ui.Color {
	if !rainbowOn {
		if branded {
			return accentSoft
		}
		return well
	}
	var n uint32
	for _, r := range key {
		n = n*31 + uint32(r)
	}
	return rainbowPastels[int(n%uint32(len(rainbowPastels)))]
}

// titleRule is the short bar under a page title: the colours of the rainbow in
// the rainbow theme, the accent in a colour theme, and nothing in the
// grayscale.
func titleRule(c *ui.Context) {
	switch {
	case rainbowOn:
		ui.Box(c).Size(56, 3).Radius(2).LinearGradient(rainbowGradient(90))
	case branded:
		ui.Box(c).Size(40, 3).Radius(2).Background(accent)
	}
}

// selectionEdge marks the selected entry of a list: a bar down its left side
// when vertical, else a rule under it. It is the accent in a colour theme, the
// colours of the rainbow in the rainbow theme, and nothing in the grayscale.
func selectionEdge(c *ui.Context, vertical bool) {
	if !rainbowOn && !branded {
		return
	}
	bar := ui.Box(c).Absolute().Radius(2)
	if vertical {
		bar.Width(3).Left(0).Top(space2).Bottom(space2)
	} else {
		bar.Height(3).Left(space3).Right(space3).Bottom(0)
	}
	if !rainbowOn {
		bar.Background(accent)
		return
	}
	if vertical {
		bar.LinearGradient(rainbowGradient(180))
		return
	}
	bar.LinearGradient(rainbowGradient(90))
}

// appearanceSetting picks between following the system and a fixed appearance.
func (a *app) appearanceSetting(c *ui.Context) {
	modes := []struct{ id, name string }{{appearanceLight, "亮色活力"}, {appearanceDark, "夜空暗色"}, {appearanceSystem, "跟随系统"}}
	names := make([]string, len(modes))
	selected := 0
	for i, mode := range modes {
		names[i] = mode.name
		if mode.id == a.appearanceChoice() {
			selected = i
		}
	}
	settingRow(c, "外观模式", "", func() {
		track := segmentedChoice(c.Key("appearance-mode"), "外观模式", &selected, names, 288, fontBody)
		track.OnChange(func() {
			b := track.Bounds()
			a.chooseAppearance(modes[selected].id, b.X+b.W*(float32(selected)+.5)/float32(len(modes)), b.Y+b.H/2)
		})
	})
}

// The picker leads with Earloop while the palette registry keeps classic
// first. Each strip previews canvas, text and accent in the active appearance.
func (a *app) colorThemeSetting(c *ui.Context) {
	ui.Column(c.Key("color-themes")).FillWidth().Gap(space3).Children(func() {
		ui.Text(c, "配色").FontSize(fontSmall).TextColor(muted)
		ui.Row(c).FillWidth().Wrap().Gap(space3).Children(func() {
			a.themeChip(c, colorThemes[1])
			a.themeChip(c, colorThemes[0])
			for _, theme := range colorThemes[2:] {
				a.themeChip(c, theme)
			}
		})
	})
}

func (a *app) themeChip(c *ui.Context, theme themeChoice) {
	s := theme.light
	if a.dark {
		s = theme.dark
	}
	chosen := a.themeID() == theme.id
	chipRad := radiusCard
	swatchRad := space1
	if vibrantOn {
		chipRad = 20
		swatchRad = 10
	}
	chip := ui.ButtonBase(c.Key("theme-" + theme.id)).Label(theme.name).Width((formContentWidth - 2*space3) / 3).Height(108).Radius(chipRad).TextColor(ink).Transition(colorTransition)
	softCard(chip)
	if chosen {
		chip.Border(2, accent)
		if vibrantOn {
			chip.Shadow(0, 8, 22, 0, withAlpha(accent, .18))
		}
	} else if chip.Hovered() {
		chip.Background(well)
	}
	chip.Children(func() {
		ui.Column(c).FillWidth().FillHeight().Center().Gap(10).Padding(0, 12).Children(func() {
			ui.Row(c).FillWidth().Height(28).Radius(swatchRad).Clip().Border(1, withAlpha(ink, .08)).Children(func() {
				for _, color := range []ui.Color{s.canvas, s.ink, s.accent} {
					ui.Box(c).Grow(1).FillHeight().Background(color)
				}
			})
			ui.Row(c).AlignItems(ui.Center).Gap(space2).Children(func() {
				ui.Text(c, theme.name).FontSize(fontBody).Bold().SingleLine()
				if chosen {
					if vibrantOn {
						ui.Row(c).Padding(2, 8).Radius(999).Background(accentSoft).Children(func() {
							ui.Text(c, "使用中").FontSize(10).Bold().TextColor(accentText()).SingleLine()
						})
					} else {
						ui.Icon(c, icons["check"]).Size(16, 16).TextColor(accentText())
					}
				}
			})
		})
	})
	if chip.Clicked() && !chosen {
		a.prefs.ColorTheme = theme.id
		a.savePreferences()
	}
}

// accentText is the accent where it is text or a thin icon on a ground or on
// the selected fill: the accent itself when it reads there, else nudged toward
// the ink until it does.
func accentText() ui.Color { return accentFg }
