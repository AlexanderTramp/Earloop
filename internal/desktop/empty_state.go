package desktop

import "github.com/egoist/mygo/ui"

const emptyStateIconSize float32 = 40

// emptyState composes Column, Icon and Text: MyGo v0.11.1 has no
// inline empty-state widget. The page owns any action that can fill it.
func emptyState(c *ui.Context, glyph, message string, action func()) {
	emptyStateBox(c).Grow(1).Center().Children(func() {
		if vibrantOn {
			vibrantEmptyCard(c, glyph, message, action)
			return
		}
		emptyStateMessage(c, glyph, message)
		if action != nil {
			action()
		}
	})
}

// A virtual list row has intrinsic height, not a share of the viewport.
func emptyListRow(c *ui.Context, glyph, message string) {
	emptyStateBox(c).Children(func() {
		if vibrantOn {
			vibrantEmptyCard(c, glyph, message, nil)
			return
		}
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

func vibrantEmptyCard(c *ui.Context, glyph, message string, action func()) {
	var grad ui.LinearGradient
	var halo, glow ui.Color
	switch glyph {
	case "review":
		grad = vibrantTealBlueGrad(135)
		halo, glow = ui.Hex("#ECFDF5"), vibrantBlue
	case "bookmark":
		grad = ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: ui.Hex("#A855F7"), At: 0}, {Color: vibrantRose, At: 1}}}
		halo, glow = ui.Hex("#F5F3FF"), vibrantViolet
	case "search":
		grad = ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: vibrantSky, At: 0}, {Color: ui.Hex("#4F46E5"), At: 1}}}
		halo, glow = ui.Hex("#EFF6FF"), vibrantBlue
	case "history":
		grad = ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: ui.Hex("#FF9F43"), At: 0}, {Color: ui.Hex("#EA580C"), At: 1}}}
		halo, glow = ui.Hex("#FFF7ED"), ui.Hex("#EA580C")
	default:
		grad = vibrantPrimaryGrad(135)
		halo, glow = ui.Hex("#FFF1F2"), vibrantRose
	}
	if appDark {
		halo = withAlpha(glow, .18)
	}
	card := ui.Column(c.Key("empty-card")).FillWidth().MaxWidth(420).Padding(34, 36).Gap(16).
		AlignItems(ui.Center).Radius(26)
	softCard(card)
	card.Children(func() {
		// Concentric vibrant gradient icon medallion
		ui.Box(c).Size(76, 76).Radius(24).Background(halo).Center().Children(func() {
			ui.Box(c).Size(54, 54).Radius(17).LinearGradient(grad).
				Shadow(0, 10, 22, 0, withAlpha(glow, .28)).Center().Children(func() {
				ui.Icon(c, icons[glyph]).Size(26, 26).TextColor(ui.Hex("#FFFFFF"))
			})
		})
		ui.Text(c, message).FontSize(16).Bold().TextColor(ink).TextAlign(ui.Center).LineHeight(1.45)
		if action != nil {
			ui.Box(c).Padding(space1, 0, 0, 0).Children(action)
		}
	})
}
