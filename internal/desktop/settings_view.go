package desktop

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const appVersion = "0.8.3"

// settingsPage 渲染设置：左侧是二级页面导航，右侧是当前页面的表单。
func (a *app) settingsPage(c *ui.Context) {
	ui.Row(c).Grow(1).FillWidth().Gap(space5).AlignItems(ui.Start).Children(func() {
		a.settingsNav(c)
		ui.Scroll(c.Key("settings-scroll")).Grow(1).FillHeight().Children(func() {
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
						settingRow(c, "播放 / 暂停", "在播放页使用，输入文字时保留空格输入。", func() {
							caption(c, "空格键").Padding(space1, space2).Background(well).Radius(radiusControl)
						})
						if shadowSupported {
							settingRow(c, "专注跟读", "空格播放或暂停原音。R 开始跟读或停止录音，S 回放录音。", func() {})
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
		settingRow(c, "本地内容", fmt.Sprintf("%02d 份。本地文件以引用保存，不会复制原文件；移动或替换后请重新添加。", len(a.items)), func() {})
		if a.dataDir != "" {
			a.dataDirSetting(c)
			settingRow(c, "报错日志", "本地记录报错时间、应用版本和设备信息。", func() {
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
		settingsNote(c, "基于 MyGo 的英语内容学习桌面应用：本地内容、点词查词、听写练习与口语跟读。")
	})
	a.appUpdateSettings(c)
}

func (a *app) clearAICache() {
	if err := a.store.ClearAIResults(); err != nil {
		a.reportError(err.Error())
		return
	}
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
	if a.rainbowUnlocked() && settingCheck(c, "rainbow-theme", "彩虹主题", "达到 64 级获得的奖励。关闭后界面恢复为黑白灰，随时可以再打开。", &a.prefs.RainbowTheme) {
		a.savePreferences()
	}
}

// aiCacheSettings is the AI page's last section: the results generated so far.
func (a *app) aiCacheSettings(c *ui.Context) {
	settingsSection(c, "AI 生成缓存", func() {
		settingRow(c, "清除缓存", "清除后，已生成的词义说明、节目摘要和批量翻译结果需要重新生成。学习进度、收藏、听写记录、已保存的译文及语法分析会保留。", func() {
			if button(c, "clear-ai-cache", "清除 AI 生成缓存", "", secondaryButton).Clicked() {
				a.clearAICache()
			}
		})
	})
}
