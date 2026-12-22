package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// posterFooterHeight is the white text foot of every media poster card: the
// title and its progress line, the same in the lobby, the library and a show.
const posterFooterHeight float32 = 92

// posterCardSpec is one media card: a cover picture, one badge over it and a
// white foot with the title and progress. The lobby's recent list, the local
// library and a channel's episodes draw the same card through it.
type posterCardSpec struct {
	key, label, title string
	cover             string
	placeholder       string
	height            float32
	badge             []string
	badgeBg, badgeFg  ui.Color
	selected          bool
	fraction          float32
	bottomBadge       string
	// topRight adds a control beside the badge, as the library's pick check
	// or its more menu.
	topRight func()
	// coverExtra adds an overlay to the cover, as a channel's own badge.
	coverExtra func()
	click      func()
}

// posterBadgeColors returns the badge colours of a status: a passed episode
// is mint, one being learned wears the accent, everything else the dark scrim
// over the cover.
func posterBadgeColors(status string) (bg, fg ui.Color) {
	switch status {
	case "已通关":
		return ui.Hex("#00D69F"), ui.Hex("#052E20")
	case "学习中":
		return accent, ui.Hex("#FFFFFF")
	}
	return withAlpha(ui.Hex("#0B071C"), .58), ui.Hex("#FFFFFF")
}

// posterCard draws one media card in the vibrant look: a white surface whose
// colour comes from its cover, with a white foot for the title and progress.
func (a *app) posterCard(c *ui.Context, spec posterCardSpec) ui.Element {
	card := ui.ButtonBase(c.Key(spec.key)).Label(spec.label).Tooltip(spec.title).
		FillWidth().Height(spec.height).Radius(20).Clip().
		Background(surface).Border(1, vibrantBorder()).
		Shadow(0, 10, 22, 0, withAlpha(ui.Hex("#171429"), .10))
	if spec.selected {
		card.Border(2.5, accent).Shadow(0, 14, 26, 0, withAlpha(accent, .26))
	} else if card.Hovered() {
		card.Border(2, accent).Shadow(0, 14, 26, 0, withAlpha(accent, .18))
	}
	pressFeedback(card, card.Pressed())
	bg, fg := spec.badgeBg, spec.badgeFg
	if bg == (ui.Color{}) {
		bg, fg = posterBadgeColors("")
	}
	card.Children(func() {
		ui.Column(c).Fill().Children(func() {
			ui.Box(c).FillWidth().Height(max(spec.height-posterFooterHeight, 0)).Shrink(0).Clip().Background(well).Children(func() {
				if spec.cover != "" {
					if bmp := a.thumbImageAt(spec.cover, 640); bmp != nil {
						ui.Image(c, bmp).Fill().Fit(ui.Cover)
					} else if spec.placeholder != "" {
						ui.Box(c).Fill().Center().Children(func() { icon(c, spec.placeholder, 26) })
					}
				} else if spec.placeholder != "" {
					ui.Box(c).Fill().Center().Children(func() { icon(c, spec.placeholder, 26) })
				}
				if len(spec.badge) > 0 || spec.topRight != nil {
					ui.Row(c).Absolute().Left(12).Right(12).Top(12).Gap(6).AlignItems(ui.Center).Children(func() {
						if len(spec.badge) > 0 {
							ui.Row(c).Padding(4, 10).Radius(999).Background(bg).Gap(4).AlignItems(ui.Center).Children(func() {
								for _, part := range spec.badge {
									if part != "" {
										ui.Text(c, part).FontSize(11).Bold().TextColor(fg).SingleLine()
									}
								}
							})
						}
						ui.Box(c).Grow(1)
						if spec.topRight != nil {
							spec.topRight()
						}
					})
				}
				if spec.bottomBadge != "" {
					ui.Row(c).Absolute().Left(12).Bottom(10).Padding(3, 9).Radius(999).Background(withAlpha(ui.Hex("#0B071C"), .58)).Children(func() {
						ui.Text(c, spec.bottomBadge).FontSize(10).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
					})
				}
				if spec.coverExtra != nil {
					spec.coverExtra()
				}
			})
			ui.Column(c).FillWidth().Grow(1).Padding(12, 14, 12, 14).Justify(ui.SpaceBetween).Gap(8).Children(func() {
				ui.Text(c, spec.title).FillWidth().FontSize(14).Bold().LineHeight(1.35).TextColor(ink).MaxLines(2).TextAlign(ui.Start).Tooltip(spec.title)
				ui.Row(c).FillWidth().Height(6).Radius(999).Background(withAlpha(ink, .08)).Clip().Children(func() {
					if spec.fraction > 0 {
						ui.Box(c).Grow(spec.fraction).FillHeight().Radius(999).Background(accent)
					}
					ui.Box(c).Grow(max(1-spec.fraction, .001))
				})
			})
		})
	})
	if spec.click != nil {
		card.OnClick(spec.click)
	}
	return card
}

// posterPercent is the label of a card's progress: "40%".
func posterPercent(pct int) string { return fmt.Sprintf("%d%%", pct) }
