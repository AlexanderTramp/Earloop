package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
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
	a.expireNotice(time.Now())
	switch {
	case a.err != "":
		a.toastBox(c, a.err, true)
	case a.notice != "":
		a.toastBox(c, a.notice, false)
	}
}

// expireNotice clears a notice that has been up for noticeLife. The first frame
// that sees a new notice starts its clock and arranges for a frame when it is
// due, since nothing else may redraw the window by then.
func (a *app) expireNotice(now time.Time) {
	if a.notice != a.noticeShown {
		a.noticeShown, a.noticeSince = a.notice, now
		if a.notice != "" && a.win != nil {
			win := a.win
			time.AfterFunc(noticeLife+100*time.Millisecond, win.Invalidate)
		}
	}
	if a.notice != "" && now.Sub(a.noticeSince) >= noticeLife {
		a.notice, a.noticeShown = "", ""
	}
}

// toastText returns text as the toast shows it. A URL loses its query and
// fragment: it carries credentials, and its unbreakable length would otherwise
// push the close button out of the card.
func toastText(text string) string {
	return logURL.ReplaceAllStringFunc(text, redactLogURL)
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
	ui.Row(c.Key("toast")).Absolute().Right(space4).Bottom(playerBarHeight+space4).MinWidth(toastMinWidth).MaxWidth(toastMaxWidth).Padding(space2, space2, space2, space4).Gap(space3).
		Background(bg).Border(1, line).Radius(radiusCard).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .16)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, toastText(text)).Grow(1).Basis(0).MinWidth(0).FontSize(fontSmall).LineHeight(lineHeight).TextColor(fg).MaxLines(3)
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
