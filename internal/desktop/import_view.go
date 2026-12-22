package desktop

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// importPage uses the same section and row layout as Settings.
func (a *app) importPage(c *ui.Context) {
	a.dropStaleSearch()
	if vibrantOn {
		a.vibrantImportPage(c)
		a.documentImportModal(c)
		return
	}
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

// Keep search and link drafts when the learner changes input sources.
func (a *app) vibrantImportPage(c *ui.Context) {
	scroll := ui.Scroll(c.Key("import-scroll")).FillWidth().Grow(1)
	mode := ui.Local(scroll, "source", func() int {
		if a.douyinDraft == nil && (a.searching || a.searched || a.searchError != "") {
			return 1
		}
		return 0
	})
	top, bottom := float32(4), float32(24)
	if a.floatingChrome() {
		top += floatingNavClear(c)
		bottom += floatingPlayerClear()
	}
	scroll.Children(func() {
		_, h := c.Size()
		ui.Column(c).FillWidth().Gap(24).Padding(top, 0, bottom, 0).Children(func() {
			softCard(ui.Column(c.Key("import-main")).FillWidth().MinHeight(min(446, h*.46)).Gap(22).Padding(36, 44).Radius(26)).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(16).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
						ui.Text(c, "添加素材").FontSize(28).Bold()
						caption(c, "粘贴链接、搜索节目，或从本地导入音视频与文档。").SingleLine()
					})
					switch vibrantViewSwitch(c, "import-source", []string{"在线链接", "搜索节目", "本地音视频", "导入文档"}, *mode) {
					case 0:
						*mode = 0
					case 1:
						*mode = 1
					case 2:
						if !a.importing {
							a.pickFiles()
						}
					case 3:
						if !a.importing {
							a.pickDocuments()
						}
					}
				})
				if *mode == 1 {
					a.importSearchField(c)
					a.importSearchResults(c)
				} else {
					ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
						ui.TextInput(c.Key("import-url"), &a.importURL).Label("链接或 RSS 地址").Placeholder("粘贴视频、播客或 RSS 链接").Grow(1).MinWidth(0).Height(54).Radius(16).Padding(0, 18).Background(well).Border(2, accent).OnSubmit(a.importLink)
						button(c, "import-link", "导入并开始学习", "next", primaryButton).Label("添加链接或 RSS").Height(48).Padding(0, 24).Disabled(a.importing).OnClick(a.importLink)
					})
					a.douyinImportPreview(c)
					ui.Row(c).FillWidth().Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
						caption(c, "支持来源")
						for _, src := range []string{"抖音视频 / 博主主页", "YouTube 视频 / 频道", "哔哩哔哩 / UP 主", "BBC / 小宇宙 / Apple Podcasts", "RSS"} {
							ui.Box(c).Padding(5, 10).Radius(999).Background(well).Children(func() { ui.Text(c, src).FontSize(12).Bold().TextColor(accentFg).SingleLine() })
						}
					})
				}
			})
			ui.Row(c).FillWidth().Gap(18).Children(func() {
				source := func(label, title, detail string, tint ui.Color, body func()) {
					softCard(ui.Column(c.Key("source-" + label)).Grow(1).Basis(0).MinWidth(0).MinHeight(min(230, h*.25)).Padding(20).Radius(22).Gap(12)).Children(func() {
						ui.Box(c).Padding(4, 10).Radius(999).Background(tint).AlignSelf(ui.Start).Children(func() { ui.Text(c, label).FontSize(12).Bold().TextColor(ui.Hex("#FFFFFF")) })
						ui.Text(c, title).FontSize(18).Bold().SingleLine()
						caption(c, detail).MaxLines(2)
						ui.Box(c).Grow(1)
						body()
					})
				}
				source("本地音视频", "从文件导入", "同名的 SRT 或 VTT 字幕会自动配对。", vibrantRose, func() {
					button(c, "import-files", "添加本地文件", "plus", secondaryButton).Height(heightLarge).Disabled(a.importing).OnClick(a.pickFiles)
				})
				source("订阅列表", "批量订阅", "从 OPML 或 XML 文件导入节目。", vibrantBlue, func() {
					button(c, "import-opml", "添加 OPML 订阅列表", "plus", secondaryButton).Height(heightLarge).Disabled(a.importing).OnClick(a.pickOPML)
				})
				source("自定义封面", "封面图片", a.importCoverHint(), vibrantMintLip, func() { a.importCoverControl(c, "import-cover", "封面图片") })
				source("文档", "文档与离线朗读", "支持 TXT、DOCX 和 PDF。", vibrantViolet, func() {
					button(c, "import-documents", "选择文档", "plus", secondaryButton).Label("选择本地文档").Height(heightLarge).Disabled(a.importing).OnClick(a.pickDocuments)
				})
			})
		})
	})
}
