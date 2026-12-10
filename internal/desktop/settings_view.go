package desktop

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const appVersion = "1.1.0"

// settingsPage 渲染设置：顶部是二级页面的分类标签，其下是当前页面的表单。
func (a *app) settingsPage(c *ui.Context) {
	ui.Column(c).Grow(1).FillWidth().Gap(space4).Children(func() {
		a.settingsNav(c)
		ui.Scroll(c.Key("settings-scroll")).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().MaxWidth(settingsContentWidth).Gap(space5).Padding(space2, space3, space5, 0).Children(func() {
				switch a.settingsTab {
				case settingsLearn:
					a.learnSettings(c)
				case settingsAppearance:
					settingsSection(c, "外观", func() {
						a.appearanceSetting(c)
						a.colorThemeSetting(c)
						a.rainbowSetting(c)
					})
				case settingsTools:
					a.toolSettings(c)
				case settingsUpdate:
					a.updateSettings(c)
				case settingsData:
					a.dataSettings(c)
				case settingsShortcuts:
					settingsSection(c, "快捷键", func() {
						shortcutRow(c, "播放 / 暂停", "空格键")
						if shadowSupported {
							shortcutRow(c, "口语跟读：开始 / 停止录音", "R")
							shortcutRow(c, "口语跟读：回放录音", "S")
						}
					})
				case settingsAbout:
					a.aboutSettings(c)
				default:
					a.aiSettings(c)
					a.aiCacheSettings(c)
				}
			})
		})
	})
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
	})
	a.resetSettings(c)
}

func (a *app) aboutSettings(c *ui.Context) {
	settingsSection(c, "版本", func() {
		settingRow(c, "应用版本", "", func() { ui.Text(c, appVersion).Font("monospace").FontSize(fontSmall) })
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

// settingsCard 渲染设置页中的一组相关内容。
func settingsCard(c *ui.Context, body func()) {
	panel(c).FillWidth().Children(body)
}

func mygoVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/egoist/mygo" {
				return dep.Version
			}
		}
	}
	return "未知"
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

// shortcutRow is one shortcut of the shortcuts page: what it does, and its key.
func shortcutRow(c *ui.Context, action, key string) {
	settingRow(c, action, "", func() {
		caption(c, key).Padding(space1, space2).Background(well).Radius(radiusControl)
	})
}
