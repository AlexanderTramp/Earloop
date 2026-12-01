package desktop

import "github.com/egoist/mygo/ui"

// scoped fades and lifts a page in when the learner switches between the
// normal page and focus practice. The page the app opens on does not animate.
func (a *app) scoped(page ui.Element) ui.Element {
	if a.scopeSwitched {
		return page.Transition(practiceSwap)
	}
	return page
}

// scopeSwitch is the switch between the normal page and focus practice. It
// sits at the right end of the page bar on both pages, so it stays under the
// pointer when the page changes, and it is the only way in or out of focus
// practice.
func (a *app) scopeSwitch(c *ui.Context) {
	selected := 0
	if a.practiceActive() {
		selected = 1
	}
	track := segmentedChoice(c.Key("scope-switch"), "界面模式", &selected, []string{"普通", "专注"}, 132, fontBody)
	track.OnChange(func() {
		if selected == 1 {
			a.openFocus(true)
		} else {
			a.exitFocus()
		}
	})
	// Focus practice needs sentences to practise: without them the switch is
	// off, as the button it replaced was.
	if !a.practiceActive() && !a.canFocus() {
		track.Disabled(true)
	}
}

// canFocus says that the open episode has sentences to practise.
func (a *app) canFocus() bool {
	item := a.item()
	return item != nil && len(item.Episode.Segments) > 0
}
