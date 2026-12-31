package desktop

import "github.com/egoist/mygo/ui"

// vibrantOn is true whenever the High-Energy Vibrant architecture is active
// (all color themes except the easter-egg rainbow skin). vibrantDefaultTheme
// is true when the canonical Earloop Coral-Rose / Night-Indigo palette is active.
var (
	vibrantOn           bool
	vibrantDefaultTheme bool
)

// Vibrant gradient palette matching Figma pages 01C (Light Default) and 01B (Dark).
var (
	vibrantCoral    = ui.Hex("#FF8E42")
	vibrantRose     = ui.Hex("#E8346D")
	vibrantRoseLip  = ui.Hex("#A81847")
	vibrantMint     = ui.Hex("#00E5A8")
	vibrantMintDeep = ui.Hex("#00B884")
	vibrantMintLip  = ui.Hex("#047857")
	vibrantSky      = ui.Hex("#38BDF8")
	vibrantBlue     = ui.Hex("#0284C7")
	vibrantViolet   = ui.Hex("#6D28D9")
	vibrantLavender = ui.Hex("#EDE9FE")

	vibrantLightCanvasStart = ui.Hex("#F6F4FF")
	vibrantLightCanvasEnd   = ui.Hex("#FFF8F5")
	vibrantLightBorder      = ui.Hex("#E6E1F7")
	vibrantLightWell        = ui.Hex("#F1EEFA")

	vibrantDarkCanvasStart = ui.Hex("#120933")
	vibrantDarkCanvasEnd   = ui.Hex("#1F1152")
)

func vibrantPrimaryGrad(angle float32) ui.LinearGradient {
	if !vibrantDefaultTheme {
		top := mix(accent, ui.Hex("#FFFFFF"), .20)
		return ui.LinearGradient{
			Angle: angle,
			Stops: []ui.GradientStop{
				{Color: top, At: 0},
				{Color: accent, At: 1},
			},
		}
	}
	return ui.LinearGradient{
		Angle: angle,
		Stops: []ui.GradientStop{
			{Color: vibrantCoral, At: 0},
			{Color: vibrantRose, At: 1},
		},
	}
}

func vibrantMintGrad(angle float32) ui.LinearGradient {
	return ui.LinearGradient{
		Angle: angle,
		Stops: []ui.GradientStop{
			{Color: vibrantMint, At: 0},
			{Color: vibrantMintDeep, At: 1},
		},
	}
}

func vibrantTealBlueGrad(angle float32) ui.LinearGradient {
	return ui.LinearGradient{
		Angle: angle,
		Stops: []ui.GradientStop{
			{Color: ui.Hex("#00C896"), At: 0},
			{Color: vibrantBlue, At: 1},
		},
	}
}

func vibrantCanvasGrad() ui.LinearGradient {
	if !vibrantDefaultTheme {
		return ui.LinearGradient{
			Angle: 135,
			Stops: []ui.GradientStop{
				{Color: canvas, At: 0},
				{Color: mix(canvas, accent, .04), At: 1},
			},
		}
	}
	if appDark {
		return ui.LinearGradient{
			Angle: 145,
			Stops: []ui.GradientStop{
				{Color: vibrantDarkCanvasStart, At: 0},
				{Color: vibrantDarkCanvasEnd, At: 1},
			},
		}
	}
	return ui.LinearGradient{
		Angle: 135,
		Stops: []ui.GradientStop{
			{Color: vibrantLightCanvasStart, At: 0},
			{Color: vibrantLightCanvasEnd, At: 1},
		},
	}
}

func vibrantPillRadius() float32 {
	if vibrantOn {
		return 999
	}
	return radiusControl
}

// applyVibrantPrimary styles a primary CTA as a chunky tactile 3D capsule button
// matching the approved Figma 01C / 01B design.
func applyVibrantPrimary(b ui.Element, hovered, pressed bool) ui.Element {
	lipY := float32(4)
	if pressed {
		lipY = 1
	} else if hovered {
		lipY = 5
	}
	lipCol := vibrantRoseLip
	glowCol := vibrantRose
	if !vibrantDefaultTheme {
		lipCol = mix(accent, ui.Hex("#000000"), .28)
		glowCol = accent
	}
	return b.Radius(999).
		LinearGradient(vibrantPrimaryGrad(90)).
		TextColor(onAccent).
		Shadow(0, lipY, 0, 0, lipCol).
		Shadow(0, 10, 22, 0, withAlpha(glowCol, .26))
}

// applyVibrantPrimaryCircle styles a compact circular CTA (32–36 px) with a
// tighter 3 px bottom lip so the disc stays optically round.
func applyVibrantPrimaryCircle(b ui.Element, pressed bool) ui.Element {
	lipY := float32(3)
	if pressed {
		lipY = 1
	}
	lipCol := vibrantRoseLip
	glowCol := vibrantRose
	if !vibrantDefaultTheme {
		lipCol = mix(accent, ui.Hex("#000000"), .28)
		glowCol = accent
	}
	return b.Radius(999).
		LinearGradient(vibrantPrimaryGrad(135)).
		TextColor(onAccent).
		Shadow(0, lipY, 0, 0, lipCol).
		Shadow(0, 8, 18, 0, withAlpha(glowCol, .26))
}

// vibrantSecondaryText returns the foreground color used by secondary vibrant
// pills so icons drawn inside non-button containers stay in sync with
// applyVibrantSecondary.
func vibrantSecondaryText() ui.Color {
	if appDark {
		return ui.Hex("#EDE9FE")
	}
	if !vibrantDefaultTheme {
		return ink
	}
	return ui.Hex("#5B21B6")
}

// applyVibrantSecondary styles a secondary button as a tactile high-energy
// lavender pill with crisp border and subtle 2px 3D bottom lip (light) or
// frosted glass pill (dark).
func applyVibrantSecondary(b ui.Element, hovered, isPressed bool) ui.Element {
	lipY := float32(2)
	if isPressed {
		lipY = 0
	}
	fg := vibrantSecondaryText()
	if appDark {
		bg := withAlpha(ui.Hex("#FFFFFF"), .10)
		border := withAlpha(ui.Hex("#FFFFFF"), .18)
		if hovered {
			bg = withAlpha(ui.Hex("#FFFFFF"), .16)
		}
		if isPressed {
			bg = withAlpha(ui.Hex("#FFFFFF"), .22)
		}
		return b.Radius(999).Background(bg).Border(1, border).TextColor(fg).
			Shadow(0, lipY, 0, 0, withAlpha(ui.Hex("#000000"), .35))
	}
	bg := ui.Hex("#F5F1FF")
	border := ui.Hex("#DDD6FE")
	lip := ui.Hex("#DDD6FE")
	if !vibrantDefaultTheme {
		bg = well
		border = line
		lip = line
	}
	if hovered {
		bg = ui.Hex("#EDE7FE")
		border = ui.Hex("#C4B5FD")
		if !vibrantDefaultTheme {
			bg = pressed
		}
	}
	if isPressed {
		bg = ui.Hex("#E3DCFB")
		if !vibrantDefaultTheme {
			bg = pressed
		}
	}
	return b.Radius(999).Background(bg).Border(1, border).TextColor(fg).Shadow(0, lipY, 0, 0, lip)
}

// vibrantBorder returns the soft lavender hairline in vibrant light mode,
// falling back to the theme line elsewhere.
func vibrantBorder() ui.Color {
	if vibrantOn && vibrantDefaultTheme && !appDark {
		return vibrantLightBorder
	}
	return line
}

// vibrantGlow returns the accent glow color for active vibrant pills and
// switches.
func vibrantGlow() ui.Color {
	if vibrantDefaultTheme {
		return vibrantRose
	}
	return accent
}

// vibrantIconPill is the square icon action of the high-energy theme: the same
// lavender pill with its 2 px lip that a secondary button has, so the more
// menus of the playback page and the lobby share one shape.
func vibrantIconPill(c *ui.Context, key, label, tooltip, name string, size float32) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(tooltip).Size(size, size).
		Radius(vibrantPillRadius()).TextColor(ink).Shrink(0).Transition(colorTransition)
	applyVibrantSecondary(b, b.Hovered(), b.Pressed())
	pressFeedback(b, b.Pressed())
	b.Children(func() { icon(c, name, 16) })
	return b
}
