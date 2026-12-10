package desktop

import (
	"fmt"

	"earloop/internal/library"
	"github.com/egoist/mygo/ui"
)

// recentShown is how many episodes the recent list offers.
const recentShown = 4

// recentCardMinWidth is the narrowest a card of the recent list gets.
const recentCardMinWidth float32 = 220

// recentColumns is how many columns n cards take in a width: they fill one
// line when they fit, and otherwise two lines of two, never a line with one
// left over.
func recentColumns(n int, room float32) int {
	fit := int((room + libraryGap) / (recentCardMinWidth + libraryGap))
	switch {
	case n >= 4:
		if fit >= 4 {
			return 4
		}
		return min(2, max(fit, 1))
	case n == 3:
		if fit >= 3 {
			return 3
		}
		return 1
	}
	// One or two cards keep the width one of two has.
	return min(2, max(fit, 1))
}

// homeRoom is the width the home page leaves for its content: the window
// without the sidebar, which folds into a rail, and the page's padding.
func (a *app) homeRoom(c *ui.Context) float32 {
	width, _ := c.Size()
	return width - a.sidebarSpan() - 2*space5 - space4
}

// homeRecentSection lists the episodes the learner has practised lately, other
// than the one the main card continues, to change between a few at a click.
func (a *app) homeRecentSection(c *ui.Context) {
	main := a.suggestedPractice().index
	var shown []int
	for _, i := range a.recentItems(len(a.items)) {
		if i != main && a.homePracticeReady(i) && studied(a.items[i]) {
			shown = append(shown, i)
		}
		if len(shown) == recentShown {
			break
		}
	}
	if len(shown) == 0 {
		return
	}
	cols := recentColumns(len(shown), a.homeRoom(c))
	ui.Column(c.Key("home-recent")).FillWidth().Gap(space2).Children(func() {
		title(c, "最近学习")
		for _, row := range cardRows(len(shown), cols) {
			ui.Grid(c.Key(fmt.Sprintf("home-recent-row-%d", row[0]))).Columns(cols).Gap(libraryGap).FillWidth().Children(func() {
				for _, i := range shown[row[0]:row[1]] {
					a.recentCard(c, i)
				}
			})
		}
	})
}

// recentCard opens an episode where it was left. A title cut short is shown
// whole on hover.
func (a *app) recentCard(c *ui.Context, i int) {
	item := a.items[i]
	b := ui.ButtonBase(c.Key("recent-"+item.Episode.ID)).Label("打开 "+item.Episode.Title).Tooltip(item.Episode.Title).FillWidth().Padding(space3).Background(surface).Border(1, line).Radius(radiusCard).Justify(ui.Start)
	if b.Hovered() {
		b.Background(well)
	}
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			a.thumb(c, a.episodeThumb(item.Episode), "headphones", 64, 64)
			ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
				ui.Text(c, item.Episode.Title).FontSize(fontBody).Bold().MaxLines(2).TextAlign(ui.Start)
				caption(c, a.recentPosition(item)).SingleLine()
				a.recentMode(c, item)
			})
		})
	}).OnClick(func() {
		s := practiceSuggestion(item)
		s.index = i
		a.openHomePractice(s)
	})
}

// recentMode names the way the episode was last practised, in the hue of that
// mode: its icon and its name, so the hue never stands alone.
func (a *app) recentMode(c *ui.Context, item library.Item) {
	mode := item.Session.Mode
	tint := roleOf(modeRole(mode))
	ui.Row(c).Gap(space1).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icons[modeIcons[mode]]).Size(12, 12).TextColor(tint.fg)
		ui.Text(c, modeName(mode)).FontSize(fontCaption).Bold().TextColor(tint.fg).SingleLine()
	})
}

// recentPosition is where an episode was left, in whole sentences.
func (a *app) recentPosition(item library.Item) string {
	units := a.homeUnitsOf(item.Episode)
	cur := unitIndexAt(units, blockIndexIn(item.Episode.Segments, item.Session.SegmentID))
	return fmt.Sprintf("全篇第 %d / %d 句", max(cur, 0)+1, len(units))
}
