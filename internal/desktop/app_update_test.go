package desktop

import (
	"context"
	"errors"
	"fmt"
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

// fakeInstaller is the signed updater of MyGo, without a network.
type fakeInstaller struct {
	enabled   bool
	installed bool
	err       error
	reported  []int64
	relaunch  int
}

func (f *fakeInstaller) Enabled() bool { return f.enabled }
func (f *fakeInstaller) Install(_ context.Context, progress func(done, total int64)) (bool, error) {
	for _, done := range []int64{250, 500, 1000} {
		progress(done, 1000)
		f.reported = append(f.reported, done)
	}
	return f.installed, f.err
}
func (f *fakeInstaller) Relaunch() { f.relaunch++ }

// updateApp is an about page that has found version 0.9.0.
func updateApp(inst *fakeInstaller) *app { return foundUpdate(&app{current: -1}, inst) }

// foundUpdate makes a the settings about page, on which version 0.9.0 is found.
func foundUpdate(a *app, inst *fakeInstaller) *app {
	a.openSettings(settingsAbout)
	a.appUpdate.installer = inst
	a.appUpdate.check = func(context.Context) (appupdate.Release, error) {
		return appupdate.Release{Version: "0.9.0", Newer: true, URL: appupdate.ReleasesURL + "/tag/v0.9.0"}, nil
	}
	a.checkAppUpdate()
	return a
}

func TestAppUpdateInstallsInPlaceAndRestarts(t *testing.T) {
	inst := &fakeInstaller{enabled: true, installed: true}
	a := updateApp(inst)
	tester := ui.NewTester(a.aboutSettings, 800, 650)
	if !tester.HasText("发现新版本 v0.9.0") || !tester.HasText("立即更新") {
		t.Fatalf("an updatable app must offer to update: %v", tester.Texts())
	}
	if err := tester.Click("立即更新"); err != nil {
		t.Fatal(err)
	}
	if !a.appUpdate.installed || a.appUpdate.installing || a.appUpdate.percent.Load() != 100 {
		t.Fatalf("install did not finish: %+v", a.appUpdate.installed)
	}
	if !tester.HasText("新版本 v0.9.0 已就绪") || tester.HasText("立即更新") {
		t.Fatalf("a finished install must ask for a restart: %v", tester.Texts())
	}
	if err := tester.Click("重启并更新"); err != nil {
		t.Fatal(err)
	}
	if inst.relaunch != 1 {
		t.Fatalf("relaunched %d times", inst.relaunch)
	}
}

func TestAppUpdateInstallFailureKeepsTheDownloadPage(t *testing.T) {
	inst := &fakeInstaller{enabled: true, err: errors.New("签名不符")}
	a := updateApp(inst)
	tester := ui.NewTester(a.aboutSettings, 800, 650)
	if err := tester.Click("立即更新"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("更新失败：签名不符") || !tester.HasText("立即更新") || a.appUpdate.installed {
		t.Fatalf("a failed install must say why and allow another try: %v", tester.Texts())
	}
	// The release has no signed update yet: only the download page is left.
	inst.err, inst.installed = nil, false
	if err := tester.Click("立即更新"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("还不能在应用里更新") || tester.HasText("立即更新") {
		t.Fatalf("without a signed update the app must not offer to install: %v", tester.Texts())
	}
}

func TestAppUpdateWithoutInstallerDownloads(t *testing.T) {
	a := updateApp(&fakeInstaller{enabled: false})
	tester := ui.NewTester(a.aboutSettings, 800, 650)
	if !tester.HasText("发现新版本 v0.9.0") || tester.HasText("立即更新") {
		t.Fatalf("a development build cannot install in place: %v", tester.Texts())
	}
}

// TestSettingsLabelAndHintShareALine guards the one-line rule: a setting's name
// and its explanation are one paragraph, so a short explanation never sits on a
// second line of its own.
func TestSettingsLabelAndHintShareALine(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, tab := range []settingsTab{settingsAbout, settingsTools, settingsLearn, settingsAppearance} {
			a, _ := newProviderApp(t)
			foundUpdate(a, &fakeInstaller{enabled: true, installed: true})
			a.openSettings(tab)
			tt := newTester(a, size[0], size[1])
			tt.Frame()
			focusVideoScreenshot(t, tt, fmt.Sprintf("settings-%d", tab), size)
		}
	}
	a, _ := newProviderApp(t)
	foundUpdate(a, &fakeInstaller{enabled: true})
	tt := newTester(a, 1340, 900)
	tt.Frame()
	label, ok1 := tt.Find("检查新版本  检查正式发布的版本，点一下就能在应用里更新并重启。学习记录保存在独立的数据目录中。")
	check, ok2 := tt.Find("检查更新")
	if !ok1 || !ok2 || check.Y < label.Y {
		t.Fatalf("buttons must follow the label: %+v %+v", label, check)
	}
	found, ok := tt.Find("发现新版本 v0.9.0  当前版本 v" + appVersion)
	if !ok {
		t.Fatalf("found line missing: %v", tt.Texts())
	}
	notes, _ := tt.Find("更新说明")
	install, _ := tt.Find("立即更新")
	if notes.Y < found.Y+found.H || install.Y != notes.Y {
		t.Fatalf("the update buttons must share a row under the line: %+v %+v %+v", found, notes, install)
	}
	if notes.X != check.X {
		t.Fatalf("the buttons of both rows must start at the same left edge: %v and %v", notes.X, check.X)
	}
	if install.H != notes.H || install.H != check.H {
		t.Fatalf("every button of the update section needs one height: %v %v %v", install.H, notes.H, check.H)
	}
}
