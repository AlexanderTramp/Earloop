package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// suggestionLife is how long a suggestion stays on screen when nobody answers
// it. It is longer than a notice because it asks for a decision.
const suggestionLife = 30 * time.Second

// suggestion is a question the app puts to the learner without interrupting
// them: a card floating over the corner of the page, with one action that
// does what it suggests, and a way to say no. It never changes anything by
// itself.
type suggestion struct {
	text   string
	action string
	run    func()
	// decline is the label of the button that says no for good; onDecline
	// remembers it, so that the same suggestion does not come back.
	decline   string
	onDecline func()
	// episode, when set, ties the suggestion to the episode it was made in.
	episode string
	since   time.Time
}

// suggest shows s in place of any suggestion still up.
func (a *app) suggest(s suggestion) {
	s.since = time.Time{}
	a.suggestion = &s
}

// suggestionCard draws the open suggestion, if it is still wanted: it goes
// when answered, when it has waited suggestionLife, or when the learner has
// left the episode it was about.
func (a *app) suggestionCard(c *ui.Context) {
	s := a.suggestion
	if s == nil {
		return
	}
	if s.episode != "" && (a.item() == nil || a.item().Episode.ID != s.episode) {
		a.suggestion = nil
		return
	}
	if s.since.IsZero() {
		s.since = c.Now()
	}
	rem := suggestionLife - c.Now().Sub(s.since)
	if rem <= 0 {
		a.suggestion = nil
		return
	}
	c.After(rem + 20*time.Millisecond)
	bottom := float32(playerBarHeight + space4)
	if a.page == pageStudy && a.workbenchPracticeActive() {
		bottom = playerBarHeight + 64
		if vibrantOn {
			bottom += space3 + 48
		} // second row of practice actions
	}
	if a.err != "" || a.notice != "" {
		bottom += 64 // clear of the toast
	}
	card := ui.Column(c.Key("suggestion")).Absolute().Right(space4).Bottom(bottom).MinWidth(toastMinWidth).MaxWidth(toastMaxWidth).Padding(space3, space3, space3, space4).Gap(space3).
		Background(canvas).Border(1, line).Radius(radiusCard).Shadow(0, 8, 24, 0, shadowOf(.16))
	if vibrantOn {
		card.Background(surface).Border(1, vibrantBorder()).Radius(22).Shadow(0, 12, 32, 0, withAlpha(ui.Hex("#4C1D95"), .16))
	}
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Start).Children(func() {
			ui.Text(c, s.text).Grow(1).Basis(0).MinWidth(0).FontSize(fontSmall).LineHeight(lineHeight).MaxLines(4)
			if toneIconAction(c, "suggestion-close", "知道了", "close", iconTone{rest: ink, hover: ink, hoverFill: pressed}).Clicked() {
				a.suggestion = nil
			}
		})
		ui.Row(c).FillWidth().Gap(space2).Children(func() {
			if button(c, "suggestion-action", s.action, "", primaryButton).Height(heightControl).Clicked() {
				a.suggestion = nil
				s.run()
			}
			if s.decline != "" && button(c, "suggestion-decline", s.decline, "", secondaryButton).Height(heightControl).Clicked() {
				a.suggestion = nil
				if s.onDecline != nil {
					s.onDecline()
				}
			}
		})
	})
}
