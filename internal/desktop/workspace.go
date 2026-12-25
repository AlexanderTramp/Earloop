package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/source"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func (a *app) view(c *ui.Context) {
	// The theme the window starts a frame with follows the system, so its Dark
	// flag is the system's appearance.
	a.applySkin(c.Theme().Dark)
	a.reduceMotion = c.Preferences().ReduceMotion
	c.SetTheme(appTheme())
	if a.review.open && a.page != a.review.from {
		// Leaving the page a round was opened in ends the round.
		a.closeReview()
	}
	if a.review.open {
		if round := a.review.round; round != nil {
			round.audio.tick(c)
		}
	} else {
		a.tick(c)
	}
	// The player bar spans the whole window under the sidebar and the page.
	rootCol := ui.Column(c).Fill().Background(canvas).TextColor(ink)
	if vibrantOn && (!a.isFullSubpage() || a.review.open) {
		rootCol.LinearGradient(vibrantCanvasGrad())
	} else if vibrantOn && vibrantDefaultTheme && !appDark {
		rootCol.Background(mix(canvas, surface, .72))
	}
	rootCol.Children(func() {
		if vibrantOn && vibrantDefaultTheme && !appDark && (a.page == pageHome || a.page == pageImport) && !a.review.open {
			ui.Box(c).RadialGradient(canvasGlow(vibrantCoral)).Size(740, 680).Absolute().Left(-210).Top(-250).IgnoreInput(true)
			ui.Box(c).RadialGradient(canvasGlow(vibrantSky)).Size(760, 680).Absolute().Right(-190).Top(-210).IgnoreInput(true)
		}
		if rainbowOn {
			ui.Box(c.Key("rainbow-bar")).FillWidth().Height(4).LinearGradient(rainbowGradient(90))
		}
		a.windowBody(c)
		if vibrantOn && a.importing && (a.review.open || a.collectionDetailActive() || a.isFullSubpage()) {
			a.floatingImportPill(c)
		}
		a.toast(c)
		a.suggestionCard(c)
		if !a.review.open {
			a.wordCard(c)
			a.microphoneDialog(c)
		}
		a.eggOverlay(c)
		a.appearanceWaveOverlay(c)
		a.componentAskModal(c)
		a.setupOverlay(c)
		a.diagnosisView(c)
		if !a.review.open && a.page == pageStudy {
			shadowFireworks(c, a.celebration)
		}
		if r := a.review.round; a.review.open && r != nil && r.celebrate {
			shadowFireworks(c, r.celebrateAt)
		}
	})
	a.saveSidePanel(c)
	a.finishDeletion()
	a.finishReset()
}

// windowBody is what fills the window: the sidebar with the page and the
// player bar. It is built a second time, in the old colours, while the
// appearance ripple spreads (appearance_wave.go).
func (a *app) windowBody(c *ui.Context) {
	detail := a.review.open || a.collectionDetailActive()
	useIsland := a.floatingChrome()
	if vibrantOn {
		if useIsland {
			// The navigation island and the player bar float over the page: it fills
			// the window, and a page that scrolls in one box keeps their room inside
			// its content so it scrolls underneath them.
			ui.Column(c.Key("vibrant-shell")).Grow(1).FillWidth().Children(func() {
				// The bars come first in the tree (the navigation reads first) and sit
				// on top of the page by their z-order.
				ui.Column(c.Key("floating-nav")).Absolute().Left(0).Right(0).Top(0).Children(func() { a.topNavIsland(c) })
				page := ui.Column(c.Key(a.pageSwapKey())).Grow(1).FillWidth()
				if a.floatingScrolledPage() {
					page.Padding(0, vibrantPageInset(c), 0, vibrantPageInset(c)).Gap(space4)
				} else {
					page.Padding(floatingNavClear(c), vibrantPageInset(c), floatingPlayerClear(), vibrantPageInset(c)).Gap(space4)
				}
				if a.pageSwapped {
					page.Transition(studyPageSwap)
				}
				page.Children(func() { a.content(c) })
				ui.Column(c.Key("floating-player")).Absolute().Left(0).Right(0).Bottom(0).Children(func() { a.playerBar(c) })
			})
			return
		}
		ui.Column(c.Key("vibrant-shell")).Grow(1).FillWidth().Children(func() {
			page := ui.Column(c.Key(a.pageSwapKey())).Grow(1).FillWidth()
			if !(a.isFullSubpage() && !a.review.open) {
				page.Padding(0, space5, space5, space5).Gap(space4)
			}
			if a.pageSwapped {
				page.Transition(studyPageSwap)
			}
			page.Children(func() {
				if !(a.isFullSubpage() && !a.review.open) {
					mainTopBand(c, space4)
				}
				a.content(c)
			})
		})
		if !detail && a.page != pageSummary {
			a.playerBar(c)
		}
		return
	}
	ui.Row(c).Grow(1).FillWidth().Children(func() {
		if !vibrantOn {
			a.sidebar(c)
		}
		ui.Column(c).Grow(1).FillHeight().Children(func() {
			// The study page and the browsing pages are different boxes, so
			// opening or leaving the study page fades and lifts the new one in.
			// The study page runs to the window's edges: its practice column
			// and its sentence list pad themselves.
			page := ui.Column(c.Key(a.pageSwapKey())).Grow(1).FillWidth()
			bleed := a.isFullSubpage() && !a.review.open
			if !bleed {
				page.Padding(0, space5, space5, space5).Gap(space4)
			}
			if a.pageSwapped {
				page.Transition(studyPageSwap)
			}
			page.Children(func() {
				if !bleed {
					mainTopBand(c, space4)
				}
				a.content(c)
			})
		})
	})
	if detail {
		return
	}
	a.playerBar(c)
}

// isFullSubpage reports whether the page owns the full window chrome without
// the browsing navigation island or persistent bottom player bar.
func (a *app) isFullSubpage() bool {
	return a.page == pageStudy || a.page == pageSummary
}

// floatingChrome reports whether the browsing page shows under the floating
// navigation island and player bar of the vibrant theme.
func (a *app) floatingChrome() bool {
	return vibrantOn && !a.review.open && !a.collectionDetailActive() && !a.isFullSubpage()
}

// floatingScrolledPage reports whether the page scrolls in one box that runs
// under the floating navigation island and player bar; its content keeps their
// room itself. The other pages keep their fixed headers between the two.
func (a *app) floatingScrolledPage() bool {
	switch a.page {
	case pageHome, pageReviews, pageSettings, pageImport:
		return true
	}
	return false
}

// navigationIslandHeight is the full height of the navigation island with its
// padding, as WindowChrome lays it out.
func navigationIslandHeight(c *ui.Context) float32 {
	top := float32(20)
	if bar := c.TitleBar(); bar.Left > 0 {
		top = max(0, (bar.Height-62)/2)
	}
	return top + 62 + space2
}

// floatingNavClear is the room a page keeps at its top to start below the
// floating navigation island.
func floatingNavClear(c *ui.Context) float32 {
	return navigationIslandHeight(c) + 14
}

// floatingPlayerClear is the room a page keeps at its foot so its last row can
// scroll above the floating player bar.
func floatingPlayerClear() float32 {
	return playerBarHeight + space3 + space4
}

var studyPageSwap = ui.ElementTransition{
	Animation: &ui.Smooth,
	Enter:     &ui.Motion{Y: 16},
	Exit:      &ui.Motion{Y: 10},
}

// pageSwapKey names the box the main area is built in: the study page has one
// of its own, every browsing page shares another.
func (a *app) pageSwapKey() string {
	switch a.page {
	case pageStudy:
		return "page-study"
	case pageSummary:
		return "page-summary"
	default:
		return "page-browse"
	}
}

// content 根据侧边栏选中的入口渲染主区域。
func (a *app) content(c *ui.Context) {
	a.syncOpening()
	if a.review.open {
		a.reviewPanel(c)
		return
	}
	switch a.page {
	case pageHome:
		a.homePage(c)
	case pageStudy:
		a.studyPage(c)
	case pageLibrary:
		if vibrantOn {
			a.vibrantLibraryPage(c)
		} else {
			a.libraryPage(c)
		}
	case pageDocument:
		a.documentPage(c)
	case pageHistory:
		if vibrantOn {
			a.vibrantMediaShell(c, func() { a.historyPage(c) })
		} else {
			a.historyPage(c)
		}
	case pageReviews:
		a.reviewList(c)
	case pageSettings:
		a.settingsPage(c)
	case pageImport:
		a.importPage(c)
	case pageShows:
		if show := a.currentShow(); vibrantOn && show != nil && channelOf(*show) == channelPodcast && !isNCE(*show) {
			ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
				if backButton(c, "podcast-back", "返回订阅").Clicked() {
					a.showID = ""
				}
				ui.Text(c, show.Title).Bold().SingleLine().Grow(1).MinWidth(0)
			})
			a.showDetail(c, *show)
		} else if vibrantOn {
			a.vibrantMediaShell(c, func() { a.showsPage(c) })
		} else {
			a.showsPage(c)
		}
	case pageDiscover:
		a.discoverPage(c)
	case pageCollection:
		a.collectionPage(c)
	case pageSummary:
		a.summaryPage(c)
	case pageProfile:
		a.profilePage(c)
	}
}

// pageHeader 渲染页面标题与可选的说明；所有页面共用。
// setMode 切换学习模式，并保留当前句与听写草稿。
func (a *app) setMode(mode study.Mode) {
	item := a.item()
	if item == nil || item.Session.Mode == mode {
		return
	}
	a.saveDraft()
	a.stopWordAudio()
	a.playWhenReady = false
	a.stopAfterCaption = false
	a.resetShadow()
	if a.player != nil {
		a.player.Pause()
	}
	item.Session.Mode = mode
	a.practice.Finished = false
	if mode == study.Dictation || mode == study.Shadow {
		// The task lives in the 练习 workbench.
		a.sidebarTab = tabPractice
	} else if mode == study.Watch && a.sidebarTab == tabPractice && !a.practice.RoundEnd {
		a.sidebarTab = tabSentences
	}
	// The sentence the mode practises may be a different one, so is its draft.
	a.loadDraft()
	a.grade = nil
	a.revealed = false
	a.listening.hideRevealedAnswers()
	a.keepCursorInUnits()
	if err := a.save(); err != nil {
		a.reportError(err.Error())
	}
}

// The picture of an episode in the library list, 16:9.
const (
	libraryThumbWidth  float32 = 96
	libraryThumbHeight float32 = 54
)

func (a *app) libraryPage(c *ui.Context) {
	materials := a.materials()
	a.syncGroupFilter()
	if len(materials) == 0 {
		a.emptyLibrary(c)
		return
	}
	listPageColumn(c, "library-page", func() {
		rows := materialRows(materials, a.libraryQuery, a.groupUI.filter, a.memberships, a.groups, a.groupUI.byGroup)
		a.libraryToolbar(c, materialVisibleIDs(rows, materials), materials)
		search := ui.TextInput(c.Key("library-search"), &a.libraryQuery).Placeholder("搜索标题").Label("搜索素材").FillWidth().Height(heightLarge)
		if vibrantOn {
			search.Radius(999).Background(surface).Border(1.5, vibrantBorder()).Padding(0, 16)
		}
		a.manageGroups(c)
		if len(rows) == 0 {
			emptyState(c, "search", "没有匹配的内容。", nil)
			return
		}
		if a.startingOut() {
			note(c, startHint)
		}
		cols := a.libraryColumns(c)
		grid := materialGridRows(rows, cols)
		a.libraryList.Key = func(i int) any { return grid[i].key(materials) }
		staggeredList(c, "library-list", &a.libraryList, len(grid), 0, func(row int, entry listEntry) {
			if grid[row].heading.heading != "" {
				entry.apply(ui.Column(c.Key("library-heading-entry")).FillWidth(), row, 0, 1).Children(func() {
					materialHeading(c, grid[row].heading)
				})
				return
			}
			indices := grid[row].cards
			cardGrid(c, "library-cards-"+materials[indices[0]].id, cols).Children(func() {
				for column, i := range indices {
					m := materials[i]
					el := entry.apply(ui.Box(c.Key("library-row-"+m.id)).FillWidth(), row, column, cols)
					if m.doc {
						a.documentCard(c, el, m)
					} else {
						a.libraryCard(c, el, m.media)
					}
				}
			})
		}).Grow(1).FillWidth()
	})
}

// The library is a grid of compact horizontal cards, where the history is a
// list of rows: cards at least this wide, with the picture beside the title.
const (
	libraryCardMinWidth float32 = 264
	libraryCardMaxCols          = 3
	libraryGap                  = space4
)

// libraryColumns is how many cards fit across the page's width.
func (a *app) libraryColumns(c *ui.Context) int {
	return a.cardColumns(c, libraryCardMinWidth, libraryCardMaxCols)
}

// cardColumns is how many cards at least minWidth wide fit across a page of
// the main area, at most `most`; a narrow window gets one column.
func (a *app) cardColumns(c *ui.Context, minWidth float32, most int) int {
	width, _ := c.Size()
	room := min(width-a.sidebarSpan()-2*space5, listPageWidth) - space4 // the page's padding and the scroll bar
	cols := int((room + libraryGap) / (minWidth + libraryGap))
	return min(max(cols, 1), most)
}

// cardRows splits n entries into lines of at most cols, as [start, end) pairs.
func cardRows(n, cols int) [][2]int {
	var rows [][2]int
	for start := 0; start < n; start += cols {
		rows = append(rows, [2]int{start, min(start+cols, n)})
	}
	return rows
}

// cardGrid is one line of a card list: its cards share the width evenly, with
// the gap that also spaces the lines.
func cardGrid(c *ui.Context, key string, cols int) ui.Element {
	return ui.Grid(c.Key(key)).Columns(cols).Gap(libraryGap).FillWidth().Margin(0, 0, libraryGap, 0)
}

// Kinds of episode, the groups of the library list, in the order they appear.
const (
	kindYouTube    = "YouTube"
	kindPodcast    = "播客"
	kindXiaoyuzhou = "小宇宙"
	kindLocal      = "本地文件"
	kindOther      = "链接"
)

var kindOrder = []string{kindYouTube, source.Bilibili, kindPodcast, kindXiaoyuzhou, kindLocal, kindOther}

// kindOf says where an episode came from, from the label it was imported
// under: "YouTube · 频道名", "播客 · 节目名", "小宇宙 · 节目名", a local file
// or a pasted link of any other kind.
func kindOf(ep study.Episode) string {
	origin, _, _ := strings.Cut(ep.Source, " · ")
	switch origin {
	case kindYouTube, source.Bilibili, kindPodcast, kindXiaoyuzhou, kindLocal:
		return origin
	case "":
		return kindLocal
	}
	return kindOther
}

// libraryCard draws an episode of the library: a compact horizontal card with
// its picture on the left, its title and source beside it, and its difficulty,
// progress and actions along the foot. While episodes are being picked, a check
// box sits over the picture, and a click picks the episode instead of opening
// it.
func (a *app) libraryCard(c *ui.Context, el ui.Element, i int) {
	item := a.items[i]
	ep := item.Episode
	selected := i == a.current
	click := func() { a.selectEpisode(i); a.showStudy() }
	if a.pick.active {
		selected = a.pick.ids[ep.ID]
		click = func() { a.pick.set(ep.ID, !a.pick.ids[ep.ID]) }
	}
	done, total := progressOf(item)
	var progress float32
	if total > 0 {
		progress = float32(done) / float32(total)
	}
	a.materialCard(c, el, ep.ID, ep.Title, selected, "删除这一集？", a.episodeDeleteHint(ep), click, materialCardBody{
		coverable: kindOf(ep) == kindLocal,
		cover: func() {
			a.coverThumb(c, a.episodeThumb(ep), "headphones", durationText(episodeSeconds(ep)))
		},
		subtitle: sourceLabel(ep),
		subtitleSide: func() {
			a.episodeStarRow(c, "stars-"+ep.ID, ep.ID, 14)
		},
		progress: progress,
		meta: func() {
			if vibrantOn {
				if v, ok := a.difficultyOf(ep); ok {
					bg, fg := ui.Hex("#EFF6FF"), ui.Hex("#0284C7")
					switch v.level {
					case study.Easy:
						bg, fg = ui.Hex("#ECFDF5"), ui.Hex("#047857")
					case study.Hard:
						bg, fg = ui.Hex("#FFF7ED"), ui.Hex("#EA580C")
					}
					if appDark {
						bg = withAlpha(fg, .18)
						fg = mix(fg, ui.Hex("#FFFFFF"), .45)
					}
					ui.Row(c).Padding(3, 10).Gap(4).Radius(999).Background(bg).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icons[iconName(v.level)]).Size(12, 12).TextColor(fg)
						ui.Text(c, v.text()).FontSize(11).Bold().TextColor(fg).SingleLine()
					})
				}
				if total > 0 {
					pillBg, pillFg := vibrantLavender, vibrantViolet
					if appDark {
						pillBg, pillFg = withAlpha(vibrantViolet, .22), ui.Hex("#C4B5FD")
					}
					ui.Row(c).Padding(3, 10).Radius(999).Background(pillBg).AlignItems(ui.Center).Children(func() {
						ui.Text(c, fmt.Sprintf("第 %d 句", done)).FontSize(11).Bold().TextColor(pillFg).SingleLine()
					})
				}
				return
			}
			if v, ok := a.difficultyOf(ep); ok {
				ui.Row(c).Gap(space1).AlignItems(ui.Center).Children(func() {
					icon(c, iconName(v.level), 14)
					caption(c, v.text()).SingleLine()
				})
			}
			if total > 0 {
				caption(c, fmt.Sprintf("第 %d 句", done)).SingleLine()
			}
		},
	})
}

// documentCard draws a reading document of the library: a compact horizontal
// card with its cover glyph on the left and its title and kind beside it. A
// click opens it, or picks it while episodes and documents are being picked.
func (a *app) documentCard(c *ui.Context, el ui.Element, m materialItem) {
	d := a.documents[m.document]
	selected := false
	click := func() { a.openDocument(d.ID) }
	if a.pick.active {
		selected = a.pick.ids[d.ID]
		click = func() { a.pick.set(d.ID, !a.pick.ids[d.ID]) }
	}
	detail := "文档"
	if m.synthesized {
		detail = "文档 · 已合成"
	}
	a.materialCard(c, el, d.ID, d.Title, selected, "删除这份文档？", documentDeleteHint, click, materialCardBody{
		coverable: true,
		cover:     func() { a.coverThumb(c, a.materialCoverAddress(d.ID), "book", "") },
		subtitle:  detail,
		progress:  a.documentProgress(d.ID),
	})
}

// documentProgress is how far a document's own playback has reached, or zero
// when it has no real progress yet. Plain documents never get a fake line.
func (a *app) documentProgress(id string) float32 {
	for _, item := range a.items {
		if item.Episode.ID != id {
			continue
		}
		done, total := progressOf(item)
		if total > 0 && done > 0 {
			return float32(done) / float32(total)
		}
		return 0
	}
	return 0
}

// materialCardBody is what fills the shared cover, title and foot of a library
// card: subtitle sits under the title, meta draws the media-only lines at the
// left of the foot, and progress fills the thin line along its bottom when it
// is positive.
type materialCardBody struct {
	coverable    bool
	cover        func()
	subtitle     string
	subtitleSide func()
	meta         func()
	progress     float32
}

// materialCard is the one card shell and body shared by episodes and documents:
// its cover, title, subtitle and foot, the click that opens or picks it, and
// the check box, delete control or confirmation veil laid over it.
func (a *app) materialCard(c *ui.Context, el ui.Element, id, title string, selected bool, question, hint string, click func(), body materialCardBody) {
	el.Children(func() {
		cardRad := radiusCard
		if vibrantOn {
			cardRad = 20
		}
		card := ui.ButtonBase(c.Key("library-card-" + id)).Label(title).FillWidth().Padding(space4).Radius(cardRad)
		softCard(card)
		if selected {
			card.Border(2, accent)
		} else if card.Hovered() {
			if vibrantOn {
				card.Border(1.5, accent)
			} else {
				card.Background(well)
			}
		}
		card.Children(func() {
			ui.Column(c).FillWidth().Gap(space3).Children(func() {
				ui.Row(c).FillWidth().Gap(space4).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Width(libraryThumbWidth).Shrink(0).Children(func() {
						body.cover()
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
						ui.Text(c, title).FillWidth().FontSize(fontBody).Bold().LineHeight(lineHeight).MaxLines(2).TextAlign(ui.Start)
						if body.subtitle != "" || body.subtitleSide != nil {
							ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
								if body.subtitle != "" {
									caption(c, body.subtitle).Grow(1).MinWidth(0).SingleLine()
								}
								if body.subtitleSide != nil {
									body.subtitleSide()
								}
							})
						}
					})
				})
				ui.Row(c).FillWidth().MinHeight(28).Gap(space2).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Grow(1).MinWidth(0).Gap(space2).AlignItems(ui.Center).Children(func() {
						if body.meta != nil {
							body.meta()
						}
					})
					if a.pick.active || a.confirmDelete == id {
						return
					}
					more := iconAction(c, "material-more-"+id, "更多 "+title, "more").Size(28, 28)
					more.PopoverMenuButton(func(m *ui.Menu) {
						if body.coverable && m.Item("设置封面").Chosen() {
							a.chooseMaterialCover(id, title)
						}
						if body.coverable {
							m.Separator()
						}
						if m.Item("删除").Chosen() {
							a.confirmDelete = id
						}
					})
				})
				if body.progress > 0 {
					progressBar(c, body.progress)
				}
			})
		}).OnClick(click)
		if a.pick.active {
			ui.Box(c).Absolute().Left(space3).Top(space3).Background(surface).Radius(radiusControl).Padding(space1).Children(func() {
				on := a.pick.ids[id]
				if ui.Checkbox(c.Key("pick-"+id), &on, "").Label("选择 " + title).Changed() {
					a.pick.set(id, on)
				}
			})
			return
		}
		if a.confirmDelete == id {
			a.deleteVeilFor(c, id, title, question, hint)
			return
		}
	})
}

// listRow is the shared list entry of the library and subscriptions: a full
// width button with a hairline below it and a fill when selected or hovered.
func listRow(c *ui.Context, label string, selected bool, body func()) ui.Element {
	b := ui.ButtonBase(c).FillWidth().Padding(space4, space3).BorderWidth(0, 0, 1, 0).BorderColor(line).Label(label)
	switch {
	case b.Pressed():
		b.Background(pressed)
	case selected || b.Hovered():
		b.Background(well)
	}
	return b.Children(func() {
		ui.Column(c).FillWidth().Gap(space2).Children(body)
	})
}

func (a *app) empty(c *ui.Context) {
	ui.Box(c).Grow(1).FillWidth().Center().Children(func() {
		panel(c).Width(380).Padding(space5).Gap(space4).Children(func() {
			ui.Icon(c, icons["headphones"]).Size(32, 32)
			ui.Text(c, "从一份真实的英语开始").FontSize(fontHeading).Bold()
			if button(c, "start-import", "添加素材", "plus", primaryButton).FillWidth().Clicked() {
				a.page = pageImport
			}
		})
	})
}

// sourceLabel names where an episode came from and where its subtitles did.
func sourceLabel(ep study.Episode) string {
	label := ep.Source
	if label == "" {
		label = "本地文件"
	}
	if ep.SubtitleSource != "" {
		label += " / " + ep.SubtitleSource
	}
	return label
}
