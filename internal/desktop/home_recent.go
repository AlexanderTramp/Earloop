package desktop

import (
	"fmt"

	"earloop/internal/library"
	"github.com/egoist/mygo/ui"
)

// recentShown is how many episodes the recent list offers.
const recentShown = 4

// homeWidth is the width the browsing page gives its content: the window
// without the sidebar, which folds into a rail, and the page's padding.
func (a *app) homeWidth(c *ui.Context) float32 {
	width, _ := c.Size()
	return width - a.sidebarSpan() - 2*space5
}

// homeRoom is homeWidth without the room a scroll bar takes.
func (a *app) homeRoom(c *ui.Context) float32 {
	return a.homeWidth(c) - space4
}

// recentIndices lists the episodes the learner practised lately, other than
// the one the main card continues.
func (a *app) recentIndices() []int {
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
	return shown
}

// recentRows is the compact list of recent episodes: a cover, the title, where
// the episode was left, and a chevron, separated by inset hairlines.
func (a *app) recentRows(c *ui.Context, indices []int) {
	ui.Column(c.Key("recent-rows")).FillWidth().Children(func() {
		for n, i := range indices {
			if n > 0 {
				insetDivider(c)
			}
			a.recentRow(c, i)
		}
	})
}

// recentRow opens an episode where it was left. A title cut short is shown
// whole on hover.
func (a *app) recentRow(c *ui.Context, i int) {
	item := a.items[i]
	b := ui.ButtonBase(c.Key("recent-"+item.Episode.ID)).Label("打开 "+item.Episode.Title).Tooltip(item.Episode.Title).
		FillWidth().MinWidth(0).MinHeight(52).Padding(space2, 0).Radius(radiusControl).Justify(ui.Start).TextColor(ink)
	if b.Hovered() {
		b.Background(well)
	}
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(48, 48).Shrink(0).Children(func() {
				a.thumb(c, a.episodeThumb(item.Episode), "headphones", 48, 48)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, item.Episode.Title).FontSize(fontBody).Bold().SingleLine().TextAlign(ui.Start)
				caption(c, a.recentPosition(item)).SingleLine()
			})
			ui.Icon(c, icons["chevron"]).Size(13, 13).TextColor(muted)
		})
	})
	if b.Clicked() {
		s := practiceSuggestion(item)
		s.index = i
		a.openHomePractice(s)
	}
}

// recentPosition is where an episode was left, in whole sentences.
func (a *app) recentPosition(item library.Item) string {
	units := a.homeUnitsOf(item.Episode)
	cur := unitIndexAt(units, blockIndexIn(item.Episode.Segments, item.Session.SegmentID))
	return fmt.Sprintf("全篇第 %d / %d 句", max(cur, 0)+1, len(units))
}
