package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"earloop/internal/library"
	"earloop/internal/providers"
	"earloop/internal/study"
	"earloop/internal/tools"
	"github.com/egoist/mygo/ui"
)

// modelApp is an app whose tools live in a temporary folder and whose build
// ships the offline runtime; the model is not downloaded yet.
func offlineModelApp(t *testing.T) *app {
	t.Helper()
	a := &app{current: -1}
	a.tools = tools.NewManager(t.TempDir())
	a.model.hasRuntime = func() bool { return true }
	return a
}

// installModel puts a model where a download would.
func installModel(t *testing.T, a *app) {
	t.Helper()
	asset := a.toolbox().Assets[tools.TranslationModel]
	path := filepath.Join(a.toolbox().Dir, asset.Dir, asset.Entry)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("GGUF"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOfflineModelIsWantedOnlyWhenItWouldBeUsed(t *testing.T) {
	a := offlineModelApp(t)
	if !a.wantsOfflineModel() {
		t.Fatal("a fresh install with the runtime must fetch the model")
	}
	a.model.hasRuntime = func() bool { return false }
	if a.wantsOfflineModel() {
		t.Fatal("a build without the runtime has nothing to fetch the model for")
	}
	a.model.hasRuntime = func() bool { return true }
	a.prov.settings = providers.Settings{Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: "http://x/v1", Models: []string{"m"}}}, Default: "p/m"}
	if a.wantsOfflineModel() {
		t.Fatal("a configured translation model makes the offline one unnecessary")
	}
	a.prov.settings = providers.Settings{}
	installModel(t, a)
	if a.wantsOfflineModel() {
		t.Fatal("a model already on this machine is never downloaded again")
	}
}

func TestOfflineModelDownloadHoldsTranslationsAndFindsTheModel(t *testing.T) {
	a := offlineModelApp(t)
	fetched := 0
	a.model.fetch = func(ctx context.Context, progress tools.Progress) error {
		fetched++
		progress("下载源：example.com", 0, 1000)
		progress("下载源：example.com", 500, 1000)
		if !a.waitingForOfflineModel() || a.offlineModelStatus() != "正在下载 50%（0 / 0 MB）" {
			t.Errorf("while downloading: waiting %v, status %q", a.waitingForOfflineModel(), a.offlineModelStatus())
		}
		a.tr.queue = []string{"held"}
		a.translateNext()
		if len(a.tr.queue) != 1 {
			t.Error("a queued translation started before the model arrived")
		}
		installModel(t, a)
		return nil
	}
	a.downloadOfflineModel()
	if fetched != 1 || a.model.running || a.model.err != "" {
		t.Fatalf("download: fetched %d, running %v, err %q", fetched, a.model.running, a.model.err)
	}
	if _, ok := a.offlineModelPath(); !ok || a.offlineModelStatus() != "已下载" {
		t.Fatalf("the model is not found afterwards: %q", a.offlineModelStatus())
	}
	if len(a.tr.queue) != 0 {
		t.Fatal("the held translation did not go on once the model arrived")
	}
	a.downloadOfflineModel()
	if fetched != 1 {
		t.Fatal("a model that is here was fetched again")
	}
}

func TestOfflineModelFailureCanBeRetriedFromTheSettings(t *testing.T) {
	a := offlineModelApp(t)
	a.page, a.settingsTab = pageSettings, settingsTools
	fail := true
	a.model.fetch = func(context.Context, tools.Progress) error {
		if fail {
			return errors.New("网络中断")
		}
		installModel(t, a)
		return nil
	}
	a.downloadOfflineModel()
	if a.model.running || !strings.Contains(a.model.err, "网络中断") {
		t.Fatalf("a failed download must say why: running %v, err %q", a.model.running, a.model.err)
	}
	if msg := a.offlineModelMissing(errors.New("没有配置")); !strings.Contains(msg, "还没有下载好") || !strings.Contains(msg, "网络中断") {
		t.Fatalf("a translation without the model must explain: %q", msg)
	}
	tt := ui.NewTester(a.toolSettings, 800, 1800)
	tt.Frame()
	if !tt.HasText("下载失败：网络中断") {
		t.Fatalf("the settings do not show the failure: %v", tt.Texts())
	}
	fail = false
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("离线翻译模型  已下载") || tt.HasText("下载失败") {
		t.Fatalf("a retry did not fetch the model: %v", tt.Texts())
	}
}

func TestOfflineModelRowShowsPendingAndHidesWithoutRuntime(t *testing.T) {
	a := offlineModelApp(t)
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a.openSettings(settingsTools)
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		if !tt.HasText("离线翻译模型  未下载，约 1.1 GB；需要时会先询问") || !tt.HasText("立即下载") {
			t.Fatalf("%v: pending model not shown: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "offline-model-row", size)
	}
	a.model.hasRuntime = func() bool { return false }
	tt := ui.NewTester(a.toolSettings, 800, 1800)
	tt.Frame()
	if tt.HasText("离线翻译模型") {
		t.Fatal("a build without the runtime offers a model it cannot use")
	}
}

func TestQueuedTranslationShowsTheModelDownloadInTheTaskCentre(t *testing.T) {
	a := offlineModelApp(t)
	a.items = []library.Item{{Episode: study.Episode{ID: "ep", Title: "Held", Segments: []study.Segment{{ID: "s1", Text: "Hello."}}}}}
	a.model.running, a.model.done, a.model.total = true, 250, 1000
	a.tr.queue = []string{"ep"}
	tt := ui.NewTester(func(c *ui.Context) { a.taskPanel(c, a.taskGroups()) }, 600, 420)
	tt.Frame()
	if !tt.HasText("离线翻译模型 · 25%") || !tt.HasText("等待离线翻译模型") {
		t.Fatalf("a held translation does not show why it waits: %v", tt.Texts())
	}
}
