package desktop

import (
	"fmt"

	"earloop/internal/library"
	"earloop/internal/source"
	"github.com/egoist/mygo/ui"
)

// vibrantMediaShell wraps the 素材与订阅 pages (全部本地素材 / 播放记录 / 订阅频道 / 新概念英语)
// in the Figma 01C · 05 two-column layout: a sleek left floating subscription rail
// beside the right content column.
func (a *app) vibrantMediaShell(c *ui.Context, right func()) {
	ui.Row(c.Key("vibrant-media-shell")).Grow(1).FillWidth().Gap(20).AlignItems(ui.Stretch).Children(func() {
		a.vibrantMediaRail(c)
		ui.Column(c.Key("vibrant-media-main")).Grow(1).MinWidth(0).FillHeight().Gap(space4).Children(right)
	})
}

func (a *app) vibrantMediaRail(c *ui.Context) {
	rail := ui.Column(c.Key("vibrant-media-rail")).Width(270).Shrink(0).FillHeight().
		Padding(14, 10, 14, 12).Gap(space2).Radius(24)
	softCard(rail)
	rail.Children(func() {
		ui.Scroll(c.Key("vibrant-media-rail-scroll")).Grow(1).FillWidth().Children(func() {
			// Right padding keeps the scrollbar completely clear of pills and count badges.
			ui.Column(c).FillWidth().Padding(0, 12, space2, 0).Gap(space2).Children(func() {
				// Level 1: Core Library Views inside a tinted container with colored icons
				coreBg := ui.Hex("#F8F6FF")
				if appDark {
					coreBg = withAlpha(ui.Hex("#FFFFFF"), .04)
				}
				ui.Column(c.Key("rail-core-group")).FillWidth().Padding(6).Gap(4).Radius(16).Background(coreBg).Border(1, vibrantBorder()).Children(func() {
					a.vibrantCoreRailItem(c, "rail-all-local", "全部本地素材", "library", ui.Hex("#E8346D"),
						fmt.Sprintf("%d", len(a.materials())), a.page == pageLibrary && materialFilterGroup(a.groups, a.groupUI.filter) == "", func() {
							a.page = pageLibrary
							a.groupUI.filter = ""
						})
					a.vibrantCoreRailItem(c, "rail-history", "播放记录", "history", ui.Hex("#0284C7"),
						fmt.Sprintf("%d", len(a.recentItems(50))), a.page == pageHistory, func() {
							a.page = pageHistory
						})
					if a.course.ID != "" {
						a.vibrantCoreRailItem(c, "rail-nce", "新概念英语全四册", "book", ui.Hex("#059669"),
							fmt.Sprintf("%d", a.course.Total), a.nceOpen(), a.openNCE)
					}
				})

				// Material groups
				if len(a.groups) > 0 {
					a.vibrantMaterialGroupRail(c)
				}

				// Level 2: Subscribed Channels grouped cleanly with mini covers & lighter resting weight
				if len(a.shows) > 0 {
					ui.Row(c).FillWidth().Padding(space2, 8, 2, 8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "我的订阅").FontSize(11).Bold().TextColor(muted).SingleLine()
						ui.Box(c).Grow(1)
						caption(c, fmt.Sprintf("%d 个频道", len(a.shows))).SingleLine()
					})
					for _, row := range showsRows(a.shows) {
						if row.show < 0 {
							ui.Row(c.Key("rail-group-"+row.heading)).FillWidth().Gap(6).AlignItems(ui.Center).Padding(10, 8, 2, 8).Children(func() {
								subscriptionMark(c, row.icon)
								ui.Text(c, row.heading).FontSize(11).Bold().TextColor(muted).SingleLine()
								ui.Box(c).Grow(1)
							})
							continue
						}
						s := a.shows[row.show]
						active := a.page == pageShows && a.showID == s.ID
						fresh := s.Total - s.Imported
						a.vibrantShowRailItem(c, s, active, fresh)
					}
				}
			})
		})
	})
}

func (a *app) vibrantMaterialGroupRail(c *ui.Context) {
	counts := map[string]int{}
	for _, m := range a.materials() {
		if g := a.memberships[m.id]; g != "" {
			counts[g]++
		}
	}
	filter := ""
	if a.page == pageLibrary || a.page == pageDocument {
		filter = materialFilterGroup(a.groups, a.groupUI.filter)
	}
	ui.Row(c).FillWidth().Padding(space2, 8, 2, 8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "我的分组").FontSize(11).Bold().TextColor(muted).SingleLine()
		ui.Box(c).Grow(1)
		caption(c, fmt.Sprintf("%d 个分组", len(a.groups))).SingleLine()
	})
	for _, g := range a.groups {
		id, name := g.ID, g.Name
		active := filter == id
		b := ui.ButtonBase(c.Key("open-material-group-"+id)).Label("打开分组 "+name).Tooltip(name).
			FillWidth().Height(36).Padding(0, 8).Gap(8).Radius(11).Justify(ui.Start).Transition(colorTransition)
		if active {
			b.Current(ui.CurrentPage)
			b.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF"))
		} else {
			restFg := ui.Hex("#3A3456")
			if appDark {
				restFg = ui.Hex("#D6D1F0")
			}
			if b.Hovered() {
				b.Background(well)
				restFg = ink
			}
			b.TextColor(restFg)
		}
		b.Children(func() {
			iconCol := ui.Hex("#7C3AED")
			if active {
				iconCol = ui.Hex("#FFFFFF")
			} else if appDark {
				iconCol = ui.Hex("#C4B5FD")
			}
			ui.Icon(c, icons["folder"]).Size(15, 15).TextColor(iconCol).Shrink(0)
			title := ui.Text(c, name).Grow(1).MinWidth(0).FontSize(13).SingleLine().TextAlign(ui.Start)
			if active {
				title.Bold()
			} else {
				title.FontWeight(500)
			}
			if cnt := counts[id]; cnt > 0 {
				bg, fg := withAlpha(ink, .06), muted
				if active {
					bg, fg = withAlpha(ui.Hex("#FFFFFF"), .24), ui.Hex("#FFFFFF")
				}
				ui.Row(c).Padding(2, 7).Radius(999).Background(bg).Shrink(0).Children(func() {
					ui.Text(c, fmt.Sprint(cnt)).FontSize(11).Bold().TextColor(fg).SingleLine()
				})
			}
		}).OnClick(func() {
			a.page = pageLibrary
			a.groupUI.filter = id
			a.groupUI.byGroup = true
		})
	}
}

func (a *app) vibrantCoreRailItem(c *ui.Context, key, label, glyph string, tint ui.Color, count string, active bool, click func()) {
	b := ui.ButtonBase(c.Key(key)).Label(label).FillWidth().Height(38).Padding(0, 10).Gap(8).
		Radius(12).Justify(ui.Start).Transition(colorTransition)
	if active {
		b.Current(ui.CurrentPage)
		b.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF"))
	} else {
		if b.Hovered() {
			b.Background(well)
		}
		b.TextColor(ink)
	}
	b.Children(func() {
		iconCol := tint
		if active {
			iconCol = ui.Hex("#FFFFFF")
		} else if appDark {
			iconCol = mix(tint, ui.Hex("#FFFFFF"), .30)
		}
		ui.Icon(c, icons[glyph]).Size(15, 15).TextColor(iconCol).Shrink(0)
		ui.Text(c, label).Grow(1).MinWidth(0).FontSize(13).Bold().SingleLine().TextAlign(ui.Start)
		if count != "" && count != "0" {
			bg, fg := withAlpha(ink, .06), muted
			if active {
				bg, fg = withAlpha(ui.Hex("#FFFFFF"), .24), ui.Hex("#FFFFFF")
			}
			ui.Row(c).Padding(2, 7).Radius(999).Background(bg).Shrink(0).Children(func() {
				ui.Text(c, count).FontSize(11).Bold().TextColor(fg).SingleLine()
			})
		}
	}).OnClick(click)
}

func (a *app) vibrantShowRailItem(c *ui.Context, s library.Show, active bool, fresh int) {
	b := ui.ButtonBase(c.Key("rail-show-"+s.ID)).Label("打开订阅 "+s.Title).Tooltip(s.Title).FillWidth().Height(36).Padding(0, 8).Gap(8).
		Radius(11).Justify(ui.Start).Transition(colorTransition)
	if active {
		b.Current(ui.CurrentPage)
		b.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF"))
	} else {
		restFg := ui.Hex("#3A3456")
		if appDark {
			restFg = ui.Hex("#D6D1F0")
		}
		if b.Hovered() {
			b.Background(well)
			restFg = ink
		}
		b.TextColor(restFg)
	}
	b.Children(func() {
		ui.Box(c).Size(22, 22).Radius(6).Clip().Shrink(0).Children(func() {
			a.thumb(c, s.Cover, "rss", 22, 22)
		})
		title := ui.Text(c, subscriptionTitle(s)).Grow(1).MinWidth(0).FontSize(13).SingleLine().TextAlign(ui.Start)
		if active {
			title.Bold()
		} else {
			title.FontWeight(500)
		}
		if fresh > 0 {
			badge := fmt.Sprint(fresh)
			if fresh > maxBadge {
				badge = fmt.Sprintf("%d+", maxBadge)
			}
			bg, fg := ui.Hex("#ECFDF5"), ui.Hex("#047857")
			if active {
				bg, fg = withAlpha(ui.Hex("#FFFFFF"), .24), ui.Hex("#FFFFFF")
			} else if appDark {
				bg, fg = withAlpha(vibrantMint, .18), vibrantMint
			}
			ui.Row(c).Padding(2, 7).Radius(999).Background(bg).Shrink(0).Children(func() {
				ui.Text(c, badge).FontSize(10).Bold().TextColor(fg).SingleLine()
			})
		} else if s.Total > 0 {
			cntCol := muted
			if active {
				cntCol = withAlpha(ui.Hex("#FFFFFF"), .85)
			}
			ui.Text(c, fmt.Sprintf("%d", s.Total)).FontSize(11).TextColor(cntCol).SingleLine().Shrink(0)
		}
	}).OnClick(func() {
		a.openShow(s.ID)
	})
}

func (a *app) showFreshCount(showID string) int {
	n := 0
	for _, u := range a.updates {
		if u.ShowID == showID && a.libraryIndexOf(u.Item) < 0 {
			n++
		}
	}
	return n
}

func (a *app) vibrantRailItem(c *ui.Context, key, label, badge string, active, highlight bool, click func()) {
	b := ui.ButtonBase(c.Key(key)).Label(label).FillWidth().Height(40).Padding(0, 12).Gap(8).
		Radius(12).Justify(ui.Start).Transition(colorTransition)
	if active {
		b.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF"))
	} else {
		fg := ink
		if b.Hovered() {
			b.Background(well)
		}
		b.TextColor(fg)
	}
	b.Children(func() {
		ui.Text(c, label).Grow(1).MinWidth(0).FontSize(13).Bold().SingleLine().TextAlign(ui.Start)
		if badge != "" && badge != "0" {
			bg, fg := vibrantLightWell, muted
			if active {
				bg, fg = withAlpha(ui.Hex("#FFFFFF"), .24), ui.Hex("#FFFFFF")
			} else if highlight {
				bg, fg = ui.Hex("#ECFDF5"), ui.Hex("#047857")
				if appDark {
					bg, fg = withAlpha(vibrantMint, .18), vibrantMint
				}
			} else if appDark {
				bg, fg = withAlpha(ui.Hex("#FFFFFF"), .08), muted
			}
			ui.Row(c).Padding(2, 8).Radius(999).Background(bg).Shrink(0).Children(func() {
				ui.Text(c, badge).FontSize(11).Bold().TextColor(fg).SingleLine()
			})
		}
	}).OnClick(click)
}

// vibrantLibraryPage implements Figma 01C · 05: left subscription rail +
// right hero header card + 4-column 3:4 real-cover poster grid.
func (a *app) vibrantLibraryPage(c *ui.Context) {
	materials := a.materials()
	a.syncGroupFilter()
	a.vibrantMediaShell(c, func() {
		if len(materials) == 0 {
			a.emptyLibrary(c)
			return
		}
		rows := materialRows(materials, a.libraryQuery, a.groupUI.filter, a.memberships, a.groups, a.groupUI.byGroup)
		visible := materialVisibleIDs(rows, materials)

		// Top Hero Header Card matching Figma 01C · 05
		header := ui.Row(c.Key("vibrant-library-hero")).FillWidth().Padding(18, 22).Gap(16).AlignItems(ui.Center).
			Radius(22).Background(surface).Border(1.5, accent).
			Shadow(0, 10, 26, 0, withAlpha(ui.Hex("#4C1D95"), .07))
		header.Children(func() {
			ui.Box(c).Size(46, 46).Radius(15).LinearGradient(vibrantPrimaryGrad(135)).Center().Shrink(0).Children(func() {
				ui.Icon(c, icons["library"]).Size(22, 22).TextColor(ui.Hex("#FFFFFF"))
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, "全部本地素材").FontSize(18).Bold().SingleLine()
				caption(c, fmt.Sprintf("%d 份素材", len(materials))).SingleLine()
			})
			if len(a.items) > 0 {
				recent := a.recentItems(1)
				targetIdx := 0
				if len(recent) > 0 {
					targetIdx = recent[0]
				}
				button(c, "library-continue-latest", "继续最近一条", "play", primaryButton).Height(38).OnClick(func() {
					a.selectEpisode(targetIdx)
					a.showStudy()
				})
			}
		})

		// Vibrant Toolbar: search + view switch + group filter + manage groups + pick
		a.vibrantLibraryToolbar(c, materials)

		// Multi-pick bar when selection mode is active
		if a.pick.active {
			a.vibrantPickBar(c, visible)
		}

		// Inline group management panel when open
		a.manageGroups(c)

		if len(rows) == 0 {
			emptyState(c, "search", "没有匹配的内容。", nil)
			return
		}

		// Start hint for beginners who have not yet begun or rated an episode
		if a.startingOut() {
			hintBg := ui.Hex("#F5F1FF")
			hintFg := ui.Hex("#5B21B6")
			if appDark {
				hintBg = withAlpha(vibrantViolet, .18)
				hintFg = ui.Hex("#DDD6FE")
			}
			ui.Row(c.Key("library-start-hint")).FillWidth().Padding(10, 14).Gap(8).AlignItems(ui.Center).
				Radius(14).Background(hintBg).Border(1, vibrantBorder()).Children(func() {
				ui.Icon(c, icons["info"]).Size(15, 15).TextColor(hintFg).Shrink(0)
				ui.Text(c, startHint).FontSize(13).TextColor(hintFg).Grow(1)
			})
		}

		width, _ := c.Size()
		room := width - 270 - 20 - 2*vibrantPageInset(c) - space4
		cols := int((room + 16) / (210 + 16))
		cols = min(max(cols, 2), 4)
		grid := materialGridRows(rows, cols)

		palettes := []ui.LinearGradient{
			{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#FF5C93"), At: 0}, {Color: ui.Hex("#7C3AED"), At: 1}}},
			{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#38BDF8"), At: 0}, {Color: ui.Hex("#2563EB"), At: 1}}},
			{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#10B981"), At: 0}, {Color: ui.Hex("#047857"), At: 1}}},
			{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#FF9F43"), At: 0}, {Color: ui.Hex("#EA580C"), At: 1}}},
			{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#A855F7"), At: 0}, {Color: ui.Hex("#4F46E5"), At: 1}}},
			{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#06B6D4"), At: 0}, {Color: ui.Hex("#0284C7"), At: 1}}},
		}

		a.libraryList.Key = func(r int) any { return grid[r].key(materials) }
		staggeredList(c, "library-list", &a.libraryList, len(grid), 0, func(row int, entry listEntry) {
			gr := grid[row]
			if gr.heading.heading != "" {
				entry.apply(ui.Column(c.Key("library-heading-entry-"+gr.heading.section)).FillWidth(), row, 0, 1).Children(func() {
					vibrantMaterialHeading(c, gr.heading)
				})
				return
			}
			ui.Grid(c.Key("library-poster-row-"+materials[gr.cards[0]].id)).Columns(cols).Gap(16).FillWidth().Margin(0, 0, 16, 0).Children(func() {
				for col, idx := range gr.cards {
					m := materials[idx]
					grad := palettes[idx%len(palettes)]
					el := entry.apply(ui.Box(c.Key("library-row-"+m.id)).FillWidth(), row, col, cols)
					a.vibrantMaterialPoster(c, el, m, grad)
				}
			})
		}).Grow(1).FillWidth()
	})
}

func vibrantMaterialHeading(c *ui.Context, row materialRow) {
	ui.Row(c.Key("library-group-"+row.section)).FillWidth().Gap(8).AlignItems(ui.Center).Padding(space2, 4, 2, 4).Children(func() {
		ui.Text(c, row.heading).FontSize(15).Bold().TextColor(ink).SingleLine()
		bg := ui.Hex("#EDE9FE")
		fg := ui.Hex("#5B21B6")
		if appDark {
			bg = withAlpha(ui.Hex("#FFFFFF"), .10)
			fg = ui.Hex("#DDD6FE")
		}
		ui.Row(c).Padding(2, 8).Radius(999).Background(bg).Children(func() {
			ui.Text(c, fmt.Sprint(row.count)).FontSize(11).Bold().TextColor(fg).SingleLine()
		})
	})
}

func (a *app) vibrantLibraryToolbar(c *ui.Context, materials []materialItem) {
	total := len(materials)
	ui.Row(c.Key("library-toolbar")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		search := ui.TextInput(c.Key("library-search"), &a.libraryQuery).Placeholder("搜索标题").Label("搜索素材").
			Grow(1).MinWidth(140).MaxWidth(260).Height(heightLarge).Radius(999).
			Background(surface).Border(1, vibrantBorder()).Padding(0, 14)
		if appDark {
			search.Background(withAlpha(ui.Hex("#FFFFFF"), .07))
		}
		ui.Box(c).Grow(1)

		// View switch segmented pill: 按来源 / 按分组
		view := 0
		if a.groupUI.byGroup {
			view = 1
		}
		if clicked := vibrantViewSwitch(c, "library-view", []string{"按来源", "按分组"}, view); clicked >= 0 {
			a.groupUI.byGroup = clicked == 1
		}

		// Group filter menu button
		if len(a.groups) > 0 {
			a.vibrantGroupFilterButton(c)
		}

		// Manage groups pill
		manageBtn := ui.ButtonBase(c.Key("manage-groups")).Label("管理分组").Height(heightLarge).Padding(0, 14).Gap(6).
			Shrink(0).Transition(colorTransition).FocusBind(&a.groupUI.editor.focus, "manage-groups")
		if a.groupUI.manage {
			applyVibrantPrimary(manageBtn, manageBtn.Hovered(), manageBtn.Pressed())
		} else {
			applyVibrantSecondary(manageBtn, manageBtn.Hovered(), manageBtn.Pressed())
		}
		pressFeedback(manageBtn, manageBtn.Pressed())
		if manageBtn.Children(func() {
			ui.Text(c, "管理分组").FontSize(13).Bold().SingleLine()
		}).Clicked() {
			a.toggleGroupManage()
		}

		// Pick / Done toggle pill
		switch {
		case a.pick.active:
			doneBtn := ui.ButtonBase(c.Key("pick-done")).Label("完成").Width(64).Height(heightLarge).Padding(0, 16).
				Shrink(0).Transition(colorTransition)
			applyVibrantPrimary(doneBtn, doneBtn.Hovered(), doneBtn.Pressed())
			pressFeedback(doneBtn, doneBtn.Pressed())
			if doneBtn.Children(func() {
				ui.Text(c, "完成").FontSize(13).Bold().SingleLine()
			}).Clicked() {
				a.pick.end()
			}
		case total > 0:
			pickBtn := ui.ButtonBase(c.Key("pick-start")).Label("选择").Width(64).Height(heightLarge).Padding(0, 16).
				Shrink(0).Transition(colorTransition)
			applyVibrantSecondary(pickBtn, pickBtn.Hovered(), pickBtn.Pressed())
			pressFeedback(pickBtn, pickBtn.Pressed())
			if pickBtn.Children(func() {
				ui.Text(c, "选择").FontSize(13).Bold().SingleLine()
			}).Clicked() {
				a.pick.begin()
				a.confirmDelete = ""
			}
		}
	})
}

func vibrantViewSwitch(c *ui.Context, key string, labels []string, selected int) int {
	clicked := -1
	trackBg := ui.Hex("#F1EEFA")
	if appDark {
		trackBg = withAlpha(ui.Hex("#FFFFFF"), .08)
	}
	ui.Row(c.Key(key)).Height(heightLarge).Padding(3).Gap(2).AlignItems(ui.Center).
		Radius(999).Background(trackBg).Border(1, vibrantBorder()).Shrink(0).Children(func() {
		for i, label := range labels {
			active := i == selected
			b := ui.ButtonBase(c.Key(fmt.Sprintf("%s-%d", key, i))).Label(label).
				Height(heightLarge-6).Padding(0, 12).Radius(999).Shrink(0).Transition(colorTransition)
			if active {
				b.Current(ui.CurrentItem)
				b.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF")).
					Shadow(0, 2, 6, 0, withAlpha(vibrantRose, .25))
			} else {
				fg := muted
				if b.Hovered() {
					b.Background(well)
					fg = ink
				}
				b.TextColor(fg)
			}
			if b.Children(func() {
				ui.Text(c, label).FontSize(13).Bold().SingleLine()
			}).Clicked() {
				clicked = i
			}
		}
	})
	return clicked
}

func (a *app) vibrantGroupFilterButton(c *ui.Context) {
	filter := materialFilterGroup(a.groups, a.groupUI.filter)
	name := "全部分组"
	if filter != "" {
		name = materialGroupName(a.groups, filter)
	}
	b := ui.ButtonBase(c.Key("library-group-filter")).Label("筛选分组："+name).Tooltip("筛选分组").
		Height(heightLarge).Padding(0, 14).Gap(6).Shrink(0).Transition(colorTransition)
	applyVibrantSecondary(b, b.Hovered(), b.Pressed())
	pressFeedback(b, b.Pressed())
	b.Children(func() {
		ui.Text(c, name).FontSize(13).Bold().SingleLine()
		icon(c, "chevron-down", 13)
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item("全部分组").Radio(filter == "").Chosen() {
			a.groupUI.filter = ""
		}
		if m.Item("未分组").Radio(filter == materialUngrouped).Chosen() {
			a.groupUI.filter = materialUngrouped
		}
		m.Separator()
		for _, g := range a.groups {
			if m.Item(g.Name).Radio(filter == g.ID).Chosen() {
				a.groupUI.filter = g.ID
			}
		}
	})
}

func (a *app) vibrantPickBar(c *ui.Context, visible []string) {
	picked := a.pickedIDs(visible)
	hasDocument := a.pickedHasDocument(picked)
	unit := "集"
	if hasDocument {
		unit = "项"
	}
	barBg := ui.Hex("#F5F1FF")
	if appDark {
		barBg = withAlpha(ui.Hex("#FFFFFF"), .07)
	}
	ui.Row(c.Key("pick-bar")).FillWidth().Gap(space3).AlignItems(ui.Center).
		Padding(space2, space3).Background(barBg).Border(1, vibrantBorder()).Radius(16).Children(func() {
		all := ui.CheckOff
		switch {
		case len(visible) > 0 && len(picked) == len(visible):
			all = ui.CheckOn
		case len(picked) > 0:
			all = ui.CheckMixed
		}
		if ui.CheckboxState(c.Key("pick-all"), &all, "全选").Changed() {
			for _, id := range visible {
				a.pick.set(id, all == ui.CheckOn)
			}
		}
		caption(c, fmt.Sprintf("已选 %d %s", len(picked), unit))
		ui.Box(c).Grow(1)
		if len(picked) == 0 {
			return
		}
		if !a.pick.confirm {
			a.vibrantMoveButton(c, picked)
			delBtn := ui.ButtonBase(c.Key("pick-delete")).Label("删除所选").Height(32).Padding(0, 14).Gap(6).
				Shrink(0).Transition(colorTransition)
			applyVibrantSecondary(delBtn, delBtn.Hovered(), delBtn.Pressed())
			pressFeedback(delBtn, delBtn.Pressed())
			if delBtn.Children(func() {
				icon(c, "trash", 14)
				ui.Text(c, "删除所选").FontSize(13).Bold().SingleLine()
			}).Clicked() {
				a.pick.confirm = true
			}
			return
		}
		hint := deleteHint
		for _, id := range picked {
			if a.deleteHintForID(id) != deleteHint {
				hint = documentDeleteHint
				break
			}
		}
		caption(c, hint).SingleLine()
		cancelBtn := ui.ButtonBase(c.Key("pick-cancel")).Label("取消").Height(32).Padding(0, 12).
			Shrink(0).Transition(colorTransition)
		applyVibrantSecondary(cancelBtn, cancelBtn.Hovered(), cancelBtn.Pressed())
		if cancelBtn.Children(func() {
			ui.Text(c, "取消").FontSize(13).Bold().SingleLine()
		}).Clicked() {
			a.pick.confirm = false
		}
		confirmLabel := fmt.Sprintf("确认删除 %d %s", len(picked), unit)
		okBtn := ui.ButtonBase(c.Key("pick-confirm")).Label(confirmLabel).Height(32).Padding(0, 14).Gap(6).
			Shrink(0).Transition(colorTransition)
		applyVibrantPrimary(okBtn, okBtn.Hovered(), okBtn.Pressed())
		pressFeedback(okBtn, okBtn.Pressed())
		if okBtn.Children(func() {
			ui.Text(c, confirmLabel).FontSize(13).Bold().SingleLine()
		}).Clicked() {
			a.pick.doomed = picked
		}
	})
}

func (a *app) vibrantMoveButton(c *ui.Context, picked []string) {
	b := ui.ButtonBase(c.Key("pick-move")).Label("移动所选到分组").Tooltip("移动所选到分组").
		Height(32).Padding(0, 14).Gap(6).Shrink(0).Transition(colorTransition)
	applyVibrantSecondary(b, b.Hovered(), b.Pressed())
	pressFeedback(b, b.Pressed())
	b.Children(func() {
		ui.Text(c, "移动到分组").FontSize(13).Bold().SingleLine()
		icon(c, "chevron-down", 13)
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		ids := append([]string(nil), picked...)
		for _, g := range a.groups {
			if m.Item(g.Name).Chosen() {
				a.pick.move = &libraryMove{ids: ids, group: g.ID}
			}
		}
		if len(a.groups) > 0 {
			m.Separator()
		}
		if m.Item("未分组").Chosen() {
			a.pick.move = &libraryMove{ids: ids}
		}
	})
}

func (a *app) vibrantMaterialPoster(c *ui.Context, el ui.Element, m materialItem, grad ui.LinearGradient) {
	el.Children(func() {
		var title, coverAddr, statusLabel, diffLabel, question, hint string
		var frac float32
		var pct int
		var click func()
		var item library.Item
		var coverable bool
		selected := a.pick.active && a.pick.ids[m.id]
		if m.doc {
			d := a.documents[m.document]
			title = d.Title
			coverAddr = a.materialCoverAddress(d.ID)
			frac = a.documentProgress(d.ID)
			pct = int(frac*100 + .5)
			statusLabel = "文档"
			if m.synthesized {
				statusLabel = "文档 · 已合成"
			}
			question = "删除这份文档？"
			hint = documentDeleteHint
			coverable = true
			click = func() { a.openDocument(d.ID) }
		} else {
			item = a.items[m.media]
			title = item.Episode.Title
			coverAddr = a.episodeThumb(item.Episode)
			done, total := progressOf(item)
			if total > 0 {
				frac = float32(done) / float32(total)
				pct = percent(done, total)
			}
			switch {
			case pct >= 100:
				statusLabel = "已通关"
			case done > 0:
				statusLabel = "学习中"
			default:
				statusLabel = "未开始"
			}
			if v, ok := a.difficultyOf(item.Episode); ok {
				diffLabel = v.text()
			}
			question = "删除这条素材？"
			hint = deleteHint
			coverable = true
			mediaIdx := m.media
			click = func() {
				a.selectEpisode(mediaIdx)
				a.showStudy()
			}
		}
		if a.pick.active {
			id := m.id
			click = func() {
				a.pick.set(id, !selected)
			}
		}

		card := ui.ButtonBase(c.Key("library-card-"+m.id)).Label(title).FillWidth().Height(310).Radius(20).Clip().
			Background(surface).Border(1, vibrantBorder()).Shadow(0, 12, 26, 0, withAlpha(ui.Hex("#171429"), .12))
		if selected {
			card.Border(2.5, accent).Shadow(0, 16, 32, 0, withAlpha(accent, .28))
		} else if card.Hovered() {
			card.Border(2, accent).Shadow(0, 16, 32, 0, withAlpha(accent, .20))
		}
		pressFeedback(card, card.Pressed())
		card.Children(func() {
			ui.Column(c).Fill().Children(func() {
				// Top clean cover window
				ui.Box(c).FillWidth().Height(176).Shrink(0).LinearGradient(grad).Clip().Children(func() {
					if coverAddr != "" {
						if bmp := a.thumbImageAt(coverAddr, 640); bmp != nil {
							ui.Image(c, bmp).Fill().Fit(ui.Cover)
						}
					}
					ui.Row(c).Absolute().Left(12).Right(12).Top(12).Gap(6).AlignItems(ui.Center).Children(func() {
						pillBg := withAlpha(ui.Hex("#0B071C"), .58)
						pillFg := ui.Hex("#FFFFFF")
						if statusLabel == "已通关" {
							pillBg, pillFg = ui.Hex("#00D69F"), ui.Hex("#052E20")
						}
						ui.Row(c).Padding(4, 10).Radius(999).Background(pillBg).Children(func() {
							ui.Text(c, statusLabel).FontSize(11).Bold().TextColor(pillFg).SingleLine()
						})
						ui.Box(c).Grow(1)
						if pct > 0 && !a.pick.active {
							ui.Row(c).Padding(4, 9).Radius(999).Background(withAlpha(ui.Hex("#0B071C"), .58)).Children(func() {
								ui.Text(c, fmt.Sprintf("%d%%", pct)).FontSize(11).Bold().TextColor(ui.Hex("#FEF08A")).SingleLine()
							})
						}
						if a.pick.active {
							checkBg := withAlpha(ui.Hex("#0B071C"), .50)
							checkBorder := withAlpha(ui.Hex("#FFFFFF"), .85)
							if selected {
								checkBg = accent
								checkBorder = ui.Hex("#FFFFFF")
							}
							ui.Box(c).Size(24, 24).Radius(999).Background(checkBg).Border(2, checkBorder).Center().Shrink(0).Children(func() {
								if selected {
									ui.Icon(c, icons["check"]).Size(13, 13).TextColor(ui.Hex("#FFFFFF"))
								}
							})
						} else if a.confirmDelete != m.id {
							more := ui.ButtonBase(c.Key("material-more-"+m.id)).Label("更多 "+title).Size(26, 26).Radius(999).
								Background(withAlpha(ui.Hex("#0B071C"), .56)).TextColor(ui.Hex("#FFFFFF")).Shrink(0)
							if more.Hovered() {
								more.Background(withAlpha(ui.Hex("#0B071C"), .78))
							}
							more.Children(func() {
								icon(c, "more", 14)
							})
							more.PopoverMenuButton(func(menu *ui.Menu) {
								if coverable && menu.Item("设置封面").Chosen() {
									a.chooseMaterialCover(m.id, title)
								}
								if coverable {
									menu.Separator()
								}
								if menu.Item("删除").Chosen() {
									a.confirmDelete = m.id
								}
							})
						}
					})
					if diffLabel != "" {
						ui.Row(c).Absolute().Left(12).Bottom(10).Padding(3, 9).Radius(999).Background(withAlpha(ui.Hex("#0B071C"), .58)).Children(func() {
							ui.Text(c, diffLabel).FontSize(10).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
						})
					}
				})
				// Bottom vibrant gradient footer
				ui.Column(c).FillWidth().Grow(1).Padding(14, 16).Justify(ui.SpaceBetween).LinearGradient(grad).Children(func() {
					ui.Text(c, title).FillWidth().FontSize(14).Bold().LineHeight(1.35).TextColor(ui.Hex("#FFFFFF")).MaxLines(2).TextAlign(ui.Start).Tooltip(title)
					ui.Row(c).FillWidth().Height(10).Radius(999).Background(withAlpha(ui.Hex("#FFFFFF"), .28)).Clip().Children(func() {
						if frac > 0 {
							barCol := ui.Hex("#FEF08A")
							if pct >= 100 {
								barCol = vibrantMint
							}
							ui.Box(c).Grow(frac).FillHeight().Radius(999).Background(barCol)
						}
						ui.Box(c).Grow(max(1-frac, .001))
					})
				})
			})
		}).OnClick(click)
		if a.confirmDelete == m.id {
			a.deleteVeilFor(c, m.id, title, question, hint)
			return
		}
	})
}

// vibrantShowDetail implements Figma 01C · 05 for any subscribed channel
// (Douyin / YouTube / Podcast / Bilibili): Hero Channel Card with 3D sky-blue
// "检查新作品" + coral-rose "继续最近一条", followed by a 4-column 3:4 poster grid.
func (a *app) vibrantShowDetail(c *ui.Context, show library.Show) {
	if a.showList == nil {
		a.showList = &ui.ListState{}
	}
	// Hero Channel Card matching Figma 01C · 05
	hero := ui.Row(c.Key("vibrant-show-hero-"+show.ID)).FillWidth().Padding(18, 22).Gap(16).AlignItems(ui.Center).
		Radius(22).Background(surface).Border(1.5, accent).
		Shadow(0, 10, 26, 0, withAlpha(ui.Hex("#4C1D95"), .07))
	hero.Children(func() {
		ui.Box(c).Size(52, 52).Radius(999).Clip().Shrink(0).Border(2, accentSoft).Children(func() {
			a.thumb(c, show.Cover, "rss", 52, 52)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, subscriptionTitle(show)).FontSize(18).Bold().SingleLine()
			var sub string
			if source.IsDouyinSpace(show.FeedURL) {
				sub = a.douyinCreatorMeta(show)
			} else if meta := showMeta(show); meta != "" {
				sub = fmt.Sprintf("已收录 %d 条作品 · %s", len(a.showItems), meta)
			} else {
				sub = fmt.Sprintf("已收录 %d 条作品 · 点击封面即开即练", len(a.showItems))
			}
			caption(c, sub).SingleLine()
		})
		// Sky-blue 3D "检查新作品" button
		refreshLabel := "检查新作品"
		if a.refreshing {
			refreshLabel = "检查中…"
		}
		rf := ui.ButtonBase(c.Key("vibrant-show-refresh-"+show.ID)).Label(refreshLabel).Height(38).Padding(0, 16).Gap(6).
			Radius(999).LinearGradient(ui.LinearGradient{
			Angle: 135,
			Stops: []ui.GradientStop{{Color: vibrantSky, At: 0}, {Color: vibrantBlue, At: 1}},
		}).TextColor(ui.Hex("#FFFFFF")).Shadow(0, 3, 0, 0, ui.Hex("#0369A1")).Disabled(a.refreshing).Shrink(0)
		pressFeedback(rf, rf.Pressed())
		if rf.Children(func() {
			icon(c, "refresh", 14)
			ui.Text(c, refreshLabel).FontSize(13).Bold().SingleLine()
		}).Clicked() {
			a.refreshShow(show)
		}
		// Coral-rose 3D "继续最近一条" button
		if len(a.showItems) > 0 {
			latest := a.showItems[0]
			button(c, "vibrant-show-continue-"+show.ID, "继续最近一条", "play", primaryButton).Height(38).OnClick(func() {
				a.studyNow(show, latest)
			})
		}
	})

	items := a.showItems
	if source.IsDouyinSpace(show.FeedURL) {
		ui.Row(c.Key("vibrant-douyin-filters")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			names, selected := make([]string, len(douyinFilters)), 0
			for i, f := range douyinFilters {
				names[i] = f.label
				if a.showFilter.kind == f.kind {
					selected = i
				}
			}
			if idx := segmented(c, "douyin-filter", names, selected); idx >= 0 {
				a.showFilter.kind = douyinFilters[idx].kind
			}
		})
		filtered := make([]library.ShowItem, 0, len(a.showItems))
		for _, it := range a.showItems {
			if a.matches(it, a.showFilter) {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}

	if len(items) == 0 {
		emptyState(c, "rss", "还没有单集。", nil)
		return
	}

	width, _ := c.Size()
	room := width - 244 - 20 - 2*space5 - space4
	cols := int((room + 16) / (210 + 16))
	cols = min(max(cols, 2), 4)
	spans := cardRows(len(items), cols)

	palettes := []ui.LinearGradient{
		{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#FF5C93"), At: 0}, {Color: ui.Hex("#7C3AED"), At: 1}}},
		{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#38BDF8"), At: 0}, {Color: ui.Hex("#2563EB"), At: 1}}},
		{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#10B981"), At: 0}, {Color: ui.Hex("#047857"), At: 1}}},
		{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#FF9F43"), At: 0}, {Color: ui.Hex("#EA580C"), At: 1}}},
		{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#A855F7"), At: 0}, {Color: ui.Hex("#4F46E5"), At: 1}}},
		{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#06B6D4"), At: 0}, {Color: ui.Hex("#0284C7"), At: 1}}},
	}

	a.showList.Key = func(r int) any { return items[spans[r][0]].GUID }
	staggeredList(c, "show-items-"+show.ID, a.showList, len(spans), 0, func(row int, entry listEntry) {
		span := spans[row]
		ui.Grid(c.Key("show-poster-row-"+items[span[0]].GUID)).Columns(cols).Gap(16).FillWidth().Margin(0, 0, 16, 0).Children(func() {
			for col, pos := 0, span[0]; pos < span[1]; col, pos = col+1, pos+1 {
				ep := items[pos]
				grad := palettes[pos%len(palettes)]
				el := entry.apply(ui.Box(c.Key("show-poster-"+ep.GUID)).FillWidth(), row, col, cols)
				a.vibrantShowItemPoster(c, el, show, ep, grad)
			}
		})
	}).Grow(1).FillWidth()
}

func (a *app) vibrantShowItemPoster(c *ui.Context, el ui.Element, show library.Show, ep library.ShowItem, grad ui.LinearGradient) {
	el.Children(func() {
		libIdx := a.libraryIndexOf(ep)
		statusLabel := "按需下载"
		rightLabel := "未下载"
		var frac float32
		var pct int
		if libIdx >= 0 {
			done, total := progressOf(a.items[libIdx])
			if total > 0 {
				frac = float32(done) / float32(total)
				pct = percent(done, total)
			}
			switch {
			case pct >= 100:
				statusLabel = "已通关"
				rightLabel = "100%"
			case done > 0:
				statusLabel = "学习中"
				rightLabel = fmt.Sprintf("%d%%", pct)
			default:
				statusLabel = "未开始"
				rightLabel = "已下载"
			}
		}
		coverAddr := itemThumb(&show, ep)
		card := ui.ButtonBase(c.Key("show-ep-card-"+ep.GUID)).Label(ep.Title).FillWidth().Height(310).Radius(20).Clip().
			Background(surface).Border(1, vibrantBorder()).Shadow(0, 12, 26, 0, withAlpha(ui.Hex("#171429"), .12))
		if card.Hovered() {
			card.Border(2, accent).Shadow(0, 16, 32, 0, withAlpha(accent, .20))
		}
		pressFeedback(card, card.Pressed())
		card.Children(func() {
			ui.Column(c).Fill().Children(func() {
				ui.Box(c).FillWidth().Height(176).Shrink(0).LinearGradient(grad).Clip().Children(func() {
					if coverAddr != "" {
						if bmp := a.thumbImageAt(coverAddr, 640); bmp != nil {
							ui.Image(c, bmp).Fill().Fit(ui.Cover)
						}
					}
					ui.Row(c).Absolute().Left(12).Right(12).Top(12).AlignItems(ui.Center).Children(func() {
						pillBg, pillFg := withAlpha(ui.Hex("#0B071C"), .58), ui.Hex("#FFFFFF")
						switch statusLabel {
						case "已通关":
							pillBg, pillFg = ui.Hex("#00D69F"), ui.Hex("#052E20")
						case "学习中":
							pillBg, pillFg = accent, ui.Hex("#FFFFFF")
						}
						ui.Row(c).Padding(4, 10).Radius(999).Background(pillBg).Children(func() {
							ui.Text(c, statusLabel).FontSize(11).Bold().TextColor(pillFg).SingleLine()
						})
						ui.Box(c).Grow(1)
						ui.Row(c).Padding(4, 9).Radius(999).Background(withAlpha(ui.Hex("#0B071C"), .58)).Children(func() {
							ui.Text(c, rightLabel).FontSize(11).Bold().TextColor(ui.Hex("#FEF08A")).SingleLine()
						})
					})
					if source.IsDouyinSpace(show.FeedURL) {
						a.douyinProgressBadge(c, ep, libIdx)
					}
				})
				ui.Column(c).FillWidth().Grow(1).Padding(14, 16).Justify(ui.SpaceBetween).LinearGradient(grad).Children(func() {
					ui.Text(c, ep.Title).FillWidth().FontSize(14).Bold().LineHeight(1.35).TextColor(ui.Hex("#FFFFFF")).MaxLines(2).TextAlign(ui.Start).Tooltip(ep.Title)
					ui.Row(c).FillWidth().Height(10).Radius(999).Background(withAlpha(ui.Hex("#FFFFFF"), .28)).Clip().Children(func() {
						if frac > 0 {
							barCol := ui.Hex("#FEF08A")
							if pct >= 100 {
								barCol = vibrantMint
							}
							ui.Box(c).Grow(frac).FillHeight().Radius(999).Background(barCol)
						}
						ui.Box(c).Grow(max(1-frac, .001))
					})
				})
			})
		}).OnClick(func() {
			a.studyNow(show, ep)
		})
	})
}
