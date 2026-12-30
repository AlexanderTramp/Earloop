package desktop

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"earloop/internal/source"
)

// noticeLife is how long a notice floats before it goes away by itself.
// Errors stay until closed: they are the ones that must not be missed.
const noticeLife = 4 * time.Second

// Toast width limits: wide enough for one line of a typical message.
const (
	toastMinWidth float32 = 280
	toastMaxWidth float32 = 520
)

// toast floats the current error or notice over the bottom right corner of the
// page, above whatever is there. A notice fades after noticeLife.
func (a *app) toast(c *ui.Context) {
	if rem := a.expireNotice(c.Now()); rem > 0 {
		c.After(rem + 20*time.Millisecond)
	}
	switch {
	case a.err != "":
		a.toastBox(c, a.err, true)
	case a.notice != "":
		a.toastBox(c, a.notice, false)
	}
}

// expireNotice clears a notice that has been up for noticeLife. The first frame
// that sees a new notice starts its clock on the UI timeline and returns the
// remaining duration so the caller schedules a redraw with c.After.
func (a *app) expireNotice(now time.Time) time.Duration {
	if a.notice != a.noticeShown {
		a.noticeShown, a.noticeSince = a.notice, now
	}
	if a.notice == "" {
		return 0
	}
	rem := noticeLife - now.Sub(a.noticeSince)
	if rem <= 0 {
		a.notice, a.noticeShown = "", ""
		return 0
	}
	return rem
}

// toastText returns text as the toast shows it. A URL loses its query and
// fragment: it carries credentials, and its unbreakable length would otherwise
// push the close button out of the card.
func toastText(text string) string {
	return logURL.ReplaceAllStringFunc(text, redactLogURL)
}

// settingsPointerPrefix starts a pointer to a settings page in a message, such
// as 「设置 → 订阅与平台 → YouTube 登录状态」: the page name follows the arrow.
const settingsPointerPrefix = "设置 → "

// settingsLink returns the settings page a message points the learner to, so
// the toast can offer to open it. Only the first pointer that names a real
// page counts. 「系统设置 → …」 is macOS's own, so it never counts.
func settingsLink(text string) (settingsTab, string, bool) {
	for rest := text; ; {
		i := strings.Index(rest, settingsPointerPrefix)
		if i < 0 {
			return 0, "", false
		}
		system := strings.HasSuffix(rest[:i], "系统")
		rest = rest[i+len(settingsPointerPrefix):]
		if system {
			continue
		}
		for _, tab := range settingsTabs {
			if strings.HasPrefix(rest, tab.name) {
				return tab.value, tab.name, true
			}
		}
	}
}

// toastAction is a button of the toast: its label and what it does.
type toastAction struct {
	key, label string
	do         func()
}

// toastActions are the buttons the message calls for: the settings page it
// names, or for a browser access guide the system pane.
func (a *app) toastActions(c *ui.Context, text string) []toastAction {
	if tab, name, ok := settingsLink(text); ok {
		var acts []toastAction
		if strings.Contains(text, "抖音登录状态") {
			acts = append(acts, toastAction{"toast-douyin-sign-in", "在应用内登录抖音", func() {
				a.err, a.notice, a.noticeShown = "", "", ""
				a.openDouyinLogin()
			}})
		}
		acts = append(acts, toastAction{"toast-open-settings", "前往" + name, func() {
			a.err, a.notice, a.noticeShown = "", "", ""
			if tab == settingsAI && strings.Contains(text, "离线翻译") {
				a.openLocalModels()
				return
			}
			a.openSettings(tab)
		}})
		return acts
	}
	if _, ok := source.BrowserAccessSettingsURL(text); ok {
		// The steps stay on the card while the learner is in System Settings.
		return []toastAction{{"toast-open-settings", browserAccessLabel, func() { a.openBrowserAccessSettings(c, text) }}}
	}
	return nil
}

// toastLink draws the buttons of the message. They are filled like every
// secondary button, in the colours of the card they sit on; on the dark
// error card an outline keeps them legible.
func (a *app) toastLink(c *ui.Context, text string, isError bool) {
	for _, act := range a.toastActions(c, text) {
		b := ui.ButtonBase(c.Key(act.key)).Label(act.label).Height(heightControl).Padding(0, space3).Radius(radiusControl).FontSize(fontSmall).Shrink(0)
		switch {
		case isError:
			b.TextColor(onInk).Border(1, onInkMuted)
			if b.Hovered() {
				b.Background(inkHover)
			}
		case vibrantOn:
			applyVibrantSecondary(b, b.Hovered(), b.Pressed())
		default:
			b.TextColor(ink).Background(well)
			if b.Hovered() {
				b.Background(pressed)
			}
		}
		if b.Children(func() { ui.Text(c, act.label).SingleLine() }).Clicked() {
			act.do()
		}
	}
}

// toastBottom is the distance of the toast from the window's bottom edge: the
// window margin, plus the player bar where one stands at the foot of the page.
// The study page has none, so the toast keeps to the margin there and stays
// below the sentences of the list, not on top of them.
func (a *app) toastBottom() float32 {
	if a.page == pageStudy {
		return space4
	}
	return playerBarHeight + space4
}

// toastMaxLines is how many lines of a message the toast shows. A recovery
// guide is shown whole: cutting it would hide the step the learner needs.
func toastMaxLines(text string) int {
	if source.IsBrowserAccessGuide(text) {
		return 0
	}
	return 3
}

// toastBox draws the card. An error is inverted (white on black) to keep its
// rank in a grayscale interface; a notice is a white card.
func (a *app) toastBox(c *ui.Context, text string, isError bool) {
	fg, bg := ink, canvas
	tone := iconTone{rest: ink, hover: ink, hoverFill: pressed}
	if isError {
		fg, bg = onInk, ink
		tone = iconTone{rest: onInk, hover: onInk, hoverFill: inkHover}
	}
	box := ui.Row(c.Key("toast")).Absolute().Right(space4).Bottom(a.toastBottom()).MinWidth(toastMinWidth).MaxWidth(toastMaxWidth).Padding(space2, space2, space2, space4).Gap(space3).
		Background(bg).Border(1, line).Radius(radiusCard).Shadow(0, 8, 24, 0, shadowOf(.16)).AlignItems(ui.Center)
	if vibrantOn {
		box.Radius(22)
		if isError {
			box.Border(1, withAlpha(vibrantRose, .55)).Shadow(0, 12, 30, 0, withAlpha(ui.Hex("#2A1024"), .28))
		} else {
			box.Background(surface).Border(1, vibrantBorder()).Shadow(0, 12, 32, 0, withAlpha(ui.Hex("#4C1D95"), .16))
		}
	}
	box.Children(func() {
		ui.Text(c, toastText(text)).Grow(1).Basis(0).MinWidth(0).FontSize(fontSmall).LineHeight(lineHeight).TextColor(fg).MaxLines(toastMaxLines(text))
		a.toastLink(c, text, isError)
		label := "知道了"
		if isError {
			label = "关闭"
		}
		if toneIconAction(c, "dismiss-banner", label, "close", tone).Clicked() {
			if isError {
				a.err = ""
			} else {
				a.notice, a.noticeShown = "", ""
			}
		}
	})
}
