package desktop

import (
	"context"
	"runtime"
	"time"

	"earloop/internal/appupdate"
	"earloop/internal/netx"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type appUpdateState struct {
	checking bool
	checked  bool
	release  appupdate.Release
	err      string
	// Tests replace the network request and browser launch.
	check func(context.Context) (appupdate.Release, error)
	open  func(string) error
}

func (a *app) appUpdateSettings(c *ui.Context) {
	settingsSection(c, "应用更新", func() {
		label := "检查更新"
		if a.appUpdate.checking {
			label = "正在检查…"
		}
		settingBlock(c, "检查新版本", "检查正式发布的版本；下载后退出 Earloop，再安装新版本。学习记录保存在独立的数据目录中。", func() {
			ui.Row(c).Gap(space2).Children(func() {
				if button(c, "check-app-update", label, "refresh", primaryButton).Disabled(a.appUpdate.checking).Clicked() {
					a.checkAppUpdate()
				}
				if button(c, "open-app-releases", "打开下载页", "download", secondaryButton).Clicked() {
					a.openAppRelease(appupdate.ReleasesURL + "/latest")
				}
			})
		})
		switch {
		case a.appUpdate.checking:
			note(c, "正在连接 GitHub…")
		case a.appUpdate.err != "":
			note(c, a.appUpdate.err)
		case a.appUpdate.checked && a.appUpdate.release.Newer:
			release := a.appUpdate.release
			settingBlock(c, "发现新版本 v"+release.Version, "当前版本 v"+appVersion, func() {
				ui.Row(c).Gap(space2).Children(func() {
					if button(c, "app-update-notes", "更新说明", "", secondaryButton).Clicked() {
						a.openAppRelease(release.URL)
					}
					if url := release.DownloadURL(runtime.GOOS, runtime.GOARCH); url != "" {
						if button(c, "download-app-update", "下载新版本", "download", primaryButton).Clicked() {
							a.openAppRelease(url)
						}
					}
				})
			})
		case a.appUpdate.checked:
			note(c, "当前已是最新版本（v"+appVersion+"）。")
		}
	})
}

func (a *app) checkAppUpdate() {
	if a.appUpdate.checking {
		return
	}
	a.appUpdate.checking, a.appUpdate.checked, a.appUpdate.err = true, false, ""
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
