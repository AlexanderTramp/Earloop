package desktop

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

func icon(c *ui.Context, name string, size float32) { ui.Icon(c, icons[name]).Size(size, size) }

type buttonStyle int

const (
	// groupedButton is a button inside a container that already outlines the
	// group (the option pills, the focus method switch); it has no outline of
	// its own.
	groupedButton buttonStyle = iota
	secondaryButton
	primaryButton
)

// button is the one button component. There are two looks for a standalone
// button: primary is the filled call to action, one per task; every other
// action, cancel and skip included, is secondary with a hairline outline.
// Quiet outline-free text buttons exist only as groupedButton.
func button(c *ui.Context, key, label, name string, style buttonStyle) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(heightControl).Padding(0, space3).Gap(space2).Radius(radiusControl).TextColor(ink).FontSize(fontSmall)
	bg := ui.Color{}
	switch style {
	case primaryButton:
		b.Height(heightLarge).TextColor(onInk)
		bg = ink
		if b.Hovered() {
			bg = inkHover
		}
		if b.Pressed() {
			bg = inkActive
		}
	case secondaryButton:
		b.Border(1, line)
		if b.Hovered() {
			bg = well
		}
		if b.Pressed() {
			bg = pressed
		}
	default:
		if b.Hovered() {
			bg = well
		}
		if b.Pressed() {
			bg = pressed
		}
	}
	b.Background(bg)
	if rainbowOn && style == primaryButton {
		b.LinearGradient(rainbowGradient(90))
	}
	b.Children(func() {
		if name != "" {
			icon(c, name, 15)
		}
		ui.Text(c, label).SingleLine()
	})
	return b
}

func action(c *ui.Context, key, label, name string, primary bool) ui.Element {
	if primary {
		return button(c, key, label, name, primaryButton)
	}
	return button(c, key, label, name, secondaryButton)
}

// iconTone is the set of colors an icon button uses on a given surface.
type iconTone struct{ rest, hover, hoverFill ui.Color }

// onCanvas is for icon buttons on the canvas: muted at rest, ink on a light
// fill when hovered. It reads the colour tokens of the current skin, so it must
// be called while building, never kept in a package variable.
func onCanvas() iconTone { return iconTone{rest: muted, hover: ink, hoverFill: well} }

func iconAction(c *ui.Context, key, label, name string) ui.Element {
	return toneIconAction(c, key, label, name, onCanvas())
}

// boxedIconAction gives an icon action the same hairline outline as the
// toolbar's text buttons, so every control in a practice row reads as a button.
func boxedIconAction(c *ui.Context, key, label, name string) ui.Element {
	return iconAction(c, key, label, name).Border(1, line).Radius(radiusControl)
}

// audioPlayingIcon is the speaker shown while audio plays. Its sound waves
// pulse instead of turning into the stop square; the button still stops it.
func audioPlayingIcon(c *ui.Context) {
	name := "volume"
	if (time.Now().UnixMilli()/300)%2 == 0 {
		name = "volume-one"
	}
	ui.Icon(c, icons[name]).Size(16, 16).TextColor(muted)
	c.After(200 * time.Millisecond)
}

// audioIconButton is a speaker control. While the voice or clip is prepared it
// spins and takes no clicks, so a slow request cannot be started again and
// again; while it plays its waves animate, and the same button stops it.
func audioIconButton(c *ui.Context, key, label string, size float32, loading, playing bool, click func()) ui.Element {
	if loading {
		b := ui.ButtonBase(c.Key(key)).Label("正在准备 "+label).Size(size, size).Radius(radiusControl).Disabled(true)
		return b.Children(func() { ui.Spinner(c) })
	}
	b := ui.ButtonBase(c.Key(key)).Label(label).Size(size, size).Radius(radiusControl).TextColor(muted)
	if b.Hovered() {
		b.Background(well).TextColor(ink)
	}
	b.Children(func() {
		if playing {
			audioPlayingIcon(c)
		} else {
			icon(c, "volume", 16)
		}
	})
	if b.Clicked() {
		click()
	}
	return b
}

// toneIconAction draws a square icon button. The hover fill and icon color are
// chosen together, so the icon stays legible on any surface, including the
// inverted error banner.
func toneIconAction(c *ui.Context, key, label, name string, tone iconTone) ui.Element {
	return iconButton(c, key, label, name, tone, false)
}

// topBarAction is an icon action in the window's top band. Its tip opens below
// it: above would land under the window controls.
func topBarAction(c *ui.Context, key, label, name string) ui.Element {
	return iconButton(c, key, label, name, onCanvas(), true)
}

func iconButton(c *ui.Context, key, label, name string, tone iconTone, tipBelow bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Size(heightControl, heightControl).Radius(radiusControl).TextColor(tone.rest)
	if tipBelow {
		b.Description(label)
		ui.TooltipBase(c, b, func(tip ui.Element) {
			tip.MaxWidth(320).Padding(space1+1, space2).Radius(space1 + 1).Background(ink).TextColor(onInk).FontSize(fontSmall)
			tip.Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, .2))
			tip.Children(func() { ui.Text(c, label) })
			tip.AttachTo(b, ui.AnchorBottom, ui.AnchorTop).Margin(space1+2, 0, 0, 0)
		})
	} else {
		b.Tooltip(label)
	}
	if b.Hovered() {
		b.Background(tone.hoverFill).TextColor(tone.hover)
	}
	b.Children(func() { icon(c, name, 16) })
	return b
}
func inputLabel(c *ui.Context, text string) { ui.Text(c, text).FontSize(fontSmall).TextColor(muted) }

// segmented draws a pill track of exclusive options and returns the index
// clicked this frame, or -1.
func segmented(c *ui.Context, key string, names []string, selected int) int {
	clicked := -1
	ui.Row(c.Key(key)).Padding(2).Gap(2).Background(well).Radius(radiusControl + 2).Children(func() {
		for i, name := range names {
			b := ui.ButtonBase(c.Key(fmt.Sprintf("%s-%d", key, i))).Label(name).Height(heightControl-4).Padding(0, space3).Radius(radiusControl).TextColor(muted)
			if i == selected {
				b.Background(canvas).Border(1, line).TextColor(ink)
			} else if b.Hovered() {
				b.TextColor(ink)
			}
			if b.Children(func() { ui.Text(c, name).FontSize(fontSmall).Bold().SingleLine() }).Clicked() {
				clicked = i
			}
		}
	})
	return clicked
}
