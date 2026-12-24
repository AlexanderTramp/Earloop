package desktop

import "github.com/egoist/mygo/ui"

// subpageHeaderRow is the three-part arrangement shared by every non-first-
// level page: the return path and its title at the start, the page's main
// switch or progress in the middle, and its actions at the end. The two
// flexible gaps echo the lobby navigation island, so a subpage's header reads
// as the same kind of bar without repeating the global navigation.
func subpageHeaderRow(c *ui.Context, key string, start, middle, end func()) {
	ui.Row(c.Key(key)).FillWidth().Grow(1).AlignItems(ui.Center).Gap(space2 + 2).Children(func() {
		// The ends take an equal share of the bar, so the middle group sits
		// on the header's centre line as it does in the lobby navigation.
		ui.Row(c.Key(key + "-start")).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(space2 + 2).Children(start)
		if middle != nil {
			ui.Row(c.Key(key + "-middle")).Shrink(0).AlignItems(ui.Center).Children(middle)
		}
		ui.Row(c.Key(key + "-end")).Grow(1).MinWidth(0).Justify(ui.End).AlignItems(ui.Center).Gap(space2).Children(func() {
			if end != nil {
				end()
			}
		})
	})
}
