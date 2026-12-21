package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// topNavIsland renders the approved Figma 01C / 01B floating glass navigation
// island across browsing pages when the vibrant Earloop theme is active,
// replacing the legacy left utility sidebar.
func (a *app) topNavIsland(c *ui.Context) {
	bar := c.TitleBar()
	// Full generous 62px floating island with 14px top breathing room and space5
	// side margins aligned with the page cards below.
	topPad := float32(14)
	leftPad := float32(18)
	if bar.Left > 0 {
		leftPad = max(bar.Left-space5+14, 86)
	}
	islandBg := withAlpha(ui.Hex("#FFFFFF"), .94)
	islandBorder := vibrantLightBorder
	islandShadow := withAlpha(ui.Hex("#4C1D95"), .08)
	if appDark {
		islandBg = withAlpha(ui.Hex("#FFFFFF"), .08)
		islandBorder = withAlpha(ui.Hex("#FFFFFF"), .16)
		islandShadow = withAlpha(ui.Hex("#000000"), .35)
	}

	ui.Row(c.Key("top-nav-wrap")).FillWidth().Padding(topPad, space5, space2, space5).Shrink(0).DragWindow().Children(func() {
		ui.Row(c.Key("top-nav-island")).FillWidth().Height(62).Padding(0, 18, 0, leftPad).Gap(space3).
			AlignItems(ui.Center).Radius(999).Background(islandBg).Border(1, islandBorder).
			Shadow(0, 10, 28, 0, islandShadow).DragWindow().Children(func() {

			// Left: Official Black-Square Earloop App Icon + Bold Brand (matching Figma 01C 1:1)
			brandBtn := ui.ButtonBase(c.Key("open-home")).Label("首页").Height(40).Padding(0, space2).Radius(999).TextColor(ink).Shrink(0)
			if brandBtn.Hovered() {
				brandBtn.Background(well)
			}
			if brandBtn.Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(30, 30).Radius(8).Background(ui.Hex("#0D0D0D")).Border(1, withAlpha(ui.Hex("#FFFFFF"), .18)).Center().Children(func() {
						ui.Icon(c, brandMark()).Size(20, 20).TextColor(ui.Hex("#FFFFFF"))
					})
					ui.Text(c, "Earloop").FontSize(17).Bold().SingleLine()
				})
			}).Clicked() {
				a.page = pageHome
			}

			ui.Box(c).Grow(1)

			// Center: 5 High-Energy Tactile Navigation Pill Tabs with Semantic Micro-Icons
			due := a.reviewDueCount()
			tabs := []struct {
				key, label, glyph string
				iconTint          ui.Color
				active            bool
				badge             int
				open              func()
			}{
				{"island-home", "学习大厅", "home", ui.Hex("#E8346D"), a.page == pageHome, 0, func() { a.page = pageHome }},
				{"open-reviews", "复习", "review", ui.Hex("#0284C7"), a.page == pageReviews, due, func() { a.page = pageReviews }},
				{"open-library", "素材与订阅", "library", ui.Hex("#EA580C"), a.page == pageLibrary || a.page == pageShows || a.page == pageHistory || a.page == pageDocument, 0, func() { a.page = pageLibrary; a.groupUI.filter = "" }},
				{"open-collection", "生词宝库", "bookmark", ui.Hex("#7C3AED"), a.page == pageCollection || a.page == pageProfile, 0, func() { a.openCollection(a.collectTab) }},
				{"open-discover", "发现", "compass", ui.Hex("#059669"), a.page == pageDiscover || a.nceOpen(), 0, a.openDiscover},
			}
			ui.Row(c.Key("top-nav-tabs")).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				for _, tab := range tabs {
					tb := ui.ButtonBase(c.Key(tab.key)).Label(tab.label).Height(38).Padding(0, 15).Gap(6).Radius(999).Shrink(0).Transition(colorTransition)
					if tab.active {
						lip := vibrantRoseLip
						glow := vibrantRose
						if !vibrantDefaultTheme {
							lip = mix(accent, ui.Hex("#000000"), .28)
							glow = accent
						}
						tb.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF")).
							Shadow(0, 3, 0, 0, lip).Shadow(0, 8, 18, 0, withAlpha(glow, .25))
					} else {
						restBg := ui.Hex("#FAF8FF")
						restBorder := ui.Hex("#E2DCFA")
						restFg := ui.Hex("#2D2747")
						lipCol := ui.Hex("#E4DDF9")
						if appDark {
							restBg = withAlpha(ui.Hex("#FFFFFF"), .07)
							restBorder = withAlpha(ui.Hex("#FFFFFF"), .14)
							restFg = ui.Hex("#E5E1FA")
							lipCol = withAlpha(ui.Hex("#000000"), .35)
						}
						if tb.Hovered() {
							restBg = mix(restBg, tab.iconTint, .10)
							restBorder = mix(restBorder, tab.iconTint, .35)
							restFg = ink
						}
						lipY := float32(2)
						if tb.Pressed() {
							lipY = 0
						}
						tb.Background(restBg).Border(1, restBorder).TextColor(restFg).Shadow(0, lipY, 0, 0, lipCol)
					}
					pressFeedback(tb, tb.Pressed())
					if tb.Children(func() {
						glyphCol := tab.iconTint
						if tab.active {
							glyphCol = ui.Hex("#FFFFFF")
						} else if appDark {
							glyphCol = mix(tab.iconTint, ui.Hex("#FFFFFF"), .30)
						}
						ui.Icon(c, icons[tab.glyph]).Size(14, 14).TextColor(glyphCol)
						ui.Text(c, tab.label).FontSize(13).Bold().SingleLine()
						if tab.badge > 0 {
							ui.Row(c).Padding(2, 6).Radius(999).Background(ui.Hex("#00D69F")).Children(func() {
								ui.Text(c, fmt.Sprintf("%d", tab.badge)).FontSize(11).Bold().TextColor(ui.Hex("#052E20")).SingleLine()
							})
						}
					}).Clicked() {
						tab.open()
					}
				}
			})

			ui.Box(c).Grow(1)

			// Right: Tactile Theme Toggle + Settings Gear + Glossy Emerald Import Button
			ui.Row(c.Key("top-nav-right")).Gap(space2).AlignItems(ui.Center).Shrink(0).Children(func() {
				pillBg := ui.Hex("#FAF8FF")
				pillBorder := ui.Hex("#E2DCFA")
				pillLip := ui.Hex("#E4DDF9")
				pillFg := ui.Hex("#4F46E5")
				if appDark {
					pillBg = withAlpha(ui.Hex("#FFFFFF"), .09)
					pillBorder = withAlpha(ui.Hex("#FFFFFF"), .16)
					pillLip = withAlpha(ui.Hex("#000000"), .35)
					pillFg = ui.Hex("#C4B5FD")
				}

				// Quick Light / Dark appearance toggle
				themeIcon := "palette"
				themeLabel := "切换夜空暗色"
				if appDark {
					themeLabel = "切换亮色活力"
				}
				tm := ui.ButtonBase(c.Key("toggle-appearance")).Label(themeLabel).Tooltip(themeLabel).
					Size(38, 38).Radius(999).Background(pillBg).Border(1, pillBorder).TextColor(ui.Hex("#7C3AED")).
					Shadow(0, 2, 0, 0, pillLip).Transition(colorTransition)
				if appDark {
					tm.TextColor(ui.Hex("#FDE047"))
				}
				if tm.Hovered() {
					tm.Background(mix(pillBg, ui.Hex("#7C3AED"), .12)).Border(1, mix(pillBorder, ui.Hex("#7C3AED"), .35))
				}
				pressFeedback(tm, tm.Pressed())
				if tm.Children(func() { icon(c, themeIcon, 17) }).Clicked() {
					next := appearanceDark
					if appDark {
						next = appearanceLight
					}
					b := tm.Bounds()
					a.chooseAppearance(next, b.X+b.W/2, b.Y+b.H/2)
				}

				// Settings Gear
				sb := ui.ButtonBase(c.Key("open-settings")).Label("设置").Tooltip("设置").
					Size(38, 38).Radius(999).Background(pillBg).Border(1, pillBorder).TextColor(pillFg).
					Shadow(0, 2, 0, 0, pillLip).Transition(colorTransition)
				if a.page == pageSettings {
					sb.LinearGradient(vibrantPrimaryGrad(135)).Border(0, ui.Transparent).TextColor(ui.Hex("#FFFFFF")).
						Shadow(0, 3, 0, 0, vibrantRoseLip)
				} else if sb.Hovered() {
					sb.Background(mix(pillBg, ui.Hex("#4F46E5"), .12)).Border(1, mix(pillBorder, ui.Hex("#4F46E5"), .35))
				}
				pressFeedback(sb, sb.Pressed())
				if sb.Children(func() { icon(c, "settings", 17) }).Clicked() {
					a.page = pageSettings
				}

				// Glossy High-Energy Emerald-Teal "+ 导入素材" CTA
				imp := ui.ButtonBase(c.Key("open-import")).Label("添加素材").Height(38).Padding(0, 18).Gap(6).Radius(999).
					LinearGradient(ui.LinearGradient{
						Angle: 135,
						Stops: []ui.GradientStop{
							{Color: ui.Hex("#10B981"), At: 0},
							{Color: ui.Hex("#059669"), At: 1},
						},
					}).TextColor(ui.Hex("#FFFFFF")).Shrink(0).
					Shadow(0, 6, 16, 0, withAlpha(ui.Hex("#059669"), .30))
				if imp.Hovered() {
					imp.Shadow(0, 8, 20, 0, withAlpha(ui.Hex("#059669"), .40))
				}
				pressFeedback(imp, imp.Pressed())
				if imp.Children(func() {
					ui.Icon(c, icons["plus"]).Size(14, 14).TextColor(ui.Hex("#FFFFFF"))
					ui.Text(c, "导入素材").FontSize(13).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
				}).Clicked() {
					a.page = pageImport
				}
			})
		})
	})
}
