package desktop

import (
	"fmt"

	"earloop/internal/progress"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// Shared-element identities for mode-switch motion: modeSwitchMatch flies the
// segmented control between the floating bottom dock and the right workbench,
// while modePillMatch slides the active accent capsule smoothly across segments.
type (
	modeSwitchMatch struct{}
	modePillMatch   struct{}
)

var (
	modeSwitchFly = ui.ElementTransition{Animation: &ui.Smooth, Match: modeSwitchMatch{}, Fly: true}
	modePillSlide = ui.ElementTransition{Animation: &ui.Snappy, Match: modePillMatch{}}
)

// modeIcons are the drawings of the three study modes.
var modeIcons = map[study.Mode]string{study.Watch: "headphones", study.Shadow: "mic", study.Dictation: "pen"}

// modeSwitchWidth is the width of the mode switch: three equal text segments.
const modeSwitchWidth float32 = 228

// modeSwitch is the three study modes as equal-width text segments on a quiet
// gray track, one click apart. Only the chosen one is filled, with the theme's
// accent; the others carry no icon, outline or colour of their own. An ability
// opens when the one before it is done: until then its segment shows a lock,
// and choosing it says what is left to do instead of opening it. The finer
// choice within a mode stays in a menu (practiceMethodMenu).
func (a *app) modeSwitch(c *ui.Context) {
	modes := offeredModes()
	current := a.item().Session.Mode
	selected := 0
	for i, mode := range modes {
		if mode.value == current {
			selected = i
		}
	}
	shown := selected
	parts := ui.SegmentedBase(c.Key("study-mode"), &selected, len(modes))
	trackRad := radiusControl + space1
	segRad := radiusControl
	trackBg := well
	if vibrantOn {
		trackRad = 999
		segRad = 999
		trackBg = surface
	}
	track := parts.Track.Label("学习方式").Padding(space1).Gap(space1).Radius(trackRad).Background(trackBg).Shrink(0).Transition(modeSwitchFly)
	if vibrantOn {
		track.Border(1, vibrantBorder()).Shadow(0, 6, 18, 0, withAlpha(ui.Hex("#4C1D95"), .06))
	}
	track.Children(func() {
		for i, mode := range modes {
			locked := !a.modeUnlocked(mode.value)
			seg := parts.Segment(i).Label(mode.name).Height(heightControl-space1).Padding(0, space2).Gap(space1).Radius(segRad).TextColor(muted).Transition(colorTransition)
			switch {
			case i == shown:
				seg.TextColor(onAccent)
			case seg.Hovered():
				seg.TextColor(ink).Background(pressed)
			}
			seg.Children(func() {
				if i == shown {
					pill := ui.Box(c.Key("mode-pill")).Absolute().Left(0).Right(0).Top(0).Bottom(0).ZIndex(-1).Radius(segRad).IgnoreInput(true).Transition(modePillSlide)
					if vibrantOn {
						pill.LinearGradient(vibrantPrimaryGrad(90))
					} else {
						pill.Background(accent)
					}
				}
				ui.Row(c).ZIndex(1).Gap(space1).AlignItems(ui.Center).Children(func() {
					if locked {
						ui.Icon(c, icons["lock"]).Size(12, 12).TextColor(muted)
					}
					text := ui.Text(c, mode.name).FontSize(fontSmall).Bold().SingleLine()
					if i == shown {
						text.TextColor(onAccent)
					}
				})
			})
		}
	})
	w := modeSwitchWidth
	if vibrantOn {
		w = 264
	}
	parts.Track.FillEqually().Width(w)
	if selected != shown {
		a.chooseMode(modes[selected].value)
	}
	if a.lockHint != "" {
		a.lockHintCard(c, parts.Track, a.lockHint)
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
