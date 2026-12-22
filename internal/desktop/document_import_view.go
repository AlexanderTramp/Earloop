package desktop

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

const (
	documentImportModalChrome  float32 = 180
	documentImportMinHeight    float32 = 160
	documentImportScrollHeight float32 = 520
	documentLessonFieldWidth   float32 = 112
	documentPageFieldWidth     float32 = 72
	documentGroupFieldWidth    float32 = 160
)

func (a *app) documentImportModal(c *ui.Context) {
	if !a.docImport.open {
		return
	}
	s := &a.docImport
	_, windowHeight := c.Size()
	scrollHeight := min(documentImportScrollHeight, max(documentImportMinHeight, windowHeight-2*space5-documentImportModalChrome))
	appDialog(c.Key("document-import"), &s.open, func() {
		ui.Column(c).Width(formContentWidth).Gap(space4).Children(func() {
			ui.Text(c, "导入文档").FontSize(fontHeading).Bold()
			ui.Scroll(c.Key("document-import-scroll")).FillWidth().Height(scrollHeight).Children(func() {
				ui.Column(c).FillWidth().Gap(space4).Children(func() {
					settingsSection(c, "批量分组", func() {
						settingRow(c, "分组", "", func() {
							if s.groupEditor.active && s.groupEditor.path == "" {
								ui.Column(c).Gap(space2).Children(func() {
									a.documentGroupEditorRow(c, "batch")
									if s.groupEditor.err != "" {
										groupErrorLine(c, "document-group-error-batch", s.groupEditor.err)
									}
								})
								return
							}
							a.documentBatchGroupMenu(c)
						})
					})
					a.documentImportGroupsUI(c)
					settingsSection(c, "封面", func() {
						settingRow(c, "封面图片", a.importCoverHint(), func() {
							a.importCoverControl(c, "document-import-cover", "导入封面")
						})
					})
					a.documentImportMediaUI(c)
					a.documentImportErrorsUI(c)
				})
			})
			a.documentImportActions(c)
		})
	}).Label("导入文档")
	if !s.open {
		a.cancelDocumentImport()
	}
}

func (a *app) documentBatchGroupMenu(c *ui.Context) {
	s := &a.docImport
	b := selectButton(c, "document-batch-group", a.documentGroupName(s.batchGroup)).
		Height(heightLarge).Label("批量分组").FocusBind(&s.groupFocus, "document-group-batch")
	b.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item("未分组").Radio(s.batchGroup == "").Chosen() {
			s.batchGroup = ""
		}
		for _, group := range a.groups {
			if m.Item(group.Name).Radio(s.batchGroup == group.ID).Chosen() {
				s.batchGroup = group.ID
			}
		}
		m.Separator()
		if m.Item("新建分组…").Chosen() {
			a.startDocumentGroupEditor("")
		}
	})
}

func (a *app) documentItemGroupMenu(c *ui.Context, key, label string, path string, group string, useBatch bool) {
	s := &a.docImport
	choice := "跟随批量"
	if !useBatch {
		choice = a.documentGroupName(group)
	}
	b := selectButton(c, key, choice).Height(heightLarge).Label(label).
		FocusBind(&s.groupFocus, "document-group-item-"+path)
	b.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item("跟随批量").Radio(useBatch).Chosen() {
			if index := s.indexOf(path); index >= 0 {
				s.items[index].UseBatch = true
			}
		}
		if m.Item("未分组").Radio(!useBatch && group == "").Chosen() {
			if index := s.indexOf(path); index >= 0 {
				s.items[index].UseBatch = false
				s.items[index].Group = ""
			}
		}
		for _, g := range a.groups {
			if m.Item(g.Name).Radio(!useBatch && group == g.ID).Chosen() {
				if index := s.indexOf(path); index >= 0 {
					s.items[index].UseBatch = false
					s.items[index].Group = g.ID
				}
			}
		}
		m.Separator()
		if m.Item("新建分组…").Chosen() {
			a.startDocumentGroupEditor(path)
		}
	})
}

func (a *app) documentImportGroupsUI(c *ui.Context) {
	s := &a.docImport
	groups := documentImportGroups(s.items)
	if len(groups) == 0 {
		return
	}
	settingsSection(c, "文档", func() {
		for _, group := range groups {
			hash := s.items[group[0]].Doc.BodyHash
			primary, separate := s.groupChoice(hash, group)
			showAll := len(group) == 1 || separate || s.expanded[hash]
			if len(group) > 1 {
				a.documentCandidateHeader(c, group)
			}
			for _, index := range group {
				editing := s.groupEditor.active && s.groupEditor.path == s.items[index].Path
				if len(group) > 1 && !showAll && s.items[index].Path != primary && !editing {
					continue
				}
				a.documentImportItemUI(c, index, group)
			}
		}
	})
}

func (a *app) documentGroupEditing(group []int) bool {
	s := &a.docImport
	if !s.groupEditor.active || s.groupEditor.path == "" {
		return false
	}
	for _, index := range group {
		if s.items[index].Path == s.groupEditor.path {
			return true
		}
	}
	return false
}

func (a *app) documentCandidateHeader(c *ui.Context, group []int) {
	s := &a.docImport
	hash := s.items[group[0]].Doc.BodyHash
	primary, separate := s.groupChoice(hash, group)
	editing := a.documentGroupEditing(group)
	settingsItem(c, func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%d 份正文相同", len(group))).FontSize(fontSmall).TextColor(muted).Grow(1).MaxLines(1)
			primaryName := a.documentImportItemLabel(s.items[group[0]])
			if index := s.indexOf(primary); index >= 0 {
				primaryName = a.documentImportItemLabel(s.items[index])
			}
			b := selectButton(c, "document-primary-"+hash, primaryName).Height(heightLarge).Label("主文本").Disabled(separate || editing)
			b.PopoverMenuButton(func(m *ui.Menu) {
				if editing {
					return
				}
				for _, index := range group {
					item := s.items[index]
					name := a.documentImportItemLabel(item)
					if m.Item(name).Radio(item.Path == primary).Chosen() {
						s.setPrimary(hash, item.Path)
					}
				}
			})
			mode := 0
			if separate {
				mode = 1
			}
			if clicked := segmented(c, "document-candidate-mode-"+hash, []string{"保留主文本", "分别保留"}, mode); clicked >= 0 && clicked != mode && !editing {
				s.setSeparate(hash, clicked == 1)
			}
			if !separate {
				label, name := "展开对比", "expand"
				if s.expanded[hash] {
					label, name = "收起对比", "shrink"
				}
				compare := button(c, "document-compare-"+hash, label, name, secondaryButton).
					Height(heightControl).Label(label + " " + fmt.Sprintf("%d 份", len(group)))
				if editing && s.expanded[hash] {
					compare.Disabled(true)
				} else {
					compare.OnClick(func() { s.expanded[hash] = !s.expanded[hash] })
				}
			}
		})
	})
}

func (a *app) documentImportItemUI(c *ui.Context, index int, group []int) {
	s := &a.docImport
	item := &s.items[index]
	name := a.documentImportItemName(*item)
	format := documentImportFormat(*item)
	settingsItem(c, func() {
		ui.Column(c).FillWidth().Gap(space2).Children(func() {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, format).FontSize(fontCaption).TextColor(muted)
				ui.Text(c, name).FontSize(fontSmall).TextColor(muted).MaxLines(1).Grow(1).MinWidth(0)
				if duplicate := a.documentImportDuplicate(*item); duplicate != "" {
					ui.Text(c, duplicate).FontSize(fontCaption).TextColor(muted).MaxLines(1)
				}
			})
			path := item.Path
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.End).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
					inputLabel(c, "标题")
					ui.TextInput(c.Key("document-title-"+path), &item.Doc.Title).
						Label("标题 " + name).FillWidth().Height(heightLarge)
				})
				ui.Column(c).Width(documentLessonFieldWidth).Gap(space1).Children(func() {
					inputLabel(c, "课程序号")
					ui.TextInput(c.Key("document-lesson-"+path), &item.Doc.LessonNumber).
						Label("课程序号 " + name).FillWidth().Height(heightLarge).MaxLength(8).
						OnChange(func() { a.normalizeDocumentLesson(path) })
				})
			})
			if item.Doc.Format == "pdf" {
				ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.End).Children(func() {
					ui.Column(c).Width(documentPageFieldWidth).Gap(space1).Children(func() {
						inputLabel(c, "起始页")
						ui.TextInput(c.Key("document-pdf-first-"+path), &item.PDFFirst).
							Label("起始页 " + name).FillWidth().Height(heightLarge).
							OnChange(func() { a.applyPDFRange(path) })
					})
					ui.Column(c).Width(documentPageFieldWidth).Gap(space1).Children(func() {
						inputLabel(c, "结束页")
						ui.TextInput(c.Key("document-pdf-last-"+path), &item.PDFLast).
							Label("结束页 " + name).FillWidth().Height(heightLarge).
							OnChange(func() { a.applyPDFRange(path) })
					})
					ui.Box(c).Grow(1)
					ui.Row(c).Height(heightLarge).AlignItems(ui.Center).Children(func() {
						ui.Checkbox(c.Key("document-pdf-trim-"+path), &item.TrimHeaders, "去除重复页眉页脚").
							OnChange(func() { a.applyPDFRange(path) })
					})
				})
				if item.PDFErr != "" {
					ui.Text(c, item.PDFErr).FillWidth().FontSize(fontSmall).LineHeight(lineHeight).TextColor(ink)
				}
			}
			ui.Text(c, documentImportExcerpt(item.Doc)).FillWidth().FontSize(fontBody).
				LineHeight(lineHeight).MaxLines(2).TextColor(ink)
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				meta := fmt.Sprintf("%s · %d 段 · %d 句", format, len(item.Doc.Paragraphs), len(item.Doc.Sentences))
				if item.Doc.Format == "pdf" && item.Doc.PageCount > 0 {
					meta = fmt.Sprintf("%s · 共 %d 页 · %d 段 · %d 句", format, item.Doc.PageCount, len(item.Doc.Paragraphs), len(item.Doc.Sentences))
				}
				ui.Text(c, meta).FontSize(fontCaption).TextColor(muted).Grow(1)
				if s.groupEditor.active && s.groupEditor.path == path {
					a.documentGroupEditorRow(c, "item")
				} else {
					a.documentItemGroupMenu(c, "document-item-group-"+path, "分组 "+name, path, item.Group, item.UseBatch)
				}
			})
			if s.groupEditor.active && s.groupEditor.path == path && s.groupEditor.err != "" {
				groupErrorLine(c, "document-group-error-"+path, s.groupEditor.err)
			}
			if len(item.Doc.Warnings) > 0 {
				ui.Text(c, strings.Join(item.Doc.Warnings, "；")).FillWidth().FontSize(fontCaption).
					TextColor(muted).LineHeight(lineHeight)
			}
		})
	})
}

func (a *app) documentGroupEditorRow(c *ui.Context, scope string) {
	s := &a.docImport
	ed := &s.groupEditor
	ui.Row(c.Key(fmt.Sprintf("document-group-editor-%s-%d", scope, ed.serial))).
		Height(heightLarge).Gap(space2).AlignItems(ui.Center).Children(func() {
		input := ui.TextInput(c.Key(fmt.Sprintf("document-group-new-input-%d", ed.serial)), &ed.name).
			Label("新分组名称").Placeholder("新分组名称").Width(documentGroupFieldWidth).
			Height(heightControl).FontSize(fontSmall)
		input.FocusBind(&s.groupFocus, "document-group-input").AutoFocus()
		input.OnChange(func() {
			if ed.err != "" {
				ed.err = ""
			}
		})
		input.OnSubmit(func() { a.createDocumentGroupFromImport() })
		button(c, fmt.Sprintf("document-group-cancel-%d", ed.serial), "取消", "", secondaryButton).
			Label("取消新建分组").Height(heightControl).OnClick(func() { a.cancelDocumentGroupEditor() })
		button(c, fmt.Sprintf("document-group-create-%d", ed.serial), "新建", "plus", secondaryButton).
			Label("新建分组").Height(heightControl).Disabled(strings.TrimSpace(ed.name) == "").
			OnClick(func() { a.createDocumentGroupFromImport() })
	})
}

func (a *app) documentImportErrorsUI(c *ui.Context) {
	s := &a.docImport
	any := false
	for _, item := range s.items {
		if item.Parsing || item.Err != "" {
			any = true
			break
		}
	}
	if !any {
		return
	}
	settingsSection(c, "未解析", func() {
		for index := range s.items {
			item := &s.items[index]
			if !item.Parsing && item.Err == "" {
				continue
			}
			a.documentImportErrorUI(c, index)
		}
	})
}

func (a *app) documentImportErrorUI(c *ui.Context, index int) {
	item := &a.docImport.items[index]
	path := item.Path
	name := a.documentImportItemLabel(*item)
	actionName := a.documentImportErrorActionName(*item)
	settingsItem(c, func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
				ui.Text(c, name).FontSize(fontBody).Bold().MaxLines(1)
				status := item.Err
				if item.Parsing {
					status = "正在解析…"
				}
				ui.Text(c, status).FontSize(fontSmall).LineHeight(lineHeight).TextColor(ink)
			})
			if item.Parsing {
				ui.Spinner(c)
			} else {
				button(c, "document-retry-"+path, "重试", "replay", secondaryButton).
					Label("重试 " + actionName).Height(heightLarge).OnClick(func() { a.retryDocumentImport(path) })
				button(c, "document-cancel-"+path, "取消", "", secondaryButton).
					Label("取消 " + actionName).Height(heightLarge).OnClick(func() { a.cancelDocumentImportItem(path) })
			}
		})
	})
}

func (a *app) documentImportMediaUI(c *ui.Context) {
	s := &a.docImport
	if s.pending == nil && len(s.pendingProblems) == 0 {
		return
	}
	settingsSection(c, "媒体", func() {
		if s.pending != nil {
			for _, imported := range s.pending.episodes {
				title := imported.episode.Title
				if strings.TrimSpace(title) == "" {
					title = filepath.Base(imported.episode.MediaPath)
				}
				settingsItem(c, func() {
					ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
						ui.Text(c, title).FontSize(fontBody).MaxLines(1).Grow(1).MinWidth(0)
					})
				})
			}
			for _, fetched := range s.pending.shows {
				title := fetched.show.Title
				settingsItem(c, func() {
					ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
						ui.Text(c, title).FontSize(fontBody).MaxLines(1).Grow(1).MinWidth(0)
					})
				})
			}
		}
		if s.pending != nil {
			for _, problem := range s.pending.problems {
				settingsItem(c, func() {
					ui.Text(c, problem).FontSize(fontSmall).LineHeight(lineHeight).TextColor(ink)
				})
			}
		}
		for _, problem := range s.pendingProblems {
			settingsItem(c, func() {
				ui.Text(c, problem).FontSize(fontSmall).LineHeight(lineHeight).TextColor(ink)
			})
		}
	})
}

func (a *app) documentImportActions(c *ui.Context) {
	s := &a.docImport
	ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		if s.pending != nil {
			count := len(s.pending.episodes) + len(s.pending.shows)
			if count > 0 {
				ui.Text(c, fmt.Sprintf("同时添加 %d 份媒体", count)).FontSize(fontSmall).TextColor(muted).Grow(1).MaxLines(1)
			}
		}
		if s.pending == nil || len(s.pending.episodes)+len(s.pending.shows) == 0 {
			ui.Box(c).Grow(1)
		}
		button(c, "document-import-cancel", "取消", "", secondaryButton).
			Label("取消导入").Height(heightLarge).OnClick(a.cancelDocumentImport)
		button(c, "document-import-confirm", "确认导入", "import", primaryButton).
			Height(heightLarge).Disabled(!a.documentImportCanConfirm()).OnClick(a.confirmDocumentImport)
	})
}
