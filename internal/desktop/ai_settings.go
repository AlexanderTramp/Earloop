package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/providers"
	"github.com/egoist/mygo/ui"
)

// aiSettings is the AI 与模型 page: cloud providers, task model assignment,
// local on-device models, and token usage.
func (a *app) aiSettings(c *ui.Context) {
	if i := segmented(c, "ai-tab", []string{"服务商", "模型分配", "本机模型", "用量"}, a.prov.tab); i >= 0 {
		a.prov.tab = i
		a.prov.pickTask = ""
		if i == aiTabUsage {
			a.reloadUsage()
		}
	}
	switch a.prov.tab {
	case aiTabModels:
		a.modelAssignment(c)
	case aiTabLocal:
		a.localModelSettings(c)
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

// providerEditor edits one service inside a single unified card.
//
// First-time setup shows only what is needed to connect (for presets, just the
// API Key and one primary "保存并连接" button; custom addresses show name and
// URL too). Once configured, the card itself holds no cluttered button stacks:
// the header offers 测试连接 and a single 更多 menu (修改配置 / 刷新模型 /
// 手动添加模型 / 删除服务商), while the card focuses purely on status and
// picking the default model.
func (a *app) providerEditor(c *ui.Context) {
	pv := &a.prov
	id := pv.draft.ID
	working := pv.working(id)
	preset, isPreset := providers.PresetByID(pv.draft.PresetID)
	needsSetup := a.providerNeedsSetup(pv.draft, preset)
	heading := strings.TrimSpace(pv.draft.Name)
	if heading == "" {
		heading = map[bool]string{true: "添加服务商", false: "编辑服务商"}[pv.isNew]
	}

	ui.Column(c).FillWidth().Gap(space3).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			if backButton(c, "close-editor", "返回服务商列表").Clicked() {
				a.closeEditor()
			}
			serviceLogo(c, pv.draft.PresetID, pv.draft.Name, pv.draft.BaseURL, presetLogoSize)
			title(c, heading)
			ui.Box(c).Grow(1)
			if !pv.isNew {
				a.providerHeaderActions(c, id, needsSetup, working)
			}
		})

		cardRad := radiusCard
		if vibrantOn {
			cardRad = 22
		}
		softCard(ui.Column(c).FillWidth().Radius(cardRad).Clip()).Children(func() {
			if needsSetup {
				a.providerSetupBody(c, id, preset, isPreset, working)
				return
			}
			if pv.editingConn {
				a.providerConnectionForm(c, preset, working)
			} else {
				a.providerConnectionSummary(c, id, preset)
			}
			insetDivider(c)
			a.providerModelsBody(c, working)
		})
	})
}

// providerHeaderActions keeps at most two quiet controls in the top-right:
// 测试连接 (once configured) and a 更多 menu holding secondary management
// actions. When deleting, it switches in place to a two-step confirmation.
func (a *app) providerHeaderActions(c *ui.Context, id string, needsSetup, working bool) {
	pv := &a.prov
	if pv.confirmDelete {
		if button(c, "cancel-delete", "取消", "", secondaryButton).Clicked() {
			pv.confirmDelete = false
		}
		if button(c, "confirm-delete", "确认删除并清除密钥", "", secondaryButton).Clicked() {
			a.deleteProvider(id)
		}
		return
	}
	if !needsSetup {
		if a.answerButton(c, "test-provider", "测试连接", "spark", secondaryButton, "测试中…", pv.busy[id] != "").Disabled(working).Clicked() {
			a.testProvider()
		}
	}
	var more ui.Element
	if vibrantOn {
		more = vibrantIconPill(c, "provider-more", "更多服务商操作", "更多操作", "more", heightControl)
	} else {
		more = iconAction(c, "provider-more", "更多服务商操作", "more").Tooltip("更多操作")
	}
	more.PopoverMenuButton(func(m *ui.Menu) {
		if !needsSetup {
			if m.Item("修改配置").Disabled(working).Chosen() {
				pv.editingConn = true
			}
			if m.Item("刷新模型").Disabled(working).Chosen() {
				a.fetchModels()
			}
			if m.Item("手动添加模型").Disabled(working).Chosen() {
				pv.addingModel = true
				pv.modelInputHandle.Focus(c)
			}
			m.Separator()
		}
		if m.Item("删除服务商").Danger().Chosen() {
			pv.confirmDelete = true
		}
	})
}

// providerSetupBody is the guided first-time setup view: paste API Key (or
// verify local address) and connect in a single click.
func (a *app) providerSetupBody(c *ui.Context, id string, preset providers.Preset, isPreset, working bool) {
	pv := &a.prov
	ui.Column(c).FillWidth().Padding(space5, space4).Gap(space4).Children(func() {
		if !isPreset || preset.Local || pv.showAdvanced {
			a.providerNameURLRow(c, a.testProvider)
		}
		if !preset.Local {
			a.providerKeyField(c, preset, a.testProvider)
		}
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			if isPreset && !preset.Local {
				toggleLabel := "修改名称与地址"
				if pv.showAdvanced {
					toggleLabel = "收起名称与地址"
				} else if host := hostOf(pv.draft.BaseURL); host != "" {
					toggleLabel = "修改名称与地址 · " + host
				}
				if button(c, "toggle-advanced", toggleLabel, "", groupedButton).Clicked() {
					pv.showAdvanced = !pv.showAdvanced
				}
			}
			ui.Box(c).Grow(1)
			cta := "保存并连接"
			if preset.Local {
				cta = "连接并获取模型"
			}
			if a.answerButton(c, "connect-provider", cta, "spark", primaryButton, "连接中…", pv.busy[id] != "").Disabled(working).Clicked() {
				a.testProvider()
			}
		})
	})
}

// providerConnectionSummary is the calm one-line connection bar shown once a
// provider is already configured, with zero extra buttons competing for attention.
func (a *app) providerConnectionSummary(c *ui.Context, id string, preset providers.Preset) {
	pv := &a.prov
	host := hostOf(pv.draft.BaseURL)
	status := pv.status[id]

	ui.Row(c).FillWidth().Padding(space3, space4).Gap(space2).AlignItems(ui.Center).Children(func() {
		switch {
		case strings.HasPrefix(status, "连接正常"):
			ui.Icon(c, icons["check-circle"]).Size(15, 15).TextColor(good).Shrink(0)
			ui.Text(c, status).FontSize(fontSmall).Bold().TextColor(good).SingleLine()
			if host != "" {
				ui.Text(c, "· "+host).FontSize(fontSmall).TextColor(muted).SingleLine()
			}
		case status != "":
			ui.Text(c, status).FontSize(fontSmall).TextColor(bad).SingleLine()
		case a.hasStoredKey(pv.draft):
			ui.Icon(c, icons["check-circle"]).Size(15, 15).TextColor(good).Shrink(0)
			ui.Text(c, "已保存 API Key").FontSize(fontSmall).TextColor(ink).SingleLine()
			if host != "" {
				ui.Text(c, "· "+host).FontSize(fontSmall).TextColor(muted).SingleLine()
			}
		case preset.Local:
			ui.Text(c, "本地服务 · "+host).FontSize(fontSmall).TextColor(muted).SingleLine()
		default:
			ui.Text(c, host).FontSize(fontSmall).TextColor(muted).SingleLine()
		}
	})
}

// providerConnectionForm expands inline when the user chooses 修改配置 from the
// header menu on an existing provider.
func (a *app) providerConnectionForm(c *ui.Context, preset providers.Preset, working bool) {
	ui.Column(c).FillWidth().Padding(space4).Gap(space3).Children(func() {
		a.providerNameURLRow(c, a.saveProviderAndClose)
		a.providerKeyField(c, preset, a.saveProviderAndClose)
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Padding(space1, 0, 0, 0).Children(func() {
			ui.Box(c).Grow(1)
			if button(c, "cancel-connection", "取消", "", secondaryButton).Disabled(working).Clicked() {
				a.cancelConnectionEdit()
			}
			if button(c, "save-provider", "保存", "check", primaryButton).Disabled(working).Clicked() {
				a.saveProviderAndClose()
			}
		})
	})
}

func (a *app) providerNameURLRow(c *ui.Context, onSubmit func()) {
	pv := &a.prov
	ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.End).Children(func() {
		ui.Column(c).Width(240).Gap(space1).Children(func() {
			ui.Text(c, "名称").FontSize(fontSmall).TextColor(muted)
			ui.TextInput(c.Key("provider-name"), &pv.draft.Name).Placeholder("例如 DeepSeek").Label("服务商名称").FillWidth().Height(heightControl).OnSubmit(onSubmit)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
			ui.Text(c, "服务地址").FontSize(fontSmall).TextColor(muted)
			ui.TextInput(c.Key("provider-url"), &pv.draft.BaseURL).Placeholder("https://api.example.com/v1").Label("服务商地址").FillWidth().Height(heightControl).OnSubmit(onSubmit)
		})
	})
}

func (a *app) providerKeyField(c *ui.Context, preset providers.Preset, onSubmit func()) {
	pv := &a.prov
	placeholder := "粘贴 API Key"
	switch {
	case a.hasStoredKey(pv.draft):
		placeholder = "已保存，留空则保持不变"
	case preset.Local:
		placeholder = "本地服务可留空"
	}
	ui.Column(c).FillWidth().Gap(space1).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "API Key").FontSize(fontSmall).TextColor(muted)
			if a.hasStoredKey(pv.draft) {
				ui.Row(c).Gap(space1).AlignItems(ui.Center).Padding(1, space2).Background(goodSoft).Radius(999).Children(func() {
					ui.Icon(c, icons["check"]).Size(11, 11).TextColor(good)
					ui.Text(c, "已保存").FontSize(fontCaption).Bold().TextColor(good).SingleLine()
				})
			}
			ui.Box(c).Grow(1)
			if preset.KeyURL != "" {
				ui.Link(c.Key("provider-key-link"), "获取 API Key", preset.KeyURL).FontSize(fontCaption).TextColor(accentText()).Underline().Tooltip(preset.KeyURL)
			}
		})
		ui.TextInput(c.Key("provider-key"), &pv.key).Password().Placeholder(placeholder).Label("服务商密钥").FillWidth().Height(heightControl).OnSubmit(onSubmit)
	})
}

// modelSearchThreshold is the minimum number of models before the search field
// appears; short lists stay uncluttered.
const modelSearchThreshold = 5

// providerModelsBody renders the model selection section and on-demand search /
// manual-add controls inside the unified provider card.
func (a *app) providerModelsBody(c *ui.Context, working bool) {
	pv := &a.prov
	p := pv.draft
	if len(p.Models) <= modelSearchThreshold && pv.modelQuery != "" {
		pv.modelQuery = ""
	}
	var shown []string
	q := strings.ToLower(strings.TrimSpace(pv.modelQuery))
	for _, m := range p.Models {
		if q == "" || strings.Contains(strings.ToLower(m), q) {
			shown = append(shown, m)
		}
	}

	defaultProviderID, _, _ := providers.SplitRef(pv.settings.Default)
	fetching := pv.busy[modelsKey(p.ID)] != ""
	ui.Row(c).FillWidth().Padding(space3, space4).Gap(space2).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "默认模型").FontSize(fontBody).Bold()
		ui.Text(c, fmt.Sprint(len(p.Models))).FontSize(fontCaption).Bold().TextColor(muted).Padding(1, space2).Background(well).Radius(999)
		switch {
		case fetching:
			ui.Spinner(c).TextColor(muted)
			ui.Text(c, "获取中…").FontSize(fontCaption).TextColor(muted).SingleLine()
		case pv.settings.Default == "" && len(p.Models) > 0:
			ui.Text(c, "未选择").FontSize(fontCaption).Bold().TextColor(accentText()).Padding(1, space2).Background(accentSoft).Radius(999)
		case pv.settings.Default != "" && defaultProviderID != p.ID:
			ui.Text(c, "当前使用 "+a.refLabel(pv.settings.Default)).FontSize(fontCaption).TextColor(muted).SingleLine()
		}
	})

	if pv.addingModel {
		pv.modelInputHandle.OnShortcut(c, 0, ui.KeyEscape, func() {
			pv.addingModel = false
			pv.modelInput = ""
		})
		ui.Row(c.Key("manual-model-row")).FillWidth().Padding(0, space4, space3, space4).Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c.Key("model-input"), &pv.modelInput).Bind(&pv.modelInputHandle).Grow(1).Height(heightControl).Placeholder("输入模型名，例如 deepseek-chat").Label("手动添加模型").FontSize(fontSmall).OnSubmit(a.addModel)
			if button(c, "add-model", "添加", "check", secondaryButton).Disabled(strings.TrimSpace(pv.modelInput) == "").Clicked() {
				a.addModel()
			}
			if button(c, "cancel-add-model", "取消", "", groupedButton).Clicked() {
				pv.addingModel = false
				pv.modelInput = ""
			}
		})
	}

	if len(p.Models) > modelSearchThreshold {
		ui.Box(c).FillWidth().Padding(0, space4, space3, space4).Children(func() {
			ui.SearchField(c.Key("model-query"), &pv.modelQuery).Placeholder("搜索模型").Label("搜索模型").FillWidth().Height(heightControl).FontSize(fontSmall)
		})
	}

	switch {
	case len(p.Models) == 0:
		ui.Row(c).FillWidth().Padding(space1, space4, space4, space4).Gap(space2).AlignItems(ui.Center).Children(func() {
			note(c, "还没有模型。").Grow(1)
			if !pv.addingModel {
				if button(c, "toggle-add-model", "手动添加", "plus", secondaryButton).Disabled(working).Clicked() {
					pv.addingModel = true
					pv.modelInputHandle.Focus(c)
				}
			}
			if a.answerButton(c, "fetch-models", "获取模型", "download", primaryButton, "获取中…", fetching).Disabled(working).Clicked() {
				a.fetchModels()
			}
		})
	case len(shown) == 0:
		ui.Box(c).FillWidth().Padding(space1, space4, space4, space4).Children(func() {
			note(c, "没有匹配的模型。")
		})
	default:
		a.providerModelList(c, p, shown)
	}
}

// providerModelList draws the provider's selectable model rows inside the card.
// Clicking a row immediately sets it as the default model; right-clicking
// offers removing the model so rows stay calm and button-free.
func (a *app) providerModelList(c *ui.Context, p providers.Provider, models []string) {
	pv := &a.prov
	pv.modelList.Key = func(i int) any { return models[i] }
	rowRad := radiusControl
	if vibrantOn {
		rowRad = 10 // concentric with 22 px card radius and 12 px inset padding
	}
	ui.Box(c).FillWidth().Padding(0, space3, space3, space3).Children(func() {
		staggeredRows(c, "provider-models", pv.modelList, len(models), 0, func(i int) {
			m := models[i]
			selected := providers.Ref(p.ID, m) == pv.settings.Default
			ui.Column(c.Key("model-row-"+m)).FillWidth().Padding(0, 0, space1, 0).Children(func() {
				b := ui.ButtonBase(c.Key("pick-model-"+m)).FillWidth().Label("模型 "+m).Padding(space2+2, space3).Radius(rowRad).Transition(colorTransition)
				hovered := b.Hovered()
				switch {
				case b.Pressed():
					b.Background(pressed)
				case selected:
					b.Background(accentSoft)
				case hovered:
					b.Background(well)
				}
				b.ContextMenu(func(menu *ui.Menu) {
					if menu.Item("移除模型").Danger().Chosen() {
						a.removeModel(m)
					}
				})
				b.Children(func() {
					ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
						if selected {
							ui.Icon(c, icons["check-circle"]).Size(16, 16).TextColor(accentText()).Shrink(0)
						} else {
							ringColor := line
							if hovered {
								ringColor = accentText()
							}
							ui.Box(c).Size(16, 16).Radius(8).Border(1.5, ringColor).Shrink(0)
						}
						name := ui.Text(c, m).Grow(1).FontSize(fontBody).Font("monospace").SingleLine()
						if selected {
							name.Bold()
						}
						if selected {
							ui.Text(c, "当前默认").FontSize(fontCaption).Bold().TextColor(accentText()).Padding(2, space2).Background(surface).Radius(999).Shrink(0)
						} else {
							action := ui.Text(c, "设为默认").FontSize(fontCaption).TextColor(muted).Shrink(0)
							if hovered {
								action.TextColor(accentText()).Bold()
							}
						}
					})
				}).OnClick(func() {
					a.chooseModel(taskDefault, providers.Ref(p.ID, m))
					a.notice = "默认模型：" + m
				})
			})
		}).FillWidth().Height(min(float32(len(models))*(modelRowHeight+space1), 268))
	})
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
