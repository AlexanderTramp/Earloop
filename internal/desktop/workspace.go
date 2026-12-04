package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/library"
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
	ui.Column(c).Fill().Background(canvas).TextColor(ink).Children(func() {
		if rainbowOn && !a.practiceActive() {
			ui.Box(c.Key("rainbow-bar")).FillWidth().Height(4).LinearGradient(rainbowGradient(90))
		}
		a.windowBody(c)
		a.toast(c)
		a.suggestionCard(c)
		if !a.review.open {
			a.wordCard(c)
			a.microphoneDialog(c)
		}
		a.eggOverlay(c)
		a.appearanceWaveOverlay(c)
		a.componentSetupOverlay(c)
		a.setupOverlay(c)
		if !a.review.open && (a.page == pageStudy || a.page == pageFocus) {
			shadowFireworks(c, a.celebration)
		}
	})
	a.finishDeletion()
	a.finishReset()
}

// windowBody is what fills the window: the focus page, or the
// sidebar with the page and the player bar. It is built a second time, in the
// old colours, while the appearance ripple spreads (appearance_wave.go).
func (a *app) windowBody(c *ui.Context) {
	if a.practiceActive() {
		a.scoped(ui.Column(c.Key("scope-focus")).Grow(1).FillWidth().Padding(0, space5, space5, space5).Gap(space4)).Children(func() {
			if a.review.open {
				a.reviewPage(c)
				return
			}
			mainTopBand(c, space4)
			a.focusPage(c)
		})
	} else {
		a.scoped(ui.Row(c.Key("scope-normal")).Grow(1).FillWidth()).Children(func() {
			a.sidebar(c)
			ui.Column(c).Grow(1).FillHeight().Children(func() {
				// The study page and the browsing pages are different boxes, so
				// opening or leaving the study page fades and lifts the new one in.
				page := ui.Column(c.Key(a.pageSwapKey())).Grow(1).FillWidth().Padding(0, space5, space5, space5).Gap(space4)
				if a.scopeSwitched {
					page.Transition(practiceSwap)
				}
				page.Children(func() {
					mainTopBand(c, space4)
					a.content(c)
				})
			})
		})
		if !a.review.open {
			if a.page != pageStudy && a.tr.running {
				ui.Box(c.Key("browse-translation-progress")).FillWidth().Shrink(0).Padding(space2, space4).Background(surface).Children(func() {
					a.translationProgress(c, a.tr.episode)
				})
			}
			a.playerBar(c)
		}
	}
}

// pageSwapKey names the box the main area is built in: the study page has one
// of its own, every browsing page shares another.
func (a *app) pageSwapKey() string {
	if a.page == pageStudy {
		return "page-study"
	}
	return "page-browse"
}

// content 根据侧边栏选中的入口渲染主区域。
func (a *app) content(c *ui.Context) {
	if a.review.open {
		a.reviewPanel(c)
		return
	}
	switch a.page {
	case pageHome:
		a.homePage(c)
	case pageStudy:
		a.studyPage(c)
	case pageFocus:
		a.focusPage(c)
	case pageLibrary:
		a.libraryPage(c)
	case pageHistory:
		a.historyPage(c)
	case pageReviews:
		a.reviewList(c)
	case pageSettings:
		a.settingsPage(c)
	case pageImport:
		a.importPage(c)
	case pageShows:
		a.showsPage(c)
	case pageDiscover:
		a.discoverPage(c)
	case pageWords:
		a.wordsPage(c)
	case pageGrammar:
		a.grammarPage(c)
	case pageProfile:
		if a.prefs.StarMode {
			a.profilePage(c)
		} else {
			a.homePage(c)
		}
	}
}

// pageHeader 渲染页面标题与可选的说明；所有页面共用。
func pageHeader(c *ui.Context, heading, subtitle string) {
	ui.Column(c).FillWidth().Gap(space1).Children(func() {
		ui.Text(c, heading).FontSize(fontHeading).Bold().SingleLine()
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(fontSmall).TextColor(muted).MaxLines(1)
		}
		rainbowRule(c)
	})
}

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
	a.grade = nil
	a.revealed = false
	a.listening.hideRevealedAnswers()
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
	rows := libraryRows(a.items, a.libraryQuery)
	a.libraryToolbar(c, rows)
	ui.TextInput(c.Key("library-search"), &a.libraryQuery).Placeholder("搜索标题").Label("已下载搜索").FillWidth().Height(heightLarge)
	if len(rows) == 0 {
		note(c, "没有匹配的内容。可以在左侧点击「添加素材」添加。")
	} else if a.startingOut() {
		note(c, startHint)
	}
	cols := a.libraryColumns(c)
	grid := libraryGridRows(rows, cols)
	a.libraryList.Key = func(i int) any { return grid[i].key(a.items) }
	staggeredList(c, "library-list", &a.libraryList, len(grid), 0, func(row int, entry listEntry) {
		if grid[row].heading.heading != "" {
			entry.apply(ui.Column(c.Key("library-heading-entry")).FillWidth(), row, 0, 1).Children(func() {
				a.libraryHeading(c, grid[row].heading)
			})
			return
		}
		indices := grid[row].cards
		cardGrid(c, "library-cards-"+a.items[indices[0]].Episode.ID, cols).Children(func() {
			for column, i := range indices {
				el := entry.apply(ui.Box(c.Key("library-row-"+a.items[i].Episode.ID)).FillWidth(), row, column, cols)
				a.libraryCard(c, el, i)
			}
		})
	}).Grow(1).FillWidth()
}

// The library is a grid of cards, where the history is a list of rows: cards
// at least this wide, with the picture above the title.
const (
	libraryCardMinWidth float32 = 232
	libraryCardMaxCols          = 5
	libraryGap                  = space3
)

// libraryColumns is how many cards fit across the page's width.
func (a *app) libraryColumns(c *ui.Context) int {
	return a.cardColumns(c, libraryCardMinWidth, libraryCardMaxCols)
}

// cardColumns is how many cards at least minWidth wide fit across a page of
// the main area, at most `most`; a narrow window gets one column.
func (a *app) cardColumns(c *ui.Context, minWidth float32, most int) int {
	width, _ := c.Size()
	side := sidebarWidth
	if a.prefs.CompactSidebar {
		side = railWidth
	}
	room := width - side - 2*space5 - space4 // the page's padding and the scroll bar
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

// libraryGridRow is a line of the library list: a heading, or up to a row of
// episode cards (by index in the library).
type libraryGridRow struct {
	heading libraryRow
	cards   []int
}

func (r libraryGridRow) key(items []library.Item) any {
	if r.heading.heading != "" {
		return r.heading.key(items)
	}
	return "cards:" + items[r.cards[0]].Episode.ID
}

// libraryGridRows lays the library rows out in lines of at most cols cards,
// each group of episodes starting on a line of its own under its heading.
func libraryGridRows(rows []libraryRow, cols int) []libraryGridRow {
	var grid []libraryGridRow
	for _, row := range rows {
		switch {
		case row.heading != "":
			grid = append(grid, libraryGridRow{heading: row})
		case len(grid) > 0 && len(grid[len(grid)-1].cards) > 0 && len(grid[len(grid)-1].cards) < cols:
			last := &grid[len(grid)-1]
			last.cards = append(last.cards, row.index)
		default:
			grid = append(grid, libraryGridRow{cards: []int{row.index}})
		}
	}
	return grid
}

// libraryRow is one line of the library list: a heading that starts a group of
// episodes, or an episode (by its index in the library).
type libraryRow struct {
	heading string
	count   int
	index   int
}

func (r libraryRow) key(items []library.Item) any {
	if r.heading != "" {
		return "group:" + r.heading
	}
	return items[r.index].Episode.ID
}

// Kinds of episode, the groups of the library list, in the order they appear.
const (
	kindYouTube    = "YouTube"
	kindPodcast    = "播客"
	kindXiaoyuzhou = "小宇宙"
	kindLocal      = "本地文件"
	kindOther      = "链接"
)

var kindOrder = []string{kindYouTube, kindPodcast, kindXiaoyuzhou, kindLocal, kindOther}

// kindOf says where an episode came from, from the label it was imported
// under: "YouTube · 频道名", "播客 · 节目名", "小宇宙 · 节目名", a local file
// or a pasted link of any other kind.
func kindOf(ep study.Episode) string {
	origin, _, _ := strings.Cut(ep.Source, " · ")
	switch origin {
	case kindYouTube, kindPodcast, kindXiaoyuzhou, kindLocal:
		return origin
	case "":
		return kindLocal
	}
	return kindOther
}

// libraryRows lays out the episodes whose title has the query in it, grouped by
// kind, each group under a heading with its size; groups without episodes are
// left out. Episodes keep the library's order within a group.
func libraryRows(items []library.Item, query string) []libraryRow {
	query = strings.ToLower(query)
	groups := map[string][]int{}
	for i, item := range items {
		if strings.Contains(strings.ToLower(item.Episode.Title), query) {
			kind := kindOf(item.Episode)
			groups[kind] = append(groups[kind], i)
		}
	}
	var rows []libraryRow
	for _, kind := range kindOrder {
		if len(groups[kind]) == 0 {
			continue
		}
		rows = append(rows, libraryRow{heading: kind, count: len(groups[kind])})
		for _, i := range groups[kind] {
			rows = append(rows, libraryRow{index: i})
		}
	}
	return rows
}

func (a *app) libraryHeading(c *ui.Context, row libraryRow) {
	ui.Row(c.Key("library-group-"+row.heading)).FillWidth().Gap(space2).AlignItems(ui.Center).Padding(space4, space1, space2, space1).Children(func() {
		ui.Text(c, row.heading).FontSize(fontBody).Bold()
		caption(c, fmt.Sprint(row.count))
	})
}

// libraryCards draws one line of episode cards.
// libraryCard draws an episode of the library: its picture above its title,
// source and stars. While episodes are being picked, a check box sits on the
// picture, and a click picks the episode instead of opening it.
func (a *app) libraryCard(c *ui.Context, el ui.Element, i int) {
	item := a.items[i]
	ep := item.Episode
	selected := i == a.current
	click := func() { a.selectEpisode(i); a.showStudy() }
	if a.pick.active {
		selected = a.pick.ids[ep.ID]
		click = func() { a.pick.set(ep.ID, !a.pick.ids[ep.ID]) }
	}
	el.Children(func() {
		card := ui.ButtonBase(c.Key("library-card-"+ep.ID)).Label(ep.Title).FillWidth().Padding(space2).Radius(radiusCard).Background(surface).Border(1, line)
		if selected {
			card.Border(2, ink)
		} else if card.Hovered() {
			card.Background(well)
		}
		card.Children(func() {
			ui.Column(c).FillWidth().Gap(space2).Children(func() {
				a.coverThumb(c, a.episodeThumb(ep), "headphones", durationText(episodeSeconds(ep)))
				ui.Column(c).FillWidth().Gap(space1).Padding(0, space1, space1, space1).Children(func() {
					ui.Text(c, ep.Title).FillWidth().FontSize(fontBody).Bold().LineHeight(lineHeight).MaxLines(2).MinHeight(fontBody * lineHeight * 2).TextAlign(ui.Start)
					caption(c, fmt.Sprintf("%02d 句 / %s", len(ep.Segments), sourceLabel(ep))).SingleLine()
					if v, ok := a.difficultyOf(ep); ok {
						ui.Row(c).FillWidth().Gap(space1).AlignItems(ui.Center).Children(func() {
							icon(c, iconName(v.level), 14)
							caption(c, v.text()).SingleLine()
						})
					}
					a.episodeStarRow(c, "stars-"+ep.ID, ep.ID, 14)
				})
			})
		}).OnClick(click)
		if a.pick.active {
			ui.Box(c).Absolute().Left(space3).Top(space3).Background(surface).Radius(radiusControl).Padding(space1).Children(func() {
				on := a.pick.ids[ep.ID]
				if ui.Checkbox(c.Key("pick-"+ep.ID), &on, "").Label("选择 " + ep.Title).Changed() {
					a.pick.set(ep.ID, on)
				}
			})
			return
		}
		if a.confirmDelete == ep.ID {
			a.deleteVeil(c, ep)
			return
		}
		ui.Box(c).Absolute().Right(space3).Top(space3).Background(surface).Radius(radiusControl).Children(func() {
			a.deleteControl(c, ep)
		})
	})
}

// listRow is the shared list entry of the library and subscriptions: a full
// width button with a hairline below it and a fill when selected or hovered.
func listRow(c *ui.Context, label string, selected bool, body func()) ui.Element {
	b := ui.ButtonBase(c).FillWidth().Padding(space4, space3).BorderWidth(0, 0, 1, 0).BorderColor(line).Label(label)
	if selected || b.Hovered() {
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
			note(c, "添加音视频和配套字幕，在原声、听写与跟读之间，找到自己的节奏。")
			if button(c, "start-import", "添加素材", "plus", primaryButton).FillWidth().Clicked() {
				a.page = pageImport
			}
			caption(c, "本地文件 / 链接 / RSS / YouTube / OPML")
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
