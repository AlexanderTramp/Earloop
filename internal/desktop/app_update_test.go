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

// A newer release found by the quiet check on launch puts a red dot on the
// settings gear and the sidebar's settings row; a quiet failure stays quiet.
func TestNewReleasePutsARedDotOnSettings(t *testing.T) {
	a := docsApp(t)
	a.applySkin(false)
	a.appUpdate.check = func(context.Context) (appupdate.Release, error) {
		return appupdate.Release{Version: "9.9.9", Newer: true, URL: appupdate.ReleasesURL + "/tag/v9.9.9"}, nil
	}
	countDots := func(tt *ui.Tester, box ui.Rect) int {
		img := tt.Image()
		n := 0
		for y := int(box.Y); y < int(box.Y+box.H); y++ {
			for x := int(box.X); x < int(box.X+box.W); x++ {
				if near(img.At(x, y), accent, 24) {
					n++
				}
			}
		}
		return n
	}
	tt := ui.NewTester(a.topNavIsland, 1120, 100)
	tt.SetTitleBar(macBar)
	settle(tt)
	gear, ok := tt.AccessByRole(ui.RoleButton, "设置")
	if !ok {
		t.Fatal("settings gear missing")
	}
	if n := countDots(tt, gear.Bounds); n != 0 {
		t.Fatalf("settings gear already has %d accent pixels", n)
	}
	a.autoCheckAppUpdate()
	if !a.appUpdateAvailable() {
		t.Fatal("the quiet check did not notice the release")
	}
	tt.Frame()
	gear, _ = tt.AccessByRole(ui.RoleButton, "设置")
	if n := countDots(tt, gear.Bounds); n < 12 {
		t.Fatalf("settings gear update dot missing: %d accent pixels", n)
	}

	b := docsApp(t)
	b.applySkin(false)
	b.appUpdate.check = func(context.Context) (appupdate.Release, error) {
		return appupdate.Release{}, errors.New("offline")
	}
	b.autoCheckAppUpdate()
	if b.appUpdate.err != "" || b.appUpdate.checked || b.appUpdateAvailable() {
		t.Fatalf("the quiet check surfaced its failure: err=%q checked=%v", b.appUpdate.err, b.appUpdate.checked)
	}

	st := sidebarTester(a, 260, 720)
	st.Frame()
	row, ok := st.AccessByRole(ui.RoleButton, "设置")
	if !ok {
		t.Fatal("sidebar settings row missing")
	}
	if n := countDots(st, row.Bounds); n < 12 {
		t.Fatalf("sidebar settings dot missing: %d accent pixels", n)
	}
}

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
		return appupdate.Release{Version: appVersion()}, nil
	}
	a.checkAppUpdate()
	tester := ui.NewTester(a.aboutSettings, 800, 650)
	if !tester.HasText("当前已是最新版本（v" + appVersion() + "）。") {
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

// TestSettingsLabelAndHintShareALine guards the update rows of the about page:
// a row's status stays on the line of its name, and the buttons of both rows
// share one right edge. (The name predates the removal of setting descriptions.)
func TestSettingsLabelAndHintShareALine(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, tab := range []settingsTab{settingsAbout, settingsTools, settingsLearn, settingsAppearance} {
			a, _ := newProviderApp(t)
			foundUpdate(a, &fakeInstaller{enabled: true, installed: true})
			a.openSettings(tab)
			tt := newTester(a, size[0], size[1])
			tt.Frame()
			saveScreenshot(t, tt, fmt.Sprintf("settings-%d", tab), size)
		}
	}
	a, _ := newProviderApp(t)
	foundUpdate(a, &fakeInstaller{enabled: true})
	tt := newTester(a, 1340, 900)
	tt.Frame()
	label, ok1 := tt.Find("检查新版本")
	check, ok2 := tt.Find("检查更新")
	open, ok3 := tt.Find("打开下载页")
	if !ok1 || !ok2 || !ok3 || check.X < label.X+label.W || open.X < check.X+check.W {
		t.Fatalf("the buttons sit at the right of the label: %+v %+v %+v", label, check, open)
	}
	found, ok := tt.Find("发现新版本 v0.9.0  当前版本 v" + appVersion())
	if !ok {
		t.Fatalf("found line missing: %v", tt.Texts())
	}
	notes, _ := tt.Find("更新说明")
	install, _ := tt.Find("立即更新")
	if notes.X < found.X+found.W || install.X < notes.X+notes.W || install.Y != notes.Y {
		t.Fatalf("the update buttons must share the row of the line, on its right: %+v %+v %+v", found, notes, install)
	}
	if install.X+install.W != open.X+open.W {
		t.Fatalf("the buttons of both rows must end at the same right edge: %v and %v", install.X+install.W, open.X+open.W)
	}
	if install.H != notes.H || install.H != check.H {
		t.Fatalf("every button of the update section needs one height: %v %v %v", install.H, notes.H, check.H)
	}
}

// TestSettingsRowsAreCardRowsWithControlsOnTheRight guards the card layout of
// the settings sections: the switch and segmented control of a row sit at the
// right edge, the second row is below the first, and a switch turns over on
// each click.
func TestSettingsRowsAreCardRowsWithControlsOnTheRight(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, _ := newProviderApp(t)
		a.openSettings(settingsTools)
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		heading, ok1 := tt.Find("自动转写")
		high, ok2 := tt.Find("高精度")
		fast, ok3 := tt.Find("快速")
		if !ok1 || !ok2 || !ok3 || high.Y <= heading.Y || fast.X >= high.X {
			t.Fatalf("%v: the model choice sits in a row below the section title: %+v %+v %+v", size, heading, fast, high)
		}
		if right := high.X + high.W; right < float32(size[0])*0.6 {
			t.Fatalf("%v: the segmented control belongs at the right edge of the card, got %v", size, right)
		}
		before := a.prefs.Transcribe
		for i := 0; i < 2; i++ {
			if err := tt.Click("没有字幕时自动转写"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if want := before != (i == 0); a.prefs.Transcribe != want {
				t.Fatalf("%v: click %d left Transcribe=%v, want %v", size, i+1, a.prefs.Transcribe, want)
			}
		}
	}
}
