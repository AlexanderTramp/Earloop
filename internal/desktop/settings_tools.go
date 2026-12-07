package desktop

import (
	"context"
	"fmt"

	"earloop/internal/tools"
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
		settingRow(c, "检查间隔", "应用打开期间按间隔重新读取所有订阅，发现新剧集时提示。只更新节目列表，不会自动下载或转写。", func() {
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
	a.regionSettings(c)
}

func (a *app) toolSettings(c *ui.Context) {
	a.componentSettings(c)
	settingsSection(c, "自动转写", func() {
		if settingCheck(c, "transcribe", "没有字幕时自动转写", "先读取视频里内嵌的字幕，没有的话再用本机的 Whisper 识别英语语音。识别完全在本机进行，音频不会上传。", &a.prefs.Transcribe) {
			a.savePreferences()
		}
		names, selected := make([]string, len(asrModels)), 0
		for i, model := range asrModels {
			names[i] = model.name
			if model.id == a.prefs.Model {
				selected = i
			}
		}
		hint := fmt.Sprintf("%s（Whisper %s，%s）。模型越大越准，也越慢。", asrModels[selected].name, asrModels[selected].id, asrModels[selected].size)
		settingRow(c, "识别模型", hint, func() {
			if i := segmented(c, "asr-model", names, selected); i >= 0 {
				a.prefs.Model = asrModels[i].id
				a.savePreferences()
			}
		})
	})
	settingsSection(c, "中文翻译", func() {
		if settingCheck(c, "auto-translate", "添加素材后自动翻译成中文", "把英语字幕翻译成中文。优先使用「设置 → AI 服务」中选择的翻译模型，否则使用离线模型。", &a.prefs.AutoTranslate) {
			a.savePreferences()
		}
		a.offlineModelRow(c)
	})
	settingsSection(c, "工具", func() {
		settingsNote(c, "需要的工具会在首次使用时自动下载到应用的数据目录，也会优先使用你电脑上已安装的版本。")
		a.toolRow(c, tools.YtDlp, "yt-dlp", "下载 YouTube 视频")
		a.toolRow(c, tools.FFmpeg, "ffmpeg", "转换音频、读取内嵌字幕")
		a.toolRow(c, tools.CrispASR, "语音识别引擎", "CrispASR / whisper.cpp")
		a.toolRow(c, "model:"+a.prefs.Model, "识别模型", "Whisper "+a.prefs.Model)
	})
	settingsSection(c, "YouTube 登录状态", func() {
		signedIn := a.youtube != nil && a.youtube.signedIn
		status, label := "尚未登录", "在应用内登录 YouTube"
		if signedIn {
			status, label = "已登录", "重新登录"
		}
		settingRow(c, status, "YouTube 偶尔会要求验证身份才能下载。推荐在应用内登录一次：登录信息只保存在本应用里，下载时临时交给 yt-dlp，不依赖任何浏览器。", func() {
			ui.Row(c).Gap(space2).Children(func() {
				if signedIn && button(c, "youtube-sign-out", "退出登录", "", secondaryButton).Clicked() {
					a.signOutYouTube()
				}
				if button(c, "youtube-sign-in", label, "", primaryButton).Clicked() {
					a.openYouTubeSignIn()
				}
			})
		})
		settingRow(c, "请求暂停", "遇到 YouTube 限流时，应用会暂停请求一小时。可以提前解除暂停，再点击视频重试；如果仍被限流，会重新暂停。", func() {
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
		settingBlock(c, "借用浏览器的登录状态", "未在应用内登录时才会用到。macOS 常不允许其他应用读取 Chrome 的数据文件夹，此时 yt-dlp 会提示找不到 Chrome 的 cookies 数据库，应用会自动改为不带登录下载；遇到这种情况请用上面的应用内登录。", func() {
			ui.Row(c).Children(func() {
				if i := segmented(c, "browser", names, selected); i >= 0 {
					a.prefs.Browser = browsers[i].id
					a.savePreferences()
				}
			})
		})
	})
}

// toolRow shows whether one tool is ready and offers to install or update it.
func (a *app) toolRow(c *ui.Context, name, label, detail string) {
	settingsItem(c, func() {
		ui.Row(c.Key("tool-" + name)).FillWidth().Gap(space4).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(space1).Children(func() { settingLabel(c, label, detail+" · "+a.toolStatus(name)) })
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
