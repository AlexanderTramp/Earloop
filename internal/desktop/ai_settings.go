package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/providers"
	"github.com/egoist/mygo/ui"
)

// aiSettings is the AI 服务 page: providers, which model serves which task,
// and what has been used.
func (a *app) aiSettings(c *ui.Context) {
	if i := segmented(c, "ai-tab", []string{"服务商", "模型分配", "用量"}, a.prov.tab); i >= 0 {
		a.prov.tab = i
		a.prov.pickTask = ""
		if i == aiTabUsage {
			a.reloadUsage()
		}
	}
	switch a.prov.tab {
	case aiTabModels:
		a.modelAssignment(c)
	case aiTabUsage:
		a.usagePanel(c)
	default:
		if a.prov.editing != "" {
			a.providerEditor(c)
		} else {
			a.providerList(c)
		}
	}
}

// providerList lists the configured services with the ways to add more.
func (a *app) providerList(c *ui.Context) {
	pv := &a.prov
	settingsSectionWith(c, fmt.Sprintf("服务商  %d", len(pv.settings.Providers)), func() {
		if button(c, "scan-imports", "从本机导入", "import", secondaryButton).Clicked() {
			a.scanImports()
		}
		if button(c, "add-provider", "添加服务商", "plus", primaryButton).Clicked() {
			pv.adding = !pv.adding
		}
	}, func() {
		if len(pv.settings.Providers) == 0 && !pv.adding {
			settingsNote(c, "还没有服务商。")
		}
		if pv.adding {
			settingsItem(c, func() { a.presetChooser(c) })
		}
		for _, p := range pv.settings.Providers {
			settingsRaw(c, func() { a.providerRow(c, p) })
		}
	})
	if pv.scanned {
		a.importCandidates(c)
	}
}

func (a *app) presetChooser(c *ui.Context) {
	ui.Row(c).FillWidth().Gap(space2).Wrap().Children(func() {
		for _, preset := range providers.Presets {
			if presetButton(c, "preset-"+preset.ID, preset.Name, func() { presetLogo(c, preset, presetLogoSize) }).Clicked() {
				a.startAdd(preset)
			}
		}
		if presetButton(c, "preset-custom", "自定义地址", func() { icon(c, "link", 16) }).Clicked() {
			a.startAdd(providers.Preset{ID: "custom", Name: ""})
		}
	})
}

// presetLogoSize is the logo tile of the services in the list to add from.
const presetLogoSize float32 = 28

// providerLogoSize is the logo tile of a configured service.
const providerLogoSize float32 = 36

// presetButton is one service to choose from: its logo and name on a
// gray-filled button.
func presetButton(c *ui.Context, key, name string, lead func()) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(name).Height(presetLogoSize+space3).Padding(0, space3, 0, space2).Radius(radiusControl).Background(well).TextColor(ink)
	if b.Hovered() {
		b.Background(pressed)
	}
	return b.Children(func() {
		ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
			lead()
			ui.Text(c, name).FontSize(fontSmall).SingleLine()
		})
	})
}

func (a *app) providerRow(c *ui.Context, p providers.Provider) {
	pv := &a.prov
	defaultID, _, _ := providers.SplitRef(pv.settings.Default)
	meta := []string{hostOf(p.BaseURL), fmt.Sprintf("%d 个模型", len(p.Models))}
	if a.hasStoredKey(p) {
		meta = append(meta, "已保存密钥")
	} else if preset, ok := providers.PresetByID(p.PresetID); !ok || !preset.Local {
		meta = append(meta, "未设置密钥")
	}
	settingsRowButton(c, "编辑服务商 "+p.Name, false, true, func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			serviceLogo(c, p.PresetID, p.Name, p.BaseURL, providerLogoSize)
			ui.Column(c).Grow(1).Gap(space1).Children(func() {
				ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
					ui.Text(c, p.Name).FontSize(fontBody).Bold().SingleLine()
					if p.ID == defaultID {
						chip(c, "默认")
					}
				})
				caption(c, strings.Join(meta, " · "))
			})
			ui.Text(c, "编辑").FontSize(fontSmall).TextColor(muted)
		})
	}).OnClick(func() { a.openEditor(p, false) })
}

// chip is a small filled label.
func chip(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(fontCaption).Bold().Padding(1, space2).Background(well).Radius(space2)
}

func (a *app) importCandidates(c *ui.Context) {
	pv := &a.prov
	settingsSectionWith(c, "本机已有的配置", func() {
		if button(c, "close-imports", "关闭", "", secondaryButton).Clicked() {
			pv.scanned = false
		}
	}, func() {
		if len(pv.imports) == 0 {
			settingsNote(c, "没有发现可导入的服务。")
			return
		}
		for i, cand := range pv.imports {
			settingsItem(c, func() {
				ui.Row(c.Key(fmt.Sprintf("import-%d", i))).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
					serviceLogo(c, cand.PresetID, cand.Name, cand.BaseURL, providerLogoSize)
					ui.Column(c).Grow(1).Gap(space1).Children(func() {
						ui.Text(c, cand.Name).FontSize(fontBody).Bold().SingleLine()
						caption(c, fmt.Sprintf("%s · %s · %s", cand.Source, hostOf(cand.BaseURL), cand.MaskedKey()))
					})
					if button(c, fmt.Sprintf("import-%d-add", i), "导入 "+cand.Name, "plus", secondaryButton).Clicked() {
						a.importCandidate(i)
					}
				})
			})
		}
	})
}

// providerEditor edits one service: connection, key, and its model list. The
// answer to each button is the button's own for a moment (answerButton), or a
// notice, so that no line of status takes room from the form.
func (a *app) providerEditor(c *ui.Context) {
	pv := &a.prov
	id := pv.draft.ID
	working := pv.working(id)
	preset, _ := providers.PresetByID(pv.draft.PresetID)
	ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		if backButton(c, "close-editor", "返回服务商列表").Clicked() {
			a.closeEditor()
		}
		serviceLogo(c, pv.draft.PresetID, pv.draft.Name, pv.draft.BaseURL, presetLogoSize)
		title(c, map[bool]string{true: "添加服务商", false: "编辑服务商"}[pv.isNew])
	})
	settingsSection(c, "连接", func() {
		settingBlock(c, "名称", "", func() {
			ui.TextInput(c.Key("provider-name"), &pv.draft.Name).Placeholder("例如 DeepSeek").Label("服务商名称").FillWidth().Height(heightControl)
		})
		settingBlock(c, "服务地址", "", func() {
			ui.TextInput(c.Key("provider-url"), &pv.draft.BaseURL).Placeholder("https://api.example.com/v1").Label("服务商地址").FillWidth().Height(heightControl)
		})
		placeholder := "粘贴 API Key"
		switch {
		case a.hasStoredKey(pv.draft):
			placeholder = "已保存，留空则保持不变"
		case preset.Local:
			placeholder = "本地服务可留空"
		}
		settingBlock(c, "API Key", "", func() {
			ui.TextInput(c.Key("provider-key"), &pv.key).Password().Placeholder(placeholder).Label("服务商密钥").FillWidth().Height(heightControl)
			if preset.KeyURL != "" {
				ui.RichText(c).FillWidth().FontSize(fontCaption).TextColor(muted).Children(func() {
					ui.Text(c, "在这里创建 Key：")
					ui.Link(c.Key("provider-key-link"), preset.KeyURL, preset.KeyURL).Underline()
				})
			}
		})
		settingsItem(c, func() {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				if !pv.isNew {
					a.deleteButton(c, id)
				}
				ui.Box(c).Grow(1)
				if a.answerButton(c, "test-provider", "测试连接", "spark", secondaryButton, "测试中…", pv.busy[id] != "").Disabled(working).Clicked() {
					a.testProvider()
				}
				if a.answerButton(c, "save-provider", "保存", "check", primaryButton, "", false).Disabled(working).Clicked() {
					if a.saveProvider() {
						a.flashAnswer("save-provider", "已保存")
					}
				}
			})
		})
	})
	a.modelPicker(c)
}

// deleteButton asks twice before forgetting a provider and its key.
func (a *app) deleteButton(c *ui.Context, id string) {
	pv := &a.prov
	if !pv.confirmDelete {
		if button(c, "delete-provider", "删除", "", secondaryButton).Clicked() {
			pv.confirmDelete = true
		}
		return
	}
	if button(c, "cancel-delete", "取消", "", secondaryButton).Clicked() {
		pv.confirmDelete = false
	}
	if button(c, "confirm-delete", "确认删除并清除密钥", "", secondaryButton).Clicked() {
		a.deleteProvider(id)
	}
}

// modelPicker lists the models of the provider being edited; a click makes
// one the default. Models can also be added by name.
func (a *app) modelPicker(c *ui.Context) {
	pv := &a.prov
	p := pv.draft
	var shown []string
	q := strings.ToLower(strings.TrimSpace(pv.modelQuery))
	for _, m := range p.Models {
		if q == "" || strings.Contains(strings.ToLower(m), q) {
			shown = append(shown, m)
		}
	}
	settingsSectionWith(c, fmt.Sprintf("模型  %d", len(p.Models)), func() {
		if a.answerButton(c, "fetch-models", "获取模型", "download", primaryButton, "获取中…", pv.busy[modelsKey(p.ID)] != "").Disabled(pv.working(p.ID)).Clicked() {
			a.fetchModels()
		}
	}, func() {
		switch {
		case len(p.Models) == 0:
			settingsNote(c, "还没有模型。")
		case len(shown) == 0:
			settingsItem(c, func() { modelSearch(c, &pv.modelQuery) })
			settingsNote(c, "没有匹配的模型。")
		default:
			settingsItem(c, func() { modelSearch(c, &pv.modelQuery) })
			settingsRaw(c, func() {
				a.modelList(c, "provider-models", pv.modelList, shown, func(m string) bool { return providers.Ref(p.ID, m) == pv.settings.Default }, func(m string) {
					a.chooseModel(taskDefault, providers.Ref(p.ID, m))
					a.notice = "默认模型：" + m
				})
			})
		}
		settingsItem(c, func() {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c.Key("model-input"), &pv.modelInput).Grow(1).Height(heightControl).Placeholder("手动添加模型名").Label("手动添加模型").FontSize(fontSmall).OnSubmit(a.addModel)
				if button(c, "add-model", "添加", "plus", secondaryButton).Disabled(strings.TrimSpace(pv.modelInput) == "").Clicked() {
					a.addModel()
				}
			})
		})
	})
}

// modelSearch is the field that narrows a list of models.
func modelSearch(c *ui.Context, query *string) {
	ui.TextInput(c.Key("model-query"), query).Placeholder("搜索模型").Label("搜索模型").FillWidth().Height(heightControl).FontSize(fontSmall)
}

// modelList draws a scrolling list of model names; chosen marks the current one.
func (a *app) modelList(c *ui.Context, key string, state *ui.ListState, models []string, chosen func(string) bool, pick func(string)) {
	state.Key = func(i int) any { return models[i] }
	staggeredRows(c, key, state, len(models), 0, func(i int) {
		m := models[i]
		settingsRowButton(c, "模型 "+m, chosen(m), i == 0, func() {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, m).Grow(1).FontSize(fontBody).Font("monospace").SingleLine()
				if chosen(m) {
					chip(c, "默认")
				}
			})
		}).OnClick(func() { pick(m) })
	}).FillWidth().Height(min(float32(len(models))*modelRowHeight, 220))
}

// modelRowHeight is the height of a row of a model list.
const modelRowHeight float32 = 44

// modelAssignment shows which model serves the default and each task, and
// opens the picker for one of them.
func (a *app) modelAssignment(c *ui.Context) {
	pv := &a.prov
	settingsSection(c, "模型分配", func() {
		a.assignRow(c, taskDefault, "默认模型", pv.settings.Default, false)
		for _, t := range providers.TaskNames {
			a.assignRow(c, t.ID, t.Name, pv.settings.Tasks[t.ID], true)
		}
	})
	if pv.pickTask != "" {
		a.assignPicker(c)
	}
}

func (a *app) assignRow(c *ui.Context, task, name, ref string, canInherit bool) {
	pv := &a.prov
	value := "未选择"
	switch {
	case ref != "":
		value = a.refLabel(ref)
	case canInherit && pv.settings.Default != "":
		value = "跟随默认 · " + a.refLabel(pv.settings.Default)
	case canInherit:
		value = "跟随默认"
	}
	settingRow(c, name, value, func() {
		ui.Row(c.Key("assign-" + task)).Gap(space2).AlignItems(ui.Center).Children(func() {
			if canInherit && ref != "" {
				if button(c, "inherit-"+task, "跟随默认", "", secondaryButton).Clicked() {
					a.chooseModel(task, "")
				}
			}
			pick := button(c, "pick-"+task, "选择", "", secondaryButton).Label("选择" + name + "的模型")
			if pick.Clicked() {
				pv.pickTask, pv.pickQuery = task, ""
				pv.pickList = &ui.ListState{}
			}
		})
	})
}

// refLabel names a provider model or the built-in translation option.
func (a *app) refLabel(ref string) string {
	if ref == offlineTranslationRef {
		return offlineTranslationName + " · " + a.offlineAssignmentStatus()
	}
	id, model, ok := providers.SplitRef(ref)
	if !ok {
		return ref
	}
	if _, found := a.prov.settings.Find(id); !found {
		return ref + "（服务商已删除）"
	}
	return a.providerName(id) + " / " + model
}

// assignPicker lists every model of every provider for the chosen task.
func (a *app) assignPicker(c *ui.Context) {
	pv := &a.prov
	models := pv.settings.AllModels(pv.pickQuery)
	settingsSectionWith(c, "选择模型", func() {
		if button(c, "close-picker", "取消", "", secondaryButton).Clicked() {
			pv.pickTask = ""
		}
	}, func() {
		settingsItem(c, func() {
			ui.TextInput(c.Key("pick-query"), &pv.pickQuery).Placeholder("搜索 服务商/模型").Label("搜索全部模型").FillWidth().Height(heightControl).FontSize(fontSmall)
		})
		query := strings.TrimSpace(pv.pickQuery)
		showOffline := pv.pickTask == providers.TaskTranslate && a.offlineRuntime() &&
			strings.Contains(offlineTranslationName, query)
		if showOffline {
			settingsRaw(c, func() {
				settingsRowButton(c.Key("pick-offline-translation"), "选用"+offlineTranslationName, a.prefersOfflineTranslation(), true, func() {
					ui.Text(c, offlineTranslationName).Grow(1).FontSize(fontBody)
					caption(c, a.offlineAssignmentStatus())
				}).OnClick(func() {
					a.chooseModel(providers.TaskTranslate, offlineTranslationRef)
					pv.pickTask = ""
				})
			})
		}
		if len(models) == 0 {
			if !showOffline {
				settingsNote(c, "还没有可选的模型。")
			}
			return
		}
		if pv.pickList == nil {
			pv.pickList = &ui.ListState{}
		}
		pv.pickList.Key = func(i int) any { return models[i].Ref() }
		current := pv.settings.Default
		if pv.pickTask != taskDefault {
			current = pv.settings.Tasks[pv.pickTask]
		}
		settingsRaw(c, func() {
			staggeredRows(c, "pick-list", pv.pickList, len(models), 0, func(i int) {
				m := models[i]
				settingsRowButton(c, "选用 "+m.Ref(), m.Ref() == current, i == 0, func() {
					ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
						ui.Text(c, m.Model).Grow(1).FontSize(fontBody).Font("monospace").SingleLine()
						caption(c, m.Provider.Name)
					})
				}).OnClick(func() {
					a.chooseModel(pv.pickTask, m.Ref())
					pv.pickTask = ""
				})
			}).FillWidth().Height(min(float32(len(models))*modelRowHeight, 264))
		})
	})
}

// usagePanel totals what each model was asked to do.
func (a *app) usagePanel(c *ui.Context) {
	pv := &a.prov
	periods := []struct {
		days int
		name string
	}{{7, "近 7 天"}, {30, "近 30 天"}, {0, "全部"}}
	selected := 0
	names := make([]string, len(periods))
	for i, p := range periods {
		names[i] = p.name
		if p.days == pv.usageDays {
			selected = i
		}
	}
	settingsSectionWith(c, "用量", func() {
		if i := segmented(c, "usage-period", names, selected); i >= 0 {
			pv.usageDays = periods[i].days
			a.reloadUsage()
		}
	}, func() {
		if len(pv.usage) == 0 {
			settingsNote(c, "还没有调用。")
			return
		}
		var calls, in, out int
		for _, u := range pv.usage {
			calls += u.Calls
			in += u.PromptTokens
			out += u.Completion
		}
		settingsItem(c, func() { usageLine(c, "合计", calls, in, out, true) })
		for _, u := range pv.usage {
			settingsItem(c, func() {
				usageLine(c, a.providerName(u.Provider)+" / "+u.Model, u.Calls, u.PromptTokens, u.Completion, false)
			})
		}
		settingsItem(c, func() {
			ui.Row(c).Children(func() {
				if button(c, "clear-usage", "清除用量统计", "", secondaryButton).Clicked() {
					if err := a.store.ClearUsage(); err != nil {
						a.reportError(err.Error())
						return
					}
					a.reloadUsage()
				}
			})
		})
	})
}

func usageLine(c *ui.Context, name string, calls, in, out int, bold bool) {
	tokens := "—"
	if in+out > 0 {
		tokens = fmt.Sprintf("%s 输入 / %s 输出", compact(in), compact(out))
	}
	ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
		t := ui.Text(c, name).Grow(1).FontSize(fontSmall).SingleLine()
		if bold {
			t.Bold()
		}
		ui.Text(c, fmt.Sprintf("%d 次", calls)).Width(56).FontSize(fontSmall).TextAlign(ui.End)
		ui.Text(c, tokens).Width(150).FontSize(fontSmall).TextColor(muted).TextAlign(ui.End)
	})
}

// compact abbreviates a count: 1234 becomes 1.2k.
func compact(n int) string {
	if n >= 1000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprint(n)
}
