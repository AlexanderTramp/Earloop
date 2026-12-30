package desktop

import (
	"fmt"
	"runtime"
	"sync"

	"earloop/assets"
	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
	"time"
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
	pageCollection
	pageProfile
	pageReviews
	pageDiscover
	pageDocument
	pageSummary
)

// settingsTab 表示「设置」下的二级页面；常用的在前：外观、学习、快捷键和订阅，
// 其后是需要配置的 AI 与转写工具，最后是数据和关于。
type settingsTab int

const (
	settingsAppearance settingsTab = iota // the first page, which "设置" opens on
	settingsLearn
	settingsShortcuts
	settingsSources
	settingsAI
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
}{
	{settingsAppearance, "外观", "palette"},
	{settingsLearn, "学习与生词", "book"},
	{settingsShortcuts, "快捷键", "keyboard"},
	{settingsSources, "订阅与平台", "rss"},
	{settingsAI, "AI 与模型", "spark"},
	{settingsData, "数据与组件", "database"},
	{settingsAbout, "关于", "info"},
}

func (a *app) openSettings(tab settingsTab) {
	a.page = pageSettings
	a.settingsTab = tab
}

func (a *app) openLocalModels() {
	a.openSettings(settingsAI)
	a.prov.tab = aiTabLocal
	a.prov.pickTask = ""
}

// navEntry is one destination of the sidebar and of its folded rail.
type navEntry struct {
	key, label, icon string
	active           bool
	badge            int // a count to show beside the label; 0 shows none
	open             func()
}

// navSection groups destinations under one name. A group is told apart by
// its place and its heading, never by a colour: in the sidebar colour says
// state, not category (see sidebarIconTone).
type navSection struct {
	name    string
	entries []navEntry
}

// navSections are the destinations of the sidebar in the order of the learner's
// day: 学习 (what to practise), 资料 (where the material is), 发现 (where more
// comes from). The subscriptions, which are a list of their own, follow them.
func (a *app) navSections() []navSection {
	learn := []navEntry{
		{"open-reviews", "复习清单", "review", a.page == pageReviews, a.reviewDueCount(), func() { a.page = pageReviews }},
		{"open-collection", "收藏", "bookmark", a.page == pageCollection, 0, func() { a.openCollection(a.collectTab) }},
		{"open-profile", "学习成果", "outcome", a.page == pageProfile, 0, func() { a.page = pageProfile }},
	}
	libraryActive := (a.page == pageLibrary || a.page == pageDocument) && materialFilterGroup(a.groups, a.groupUI.filter) == ""
	discoverEntries := []navEntry{
		{"open-discover", "推荐订阅", "compass", a.page == pageDiscover, 0, a.openDiscover},
	}
	for _, bc := range builtinCourses {
		if bc.id != nceShowID && a.courseShow(bc.id).ID == "" {
			continue
		}
		id := bc.id
		discoverEntries = append(discoverEntries, navEntry{
			bc.navKey, bc.navLabel, "course", a.courseOpen(id), 0, func() { a.openCourse(id) },
		})
	}
	return []navSection{
		{"学习", learn},
		{"资料", []navEntry{
			{"open-library", "素材库", "library", libraryActive, 0, func() { a.page = pageLibrary; a.groupUI.filter = "" }},
			{"open-history", "播放记录", "history", a.page == pageHistory, 0, func() { a.page = pageHistory }},
		}},
		{"发现", discoverEntries},
	}
}

// reviewDueCount is how many sentences and words are due for review today.
func (a *app) reviewDueCount() int {
	if a.store == nil {
		return 0
	}
	day := study.ReviewDay(time.Now())
	n := 0
	for _, card := range a.review.cards {
		if !card.Ready(day) {
			continue
		}
		if _, valid := a.reviewEpisode(card.ReviewKey); valid {
			n++
		}
	}
	return n + a.words().Progress(day).Due
}

// sidebar keeps the header actions and settings fixed around one scrolling
// list of destinations. Destinations and subscription groups share one row
// rhythm and one neutral dress; the only colours are the brand mark, the
// add action and the accent on what is open or due, so the eye reads where
// it is and what needs it, in that order.
func (a *app) sidebar(c *ui.Context) {
	if a.sidebarCompact() {
		a.sidebarRail(c)
		return
	}
	ui.Column(c.Key("sidebar")).Width(sidebarWidth).FillHeight().Padding(0, space3, space3, space3).Gap(space1).Background(sidebarBg).Children(func() {
		a.sidebarTopBar(c)
		a.brand(c)
		a.addMaterialEntry(c)
		ui.Scroll(c.Key("sidebar-content")).FillWidth().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(0, 0, space2, 0).Gap(space1).Children(func() {
				for _, section := range a.navSections() {
					sectionLabel(c, section.name)
					for _, entry := range section.entries {
						if navEntryItem(c, entry).Clicked() {
							entry.open()
						}
						if entry.key == "open-library" {
							a.materialGroupNav(c)
						}
					}
				}
				a.subscriptionList(c)
			})
		})
		a.taskEntry(c, false)
		a.importProgress(c)
		if a.settingsSidebarItem(c, a.page == pageSettings).Shrink(0).Clicked() {
			a.openSettings(a.settingsTab)
		}
	})
}

// addMaterialEntry is the standing entry to add material: a tinted row under
// Home, kept outside the scrolling list.
func (a *app) addMaterialEntry(c *ui.Context) {
	b := ui.ButtonBase(c.Key("import")).Label("添加素材").FillWidth().Height(heightControl).Padding(0, space2).Radius(radiusControl).Border(1, ui.Transparent).Shrink(0).TextColor(ink)
	switch {
	case a.page == pageImport:
		selectedStyle(b)
	case b.Hovered():
		b.Background(pressed)
	}
	if b.Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(20, 20).Radius(6).Background(accent).Center().Children(func() {
				ui.Icon(c, icons["plus"]).Size(14, 14).TextColor(onAccent)
			})
			ui.Text(c, "添加素材").FontSize(fontBody).Bold().SingleLine()
		})
	}).Clicked() {
		a.page = pageImport
	}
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
// colours, else the mark in the brand colour of a colour theme or the text
// colour of the grayscale.
func brandIcon(c *ui.Context, size float32, golden bool) {
	if golden {
		symbolIcon(c, symbolLoop, styleColor, size)
		return
	}
	mark := ui.Icon(c, brandMark()).Size(size, size)
	if branded {
		mark.TextColor(accent)
	}
}

// sidebarTopBar keeps the fold action clear of any controls over the sidebar.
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
	})
}

// brand opens Home.
func (a *app) brand(c *ui.Context) {
	b := ui.ButtonBase(c.Key("open-home")).Label("首页").FillWidth().MinWidth(0).Height(heightControl).Padding(0, space2).Radius(radiusControl).Border(1, ui.Transparent).Justify(ui.Start).TextColor(ink).Shrink(0)
	if a.page == pageHome {
		selectedStyle(b)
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

// sidebarCompact says that the sidebar is folded into the rail this frame.
// The study page opens with the rail, whatever the learner prefers while
// browsing, to give the task the width; the learner may unfold it there, and
// that choice lasts only until the study page is left, when the browsing
// preference is back.
func (a *app) sidebarCompact() bool {
	if a.review.open || a.collectionDetailActive() {
		return !a.detailSidebarOpen
	}
	if a.page == pageStudy && !a.review.open {
		return !a.studySidebarOpen
	}
	return a.prefs.CompactSidebar
}

// setCompactSidebar folds the sidebar into the rail, or unfolds it. On the
// study page the choice is the page's own; elsewhere it is the browsing
// preference and is remembered.
func (a *app) setCompactSidebar(compact bool) {
	if a.review.open || a.collectionDetailActive() {
		a.detailSidebarOpen = !compact
		return
	}
	if a.page == pageStudy && !a.review.open {
		a.studySidebarOpen = !compact
		return
	}
	a.prefs.CompactSidebar = compact
	a.savePreferences()
}

// sidebarSpan is the width the sidebar takes this frame.
func (a *app) sidebarSpan() float32 {
	if a.sidebarCompact() {
		return railWidth
	}
	return sidebarWidth
}

// sidebarRail keeps the same destinations in icon form. On the study page it
// narrows to the five high-frequency destinations plus settings with concise
// labels so learners never have to guess unlabelled icons; elsewhere it keeps
// every section icon. Unfold stays at the top; settings stays at the foot.
func (a *app) sidebarRail(c *ui.Context) {
	studyRail := a.page == pageStudy && !a.review.open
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
		if studyRail {
			if railLabeledBrand(c, a.page == pageHome, a.rainbowUnlocked()).Clicked() {
				a.page = pageHome
			}
			if railLabeledItem(c, "import", "添加素材", "添加", "plus", a.page == pageImport, 0).Clicked() {
				a.page = pageImport
			}
			if a.importing {
				busy := ui.ButtonBase(c.Key("import-progress-rail")).Label("正在准备素材："+a.importStatus).Tooltip("正在准备素材，点击查看进度").Size(heightLarge, heightControl).Radius(radiusControl)
				if busy.Children(func() { ui.Spinner(c) }).Clicked() {
					a.setCompactSidebar(false)
				}
			}
			ui.Box(c.Key("rail-rule-study")).Width(space5).Height(1).Background(line).Margin(space1, 0)
			if railLabeledItem(c, "open-reviews", "复习清单", "复习", "review", a.page == pageReviews, a.reviewDueCount()).Clicked() {
				a.page = pageReviews
			}
			if railLabeledItem(c, "open-collection", "收藏", "收藏", "bookmark", a.page == pageCollection, 0).Clicked() {
				a.openCollection(a.collectTab)
			}
			if railLabeledItem(c, "open-profile", "学习成果", "成果", "outcome", a.page == pageProfile, 0).Clicked() {
				a.page = pageProfile
			}
			libraryActive := (a.page == pageLibrary || a.page == pageDocument) && materialFilterGroup(a.groups, a.groupUI.filter) == ""
			if railLabeledItem(c, "open-library", "素材库", "素材", "library", libraryActive, 0).Clicked() {
				a.page = pageLibrary
				a.groupUI.filter = ""
			}
			ui.Box(c).Grow(1)
			a.taskEntry(c, true)
			if railLabeledItemWithMark(c, "open-settings", "设置", "设置", "settings", a.page == pageSettings, 0, a.settingsRailDot(c, false)).Clicked() {
				a.openSettings(a.settingsTab)
			}
			return
		}
		home := ui.ButtonBase(c.Key("open-home")).Label("首页").Size(heightLarge, heightControl).Radius(radiusControl).Border(1, ui.Transparent).Transition(colorTransition)
		if a.page == pageHome {
			selectedStyle(home)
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
			// The progress and its cancel are in the unfolded sidebar; the
			// spinner unfolds it.
			busy := ui.ButtonBase(c.Key("import-progress-rail")).Label("正在准备素材："+a.importStatus).Tooltip("正在准备素材，点击查看进度").Size(heightLarge, heightControl).Radius(radiusControl)
			if busy.Children(func() { ui.Spinner(c) }).Clicked() {
				a.setCompactSidebar(false)
			}
		}
		for i, section := range a.navSections() {
			ui.Box(c.Key(fmt.Sprintf("rail-rule-%d", i))).Width(space5).Height(1).Background(line).Margin(space1, 0)
			for _, entry := range section.entries {
				if railEntry(c, entry).Clicked() {
					entry.open()
				}
			}
		}
		ui.Box(c.Key("rail-rule-shows")).Width(space5).Height(1).Background(line).Margin(space1, 0)
		if railItem(c, "open-shows", fmt.Sprintf("订阅 %d", len(a.shows)), "rss", a.page == pageShows).Clicked() {
			a.page = pageShows
			a.showID = ""
		}
		ui.Box(c).Grow(1)
		a.taskEntry(c, true)
		if railItemWith(c, "open-settings", "设置", "settings", a.page == pageSettings, a.settingsRailDot(c, true)).Clicked() {
			a.openSettings(a.settingsTab)
		}
	})
}

func railLabeledBrand(c *ui.Context, active, golden bool) ui.Element {
	b := ui.ButtonBase(c.Key("open-home")).Label("首页").Width(56).Padding(space1, 0).Gap(2).Radius(radiusControl).Border(1, ui.Transparent).TextColor(muted).Transition(colorTransition)
	labelColor := muted
	if active {
		selectedStyle(b).TextColor(accent)
		labelColor = accent
	} else if b.Hovered() {
		b.Background(pressed).TextColor(ink)
		labelColor = ink
	}
	b.Children(func() {
		ui.Column(c).AlignItems(ui.Center).Gap(2).Children(func() {
			brandIcon(c, 20, golden)
			ui.Text(c, "首页").FontSize(10).TextColor(labelColor).SingleLine()
		})
	})
	return b
}

func railLabeledItem(c *ui.Context, key, label, short, iconName string, active bool, badge int) ui.Element {
	return railLabeledItemWithMark(c, key, label, short, iconName, active, badge, nil)
}

// railLabeledItemWithMark is railLabeledItem with an optional mark drawn on
// the icon's corner inside its box.
func railLabeledItemWithMark(c *ui.Context, key, label, short, iconName string, active bool, badge int, mark func()) ui.Element {
	a11y := label
	if badge > 0 {
		a11y = fmt.Sprintf("%s，%d 项到期", label, badge)
	}
	b := ui.ButtonBase(c.Key(key)).Label(a11y).Width(56).Padding(space1, 0).Radius(radiusControl).Border(1, ui.Transparent).TextColor(muted).Transition(colorTransition)
	labelColor := muted
	if active {
		selectedStyle(b).TextColor(accent)
		labelColor = accent
	} else if b.Hovered() {
		b.Background(pressed).TextColor(ink)
		labelColor = ink
	}
	b.Children(func() {
		ui.Column(c).AlignItems(ui.Center).Gap(2).Children(func() {
			ui.Box(c).Size(24, 20).Center().Children(func() {
				sidebarIcon(c, iconName, sidebarIconTone(active))
				if badge > 0 {
					ui.Box(c.Key(key+"-dot")).Absolute().Top(-1).Right(-2).Size(8, 8).Radius(4).Background(accent).Border(1, sidebarBg).IgnoreInput(true)
				}
				if mark != nil {
					mark()
				}
			})
			ui.Text(c, short).FontSize(10).TextColor(labelColor).SingleLine()
		})
	})
	return b
}

// railItem is an entry of the folded sidebar: an icon that is named for
// assistive technology, filled when its page is open.
func railItem(c *ui.Context, key, label, name string, active bool) ui.Element {
	return railItemWith(c, key, label, name, active, nil)
}

// railItemWith is railItem with a mark drawn over the icon's corner, which
// belongs to the button: it is placed against the button, not against the
// rail, and takes no input.
func railItemWith(c *ui.Context, key, label, name string, active bool, mark func()) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Size(heightLarge, heightControl).Radius(radiusControl).Border(1, ui.Transparent).TextColor(muted).Transition(colorTransition)
	if active {
		selectedStyle(b).TextColor(ink)
	} else if b.Hovered() {
		b.Background(pressed).TextColor(ink)
	}
	b.Children(func() {
		sidebarIcon(c, name, sidebarIconTone(active))
		if mark != nil {
			mark()
		}
	})
	return b
}

// railEntry is a destination of the rail; a due count shows as a dot.
func railEntry(c *ui.Context, entry navEntry) ui.Element {
	label := entry.label
	if entry.badge > 0 {
		label = fmt.Sprintf("%s，%d 项到期", entry.label, entry.badge)
	}
	var mark func()
	if entry.badge > 0 {
		mark = func() {
			ui.Box(c.Key(entry.key+"-dot")).Absolute().Top(space1).Right(space1).Size(8, 8).Radius(4).Background(accent).Border(1, sidebarBg).IgnoreInput(true)
		}
	}
	return railItemWith(c, entry.key, label, entry.icon, entry.active, mark)
}

// settingsSidebarItem is the expanded sidebar's 设置 row, with the red dot
// of an available update at its end.
func (a *app) settingsSidebarItem(c *ui.Context, active bool) ui.Element {
	b := sidebarNavStyle(ui.ButtonBase(c.Key("open-settings")).Label("设置"), active)
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			sidebarIcon(c, "settings", sidebarIconTone(active))
			ui.Text(c, "设置").FontSize(fontBody).SingleLine().Grow(1).TextAlign(ui.Start)
			if a.appUpdateAvailable() {
				ui.Box(c.Key("settings-update-dot")).Size(8, 8).Radius(4).Background(accent).Shrink(0).IgnoreInput(true)
			}
		})
	})
	return b
}

// settingsRailDot marks the folded rail's 设置 icon while a newer release is
// known; button says whether the mark sits on the button (the plain rail) or
// on the icon's box (the labelled rail).
func (a *app) settingsRailDot(c *ui.Context, button bool) func() {
	if !a.appUpdateAvailable() {
		return nil
	}
	return func() {
		dot := ui.Box(c.Key("settings-update-dot")).Size(8, 8).Radius(4).Background(accent).Border(1, sidebarBg).IgnoreInput(true)
		if button {
			dot.Absolute().Top(space1).Right(space1)
		} else {
			dot.Absolute().Top(-1).Right(-2)
		}
	}
}

// sidebarIconTone is the colour of a sidebar icon. Colour in the sidebar
// says state, not category: every resting icon is the same muted gray, so
// no destination shouts over another, and the accent marks only the entry
// whose page is open, in the expanded sidebar and the rail alike.
func sidebarIconTone(active bool) ui.Color {
	if active {
		return accent
	}
	return muted
}

// sectionLabel heads a group of destinations: a quiet muted heading, with
// the group's spacing, not a colour, setting it apart.
func sectionLabel(c *ui.Context, text string) {
	ui.Row(c.Key("section-"+text)).FillWidth().AlignItems(ui.Center).Padding(space4, space2, space1, space2).Children(func() {
		caption(c, text).Bold()
	})
}

// materialGroupNav lists the learner's material groups under 素材库 in the
// resource section. Clicking one opens the library filtered to it.
func (a *app) materialGroupNav(c *ui.Context) {
	if len(a.groups) == 0 {
		return
	}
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
	for _, group := range a.groups {
		id, name := group.ID, group.Name
		active := filter == id
		b := sidebarNavStyle(ui.ButtonBase(c.Key("open-material-group-"+id)).Label("打开分组 "+name), active)
		b.Tooltip(name)
		b.Children(func() {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				sidebarIcon(c, "folder", sidebarIconTone(active))
				ui.Text(c, name).FontSize(fontBody).SingleLine().Grow(1).MinWidth(0).TextAlign(ui.Start)
				caption(c, fmt.Sprint(counts[id]))
			})
		})
		if b.Clicked() {
			a.page = pageLibrary
			a.groupUI.filter = id
			a.groupUI.byGroup = true
		}
	}
}

func sidebarIcon(c *ui.Context, name string, tone ui.Color) {
	ui.Icon(c, icons[name]).Size(16, 16).TextColor(tone)
}

// navItem shares the sidebar's selected surface and neutral hover fill.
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

// navEntryItem is a destination of the expanded sidebar, with a pill at the
// end of the row for a count.
func navEntryItem(c *ui.Context, entry navEntry) ui.Element {
	label := entry.label
	if entry.badge > 0 {
		label = fmt.Sprintf("%s，%d 项到期", entry.label, entry.badge)
	}
	b := sidebarNavStyle(ui.ButtonBase(c.Key(entry.key)).Label(label), entry.active)
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			sidebarIcon(c, entry.icon, sidebarIconTone(entry.active))
			ui.Text(c, entry.label).FontSize(fontBody).SingleLine().Grow(1).TextAlign(ui.Start)
			if entry.badge > 0 {
				countPill(c, entry.badge)
			}
		})
	})
	return b
}

// countPill is a small filled count: the learner has this many to do.
func countPill(c *ui.Context, n int) {
	text := fmt.Sprint(n)
	if n > maxBadge {
		text = fmt.Sprintf("%d+", maxBadge)
	}
	ui.Box(c).Padding(0, space2).MinWidth(20).Height(18).Radius(9).Background(accent).Center().Children(func() {
		ui.Text(c, text).FontSize(fontCaption).Bold().TextColor(onAccent).SingleLine()
	})
}

func sidebarNavStyle(b ui.Element, active bool) ui.Element {
	b.FillWidth().Height(heightControl).Padding(0, space2).Radius(radiusControl).Border(1, ui.Transparent).TextColor(muted).Transition(colorTransition)
	if active {
		selectedStyle(b).TextColor(ink)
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
	softCard(ui.Column(c.Key("import-progress")).FillWidth().Padding(space3).Gap(space2).Margin(0, 0, space2, 0).Radius(radiusControl)).Children(func() {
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
		heading.OnClick(func() {
			a.subscriptionsCollapsed = !open
			a.revealSubscriptions = open
		}).Gap(space2).AlignItems(ui.Center)
		if heading.Hovered() {
			heading.TextColor(ink)
		}
		heading.Children(func() {
			ui.Icon(c, icons["chevron"]).Size(12, 12).Rotate(90 * p.Progress())
			ui.Text(c, fmt.Sprintf("订阅  %d", len(a.shows))).FontSize(fontBody).SingleLine()
		})
		overview := iconAction(c, "open-shows", "订阅总览", "rss")
		if a.page == pageShows && a.showID == "" {
			selectedStyle(overview).TextColor(ink)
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
		groups := groupByKind(a.shows)
		var firstGroupTrigger ui.Element
		hasFirst := false
		rows.Children(func() {
			row := 0
			for i, group := range groups {
				tr := a.subscriptionGroup(c, group, entry, row)
				if i == 0 {
					firstGroupTrigger = tr
					hasFirst = true
				}
				row += len(group.shows)
			}
		})
		if a.revealSubscriptions {
			if !open || len(groups) == 0 {
				a.revealSubscriptions = false
			} else if hasFirst {
				firstGroupTrigger.ScrollIntoView()
				if p.Progress() >= 1 {
					a.revealSubscriptions = false
				}
			}
		}
	}).FillWidth()
}

// subscriptionMark is the quiet mark of a kind of subscription, in the
// sidebar and on the subscriptions page: a muted icon, or a muted dot for a
// kind without one. The kind is named beside it, so it needs no colour.
func subscriptionMark(c *ui.Context, name string) {
	if name == "" {
		ui.Box(c).Size(16, 16).Center().Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(muted)
		})
		return
	}
	sidebarIcon(c, name, muted)
}

func (a *app) subscriptionGroup(c *ui.Context, g kindGroup, entry listEntry, first int) ui.Element {
	open := a.prefs.CollapsedSubscriptions&g.bit == 0
	label := fmt.Sprintf("%s  %d", g.name, len(g.shows))
	var trigger ui.Element
	ui.Column(c.Key("source-"+g.name)).FillWidth().Padding(space2, 0, 0, 0).Children(func() {
		p := ui.CollapsibleBase(c.Key("toggle"), &open)
		trigger = p.Trigger.Label(label).FillWidth().Height(heightControl).Gap(space2).Padding(0, space2).Radius(radiusControl).AlignItems(ui.Center)
		if trigger.Hovered() {
			trigger.Background(pressed)
		}
		trigger.OnClick(func() {
			if open {
				a.prefs.CollapsedSubscriptions &^= g.bit
				a.revealSubGroup = g.bit
			} else {
				a.prefs.CollapsedSubscriptions |= g.bit
				if a.revealSubGroup == g.bit {
					a.revealSubGroup = 0
				}
			}
			a.savePreferences()
		}).Children(func() {
			subscriptionMark(c, g.icon)
			caption(c, label).Bold().Grow(1).MinWidth(0).SingleLine()
			ui.Icon(c, icons["chevron"]).Size(12, 12).TextColor(muted).Rotate(90 * p.Progress())
		})
		var revealEl ui.Element
		hasReveal := false
		revealIdx := min(len(g.shows)-1, 2)
		p.Panel(func() {
			for offset, i := range g.shows {
				row := a.subscriptionRow(c, a.shows[i], entry, first+offset)
				if offset == revealIdx {
					revealEl = row
					hasReveal = true
				}
			}
		}).FillWidth().Gap(space1)
		if a.revealSubGroup == g.bit {
			if !open || len(g.shows) == 0 {
				a.revealSubGroup = 0
			} else if hasReveal {
				revealEl.ScrollIntoView()
				if p.Progress() >= 1 {
					a.revealSubGroup = 0
				}
			}
		}
	})
	return trigger
}

func (a *app) subscriptionRow(c *ui.Context, show library.Show, entry listEntry, row int) ui.Element {
	active := a.page == pageShows && a.showID == show.ID
	b := ui.ButtonBase(c.Key("show-"+show.ID)).Label("打开订阅 "+show.Title).FillWidth().Height(heightControl).Padding(0, space2).Radius(radiusControl).Border(1, ui.Transparent)
	entry.apply(b, row, 0, 1)
	if active {
		selectedStyle(b)
	} else if b.Hovered() {
		b.Background(pressed)
	}
	// The title is cut to the width of the sidebar; the tip has all of it.
	b.Tooltip(show.Title)
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			a.thumb(c, show.Cover, "rss", space5, space5)
			ui.Text(c, subscriptionTitle(show)).Grow(1).FontSize(fontBody).SingleLine().TextAlign(ui.Start)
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
	return b
}
