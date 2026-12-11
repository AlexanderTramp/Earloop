package desktop

import "github.com/egoist/mygo/ui"

const emptyStateIconSize float32 = 40

// emptyState composes Column, Icon and Text: MyGo v0.11.1 has no
// inline empty-state widget. The page owns any action that can fill it.
func emptyState(c *ui.Context, glyph, message string, action func()) {
	emptyStateBox(c).Grow(1).Center().Children(func() {
		emptyStateMessage(c, glyph, message)
		if action != nil {
			action()
		}
	})
}

// A virtual list row has intrinsic height, not a share of the viewport.
func emptyListRow(c *ui.Context, glyph, message string) {
	emptyStateBox(c).Children(func() {
		emptyStateMessage(c, glyph, message)
	})
}

func emptyStateBox(c *ui.Context) ui.Element {
	return ui.Column(c.Key("empty-state")).FillWidth().AlignItems(ui.Center).Gap(space3).Padding(space5, space3)
}

func emptyStateMessage(c *ui.Context, glyph, message string) {
	ui.Icon(c, icons[glyph]).FontSize(emptyStateIconSize).TextColor(muted)
	note(c, message).FontSize(fontHeading).TextAlign(ui.Center)
}
