package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// topNavIsland renders the approved Figma 01C / 01B floating glass navigation
// island across browsing pages when the vibrant Earloop theme is active,
// replacing the legacy left utility sidebar.
func (a *app) topNavIsland(c *ui.Context) {
	WindowChrome(c.Key("top-nav-island"), navigationChrome, func() {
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

		// Center: the text-only navigation pills
		due := a.reviewDueCount()
		tabs := []struct {
			key, label string
			iconTint   ui.Color
			active     bool
			badge      int
			open       func()
		}{
			// In learning order and grouped as the sidebar is: what to learn
			// today, review, the words kept from it, its results, then the
			// material and where new material is found.
			{"island-home", "学习大厅", ui.Hex("#E8346D"), a.page == pageHome, 0, func() { a.page = pageHome }},
			{"open-reviews", "复习", ui.Hex("#0284C7"), a.page == pageReviews, due, func() { a.page = pageReviews }},
			{"open-collection", "生词宝库", ui.Hex("#7C3AED"), a.page == pageCollection, 0, func() { a.openCollection(a.collectTab) }},
			{"open-profile", "学习成果", ui.Hex("#0D9488"), a.page == pageProfile, 0, func() { a.page = pageProfile }},
			{"open-library", "素材与订阅", ui.Hex("#EA580C"), a.page == pageLibrary || a.page == pageShows || a.page == pageHistory || a.page == pageDocument, 0, func() { a.page = pageLibrary; a.groupUI.filter = "" }},
			{"open-discover", "发现", ui.Hex("#059669"), a.page == pageDiscover || a.nceOpen(), 0, a.openDiscover},
		}
		ui.Row(c.Key("top-nav-tabs")).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			for _, tab := range tabs {
				tb := ui.ButtonBase(c.Key(tab.key)).Label(tab.label).Height(33).Padding(0, 16).Gap(6).Radius(999).Shrink(0).Transition(colorTransition)
				if tab.active {
					tb.Current(ui.CurrentPage)
					lip := vibrantRoseLip
					glow := vibrantRose
					if !vibrantDefaultTheme {
						lip = mix(accent, ui.Hex("#000000"), .28)
						glow = accent
					}
					tb.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF")).
						Shadow(0, 3, 0, 0, lip).Shadow(0, 8, 18, 0, withAlpha(glow, .25))
				} else {
					restBg, restFg := vibrantLightWell, ink
					if appDark {
						restBg = ui.Hex("#352A58")
					}
					if tb.Hovered() {
						restBg = mix(restBg, tab.iconTint, .10)

						restFg = ink
					}
					tb.Background(restBg).TextColor(restFg)
				}
				pressFeedback(tb, tb.Pressed())
				if tb.Children(func() {
					ui.Text(c, tab.label).FontSize(13).Bold().SingleLine()
					if tab.badge > 0 {
						reviewCountBadge(c, tab.badge, tab.active)
					}
				}).Clicked() {
					tab.open()
				}
			}
		})

		ui.Box(c).Grow(1)

		// Right: Optional Live Background Tasks Pill + Tactile Theme Toggle + Settings Gear + Glossy Emerald Import Button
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

			if a.importing {
				a.vibrantImportPill(c, "top-nav-import-progress")
			}

			a.vibrantTasksPill(c, 38)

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

			// Settings Gear, with a red dot while a newer release is known.
			settingsTip := "设置"
			if a.appUpdateAvailable() {
				settingsTip = "设置：有可用的更新"
			}
			sb := ui.ButtonBase(c.Key("open-settings")).Label("设置").Tooltip(settingsTip).
				Size(38, 38).Radius(999).Background(pillBg).Border(1, pillBorder).TextColor(pillFg).
				Shadow(0, 2, 0, 0, pillLip).Transition(colorTransition)
			if a.page == pageSettings {
				sb.LinearGradient(vibrantPrimaryGrad(135)).Border(0, ui.Transparent).TextColor(ui.Hex("#FFFFFF")).
					Shadow(0, 3, 0, 0, vibrantRoseLip)
			} else if sb.Hovered() {
				sb.Background(mix(pillBg, ui.Hex("#4F46E5"), .12)).Border(1, mix(pillBorder, ui.Hex("#4F46E5"), .35))
			}
			pressFeedback(sb, sb.Pressed())
			if sb.Children(func() {
				icon(c, "settings", 17)
				if a.appUpdateAvailable() {
					ring := pillBg
					if a.page == pageSettings {
						ring = ui.Hex("#FFFFFF")
					}
					ui.Box(c.Key("settings-update-dot")).Absolute().Top(4).Right(4).Size(10, 10).Radius(5).
						Background(accent).Border(1.5, ring).IgnoreInput(true)
				}
			}).Clicked() {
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
			if a.page == pageImport {
				imp.Current(ui.CurrentPage)
			}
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
}

// vibrantImportPill shows live import progress in the top island (and as a
// floating corner pill on study/detail pages where the island is hidden),
// opening a popover with the full status and a cancel action.
func (a *app) vibrantImportPill(c *ui.Context, key string) {
	status := a.importStatus
	if status == "" {
		status = "正在准备素材…"
	}
	label := "正在准备素材：" + status
	bg := withAlpha(vibrantRose, .10)
	border := withAlpha(vibrantRose, .30)
	fg := vibrantRose
	lip := withAlpha(vibrantRose, .20)
	if appDark {
		bg = withAlpha(vibrantCoral, .18)
		border = withAlpha(vibrantCoral, .38)
		fg = ui.Hex("#FED7AA")
		lip = withAlpha(ui.Hex("#000000"), .35)
	}
	pb := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).
		Height(36).Padding(0, 12).Gap(6).Radius(999).
		Background(bg).Border(1, border).TextColor(fg).
		Shadow(0, 2, 0, 0, lip).Shrink(0).Transition(colorTransition)
	open := ui.Local(pb, "open", func() bool { return false })
	if pb.Hovered() {
		pb.Background(mix(bg, fg, .10))
	}
	pressFeedback(pb, pb.Pressed())
	if pb.Children(func() {
		ui.Spinner(c).Size(14, 14).TextColor(fg)
		ui.Text(c, status).FontSize(12).Bold().TextColor(fg).SingleLine().MaxWidth(210)
	}).Clicked() {
		*open = !*open
	}
	ui.Popover(c.Key(key+"-popover"), pb, open, func() {
		pop := ui.Column(c).Width(280).Padding(space3).Gap(space3).Radius(18)
		if appDark {
			pop.Background(surface).Border(1, withAlpha(ui.Hex("#FFFFFF"), .16))
		} else {
			pop.Background(surface).Border(1, vibrantBorder())
		}
		pop.Children(func() {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c).Size(14, 14).TextColor(fg)
				ui.Text(c, "正在准备素材").FontSize(13).Bold().SingleLine()
			})
			note(c, status).MaxLines(3)
			if a.importCancel != nil {
				if button(c, key+"-cancel", "取消准备", "close", primaryButton).Height(34).Clicked() {
					a.importCancel()
					*open = false
				}
			}
		})
	})
}

// floatingImportPill keeps import progress visible and cancellable on pages
// where the top island is hidden (such as the study stage or detail views).
func (a *app) floatingImportPill(c *ui.Context) {
	if !vibrantOn || !a.importing {
		return
	}
	ui.Box(c.Key("floating-import-wrap")).Absolute().Left(space5).Bottom(space5).Children(func() {
		a.vibrantImportPill(c, "floating-import-progress")
	})
}

func reviewCountBadge(c *ui.Context, count int, active bool) {
	bg, fg := ui.Hex("#00D69F"), ui.Hex("#052E20")
	if active {
		bg, fg = ui.Hex("#FFFFFF"), vibrantRoseLip
	}
	badge := ui.Box(c.Key("review-count")).Height(20).MinWidth(20).Radius(10).Background(bg).Center().Shrink(0)
	if count > 9 {
		badge.Padding(0, 6)
	}
	badge.Children(func() {
		ui.Text(c, fmt.Sprint(count)).FontSize(12).Bold().TextColor(fg).SingleLine()
	})
}

// vibrantTasksPill is the background tasks entry of the vibrant top bars: a
// pill with the icon and the task count that opens the task centre. It shows
// only while something is in the background.
func (a *app) vibrantTasksPill(c *ui.Context, height float32) {
	groups := a.taskGroups()
	if len(groups) == 0 {
		a.tasksOpen = false
		return
	}
	tLabel := fmt.Sprintf("后台任务，%d 项", len(groups))
	bg, bd, lip, fg := ui.Hex("#FAF8FF"), ui.Hex("#E2DCFA"), ui.Hex("#E4DDF9"), ui.Hex("#4F46E5")
	if appDark {
		bg, bd, lip, fg = withAlpha(ui.Hex("#FFFFFF"), .09), withAlpha(ui.Hex("#FFFFFF"), .16), withAlpha(ui.Hex("#000000"), .35), ui.Hex("#C4B5FD")
	}
	tb := ui.ButtonBase(c.Key("open-tasks")).Label(tLabel).Tooltip(tLabel).
		Height(height).Padding(0, 12).Gap(6).Radius(999).
		Background(bg).Border(1, bd).TextColor(fg).
		Shadow(0, 2, 0, 0, lip).Shrink(0).Transition(colorTransition)
	if a.tasksOpen {
		tb.LinearGradient(vibrantPrimaryGrad(135)).Border(0, ui.Transparent).TextColor(ui.Hex("#FFFFFF"))
	} else if tb.Hovered() {
		tb.Background(mix(bg, fg, .12))
	}
	pressFeedback(tb, tb.Pressed())
	if tb.Children(func() {
		icon(c, "tasks", 15)
		countPill(c, len(groups))
	}).Clicked() {
		a.tasksOpen = !a.tasksOpen
	}
	ui.Popover(c.Key("tasks-popover"), tb, &a.tasksOpen, func() {
		a.taskPanel(c, groups)
	})
}
