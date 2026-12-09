package desktop

import (
	"fmt"

	"earloop/internal/progress"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// modeSwitch is the menu that chooses between watching, shadowing and
// dictation, and shows the chosen one. An ability opens when the one before it
// is done: until then the menu marks it, and choosing it says what is left to
// do instead of opening it. style and height are those of the other buttons
// of the row it stands in.
func (a *app) modeSwitch(c *ui.Context, style buttonStyle, height float32) {
	modes := offeredModes()
	current := a.item().Session.Mode
	name := modeName(current)
	b := selectButtonIn(c, "study-mode", name, style).Height(height).Label("学习方式").Tooltip("学习方式：" + name)
	if style == groupedButton {
		b.Padding(0, space2)
	}
	b.PopoverMenuButton(func(m *ui.Menu) {
		for _, mode := range modes {
			item := m.Item(mode.name).Radio(mode.value == current)
			if !a.modeUnlocked(mode.value) {
				item.Subtitle("未解锁")
			}
			if item.Chosen() {
				a.chooseMode(mode.value)
			}
		}
	})
	if a.lockHint != "" {
		a.lockHintCard(c, b, a.lockHint)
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
		panel.Width(300).Padding(space4).Margin(space2, 0, 0, 0).Background(canvas).Border(1, line).Radius(radiusCard).Shadow(0, 8, 24, 0, shadowOf(.12))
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
