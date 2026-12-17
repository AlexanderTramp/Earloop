package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// headerSegmented is the exclusive pill switch in a page header. It shares
// segmented's look, with a 36 high track of equal 60 wide options so it sits on
// the same line as the page's header buttons.
func headerSegmented(c *ui.Context, key string, names []string, selected int) int {
	clicked := -1
	ui.Row(c.Key(key)).Padding(space1).Gap(space1).Height(heightLarge).AlignItems(ui.Center).Background(well).Radius(radiusControl + 2).Children(func() {
		for i, name := range names {
			b := ui.ButtonBase(c.Key(fmt.Sprintf("%s-%d", key, i))).Label(name).Height(heightControl-4).MinWidth(60).Padding(0, space3).Radius(radiusControl).TextColor(muted)
			if i == selected {
				segmentOn(b, canvas)
			} else if b.Hovered() {
				b.TextColor(ink)
			}
			if b.Children(func() { ui.Text(c, name).FontSize(fontSmall).Bold().SingleLine() }).Clicked() {
				clicked = i
			}
		}
	})
	return clicked
}
