package desktop

import (
	"fmt"

	"earloop/internal/transcribe"
	"github.com/egoist/mygo/ui"
)

// sourceSettings is the 订阅与平台 page: subscription polling cadence and
// platform sign-ins for YouTube, Bilibili, and Douyin.
func (a *app) sourceSettings(c *ui.Context) {
	settingsSection(c, "自动检查订阅", func() {
		names, selected := make([]string, len(updateIntervals)), 0
		for i, option := range updateIntervals {
			names[i] = option.name
			if option.hours == a.prefs.AutoUpdateHours {
				selected = i
			}
		}
		settingRow(c, "检查间隔", "", func() {
			if i := segmented(c, "auto-update", names, selected); i >= 0 {
				a.prefs.AutoUpdateHours = updateIntervals[i].hours
				a.savePreferences()
			}
		})
		settingRow(c, "上次检查", a.lastCheckText(), func() {
			label := "立即检查全部订阅"
			if a.refreshing {
				label = "正在检查…"
			}
			if button(c, "refresh-all", label, "refresh", secondaryButton).Disabled(a.refreshing).Clicked() {
				a.refreshAllShows(true)
			}
		})
	})
	settingsSection(c, "YouTube 登录状态", func() {
		signedIn := a.youtube != nil && a.youtube.signedIn
		status := "尚未登录"
		if signedIn {
			status = "已登录"
		}
		settingRow(c, status, "", func() {
			if signedIn {
				if button(c, "youtube-sign-out", "退出登录", "", secondaryButton).Clicked() {
					a.signOutYouTube()
				}
			} else if button(c, "youtube-sign-in", "在应用内登录 YouTube", "", primaryButton).Clicked() {
				a.openYouTubeSignIn()
			}
		})
		if a.youtubePaused() {
			settingRow(c, "请求暂停", "", func() {
				if button(c, "youtube-retry-now", "提前解除暂停", "refresh", secondaryButton).Clicked() {
					a.allowYouTubeRetry()
				}
			})
		}
		names, selected := make([]string, len(browsers)), 0
		for i, browser := range browsers {
			names[i] = browser.name
			if browser.id == a.prefs.Browser {
				selected = i
			}
		}
		settingBlock(c, "借用浏览器的登录状态", "", func() {
			ui.Row(c).Children(func() {
				if i := segmented(c, "browser", names, selected); i >= 0 {
					a.prefs.Browser = browsers[i].id
					a.savePreferences()
				}
			})
		})
	})
	a.biliSettings(c)
	a.douyinSettings(c)
}

// localModelSettings is the 本机模型 sub-tab inside AI 与模型: speech
// transcription, offline language model (translation / lookup / grammar), and
// offline document narration. Internal binary names are kept out of sight.
func (a *app) localModelSettings(c *ui.Context) {
	settingsSection(c, "自动转写", func() {
		if settingCheck(c, "transcribe", "没有字幕时自动转写", &a.prefs.Transcribe) {
			a.savePreferences()
		}
		names, selected := make([]string, len(asrModels)), 0
		for i, model := range asrModels {
			names[i] = model.name
			if model.id == a.prefs.Model {
				selected = i
			}
		}
		modelHint := asrModels[selected].size
		if transcribe.FindWhisperX() != "" {
			modelHint = fmt.Sprintf("WhisperX %s，%s", asrModels[selected].id, asrModels[selected].size)
		}
		settingRow(c, "识别模型", modelHint, func() {
			if i := segmented(c, "asr-model", names, selected); i >= 0 {
				a.prefs.Model = asrModels[i].id
				a.savePreferences()
			}
		})
		if transcribe.FindWhisperX() != "" {
			settingRow(c, "识别引擎", "WhisperX "+transcribe.WhisperXVersion, func() {})
		}
	})
	settingsSection(c, "中文翻译", func() {
		if settingCheck(c, "auto-translate", "添加素材后自动翻译成中文", &a.prefs.AutoTranslate) {
			a.savePreferences()
		}
		a.offlineModelRow(c)
	})
	settingsSection(c, "离线朗读", func() {
		settingRow(c, "朗读音色", "", func() {
			a.narrationVoiceMenu(c, "narration-voice")
		})
		a.narrationModelRow(c)
	})
	settingsSection(c, "口语发音", func() {
		a.pronunciationModelRow(c)
	})
}

func (a *app) biliSettings(c *ui.Context) {
	settingsSection(c, "哔哩哔哩登录状态", func() {
		status := "未登录"
		if a.bili != nil && a.bili.account != "" {
			status = a.bili.account
		}
		settingRow(c, status, "", func() {
			if a.bili != nil && a.bili.account != "" {
				if button(c, "bili-sign-out", "退出登录", "", secondaryButton).Clicked() {
					a.signOutBili()
				}
			} else if button(c, "bili-sign-in", "在应用内登录哔哩哔哩", "", primaryButton).Clicked() {
				a.openBiliLogin()
			}
		})
	})
}
