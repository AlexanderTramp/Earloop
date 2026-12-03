package desktop

import (
	"fmt"
	"runtime"
	"sync"

	"earloop/assets"
	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// page 表示主区域当前展示的一级页面，所有入口都集中在左侧边栏。
type page int

const (
	pageStudy page = iota
	pageLibrary
	pageHistory
	pageSettings
	pageImport
	pageShows
	pageHome
	pageWords
	pageGrammar
	pageProfile
	pageFocus
	pageReviews
	pageDiscover
)

// settingsTab 表示「设置」下的二级页面；常用的在前：外观、学习、快捷键和订阅，
// 其后是需要配置的 AI 与转写工具，最后是数据和关于。
type settingsTab int

const (
	settingsAppearance settingsTab = iota // the first page, which "设置" opens on
	settingsLearn
	settingsShortcuts
	settingsUpdate
	settingsAI
	settingsTools
	settingsData
	settingsAbout
)

var studyModes = []struct {
	value study.Mode
	name  string
}{{study.Watch, "观看聆听"}, {study.Shadow, "口语跟读"}, {study.Dictation, "听写练习"}}

// shadowSupported says whether this system can record and replay the learner.
var shadowSupported = runtime.GOOS == "darwin" || runtime.GOOS == "windows"

// offeredModes are the study modes this system can run.
func offeredModes() []struct {
	value study.Mode
	name  string
} {
	modes := studyModes[:0:0]
	for _, mode := range studyModes {
		if mode.value != study.Shadow || shadowSupported {
			modes = append(modes, mode)
		}
	}
	return modes
}

var settingsTabs = []struct {
	value      settingsTab
	name, icon string
}{{settingsAppearance, "外观", "palette"}, {settingsLearn, "学习与生词", "book"}, {settingsShortcuts, "快捷键", "keyboard"}, {settingsUpdate, "订阅更新", "rss"}, {settingsAI, "AI 服务", "spark"}, {settingsTools, "转写与工具", "wave"}, {settingsData, "数据与缓存", "database"}, {settingsAbout, "关于", "info"}}

func (a *app) openSettings(tab settingsTab) {
	if a.practiceActive() {
		a.exitFocus()
	}
	a.page = pageSettings
	a.settingsTab = tab
}

// sidebar keeps the header actions and settings fixed around one scrolling
// source list. Resources and subscription groups share the same row rhythm.
func (a *app) sidebar(c *ui.Context) {
	if a.prefs.CompactSidebar {
		a.sidebarRail(c)
		return
	}
	ui.Column(c.Key("sidebar")).Width(sidebarWidth).FillHeight().Padding(0, space3, space3, space3).Gap(space1).Background(sidebarBg).Children(func() {
		a.sidebarTopBar(c)
		a.brand(c)
		ui.Scroll(c.Key("sidebar-content")).FillWidth().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Gap(space1).Children(func() {
				sectionLabel(c, "资源")
				if navItem(c, "open-discover", "推荐订阅", a.page == pageDiscover, func() { sidebarIcon(c, "compass") }).Clicked() {
					a.openDiscover()
				}
				if navItem(c, "open-nce", "新概念英语", a.nceOpen(), func() { sidebarIcon(c, "course") }).Clicked() {
					a.openNCE()
				}
				if navItem(c, "open-library", "已下载", a.page == pageLibrary, func() { sidebarIcon(c, "library") }).Clicked() {
					a.page = pageLibrary
				}
				if navItem(c, "open-history", "播放记录", a.page == pageHistory, func() { sidebarIcon(c, "history") }).Clicked() {
					a.page = pageHistory
				}
				if navItem(c, "open-reviews", "复习清单", a.page == pageReviews, func() { sidebarIcon(c, "headphones") }).Clicked() {
					a.page = pageReviews
				}
				if navItem(c, "open-words", "生词本", a.page == pageWords, func() { sidebarIcon(c, "book") }).Clicked() {
					a.page = pageWords
				}
				if navItem(c, "open-grammar", "语法", a.page == pageGrammar, func() { sidebarIcon(c, "g-tree") }).Clicked() {
					a.openGrammarBook()
				}
				if a.prefs.StarMode && navItem(c, "open-profile", "学习星星", a.page == pageProfile, func() { sidebarIcon(c, "star") }).Clicked() {
					a.page = pageProfile
				}
				a.subscriptionList(c)
			})
		})
		a.jobList(c)
		a.importProgress(c)
		if navItem(c, "open-settings", "设置", a.page == pageSettings, func() { sidebarIcon(c, "settings") }).Shrink(0).Clicked() {
			a.openSettings(a.settingsTab)
		}
	})
}

var (
	brandOnce sync.Once
	brandSVG  *ui.SVG
)

// brandMark parses the logo mark once. It is used on the UI thread only.
func brandMark() *ui.SVG {
	brandOnce.Do(func() { brandSVG = ui.MustParseSVG(assets.Mark) })
	return brandSVG
}

// brandIcon is the logo of the app: the Golden Loop once it is won, in its own
// colours, else the mark in the text colour.
func brandIcon(c *ui.Context, size float32, golden bool) {
	if golden {
		symbolIcon(c, symbolLoop, styleColor, size)
		return
	}
	ui.Icon(c, brandMark()).Size(size, size)
}

// sidebarTopBar keeps fold and import clear of any controls over the sidebar.
func (a *app) sidebarTopBar(c *ui.Context) {
	bar := c.TitleBar()
	row := ui.Row(c.Key("sidebar-top")).FillWidth().Height(topBarHeight).Shrink(0).Gap(space1).AlignItems(ui.Center).DragWindow()
	if bar.Left == 0 {
		row.Padding(0, 0, 0, (railWidth-heightControl)/2-space3)
	}
	row.Children(func() {
		if bar.Left > 0 {
			ui.Box(c).Grow(1)
		}
		if topBarAction(c, "collapse-sidebar", "收起侧边栏", "sidebar-left").Clicked() {
			a.setCompactSidebar(true)
		}
		add := topBarAction(c, "import", "添加素材", "plus").Border(1, ui.Transparent)
		if a.page == pageImport {
			add.Current(ui.CurrentPage).Background(surface).BorderColor(line).TextColor(ink)
		}
		if add.Clicked() {
			a.page = pageImport
		}
	})
}

// brand opens Home.
func (a *app) brand(c *ui.Context) {
	b := ui.ButtonBase(c.Key("open-home")).Label("首页").FillWidth().MinWidth(0).Height(heightControl).Padding(0, space2).Radius(radiusControl).Border(1, ui.Transparent).Justify(ui.Start).TextColor(ink).Shrink(0)
	if a.page == pageHome {
		b.Current(ui.CurrentPage).Background(surface).BorderColor(line)
	} else if b.Hovered() {
		b.Background(pressed)
	}
	if b.Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			brandIcon(c, 22, a.rainbowUnlocked())
			ui.Text(c, "Earloop").FontSize(fontTitle).Bold()
		})
	}).Clicked() {
		a.page = pageHome
	}
}

// setCompactSidebar folds the sidebar into the rail, or unfolds it, and
// remembers the choice.
func (a *app) setCompactSidebar(compact bool) {
	a.prefs.CompactSidebar = compact
	a.savePreferences()
}

// sidebarRail keeps the same destinations in icon form. Unfold stays at the
// top; settings stays at the foot, independent of the source list.
func (a *app) sidebarRail(c *ui.Context) {
	// The folded sidebar is at least as wide as the window controls over it,
	// so they never hang over the page beside it.
	ui.Column(c.Key("sidebar")).Width(max(railWidth, c.TitleBar().Left+space2)).FillHeight().Padding(0, space2, space3, space2).Gap(space2).AlignItems(ui.Center).Background(sidebarBg).BorderWidth(0, 1, 0, 0).BorderColor(line).Children(func() {
		expand := func() {
			if topBarAction(c, "expand-sidebar", "展开侧边栏", "sidebar-left").Clicked() {
				a.setCompactSidebar(false)
			}
		}
		if c.TitleBar().Left > 0 {
			dragBand(c, "rail-top", topBarHeight-space2)
			expand()
		} else {
			ui.Row(c.Key("rail-top")).FillWidth().Height(topBarHeight).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).DragWindow().Children(expand)
		}
		home := ui.ButtonBase(c.Key("open-home")).Label("首页").Size(heightLarge, heightControl).Radius(radiusControl).Border(1, ui.Transparent)
		if a.page == pageHome {
			home.Current(ui.CurrentPage).Background(surface).BorderColor(line)
		} else if home.Hovered() {
			home.Background(pressed)
		}
		if home.Children(func() { brandIcon(c, 22, a.rainbowUnlocked()) }).Clicked() {
			a.page = pageHome
		}
		ui.Box(c).Height(space2)
		if railItem(c, "import", "添加素材", "plus", a.page == pageImport).Clicked() {
			a.page = pageImport
		}
		if a.importing {
			ui.Spinner(c)
		}
		if railItem(c, "open-discover", "推荐订阅", "compass", a.page == pageDiscover).Clicked() {
			a.openDiscover()
		}
		if railItem(c, "open-nce", "新概念英语", "course", a.nceOpen()).Clicked() {
			a.openNCE()
		}
		if railItem(c, "open-library", "已下载", "library", a.page == pageLibrary).Clicked() {
			a.page = pageLibrary
		}
		if railItem(c, "open-history", "播放记录", "history", a.page == pageHistory).Clicked() {
			a.page = pageHistory
		}
		if railItem(c, "open-reviews", "复习清单", "headphones", a.page == pageReviews).Clicked() {
			a.page = pageReviews
		}
		if railItem(c, "open-words", "生词本", "book", a.page == pageWords).Clicked() {
			a.page = pageWords
		}
		if railItem(c, "open-grammar", "语法", "g-tree", a.page == pageGrammar).Clicked() {
			a.openGrammarBook()
		}
		if a.prefs.StarMode && railItem(c, "open-profile", "学习星星", "star", a.page == pageProfile).Clicked() {
			a.page = pageProfile
		}
		if railItem(c, "open-shows", fmt.Sprintf("订阅 %d", len(a.shows)), "rss", a.page == pageShows).Clicked() {
			a.page = pageShows
			a.showID = ""
		}
		ui.Box(c).Grow(1)
		if railItem(c, "open-settings", "设置", "settings", a.page == pageSettings).Clicked() {
			a.openSettings(a.settingsTab)
		}
	})
}

// railItem is an entry of the folded sidebar: an icon that is named for
// assistive technology, filled when its page is open.
func railItem(c *ui.Context, key, label, name string, active bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Size(heightLarge, heightControl).Radius(radiusControl).Border(1, ui.Transparent).TextColor(muted)
	if active {
		b.Current(ui.CurrentPage).Background(surface).BorderColor(line).TextColor(ink)
	} else if b.Hovered() {
		b.Background(pressed).TextColor(ink)
	}
	b.Children(func() { sidebarIcon(c, name) })
	return b
}

func sectionLabel(c *ui.Context, text string) {
	caption(c, text).Padding(space4, space2, space1, space2)
}

func sidebarIcon(c *ui.Context, name string) {
	ui.Icon(c, icons[name]).Size(16, 16)
}

// navItem shares the sidebar's white selected surface and neutral hover fill.
func navItem(c *ui.Context, key, label string, active bool, lead func()) ui.Element {
	b := sidebarNavStyle(ui.ButtonBase(c.Key(key)).Label(label), active)
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			lead()
			ui.Text(c, label).FontSize(fontBody).SingleLine()
		})
	})
	return b
}

func sidebarNavStyle(b ui.Element, active bool) ui.Element {
	b.FillWidth().Height(heightControl).Padding(0, space2).Radius(radiusControl).Border(1, ui.Transparent).TextColor(muted)
	if active {
		b.Current(ui.CurrentPage).Background(surface).BorderColor(line).TextColor(ink)
	} else if b.Hovered() {
		b.Background(pressed).TextColor(ink)
	}
	return b
}

// importProgress shows the running import in the sidebar, whichever page is open.
func (a *app) importProgress(c *ui.Context) {
	if !a.importing {
		return
	}
	ui.Column(c.Key("import-progress")).FillWidth().Padding(space3).Gap(space2).Margin(0, 0, space2, 0).Background(canvas).Border(1, line).Radius(radiusControl).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c)
			ui.Text(c, "正在准备素材").FontSize(fontSmall).Bold().Grow(1)
			if iconAction(c, "cancel-import", "取消准备", "close").Clicked() {
				a.cancelImport()
			}
		})
		note(c, a.importStatus).MaxLines(3)
	})
}

// maxBadge is the largest count a subscription's badge shows exactly.
const maxBadge = 99

// subscriptionList keeps its disclosure in the same navigation rhythm as resources.
// Its overview is one quiet icon beside the heading, not a second navigation row.
func (a *app) subscriptionList(c *ui.Context) {
	open := !a.subscriptionsCollapsed
	var p ui.CollapsibleParts
	ui.Row(c.Key("subscriptions-heading")).FillWidth().Gap(space1).AlignItems(ui.Center).Children(func() {
		p = ui.CollapsibleBase(c.Key("subscriptions"), &open)
		heading := p.Trigger.Label(fmt.Sprintf("订阅  %d", len(a.shows))).Tooltip("展开或收起订阅").
			Grow(1).MinWidth(0).Height(heightControl).Padding(0, space2).Radius(radiusControl).TextColor(muted)
		heading.OnClick(func() { a.subscriptionsCollapsed = !open }).Gap(space2).AlignItems(ui.Center)
		if heading.Hovered() {
			heading.TextColor(ink)
		}
		heading.Children(func() {
			ui.Icon(c, icons["chevron"]).Size(12, 12).Rotate(90 * p.Progress())
			ui.Text(c, fmt.Sprintf("订阅  %d", len(a.shows))).FontSize(fontBody).SingleLine()
		})
		overview := iconAction(c, "open-shows", "订阅总览", "rss")
		if a.page == pageShows && a.showID == "" {
			overview.Current(ui.CurrentPage).Background(surface).Border(1, line).TextColor(ink)
		}
		if overview.Clicked() {
			a.page, a.showID = pageShows, ""
		}
	})
	p.Panel(func() {
		rows := ui.Column(c.Key("subscription-entries")).FillWidth().Gap(space1)
		entry := listEntry{elapsed: listEntryTotal}
		if open {
			entry = listOpening(c, rows, 0)
		}
		rows.Children(func() {
			row := 0
			groups := groupByKind(a.shows)
			for _, group := range groups {
				if len(groups) > 1 {
					sectionLabel(c, fmt.Sprintf("%s  %d", group.name, len(group.shows)))
				}
				for _, i := range group.shows {
					a.subscriptionRow(c, a.shows[i], entry, row)
					row++
				}
			}
		})
	}).FillWidth()
}

func (a *app) subscriptionRow(c *ui.Context, show library.Show, entry listEntry, row int) {
	active := a.page == pageShows && a.showID == show.ID
	b := ui.ButtonBase(c.Key("show-"+show.ID)).Label("打开订阅 "+show.Title).FillWidth().Height(heightControl).Padding(0, space2).Radius(radiusControl).Border(1, ui.Transparent)
	entry.apply(b, row, 0, 1)
	if active {
		b.Current(ui.CurrentPage).Background(surface).BorderColor(line)
	} else if b.Hovered() {
		b.Background(pressed)
	}
	// The title is cut to the width of the sidebar; the tip has all of it.
	b.Tooltip(show.Title)
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			a.thumb(c, show.Cover, "rss", space5, space5)
			ui.Text(c, show.Title).Grow(1).FontSize(fontBody).SingleLine().TextAlign(ui.Start)
			if fresh := show.Total - show.Imported; fresh > 0 {
				badge := fmt.Sprint(fresh)
				if fresh > maxBadge {
					badge = fmt.Sprintf("%d+", maxBadge)
				}
				caption(c, badge)
			}
		})
	})
	if b.Clicked() {
		a.openShow(show.ID)
	}
}
