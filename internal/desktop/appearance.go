package desktop

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func icon(c *ui.Context, name string, size float32) { ui.Icon(c, icons[name]).Size(size, size) }

type buttonStyle int

const (
	// groupedButton is a button inside a container that already outlines the
	// group (the option pills); it has no outline of
	// its own.
	groupedButton buttonStyle = iota
	secondaryButton
	primaryButton
)

// button is the one button component. There are two looks for a standalone
// button: primary is the filled call to action, one per task; every other
// action, cancel and skip included, is secondary in a quiet gray fill with
// no outline. Quiet fill-free text buttons exist only as groupedButton.
func button(c *ui.Context, key, label, name string, style buttonStyle) ui.Element {
	return buttonWith(c, key, label, name, style, false)
}

// backButtonWidth is the side of the square back button.
const backButtonWidth float32 = heightLarge

// backButton is the shared navigation control: a back arrow in an outlined
// square. The accessible name and the tooltip identify the destination.
func backButton(c *ui.Context, key, destination string) ui.Element {
	if vibrantOn {
		return vibrantIconPill(c, key, destination, destination, "back", backButtonWidth)
	}
	b := ui.ButtonBase(c.Key(key)).Label(destination).Size(backButtonWidth, heightLarge).Radius(radiusControl).Background(well).TextColor(ink).Shrink(0).Transition(colorTransition)
	if b.Hovered() {
		b.Background(pressed)
	}
	if b.Pressed() {
		b.Background(mix(pressed, ink, .08))
	}
	b.Tooltip(destination)
	b.Children(func() { icon(c, "back", 18) })
	return b
}

// quietBackButton is the unobtrusive 28×28 back button for the study top bar:
// transparent at rest with a subtle well fill on hover.
func quietBackButton(c *ui.Context, key, destination string) ui.Element {
	tone := onCanvas()
	b := ui.ButtonBase(c.Key(key)).Label(destination).Size(28, 28).Radius(radiusControl).TextColor(tone.rest).Shrink(0).Transition(colorTransition)
	if b.Hovered() {
		b.Background(tone.hoverFill).TextColor(tone.hover)
	}
	if b.Pressed() {
		b.Background(pressed).TextColor(ink)
	}
	b.Tooltip(destination)
	b.Children(func() { icon(c, "back", 16) })
	return b
}

// buttonAnswer is what a button says for a moment after its action: the label
// it shows, and when that was first drawn.
type buttonAnswer struct {
	label string
	since time.Time
}

// answerLife is how long a button keeps its answer before it is itself again.
const answerLife = 2 * time.Second

// flashAnswer makes the button with key show label, behind a check, for answerLife.
func (a *app) flashAnswer(key, label string) {
	if a.answers == nil {
		a.answers = map[string]*buttonAnswer{}
	}
	a.answers[key] = &buttonAnswer{label: label}
}

// answerButton is a button that tells the learner what its action did: while
// it works it shows busyLabel behind a spinner and takes no clicks, and when
// it is done it shows its answer behind a check, then goes back to its label.
// The answer takes the button's own place, so no line of status is needed.
func (a *app) answerButton(c *ui.Context, key, label, name string, style buttonStyle, busyLabel string, busy bool) ui.Element {
	if busy {
		return buttonWith(c, key, busyLabel, name, style, true).Disabled(true)
	}
	if shown := a.answers[key]; shown != nil {
		if shown.since.IsZero() {
			shown.since = c.Now()
		}
		if left := answerLife - c.Now().Sub(shown.since); left > 0 {
			c.After(left)
			return buttonWith(c, key, shown.label, "check", style, false)
		}
		delete(a.answers, key)
	}
	return buttonWith(c, key, label, name, style, false)
}

// selectButton is the button of a menu that shows the choice made, so that it
// reads as a choice and not as an action: the outlined button with a chevron
// at its end, which only a menu has.
func selectButton(c *ui.Context, key, choice string) ui.Element {
	return selectButtonIn(c, key, choice, secondaryButton)
}

// selectButtonIn is selectButton in the look of style, for a menu in a row
// whose other buttons are grouped.
func selectButtonIn(c *ui.Context, key, choice string, style buttonStyle) ui.Element {
	return buttonFull(c, key, choice, "", style, false, "chevron-down")
}

// titleMenuButton is the button of a menu that heads a panel: its name in
// bold, where the learner is in it muted beside, and a chevron at the end, with
// no outline of its own. Callers add the menu.
func titleMenuButton(c *ui.Context, key, head, detail string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(strings.TrimSpace(head+" "+detail)).Height(heightControl).Padding(0, space2).Gap(space2).Radius(radiusControl).TextColor(ink)
	if b.Hovered() {
		b.Background(pressed)
	}
	b.Children(func() {
		ui.Text(c, head).FontSize(fontTitle).Bold().SingleLine()
		if detail != "" {
			ui.Text(c, detail).FontSize(fontSmall).TextColor(muted).SingleLine()
		}
		ui.Icon(c, icons["chevron-down"]).Size(13, 13).TextColor(muted)
	})
	return b
}

// appDialog shows a modal dialog in the app's own look. The high-energy theme
// gets a rounded soft card on a violet-tinted veil; the other themes keep the
// plain system dialog.
func appDialog(c *ui.Context, open *bool, body func()) ui.Element {
	if !vibrantOn {
		return ui.Modal(c, open, body)
	}
	return ui.DialogBase(c, open, func(backdrop, panel ui.Element) {
		veilColor := withAlpha(ui.Hex("#2A1745"), .42)
		if appDark {
			veilColor = withAlpha(ui.Hex("#07030F"), .62)
		}
		backdrop.Background(veilColor)
		w, h := c.Size()
		panel.Padding(space5).Gap(space3).Radius(26).Background(surface).Border(1, vibrantBorder()).
			MaxWidth(max(w-2*space5, 0)).MaxHeight(max(h-2*space5, 0))
		if appDark {
			panel.Border(1, withAlpha(ui.Hex("#FFFFFF"), .16)).Shadow(0, 18, 42, 0, withAlpha(ui.Hex("#000000"), .5))
		} else {
			panel.Shadow(0, 18, 44, 0, withAlpha(ui.Hex("#4C1D95"), .22))
		}
		body()
	})
}

// buttonWith draws a button; spinning puts a spinner where the icon goes.
func buttonWith(c *ui.Context, key, label, name string, style buttonStyle, spinning bool) ui.Element {
	return buttonFull(c, key, label, name, style, spinning, "")
}

// pressFeedback eases a button's colours between its states and settles it
// a touch smaller while pressed (a 0.97 detent), on a snappy spring that
// keeps its velocity when the press ends mid-flight. It only paints, so the
// layout and the button's bounds never move.
func pressFeedback(b ui.Element, pressed bool) ui.Element {
	scale := float32(1)
	if pressed {
		scale = .97
	}
	return b.Transition(colorTransition).AnimatePose(ui.Pose{Scale: scale}, ui.Snappy)
}

// buttonFull is buttonWith with an icon after the label, when trailing names
// one.
func buttonFull(c *ui.Context, key, label, name string, style buttonStyle, spinning bool, trailing string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(heightControl).Padding(0, space3).Gap(space2).Radius(vibrantPillRadius()).TextColor(ink).FontSize(fontSmall)
	bg := ui.Color{}
	switch style {
	case primaryButton:
		b.Height(heightLarge).TextColor(onAccent)
		bg = accent
		if b.Hovered() {
			bg = accentHover
		}
		if b.Pressed() {
			bg = accentActive
		}
	case secondaryButton:
		bg = well
		if b.Hovered() {
			bg = pressed
		}
		if b.Pressed() {
			bg = mix(pressed, ink, .08)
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
	pressFeedback(b, b.Pressed())
	if rainbowOn && style == primaryButton {
		b.LinearGradient(rainbowGradient(90))
	} else if vibrantOn && style == primaryButton {
		applyVibrantPrimary(b, b.Hovered(), b.Pressed())
	} else if vibrantOn && style == secondaryButton {
		applyVibrantSecondary(b, b.Hovered(), b.Pressed())
	}
	b.Children(func() {
		switch {
		case spinning && style == primaryButton:
			ui.Spinner(c).TextColor(onAccent)
		case spinning:
			ui.Spinner(c).TextColor(ink)
		case name != "":
			icon(c, name, 15)
		}
		ui.Text(c, label).SingleLine()
		if trailing != "" {
			chevron := ui.Icon(c, icons[trailing]).Size(13, 13)
			if !(vibrantOn && style == secondaryButton) {
				chevron.TextColor(muted)
			}
		}
	})
	return b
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
	b := ui.ButtonBase(c.Key(key)).Label(label).Size(heightControl, heightControl).Radius(radiusControl).TextColor(tone.rest).Transition(colorTransition)
	if tipBelow {
		b.Description(label)
		ui.TooltipBase(c, b, func(tip ui.Element) {
			tip.MaxWidth(320).Padding(space1+1, space2).Radius(space1 + 1).Background(ink).TextColor(onInk).FontSize(fontSmall)
			tip.Shadow(0, 2, 8, 0, shadowOf(.2))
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
	rad := radiusControl + 2
	trackBg := well
	if vibrantOn {
		rad = 999
		if !appDark {
			trackBg = vibrantLightWell
		}
	}
	track := ui.Row(c.Key(key)).Padding(3).Gap(2).Background(trackBg).Radius(rad)
	if vibrantOn {
		border := vibrantBorder()
		if appDark {
			border = withAlpha(ui.Hex("#FFFFFF"), .14)
		}
		track.Border(1, border)
	}
	track.Children(func() {
		for i, name := range names {
			b := ui.ButtonBase(c.Key(fmt.Sprintf("%s-%d", key, i))).Label(name).Height(heightControl-4).Padding(0, space3).Radius(vibrantPillRadius()).TextColor(muted)
			if i == selected {
				segmentOn(b, canvas)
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

// selectedStyle fills the entry the learner is on: the accent washed into
// the canvas in a colour theme, the plain surface in the grayscale. The
// fill alone marks the selection; an outline around it would only fence
// the fill in.
func selectedStyle(b ui.Element) ui.Element {
	b.Current(ui.CurrentPage)
	if branded {
		if vibrantOn {
			return b.Background(accentSoft).Radius(999)
		}
		return b.Background(accentSoft)
	}
	return b.Background(surface)
}

// segmentOn styles the chosen option of a pill track: filled with the accent
// in a colour theme, else the tint (white, or a rainbow colour).
func segmentOn(b ui.Element, tint ui.Color) ui.Element {
	if branded {
		if vibrantOn {
			return b.LinearGradient(vibrantPrimaryGrad(90)).TextColor(onAccent).
				Shadow(0, 4, 12, 0, withAlpha(vibrantGlow(), .24))
		}
		return b.Background(accent).BorderColor(accent).TextColor(onAccent)
	}
	return b.Background(tint).TextColor(ink)
}

// selectedFill is the fill of a chosen tab: the accent wash, or the well.
func selectedFill() ui.Color {
	if branded {
		return accentSoft
	}
	return well
}
