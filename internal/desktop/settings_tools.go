package desktop

import (
	"context"
	"fmt"

	"earloop/internal/tools"
	"earloop/internal/transcribe"
	"github.com/egoist/mygo/ui"
)

func (a *app) updateSettings(c *ui.Context) {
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
}

func (a *app) toolSettings(c *ui.Context) {
	settingsSection(c, "离线朗读", func() {
		settingRow(c, "朗读音色", "", func() {
			a.narrationVoiceMenu(c, "narration-voice")
		})
		a.narrationModelRow(c)
	})
	a.componentSettings(c)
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
		engine := "CrispASR（兼容）"
		modelHint := fmt.Sprintf("Whisper %s，%s", asrModels[selected].id, asrModels[selected].size)
		if transcribe.FindWhisperX() != "" {
			engine = "WhisperX " + transcribe.WhisperXVersion
			modelHint = fmt.Sprintf("WhisperX %s，%s", asrModels[selected].id, asrModels[selected].size)
		}
		settingRow(c, "识别模型", modelHint, func() {
			if i := segmented(c, "asr-model", names, selected); i >= 0 {
				a.prefs.Model = asrModels[i].id
				a.savePreferences()
			}
		})
		settingRow(c, "识别引擎", engine, func() {})
	})
	settingsSection(c, "中文翻译", func() {
		if settingCheck(c, "auto-translate", "添加素材后自动翻译成中文", &a.prefs.AutoTranslate) {
			a.savePreferences()
		}
		a.offlineModelRow(c)
	})
	settingsSection(c, "工具", func() {
		a.toolRow(c, tools.YtDlp, "yt-dlp")
		if _, ok := a.toolbox().Assets[tools.Bun]; ok {
			a.toolRow(c, tools.Bun, "脚本引擎 bun")
		}
		a.toolRow(c, tools.FFmpeg, "ffmpeg")
		if transcribe.FindWhisperX() == "" {
			a.toolRow(c, tools.CrispASR, "语音识别引擎")
			a.toolRow(c, "model:"+normalizeASRModel(a.prefs.Model), "识别模型")
		}
		if _, ok := a.toolbox().Assets[tools.RapidOCR]; ok {
			a.toolRow(c, tools.RapidOCR, "画面字幕识别")
		}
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
		settingRow(c, "请求暂停", "", func() {
			if button(c, "youtube-retry-now", "提前解除暂停", "refresh", secondaryButton).Clicked() {
				a.allowYouTubeRetry()
			}
		})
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

// toolRow shows whether one tool is ready and offers to install or update it.
func (a *app) toolRow(c *ui.Context, name, label string) {
	settingsRaw(c, func() {
		settingLine(c.Key("tool-" + name)).Children(func() {
			ui.Column(c).Grow(1).Gap(space1).Children(func() { settingLabel(c, label, a.toolStatus(name)) })
			switch {
			case a.toolbox().Managed(name) && name == tools.YtDlp:
				if button(c, "update-"+name, "检查更新", "refresh", secondaryButton).Disabled(a.importing).Clicked() {
					a.updateYtDlp()
				}
			case a.toolMissing(name):
				if button(c, "install-"+name, "立即下载", "download", secondaryButton).Disabled(a.importing).Clicked() {
					a.installTool(name, label)
				}
			}
		})
	})
}

func (a *app) toolMissing(name string) bool {
	_, installed := a.toolbox().Find(name)
	_, known := a.toolbox().Assets[name]
	return known && !installed
}

func (a *app) toolStatus(name string) string {
	asset, known := a.toolbox().Assets[name]
	switch {
	case !known:
		return "当前系统暂不支持自动安装"
	case a.toolbox().Managed(name):
		return "已安装"
	}
	if _, installed := a.toolbox().Find(name); installed {
		return "已使用系统中的版本"
	}
	return fmt.Sprintf("未安装，约 %d MB", (asset.Size+999999)/1000000)
}

// installTool downloads a tool now instead of at first use.
func (a *app) installTool(name, label string) {
	a.runImport("正在准备 "+label+"…", func(ctx context.Context, report func(string)) (outcome, error) {
		if _, err := a.ensureTool(ctx, report, name); err != nil {
			return outcome{}, err
		}
		return outcome{message: label + " 已就绪"}, nil
	})
}

func (a *app) updateYtDlp() {
	a.runImport("正在更新 yt-dlp…", func(ctx context.Context, report func(string)) (outcome, error) {
		if err := a.toolbox().UpdateYtDlp(ctx); err != nil {
			return outcome{}, err
		}
		return outcome{message: "yt-dlp 已是最新版本"}, nil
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
