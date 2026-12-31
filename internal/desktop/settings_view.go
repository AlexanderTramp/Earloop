package desktop

import (
	"errors"
	"fmt"
	"os"
	"sync"

	"earloop/assets"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const qqGroupNumber = "795249199"

var (
	qqGroupQROnce sync.Once
	qqGroupQRBmp  *ui.Bitmap
)

func qqGroupQR() *ui.Bitmap {
	qqGroupQROnce.Do(func() {
		if bmp, err := ui.DecodeBitmapScaled(assets.QQGroupQR, 560); err == nil {
			qqGroupQRBmp = bmp
		}
	})
	return qqGroupQRBmp
}

// Keep the horizontal category strip fixed while the form scrolls.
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
		case settingsSources:
			a.sourceSettings(c)
		case settingsData:
			a.dataSettings(c)
		case settingsShortcuts:
			a.shortcutKeyboardSection(c)
			settingsSection(c, "快捷键", func() {
				for _, action := range playbackActions {
					a.shortcutSetting(c, action)
				}
				if shadowSupported {
					shortcutRow(c, "口语跟读：开始 / 停止录音", "R", "mic")
					shortcutRow(c, "口语跟读：回放录音", "T", "volume")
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
			} else if a.prov.tab == aiTabProviders && a.prov.editing != "" {
				a.providerEditor(c)
			} else {
				a.aiSettings(c)
			}
		}
	}
	if vibrantOn {
		top, bottom := float32(0), space5
		if a.floatingChrome() {
			top = floatingNavClear(c)
			bottom += floatingPlayerClear()
		}
		headerRow := ui.Row(c).FillWidth().Shrink(0).Justify(ui.Center).Padding(top, 0, 0, 0)
		scrollState := ui.Local(headerRow, key, func() ui.ScrollState { return ui.ScrollState{} })
		scrollLift := scrollState.Y / 36
		if scrollLift < 0 {
			scrollLift = 0
		} else if scrollLift > 1 {
			scrollLift = 1
		}
		scrollProgress := float32(0)
		if scrollState.MaxY > 8 {
			scrollProgress = scrollState.Y / scrollState.MaxY
			if scrollProgress < 0 {
				scrollProgress = 0
			} else if scrollProgress > 1 {
				scrollProgress = 1
			}
		}
		headerRow.Children(func() {
			ui.Column(c.Key("settings-header")).FillWidth().MaxWidth(1120).MinWidth(0).Gap(space2).Children(func() {
				a.settingsNavWithLift(c, scrollLift)
				if scrollState.MaxY > 8 {
					ui.Box(c.Key("settings-scroll-progress")).FillWidth().Height(2).Radius(1).Draw(func(p *ui.Painter, r ui.Rect) {
						track := vibrantBorder()
						if appDark {
							track = withAlpha(ui.Hex("#FFFFFF"), .10)
						}
						p.Fill(r, withAlpha(track, 0.7), 1)
						if scrollProgress > 0 {
							fill := ui.Rect{X: r.X, Y: r.Y, W: max(4, r.W*scrollProgress), H: r.H}
							p.FillGradient(fill, vibrantPrimaryGrad(90), 1)
						}
					})
				}
			})
		})
		ui.Scroll(c.Key(key)).TrackScroll(scrollState).ScrollbarInsets(6, 4, 6, 4).Grow(1).FillWidth().Children(func() {
			ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
				ui.Column(c).FillWidth().MaxWidth(1120).MinWidth(0).Gap(space5).Padding(6, 0, bottom, 0).Children(body)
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
	a.aiCacheSettings(c)
	a.componentSettings(c)
	a.resetSettings(c)
}

func (a *app) aboutSettings(c *ui.Context) {
	settingsSection(c, "版本", func() {
		settingRow(c, "应用版本", "", func() { ui.Text(c, appVersion()).Font("monospace").FontSize(fontSmall) })
		settingRow(c, "MyGo", "", func() { ui.Text(c, mygoVersion()).Font("monospace").FontSize(fontSmall) })
	})
	a.appUpdateSettings(c)
	a.communitySettings(c)
	dictionarySources(c)
	a.qqGroupDialog(c)
}

func (a *app) communitySettings(c *ui.Context) {
	settingsSection(c, "交流与反馈", func() {
		settingRow(c, "QQ 交流群", qqGroupNumber, func() {
			ui.Row(c).Gap(space3).Children(func() {
				if button(c, "copy-qq-group", "复制群号", "", secondaryButton).Clicked() {
					c.WriteClipboard(qqGroupNumber)
					a.notice = "已复制 QQ 群号：" + qqGroupNumber
				}
				if button(c, "open-qq-group", "查看二维码", "", secondaryButton).Clicked() {
					a.qqGroupOpen = true
				}
			})
		})
		settingRow(c, "GitHub Issues", "", func() {
			if button(c, "open-github-issues", "反馈问题", "", secondaryButton).Clicked() {
				c.OpenURLThen("https://github.com/AlexanderTramp/Earloop/issues", func(error) {})
			}
		})
	})
}

func (a *app) qqGroupDialog(c *ui.Context) {
	appDialog(c, &a.qqGroupOpen, func() {
		ui.Column(c).Gap(space4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Earloop QQ 交流群").FontSize(fontTitle).Bold()
			if bmp := qqGroupQR(); bmp != nil {
				ui.Image(c, bmp).Size(220, 332).Fit(ui.Contain).Radius(16)
			}
			ui.Text(c, "群号："+qqGroupNumber).Font("monospace").FontSize(fontBody).TextColor(muted)
			ui.Row(c).Gap(space3).Children(func() {
				if button(c, "qq-dialog-copy", "复制群号", "", primaryButton).Clicked() {
					c.WriteClipboard(qqGroupNumber)
					a.notice = "已复制 QQ 群号：" + qqGroupNumber
				}
				if button(c, "qq-dialog-close", "关闭", "", secondaryButton).Clicked() {
					a.qqGroupOpen = false
				}
			})
		})
	})
}

// dictionarySources credits the data behind the word card: CC BY-SA 4.0 asks
// for the attribution, and the licence of the adapted data is named with it.
func dictionarySources(c *ui.Context) {
	sources := []struct{ id, name, status, url string }{
		{"open-learner-dict", "释义、等级和例句", "open-learner-dict · CC BY-SA 4.0", "https://github.com/greypapl/open-learner-dict"},
		{"ecdict", "词条、词形和考试词表", "ECDICT · MIT", "https://github.com/skywind3000/ECDICT"},
		{"cmudict", "英语音素与读音词典", "CMUdict · BSD-2-Clause", "https://github.com/cmusphinx/cmudict"},
		{"charsiu", "离线音素对齐模型", "Charsiu · MIT", "https://github.com/lingjzhu/charsiu"},
		{"tonemirror", "语调曲线与重音对比算法", "ToneMirror · MIT", "https://github.com/anthonymerx/tonemirror"},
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
		if a.capturing != action.id {
			return false
		}
		return a.handleShortcutCaptureInput(action.id, ev)
	})
	if b.Clicked() {
		a.capturing = action.id
	}
}

// handleShortcutCaptureInput consumes a key press while the settings page is
// waiting for a new combo for actionID. Shared by the list row button and the
// 60% keyboard keycaps.
func (a *app) handleShortcutCaptureInput(actionID string, ev ui.InputEvent) bool {
	if ev.Kind != ui.InputKeyDown {
		return false
	}
	switch ev.Key {
	case ui.KeyEscape:
		a.capturing = ""
	case ui.KeyTab:
		a.capturing = ""
		return false
	case ui.KeyDelete, ui.KeyBackspace:
		a.assignShortcut(actionID, keyCombo{}, true)
		a.capturing = ""
	case ui.KeyUnknown:
		// A modifier on its own: keep waiting for the key.
	default:
		if _, ok := shortcutKeyNames[ev.Key]; !ok || ev.Repeat {
			return true
		}
		if conflict := a.assignShortcut(actionID, keyCombo{mods: ev.Mods, key: ev.Key}, false); conflict != "" {
			a.notice = "该快捷键已用于「" + conflict + "」"
		}
		a.capturing = ""
	}
	return true
}
