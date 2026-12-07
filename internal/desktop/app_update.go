package desktop

import (
	"context"
	"fmt"
	"runtime"
	"sync/atomic"
	"time"

	"earloop/internal/appupdate"
	"earloop/internal/netx"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// appInstaller 是应用自带的签名更新：能在应用里下载、校验并替换新版本。
type appInstaller interface {
	// Enabled 报告这个构建能否原地更新：开发版和装在不可写位置的应用不能。
	Enabled() bool
	// Install 下载最新的已签名版本并替换应用；没有更新的版本可装时 installed 为 false。
	Install(ctx context.Context, progress func(done, total int64)) (installed bool, err error)
	// Relaunch 退出并启动已安装的新版本。
	Relaunch()
}

// mygoInstaller 用 MyGo 的 Updater 实现 appInstaller。
type mygoInstaller struct{}

func (mygoInstaller) Enabled() bool { return mygo.Updater.Enabled() }

func (mygoInstaller) Install(ctx context.Context, progress func(done, total int64)) (bool, error) {
	update, err := mygo.Updater.Check(ctx)
	if err != nil || update == nil {
		return false, err
	}
	return true, update.Install(ctx, progress)
}

func (mygoInstaller) Relaunch() { mygo.App.Relaunch() }

type appUpdateState struct {
	checking   bool
	checked    bool
	installing bool
	// installed 表示新版本已写入磁盘，重启后生效。
	installed bool
	// unavailable 表示发布里还没有可原地安装的版本，只能去下载页。
	unavailable bool
	percent     atomic.Int64
	release     appupdate.Release
	err         string
	// Tests replace the network request, browser launch and installer.
	check     func(context.Context) (appupdate.Release, error)
	open      func(string) error
	installer appInstaller
}

func (s *appUpdateState) installerOrDefault() appInstaller {
	if s.installer == nil {
		return mygoInstaller{}
	}
	return s.installer
}

func (a *app) appUpdateSettings(c *ui.Context) {
	state := &a.appUpdate
	inPlace := state.installerOrDefault().Enabled() && !state.unavailable
	settingsSection(c, "应用更新", func() {
		label := "检查更新"
		if state.checking {
			label = "正在检查…"
		}
		hint := "检查正式发布的版本；下载后退出 Earloop，再安装新版本。学习记录保存在独立的数据目录中。"
		if inPlace {
			hint = "检查正式发布的版本，点一下就能在应用里更新并重启。学习记录保存在独立的数据目录中。"
		}
		settingBlock(c, "检查新版本", hint, func() {
			ui.Row(c).Gap(space2).Children(func() {
				if button(c, "check-app-update", label, "refresh", primaryButton).Height(heightControl).Disabled(state.checking || state.installing).Clicked() {
					a.checkAppUpdate()
				}
				if button(c, "open-app-releases", "打开下载页", "download", secondaryButton).Clicked() {
					a.openAppRelease(appupdate.ReleasesURL + "/latest")
				}
			})
		})
		if state.checking {
			note(c, "正在连接 GitHub…")
			return
		}
		if state.err != "" {
			note(c, state.err)
		}
		release := state.release
		switch {
		case state.checked && release.Newer:
			a.appUpdateOffer(c, release, inPlace)
		case state.checked && state.err == "":
			note(c, "当前已是最新版本（v"+appVersion+"）。")
		}
	})
}

// appUpdateOffer 渲染找到新版本之后的一块：状态一行，操作按钮在下面靠左，和上面的检查更新对齐。
func (a *app) appUpdateOffer(c *ui.Context, release appupdate.Release, inPlace bool) {
	state := &a.appUpdate
	version := "v" + release.Version
	switch {
	case state.installed:
		settingBlock(c, "新版本 "+version+" 已就绪", "重启后生效。", func() {
			if button(c, "restart-app-update", "重启并更新", "", primaryButton).Height(heightControl).Clicked() {
				state.installerOrDefault().Relaunch()
			}
		})
	case state.installing:
		settingBlock(c, "正在下载新版本 "+version, fmt.Sprintf("已完成 %d%%，请不要关闭应用。", state.percent.Load()), func() {
			button(c, "install-app-update", "正在更新…", "", primaryButton).Height(heightControl).Disabled(true)
		})
	default:
		settingBlock(c, "发现新版本 "+version, "当前版本 v"+appVersion, func() {
			ui.Row(c).Gap(space2).Children(func() {
				if button(c, "app-update-notes", "更新说明", "", secondaryButton).Clicked() {
					a.openAppRelease(release.URL)
				}
				if inPlace {
					if button(c, "install-app-update", "立即更新", "download", primaryButton).Height(heightControl).Clicked() {
						a.installAppUpdate()
					}
				} else if url := release.DownloadURL(runtime.GOOS, runtime.GOARCH); url != "" {
					if button(c, "download-app-update", "下载新版本", "download", primaryButton).Height(heightControl).Clicked() {
						a.openAppRelease(url)
					}
				}
			})
		})
	}
}

// installAppUpdate 在后台下载并替换新版本，进度写入 percent；失败时保留下载页作为退路。
func (a *app) installAppUpdate() {
	state := &a.appUpdate
	if state.installing || state.installed {
		return
	}
	state.installing, state.err = true, ""
	state.percent.Store(0)
	installer := state.installerOrDefault()
	progress := func(done, total int64) {
		if total <= 0 {
			return
		}
		if percent := done * 100 / total; percent != state.percent.Swap(percent) {
			a.post(func() {})
		}
	}
	var installed bool
	var err error
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()
		installed, err = installer.Install(ctx, progress)
	}, func() {
		state.installing = false
		switch {
		case err != nil:
			state.err = "更新失败：" + err.Error() + "。可以稍后重试，或打开下载页手动安装。"
			recordError(a.dataDir, "应用内更新失败："+err.Error())
		case !installed:
			state.unavailable = true
			state.err = "这个版本还不能在应用里更新，请下载新版本。"
		default:
			state.installed = true
		}
	})
}

func (a *app) checkAppUpdate() {
	if a.appUpdate.checking {
		return
	}
	a.appUpdate.checking, a.appUpdate.checked, a.appUpdate.err = true, false, ""
	a.appUpdate.unavailable = false
	check := a.appUpdate.check
	if check == nil {
		client := appupdate.Client{HTTP: netx.NewClient()}
		check = func(ctx context.Context) (appupdate.Release, error) { return client.Check(ctx, appVersion) }
	}
	var release appupdate.Release
	var err error
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		release, err = check(ctx)
	}, func() {
		a.appUpdate.checking, a.appUpdate.checked = false, err == nil
		a.appUpdate.release = release
		if err != nil {
			a.appUpdate.err = err.Error()
			recordError(a.dataDir, "检查应用更新失败："+err.Error())
		}
	})
}

func (a *app) openAppRelease(url string) {
	open := a.appUpdate.open
	if open == nil {
		open = mygo.Shell.OpenExternal
	}
	a.appUpdate.err = ""
	if err := open(url); err != nil {
		a.appUpdate.err = "无法打开浏览器，请手动访问：" + url
		recordError(a.dataDir, "打开应用下载页失败："+err.Error())
	}
}
