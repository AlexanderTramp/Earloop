package desktop

import (
	"errors"
	"fmt"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// settingsPage 渲染设置：高活力主题下采用 01C · 08 左侧悬浮分类卡 + 右侧卡片表单双栏布局；
// 经典主题保持顶部二级分类标签 + 居中表单列。
func (a *app) settingsPage(c *ui.Context) {
	key := "settings-scroll-" + fmt.Sprint(a.settingsTab)
	if a.settingsTab == settingsAI && a.prov.pickTask != "" {
		key += "-picker"
	}
	body := func() {
		switch a.settingsTab {
		case settingsLearn:
			a.learnSettings(c)
		case settingsAppearance:
			settingsSection(c, "外观", func() {
				a.appearanceSetting(c)
				a.rainbowSetting(c)
			})
			a.colorThemeSetting(c)
		case settingsTools:
			a.toolSettings(c)
		case settingsUpdate:
			a.updateSettings(c)
		case settingsData:
			a.dataSettings(c)
		case settingsShortcuts:
			settingsSection(c, "快捷键", func() {
				for _, action := range playbackActions {
					a.shortcutSetting(c, action)
				}
				if shadowSupported {
					shortcutRow(c, "口语跟读：开始 / 停止录音", "R", "mic")
					shortcutRow(c, "口语跟读：回放录音", "S", "volume")
				}
				settingRow(c, "恢复默认", "", func() {
					if button(c, "shortcut-reset", "恢复默认快捷键", "", secondaryButton).Disabled(len(a.prefs.Shortcuts) == 0).Clicked() {
						a.resetShortcuts()
					}
				})
			})
		case settingsAbout:
			a.aboutSettings(c)
		default:
			if a.prov.pickTask != "" && a.prov.tab == aiTabModels {
				a.assignPicker(c)
			} else {
				a.aiSettings(c)
				a.aiCacheSettings(c)
			}
		}
	}
	if vibrantOn {
		ui.Row(c.Key("vibrant-settings-shell")).Grow(1).FillWidth().Justify(ui.Center).Children(func() {
			ui.Row(c).FillWidth().MaxWidth(1140).FillHeight().Gap(24).AlignItems(ui.Stretch).Children(func() {
				// Left floating category rail (matching Figma 01C · 08)
				nav := ui.Column(c.Key("settings-tabs")).Width(224).Shrink(0).FillHeight().
					Padding(18, 12).Gap(6).Radius(24).Role(ui.RoleTabList)
				softCard(nav)
				tabHandles := ui.Local(nav, "handles", func() []ui.Handle { return make([]ui.Handle, len(settingsTabs)) })
				nav.Children(func() {
					ui.Text(c, "系统设置").FontSize(16).Bold().Padding(4, 12, 8, 12).SingleLine()
					for i, item := range settingsTabs {
						on := item.value == a.settingsTab
						tb := ui.ButtonBase(c.Key("settings-tab-"+fmt.Sprint(item.value))).
							Role(ui.RoleTab).Label(item.name).AccessSelected(on).Bind(&(*tabHandles)[i]).
							FillWidth().Height(40).Padding(0, 14).Radius(12).Justify(ui.Start).Transition(colorTransition)
						if on {
							tb.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF"))
						} else {
							tb.TextColor(ink)
							if tb.Hovered() {
								tb.Background(well)
							}
						}
						idx := i
						tb.HandleInput(func(ev ui.InputEvent) bool {
							if ev.Kind != ui.InputKeyDown {
								return false
							}
							var next int
							switch ev.Key {
							case ui.KeyLeft, ui.KeyUp:
								next = (idx - 1 + len(settingsTabs)) % len(settingsTabs)
							case ui.KeyRight, ui.KeyDown:
								next = (idx + 1) % len(settingsTabs)
							default:
								return false
							}
							a.openSettings(settingsTabs[next].value)
							(*tabHandles)[next].Focus(c)
							return true
						})
						if tb.Children(func() {
							ui.Text(c, item.name).FontSize(13).Bold().SingleLine()
						}).Clicked() {
							a.openSettings(item.value)
						}
					}
				})
				// Right scrollable settings cards
				ui.Scroll(c.Key(key)).Grow(1).MinWidth(0).FillHeight().Children(func() {
					ui.Column(c).FillWidth().MaxWidth(formContentWidth).Gap(space5).Padding(space1, 0, space5, 0).Children(body)
				})
			})
		})
		return
	}
	ui.Row(c).FillWidth().Shrink(0).Justify(ui.Center).Children(func() {
		ui.Column(c.Key("settings-header")).Width(formContentWidth).Gap(space5).Padding(space2, 0, space3, 0).Children(func() {
			formTitle(c, "设置")
			a.settingsNav(c)
		})
	})
	formScroll(c, key, body)
}

func (a *app) dataSettings(c *ui.Context) {
	settingsSection(c, "本地数据", func() {
		settingRow(c, "本地内容", fmt.Sprintf("%02d 份", len(a.items)), func() {})
		if a.dataDir != "" {
			a.dataDirSetting(c)
			settingRow(c, "报错日志", "", func() {
				if button(c, "show-error-log", "找到日志文件", "folder", secondaryButton).Clicked() {
					path := errorLogPath(a.dataDir)
					if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
						a.notice = "还没有报错日志。"
					} else if err != nil {
						a.reportError("无法读取报错日志：" + err.Error())
					} else if a.win != nil {
						mygo.Shell.ShowItemInFolder(path)
					}
				}
			})
		}
		settingRow(c, "问题诊断", "", func() {
			if button(c, "open-diagnosis", "打开问题诊断", "info", secondaryButton).Clicked() {
				a.openDiagnosis("", "")
			}
		})
	})
	a.resetSettings(c)
}

func (a *app) aboutSettings(c *ui.Context) {
	settingsSection(c, "版本", func() {
		settingRow(c, "应用版本", "", func() { ui.Text(c, appVersion()).Font("monospace").FontSize(fontSmall) })
		settingRow(c, "MyGo", "", func() { ui.Text(c, mygoVersion()).Font("monospace").FontSize(fontSmall) })
	})
	dictionarySources(c)
	a.appUpdateSettings(c)
}

// dictionarySources credits the data behind the word card: CC BY-SA 4.0 asks
// for the attribution, and the licence of the adapted data is named with it.
func dictionarySources(c *ui.Context) {
	sources := []struct{ id, name, status, url string }{
		{"open-learner-dict", "释义、等级和例句", "open-learner-dict · CC BY-SA 4.0", "https://github.com/greypapl/open-learner-dict"},
		{"ecdict", "词条、词形和考试词表", "ECDICT · MIT", "https://github.com/skywind3000/ECDICT"},
	}
	settingsSection(c, "词典数据", func() {
		for _, s := range sources {
			settingRow(c, s.name, s.status, func() {
				if button(c, "dict-source-"+s.id, "查看来源", "", secondaryButton).Label("查看来源：" + s.status).Clicked() {
					c.OpenURLThen(s.url, func(error) {})
				}
			})
		}
	})
}

func (a *app) clearAICache() {
	if err := a.store.ClearAIResults(); err != nil {
		a.reportError(err.Error())
		return
	}
	a.overview = overviewState{}
	a.notice = "AI 缓存已清除。学习进度、收藏、听写记录和已保存的语法分析已保留。"
}

// rainbowSetting offers the prize theme of the Golden Loop once it is won.
func (a *app) rainbowSetting(c *ui.Context) {
	if a.rainbowUnlocked() && settingCheck(c, "rainbow-theme", "彩虹主题", &a.prefs.RainbowTheme) {
		a.savePreferences()
	}
}

// aiCacheSettings is the AI page's last section: the results generated so far.
func (a *app) aiCacheSettings(c *ui.Context) {
	settingsSection(c, "AI 生成缓存", func() {
		settingRow(c, "清除缓存", "", func() {
			if button(c, "clear-ai-cache", "清除 AI 生成缓存", "", secondaryButton).Clicked() {
				a.clearAICache()
			}
		})
	})
}

// shortcutRow is one fixed shortcut of the shortcuts page: the icon of
// what it does, its name, and its key.
func shortcutRow(c *ui.Context, action, key, iconName string) {
	settingsItem(c, func() {
		ui.Row(c).FillWidth().Gap(space4).AlignItems(ui.Center).Children(func() {
			shortcutLabel(c, action, iconName)
			caption(c, key).Padding(space1, space2).Background(well).Radius(radiusControl)
		})
	})
}

// shortcutLabel is the left of a shortcut row: the icon of the button the
// shortcut presses, then its name, so a row is found by the button it
// belongs to.
func shortcutLabel(c *ui.Context, name, iconName string) {
	ui.Row(c).Grow(1).Gap(space3).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icons[iconName]).Size(18, 18).TextColor(muted).Shrink(0)
		settingLabel(c, name, "")
	})
}

// shortcutSetting is one playback shortcut that the learner can change:
// its button shows the combo, and while it waits for a key it says so.
// Pressing a key then stores it, Escape cancels, and Delete takes the
// shortcut away; a combo another action already uses is refused.
func (a *app) shortcutSetting(c *ui.Context, action playbackAction) {
	settingsItem(c, func() {
		ui.Row(c).FillWidth().Gap(space4).AlignItems(ui.Center).Children(func() {
			shortcutLabel(c, action.name, action.icon)
			a.shortcutCaptureButton(c, action)
		})
	})
}

// shortcutCaptureButton is the right of a changeable shortcut row: it
// shows the combo and takes the next key pressed while it waits.
func (a *app) shortcutCaptureButton(c *ui.Context, action playbackAction) {
	label := "未设置"
	if combo, ok := a.comboFor(action.id); ok {
		label = comboText(combo)
	}
	capturing := a.capturing == action.id
	if capturing {
		label = "请按键…"
	}
	b := button(c, "shortcut-"+action.id, label, "", secondaryButton).Label("修改快捷键 " + action.name)
	b.HandleInput(func(ev ui.InputEvent) bool {
		if a.capturing != action.id || ev.Kind != ui.InputKeyDown {
			return false
		}
		switch ev.Key {
		case ui.KeyEscape:
			a.capturing = ""
		case ui.KeyTab:
			a.capturing = ""
			return false
		case ui.KeyDelete, ui.KeyBackspace:
			a.assignShortcut(action.id, keyCombo{}, true)
			a.capturing = ""
		case ui.KeyUnknown:
			// A modifier on its own: keep waiting for the key.
		default:
			if _, ok := shortcutKeyNames[ev.Key]; !ok || ev.Repeat {
				return true
			}
			if conflict := a.assignShortcut(action.id, keyCombo{mods: ev.Mods, key: ev.Key}, false); conflict != "" {
				a.notice = "该快捷键已用于「" + conflict + "」"
			}
			a.capturing = ""
		}
		return true
	})
	if b.Clicked() {
		a.capturing = action.id
	}
}
