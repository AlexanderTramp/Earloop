package desktop

import (
	"fmt"

	"earloop/internal/progress"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// modeSwitch is the switch between watching, shadowing and dictation. An
// ability opens when the one before it is done: until then it shows a lock,
// and a click says what is left to do instead of opening it.
func (a *app) modeSwitch(c *ui.Context) {
	modes := offeredModes()
	current := a.item().Session.Mode
	buttons := make([]ui.Element, len(modes))
	ui.Row(c.Key("study-mode")).Padding(2).Gap(2).Background(well).Radius(radiusControl + 2).Children(func() {
		for i, mode := range modes {
			locked := !a.modeUnlocked(mode.value)
			b := ui.ButtonBase(c.Key(fmt.Sprintf("study-mode-%d", i))).Label(mode.name).Height(heightControl-4).Padding(0, space3).Gap(space1).Radius(radiusControl).TextColor(muted)
			if mode.value == current {
				b.Background(modeTint(i)).Border(1, line).TextColor(ink)
			} else if b.Hovered() {
				b.TextColor(ink)
			}
			buttons[i] = b
			if b.Children(func() {
				if locked {
					icon(c, "lock", 12)
				}
				ui.Text(c, mode.name).FontSize(fontSmall).Bold().SingleLine()
			}).Clicked() {
				a.chooseMode(mode.value)
			}
		}
	})
	for i, mode := range modes {
		if a.lockHint == mode.value {
			a.lockHintCard(c, buttons[i], mode.value)
		}
	}
}

// chooseMode switches to an ability that is open, and opens the hint of one
// that is locked.
func (a *app) chooseMode(mode study.Mode) {
	if a.modeUnlocked(mode) {
		a.lockHint = ""
		a.setMode(mode)
		return
	}
	a.lockHint = mode
}

// lockHintCard is the card under a locked ability: how far the ability before
// it is, as a ring, and what is left to do. It closes when the ability opens.
func (a *app) lockHintCard(c *ui.Context, anchor ui.Element, mode study.Mode) {
	if a.modeUnlocked(mode) {
		a.lockHint = ""
		return
	}
	need := progress.Prerequisite(mode, a.offeredFor(a.item().Episode))
	fraction := a.fractionOf(need)
	open := true
	ui.PopoverBase(c.Key("lock-hint"), anchor, &open, func(panel ui.Element) {
		panel.Width(300).Padding(space4).Margin(space2, 0, 0, 0).Background(canvas).Border(1, line).Radius(radiusCard).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .12))
		ui.Row(c).FillWidth().Gap(space4).AlignItems(ui.Center).Children(func() {
			progressRing(c, progress.Completion(need, fraction))
			ui.Column(c).Grow(1).Gap(space1).Children(func() {
				ui.Text(c, fmt.Sprintf("先完成「%s」", modeName(need))).FontSize(fontTitle).Bold().MaxLines(2)
				note(c, a.unlockRequirement(need, mode)).MaxLines(4)
			})
		})
	})
	if !open {
		a.lockHint = ""
	}
}

// unlockRequirement says what finishing an ability takes, and how far the
// learner is.
func (a *app) unlockRequirement(need, unlocks study.Mode) string {
	if need == study.Watch {
		return fmt.Sprintf("完整看完这一集（进度 %d%%），即可解锁「%s」。", int(progress.Completion(need, a.fractionOf(need))*100), modeName(unlocks))
	}
	segments := a.item().Episode.Segments
	done := int(a.fractionOf(need)*float64(len(segments)) + .5)
	return fmt.Sprintf("需要 %d 句跟读达标才能解锁「%s」，目前 %d / %d 句。", progress.Needed(len(segments)), modeName(unlocks), done, len(segments))
}

// modeTint is the fill of the selected ability: white, or in the rainbow theme
// a colour of its own for each of the three.
func modeTint(i int) ui.Color {
	if rainbowOn {
		return []ui.Color{rainbowPastels[3], rainbowPastels[5], rainbowPastels[1]}[i%3]
	}
	return canvas
}
