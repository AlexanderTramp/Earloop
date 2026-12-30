package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"earloop/internal/appupdate"
	"github.com/egoist/mygo/ui"
)

// A newer release found by the quiet check on launch sets the update state;
// a quiet failure stays quiet.
func TestNewReleasePutsARedDotOnSettings(t *testing.T) {
	a := docsApp(t)
	a.applySkin(false)
	a.appUpdate.check = func(context.Context) (appupdate.Release, error) {
		return appupdate.Release{Version: "9.9.9", Newer: true, URL: appupdate.ReleasesURL + "/tag/v9.9.9"}, nil
	}
	tt := ui.NewTester(a.topNavIsland, 1120, 100)
	tt.SetTitleBar(macBar)
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RoleButton, "设置"); !ok {
		t.Fatal("settings gear missing")
	}
	if a.appUpdateAvailable() {
		t.Fatal("update should not be available before the quiet check")
	}
	a.autoCheckAppUpdate()
	if !a.appUpdateAvailable() {
		t.Fatal("the quiet check did not notice the release")
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "设置"); !ok {
		t.Fatal("settings gear missing after update check")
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
	if _, ok := st.AccessByRole(ui.RoleButton, "设置"); !ok {
		t.Fatal("sidebar settings row missing")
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
	a.appUpdate.goos = "darwin"
	a.appUpdate.goarch = "arm64"
	var opened []string
	a.appUpdate.open = func(u string) error { opened = append(opened, u); return nil }
	tester := ui.NewTester(a.aboutSettings, 800, 650)
	if err := tester.Click("立即更新"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("更新失败：签名不符") || !tester.HasText("立即更新") || a.appUpdate.installed {
		t.Fatalf("a failed install must say why and allow another try: %v", tester.Texts())
	}
	if !tester.HasText("下载安装包") {
		t.Fatalf("a failed install must offer the direct installer download: %v", tester.Texts())
	}
	if err := tester.Click("下载安装包"); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || !strings.HasSuffix(opened[0], "Earloop-0.9.0-macos-arm64.dmg") {
		t.Fatalf("direct installer opened %v", opened)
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

func TestR2UpdateSourceManifestAndOpenFallback(t *testing.T) {
	var hits []string
	r2ManifestOK := true
	r2ArchiveOK := true
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits = append(hits, r.URL.Path)
		switch r.URL.Path {
		case "/latest.json":
			fmt.Fprintf(w, `{"version":"1.2.3","downloadBase":"%s/r2/v1.2.3"}`, r.Header.Get("X-Base"))
		case "/r2/v1.2.3/update-darwin-arm64.json":
			if !r2ManifestOK {
				http.Error(w, "down", http.StatusBadGateway)
				return
			}
			w.Write([]byte(`{"version":"1.2.3"}`))
		case "/gh/update-darwin-arm64.json":
			w.Write([]byte(`{"version":"1.2.3-gh"}`))
		case "/r2/v1.2.3/Earloop-1.2.3.zip":
			if !r2ArchiveOK {
				http.Error(w, "missing", http.StatusNotFound)
				return
			}
			w.Write([]byte("r2-zip"))
		case "/gh/Earloop-1.2.3.zip":
			w.Write([]byte("gh-zip"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer tlsSrv.Close()
	baseClient := tlsSrv.Client()
	origRT := baseClient.Transport
	baseClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		req.Header.Set("X-Base", tlsSrv.URL)
		return origRT.RoundTrip(req)
	})
	src := &r2UpdateSource{
		http:       baseClient,
		latestURL:  tlsSrv.URL + "/latest.json",
		githubBase: tlsSrv.URL + "/gh",
		goos:       "darwin",
		goarch:     "arm64",
	}

	rc, err := src.Manifest(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(rc)
	rc.Close()
	if string(body) != `{"version":"1.2.3"}` {
		t.Fatalf("manifest = %q, hits=%v", body, hits)
	}

	// Open rewrites GitHub filename to R2 downloadBase first.
	hits = nil
	rc, err = src.Open(context.Background(), tlsSrv.URL+"/gh/Earloop-1.2.3.zip")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(rc)
	rc.Close()
	if string(body) != "r2-zip" || len(hits) != 1 || hits[0] != "/r2/v1.2.3/Earloop-1.2.3.zip" {
		t.Fatalf("Open R2 = %q, hits=%v", body, hits)
	}

	// When R2 returns 404, Open falls back to the original URL.
	hits = nil
	r2ArchiveOK = false
	rc, err = src.Open(context.Background(), tlsSrv.URL+"/gh/Earloop-1.2.3.zip")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(rc)
	rc.Close()
	if string(body) != "gh-zip" || len(hits) != 2 {
		t.Fatalf("Open fallback = %q, hits=%v", body, hits)
	}

	// When R2 manifest fails, Manifest falls back to GitHub.
	hits = nil
	r2ManifestOK = false
	rc, err = src.Manifest(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(rc)
	rc.Close()
	if string(body) != `{"version":"1.2.3-gh"}` {
		t.Fatalf("manifest fallback = %q, hits=%v", body, hits)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestSettingsLabelAndHintShareALine guards the update rows of the about page:
// a row's status stays on the line of its name, and the buttons of both rows
// share one right edge. (The name predates the removal of setting descriptions.)
func TestSettingsLabelAndHintShareALine(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, tab := range []settingsTab{settingsAbout, settingsSources, settingsAI, settingsData, settingsLearn, settingsAppearance} {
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
		a.openLocalModels()
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		heading, ok1 := tt.Find("自动转写")
		high, ok2 := tt.Find("高精度")
		balanced, ok3 := tt.Find("均衡")
		if !ok1 || !ok2 || !ok3 || high.Y <= heading.Y || balanced.X >= high.X {
			t.Fatalf("%v: the model choice sits in a row below the section title: %+v %+v %+v", size, heading, balanced, high)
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
