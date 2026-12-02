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
	settingsCard(c, func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			title(c, fmt.Sprintf("服务商  %d", len(pv.settings.Providers)))
			ui.Box(c).Grow(1)
			if button(c, "scan-imports", "从本机导入", "import", secondaryButton).Clicked() {
				a.scanImports()
			}
			if button(c, "add-provider", "添加服务商", "plus", primaryButton).Clicked() {
				pv.adding = !pv.adding
			}
		})
		if len(pv.settings.Providers) == 0 && !pv.adding {
			note(c, "还没有服务商。选一个预设，粘贴 API Key 就能用；本机已有 Codex 或 Claude Code 的配置时，也可以直接导入。")
		}
		if pv.adding {
			a.presetChooser(c)
		}
		for _, p := range pv.settings.Providers {
			a.providerRow(c, p)
		}
	})
	if pv.scanned {
		a.importCandidates(c)
	}
}

func (a *app) presetChooser(c *ui.Context) {
	ui.Column(c).FillWidth().Gap(space2).Padding(space3).Background(canvas).Border(1, line).Radius(radiusControl).Children(func() {
		caption(c, "选择服务商，下一步粘贴 API Key")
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
	})
}

// presetLogoSize is the logo tile of the services in the list to add from.
const presetLogoSize float32 = 28

// providerLogoSize is the logo tile of a configured service.
const providerLogoSize float32 = 36

// presetButton is one service to choose from: its logo and name on an
// outlined button.
func presetButton(c *ui.Context, key, name string, lead func()) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(name).Height(presetLogoSize+space3).Padding(0, space3, 0, space2).Radius(radiusControl).Border(1, line).TextColor(ink)
	if b.Hovered() {
		b.Background(well)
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
	if p.HasKey {
		meta = append(meta, "已保存密钥")
	} else if preset, ok := providers.PresetByID(p.PresetID); !ok || !preset.Local {
		meta = append(meta, "未设置密钥")
	}
	listRow(c, "编辑服务商 "+p.Name, false, func() {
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

// chip is a small outlined label.
func chip(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(fontCaption).Bold().Padding(1, space2).Border(1, line).Radius(space2)
}

func (a *app) importCandidates(c *ui.Context) {
	pv := &a.prov
	settingsCard(c, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			title(c, "本机已有的配置")
			ui.Box(c).Grow(1)
			if button(c, "close-imports", "关闭", "", secondaryButton).Clicked() {
				pv.scanned = false
			}
		})
		if len(pv.imports) == 0 {
			note(c, "没有发现可导入的服务。会读取 Codex、Claude Code 的配置和 OPENAI_API_KEY 环境变量；只支持 OpenAI 兼容的服务，已添加的地址不会重复出现。")
			return
		}
		for i, cand := range pv.imports {
			ui.Row(c.Key(fmt.Sprintf("import-%d", i))).FillWidth().Gap(space3).AlignItems(ui.Center).Padding(space2, 0).Children(func() {
				serviceLogo(c, cand.PresetID, cand.Name, cand.BaseURL, providerLogoSize)
				ui.Column(c).Grow(1).Gap(space1).Children(func() {
					ui.Text(c, cand.Name).FontSize(fontBody).Bold().SingleLine()
					caption(c, fmt.Sprintf("%s · %s · %s", cand.Source, hostOf(cand.BaseURL), cand.MaskedKey()))
				})
				if button(c, fmt.Sprintf("import-%d-add", i), "导入 "+cand.Name, "plus", secondaryButton).Clicked() {
					a.importCandidate(i)
				}
			})
		}
		caption(c, "导入只复制地址和密钥到本应用，不会改动原来的配置文件。")
	})
}

// providerEditor edits one service: connection, key, and its model list.
func (a *app) providerEditor(c *ui.Context) {
	pv := &a.prov
	id := pv.draft.ID
	busy := pv.busy[id]
	preset, _ := providers.PresetByID(pv.draft.PresetID)
	settingsCard(c, func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			if iconAction(c, "close-editor", "返回服务商列表", "back").Clicked() {
				a.closeEditor()
			}
			serviceLogo(c, pv.draft.PresetID, pv.draft.Name, pv.draft.BaseURL, presetLogoSize)
			title(c, map[bool]string{true: "添加服务商", false: "编辑服务商"}[pv.isNew])
		})
		field(c, "名称", func() {
			ui.TextInput(c.Key("provider-name"), &pv.draft.Name).Placeholder("例如 DeepSeek").Label("服务商名称").FillWidth().Height(heightLarge)
		})
		field(c, "服务地址", func() {
			ui.TextInput(c.Key("provider-url"), &pv.draft.BaseURL).Placeholder("https://api.example.com/v1").Label("服务商地址").FillWidth().Height(heightLarge)
		})
		field(c, "API Key", func() {
			placeholder := "粘贴 API Key"
			switch {
			case pv.draft.HasKey:
				placeholder = "已保存，留空则保持不变"
			case preset.Local:
				placeholder = "本地服务可留空"
			}
			ui.TextInput(c.Key("provider-key"), &pv.key).Password().Placeholder(placeholder).Label("服务商密钥").FillWidth().Height(heightLarge)
		})
		if preset.KeyURL != "" {
			ui.RichText(c).FillWidth().FontSize(fontCaption).TextColor(muted).Children(func() {
				ui.Text(c, "在这里创建 Key：")
				ui.Link(c.Key("provider-key-link"), preset.KeyURL, preset.KeyURL).Underline()
			})
		}
		caption(c, "密钥保存在系统钥匙串，不写入数据库。")
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			if button(c, "save-provider", "保存", "check", primaryButton).Disabled(busy != "").Clicked() {
				if a.saveProvider() {
					a.notice = "服务商已保存。"
				}
			}
			if button(c, "test-provider", "测试连接", "spark", secondaryButton).Disabled(busy != "").Clicked() {
				a.testProvider()
			}
			ui.Box(c).Grow(1)
			if !pv.isNew {
				a.deleteButton(c, id)
			}
		})
		if busy != "" {
			ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c)
				note(c, busy)
			})
		} else if s := pv.status[id]; s != "" {
			note(c, s)
		}
	})
	a.modelPicker(c)
}

// field is a labelled input.
func field(c *ui.Context, label string, input func()) {
	ui.Column(c).FillWidth().Gap(space2).Children(func() {
		inputLabel(c, label)
		input()
	})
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
	settingsCard(c, func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			title(c, fmt.Sprintf("模型  %d", len(p.Models)))
			ui.Box(c).Grow(1)
			if button(c, "fetch-models", "获取模型", "download", primaryButton).Disabled(pv.busy[p.ID] != "").Clicked() {
				a.fetchModels()
			}
		})
		if len(p.Models) == 0 {
			note(c, "点击右上方「获取模型」从服务商读取可选模型，也可以在下面手动添加。")
		} else {
			caption(c, "点击模型设为默认")
			ui.TextInput(c.Key("model-query"), &pv.modelQuery).Placeholder("搜索模型").Label("搜索模型").FillWidth().Height(heightControl).FontSize(fontSmall)
			if len(shown) == 0 {
				note(c, "没有匹配的模型。")
			} else {
				a.modelList(c, "provider-models", pv.modelList, shown, func(m string) bool { return providers.Ref(p.ID, m) == pv.settings.Default }, func(m string) {
					a.chooseModel(taskDefault, providers.Ref(p.ID, m))
				})
			}
		}
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c.Key("model-input"), &pv.modelInput).Grow(1).Height(heightControl).Placeholder("手动添加模型名").Label("手动添加模型").FontSize(fontSmall).OnSubmit(a.addModel)
			if button(c, "add-model", "添加", "plus", secondaryButton).Disabled(strings.TrimSpace(pv.modelInput) == "").Clicked() {
				a.addModel()
			}
		})
	})
}

// modelList draws a scrolling list of model names; chosen marks the current one.
func (a *app) modelList(c *ui.Context, key string, state *ui.ListState, models []string, chosen func(string) bool, pick func(string)) {
	state.Key = func(i int) any { return models[i] }
	staggeredRows(c, key, state, len(models), 0, func(i int) {
		m := models[i]
		listRow(c, "模型 "+m, chosen(m), func() {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, m).Grow(1).FontSize(fontBody).Font("monospace").SingleLine()
				if chosen(m) {
					chip(c, "默认")
				}
			})
		}).OnClick(func() { pick(m) })
	}).FillWidth().Height(min(float32(len(models))*44, 220))
}

// modelAssignment shows which model serves the default and each task, and
// opens the picker for one of them.
func (a *app) modelAssignment(c *ui.Context) {
	pv := &a.prov
	settingsCard(c, func() {
		title(c, "模型分配")
		note(c, "没有单独指定的任务使用默认模型。翻译这类量大的任务可以换成更快更便宜的模型。")
		a.assignRow(c, taskDefault, "默认模型", "所有任务的起点", pv.settings.Default, false)
		for _, t := range providers.TaskNames {
			a.assignRow(c, t.ID, t.Name, t.Hint, pv.settings.Tasks[t.ID], true)
		}
	})
	if pv.pickTask != "" {
		a.assignPicker(c)
	}
}

func (a *app) assignRow(c *ui.Context, task, name, hint, ref string, canInherit bool) {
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
	ui.Row(c.Key("assign-"+task)).FillWidth().Gap(space3).AlignItems(ui.Center).Padding(space2, 0).BorderWidth(0, 0, 1, 0).BorderColor(line).Children(func() {
		ui.Column(c).Width(180).Gap(space1).Children(func() {
			ui.Text(c, name).FontSize(fontBody).Bold()
			caption(c, hint)
		})
		ui.Text(c, value).Grow(1).FontSize(fontSmall).Font("monospace").TextColor(muted).MaxLines(2)
		if canInherit && ref != "" {
			if button(c, "inherit-"+task, "跟随默认", "", secondaryButton).Clicked() {
				a.chooseModel(task, "")
			}
		}
		pick := ui.ButtonBase(c.Key("pick-"+task)).Label("选择"+name+"的模型").Height(heightControl).Padding(0, space3).Radius(radiusControl).Border(1, line).TextColor(ink)
		if pick.Hovered() {
			pick.Background(well)
		}
		if pick.Children(func() { ui.Text(c, "选择").FontSize(fontSmall).SingleLine() }).Clicked() {
			pv.pickTask, pv.pickQuery = task, ""
			pv.pickList = &ui.ListState{}
		}
	})
}

// refLabel shows a "provider/model" reference with the provider's name.
func (a *app) refLabel(ref string) string {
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
	settingsCard(c, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			title(c, "选择模型")
			ui.Box(c).Grow(1)
			if button(c, "close-picker", "取消", "", secondaryButton).Clicked() {
				pv.pickTask = ""
			}
		})
		ui.TextInput(c.Key("pick-query"), &pv.pickQuery).Placeholder("搜索 服务商/模型").Label("搜索全部模型").FillWidth().Height(heightControl).FontSize(fontSmall)
		if len(models) == 0 {
			note(c, "还没有可选的模型。先到「服务商」里获取模型，或手动添加。")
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
		staggeredRows(c, "pick-list", pv.pickList, len(models), 0, func(i int) {
			m := models[i]
			listRow(c, "选用 "+m.Ref(), m.Ref() == current, func() {
				ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
					ui.Text(c, m.Model).Grow(1).FontSize(fontBody).Font("monospace").SingleLine()
					caption(c, m.Provider.Name)
				})
			}).OnClick(func() {
				a.chooseModel(pv.pickTask, m.Ref())
				pv.pickTask = ""
			})
		}).FillWidth().Height(min(float32(len(models))*44, 264))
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
	settingsCard(c, func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			title(c, "用量")
			ui.Box(c).Grow(1)
			if i := segmented(c, "usage-period", names, selected); i >= 0 {
				pv.usageDays = periods[i].days
				a.reloadUsage()
			}
		})
		if len(pv.usage) == 0 {
			note(c, "这段时间还没有调用。翻译、讲解或提问之后，这里会按服务商和模型汇总。")
			return
		}
		var calls, in, out int
		for _, u := range pv.usage {
			calls += u.Calls
			in += u.PromptTokens
			out += u.Completion
		}
		usageLine(c, "合计", calls, in, out, true)
		divider(c)
		for _, u := range pv.usage {
			usageLine(c, a.providerName(u.Provider)+" / "+u.Model, u.Calls, u.PromptTokens, u.Completion, false)
		}
		ui.Box(c).Height(space1)
		caption(c, "token 数来自服务商返回，未返回时显示 —。费用取决于各服务商的定价，这里不估算。缓存命中的结果不会再次调用，也不计入。")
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
}

func usageLine(c *ui.Context, name string, calls, in, out int, bold bool) {
	tokens := "—"
	if in+out > 0 {
		tokens = fmt.Sprintf("%s 输入 / %s 输出", compact(in), compact(out))
	}
	ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Padding(space1, 0).Children(func() {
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
