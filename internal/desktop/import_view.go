package desktop

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// importPage gathers every way of adding content in one place.
func (a *app) importPage(c *ui.Context) {
	ui.Scroll(c.Key("import-scroll")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(space4).Padding(0, space3, space3, 0).Children(func() {
			a.searchCard(c)
			a.linkCard(c)
			ui.Row(c).FillWidth().Gap(space4).AlignItems(ui.Stretch).Children(func() {
				a.localCard(c)
				a.opmlCard(c)
			})
		})
	})
}

func importCard(c *ui.Context, grow bool, iconName, heading string, body func()) {
	card := panel(c)
	if grow {
		card.Grow(1)
	} else {
		card.FillWidth()
	}
	card.Children(func() {
		ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons[iconName]).Size(16, 16)
			title(c, heading)
		})
		body()
	})
}

func (a *app) searchCard(c *ui.Context) {
	a.dropStaleSearch()
	importCard(c, false, "search", "搜索节目", func() {
		ui.Row(c).FillWidth().Gap(space2).Children(func() {
			ui.TextInput(c.Key("search-query"), &a.searchQuery).Placeholder("节目或频道名称，例如 All Ears English").Label("搜索节目").Grow(1).Height(heightLarge).OnSubmit(a.search)
			if button(c, "search", "搜索", "search", secondaryButton).Disabled(a.searching).Clicked() {
				a.search()
			}
		})
		switch {
		case a.searching:
			note(c, "正在搜索…")
		case a.searchError != "":
			ui.Text(c, a.searchError).FontSize(fontSmall).Bold()
		case a.searched && len(a.searchResults) == 0:
			note(c, "没有找到相关节目，换个关键词试试。")
		}
		for i, result := range a.searchResults {
			ui.Row(c.Key("search-result-"+strconv.Itoa(i))).FillWidth().Gap(space3).AlignItems(ui.Center).Padding(space2, 0).BorderWidth(0, 0, 1, 0).BorderColor(line).Children(func() {
				a.thumb(c, result.Cover, "rss", 40, 40)
				ui.Column(c).Grow(1).Gap(space1).Children(func() {
					ui.Text(c, result.Title).FontSize(fontBody).Bold().MaxLines(1)
					caption(c, result.Kind+" · "+result.Author)
				})
				if button(c, "subscribe-"+strconv.Itoa(i), "订阅", "plus", secondaryButton).Disabled(a.importing).Clicked() {
					a.subscribe(result.Link)
				}
			})
		}
	})
}

func (a *app) linkCard(c *ui.Context) {
	importCard(c, false, "link", "粘贴链接或 RSS", func() {
		ui.Row(c).FillWidth().Gap(space2).Children(func() {
			ui.TextInput(c.Key("import-url"), &a.importURL).Placeholder("https://…").Label("链接或 RSS 地址").Grow(1).Height(heightLarge).OnSubmit(a.importLink)
			if button(c, "import-link", "解析并添加", "plus", primaryButton).Disabled(a.importing).Clicked() {
				a.importLink()
			}
		})
	})
}

func (a *app) localCard(c *ui.Context) {
	importCard(c, true, "library", "本地文件", func() {
		if button(c, "import-files", "添加本地文件", "plus", secondaryButton).Disabled(a.importing).Clicked() {
			a.pickFiles()
		}
	})
}

func (a *app) opmlCard(c *ui.Context) {
	importCard(c, true, "rss", "OPML 订阅列表", func() {
		if button(c, "import-opml", "选择 OPML 文件", "plus", secondaryButton).Disabled(a.importing).Clicked() {
			a.pickOPML()
		}
	})
}
