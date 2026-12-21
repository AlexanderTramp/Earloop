package desktop

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// importPage uses the same section and row layout as Settings.
func (a *app) importPage(c *ui.Context) {
	a.dropStaleSearch()
	formScroll(c, "import-scroll", func() {
		formTitle(c, "添加素材")
		settingsSection(c, "在线添加", func() {
			a.importSearchField(c)
			a.importSearchResults(c)
			a.importLinkField(c)
			a.douyinImportPreview(c)
		})
		settingsSection(c, "从文件导入", func() {
			settingRow(c, "本地文件、字幕和文档", "", func() {
				st := secondaryButton
				if vibrantOn {
					st = primaryButton
				}
				button(c, "import-files", "添加", "plus", st).
					Label("添加本地文件").Height(heightLarge).Disabled(a.importing).OnClick(a.pickFiles)
			})
			settingRow(c, "OPML 订阅列表", "", func() {
				button(c, "import-opml", "添加", "plus", secondaryButton).
					Label("添加 OPML 订阅列表").Height(heightLarge).Disabled(a.importing).OnClick(a.pickOPML)
			})
			settingRow(c, "封面图片", a.importCoverHint(), func() {
				a.importCoverControl(c, "import-cover", "封面图片")
			})
		})
	})
	a.documentImportModal(c)
}

func (a *app) importSearchField(c *ui.Context) {
	settingBlock(c, "搜索节目", "", func() {
		ui.Row(c).FillWidth().Gap(space2).Children(func() {
			inp := ui.TextInput(c.Key("search-query"), &a.searchQuery).Placeholder("节目或频道名称").
				Label("搜索节目").Grow(1).MinWidth(0).Height(heightLarge).OnSubmit(a.search)
			st := secondaryButton
			if vibrantOn {
				bg := vibrantLightWell
				if appDark {
					bg = withAlpha(ui.Hex("#FFFFFF"), .07)
				}
				inp.Radius(999).Background(bg).Border(1, vibrantBorder()).Padding(0, 16)
				st = primaryButton
			}
			button(c, "search", "搜索", "search", st).
				Height(heightLarge).Disabled(a.searching).OnClick(a.search)
		})
	})
}

func (a *app) importLinkField(c *ui.Context) {
	settingBlock(c, "链接或 RSS", "", func() {
		ui.Row(c).FillWidth().Gap(space2).Children(func() {
			inp := ui.TextInput(c.Key("import-url"), &a.importURL).Placeholder("https://…").
				Label("链接或 RSS 地址").Grow(1).MinWidth(0).Height(heightLarge).OnSubmit(a.importLink)
			st := secondaryButton
			if vibrantOn {
				bg := vibrantLightWell
				if appDark {
					bg = withAlpha(ui.Hex("#FFFFFF"), .07)
				}
				inp.Radius(999).Background(bg).Border(1, vibrantBorder()).Padding(0, 16)
				st = primaryButton
			}
			button(c, "import-link", "添加", "plus", st).
				Label("添加链接或 RSS").Height(heightLarge).Disabled(a.importing).OnClick(a.importLink)
		})
	})
}

func (a *app) importSearchResults(c *ui.Context) {
	switch {
	case a.searching:
		settingsNote(c, "正在搜索…")
	case a.searchError != "":
		settingsItem(c, func() { ui.Text(c, a.searchError).FontSize(fontSmall).Bold() })
	case a.searched && len(a.searchResults) == 0:
		settingsItem(c, func() { emptyListRow(c, "search", "没有找到相关节目") })
	}
	for i, result := range a.searchResults {
		settingsItem(c, func() {
			ui.Row(c.Key("search-result-" + strconv.Itoa(i))).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
				a.thumb(c, result.Cover, "rss", 40, 40)
				ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
					ui.Text(c, result.Title).FontSize(fontBody).Bold().MaxLines(1)
					caption(c, result.Kind+" · "+result.Author)
				})
				button(c, "subscribe-"+strconv.Itoa(i), "订阅", "plus", secondaryButton).
					Height(heightLarge).Disabled(a.importing).OnClick(func() { a.subscribe(result.Link) })
			})
		})
	}
}
