package desktop

import (
	"context"
	"errors"
	"strings"
	"testing"

	"earloop/internal/appupdate"
	"github.com/egoist/mygo/ui"
)

func TestAppUpdateEntryAndRetry(t *testing.T) {
	a := &app{current: -1}
	a.openSettings(settingsAbout)
	var opened []string
	a.appUpdate.open = func(url string) error { opened = append(opened, url); return nil }
	fail := true
	a.appUpdate.check = func(ctx context.Context) (appupdate.Release, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("update check must have a deadline")
		}
		if fail {
			return appupdate.Release{}, errors.New("仓库为私有，请打开下载页")
		}
		return appupdate.Release{Version: "0.3.0", Newer: true, URL: appupdate.ReleasesURL + "/tag/v0.3.0"}, nil
	}
	tester := ui.NewTester(a.aboutSettings, 800, 650)
	if err := tester.Click("检查更新"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("仓库为私有，请打开下载页") || a.appUpdate.checking {
		t.Fatal("failed check must show a useful message and allow another attempt")
	}
	if err := tester.Click("打开下载页"); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened[0] != appupdate.ReleasesURL+"/latest" {
		t.Fatalf("download fallback opened %v", opened)
	}
	fail = false
	if err := tester.Click("检查更新"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("发现新版本 v0.3.0") || a.appUpdate.err != "" {
		t.Fatal("successful retry must replace the previous error with the new version")
	}
	if err := tester.Click("更新说明"); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 2 || opened[1] != appupdate.ReleasesURL+"/tag/v0.3.0" {
		t.Fatalf("release notes opened %v", opened)
	}
}

func TestAppUpdateCurrentVersionAndBrowserFailure(t *testing.T) {
	a := &app{}
	a.appUpdate.check = func(context.Context) (appupdate.Release, error) {
		return appupdate.Release{Version: appVersion}, nil
	}
	a.checkAppUpdate()
	tester := ui.NewTester(a.aboutSettings, 800, 650)
	if !tester.HasText("当前已是最新版本（v" + appVersion + "）。") {
		t.Fatal("current version status is missing")
	}
	a.appUpdate.open = func(string) error { return errors.New("no browser") }
	if err := tester.Click("打开下载页"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.appUpdate.err, appupdate.ReleasesURL+"/latest") {
		t.Fatal("failed browser launch should show a URL the user can open manually")
	}
}
