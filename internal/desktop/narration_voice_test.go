package desktop

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"earloop/internal/tools"
	"github.com/egoist/mygo/ui"
)

func TestNarrationVoiceIDsAndLabels(t *testing.T) {
	ids := map[string]int{
		"":           3,
		"af_heart":   3,
		"unknown":    3,
		"am_michael": 16,
		"bf_emma":    21,
		"bm_george":  26,
		"edge":       -1,
	}
	for voice, want := range ids {
		if got := narrationVoiceID(voice); got != want {
			t.Fatalf("narrationVoiceID(%q) = %d, want %d", voice, got, want)
		}
	}
	for voice, want := range map[string]string{
		"":           "美式女声 · Heart",
		"am_michael": "美式男声 · Michael",
		"bf_emma":    "英式女声 · Emma",
		"bm_george":  "英式男声 · George",
		"edge":       "Microsoft Edge 在线",
	} {
		if got := narrationVoiceLabel(voice); got != want {
			t.Fatalf("narrationVoiceLabel(%q) = %q, want %q", voice, got, want)
		}
	}
}

func TestNarrationVoiceMenuSettingsSavesAndKeepsLayout(t *testing.T) {
	sizes := [][2]int{{1340, 900}, {1120, 760}}
	for _, size := range sizes {
		for _, dark := range []bool{false, true} {
			theme := "light"
			if dark {
				theme = "dark"
			}
			name := fmt.Sprintf("%dx%d-%s", size[0], size[1], theme)
			t.Run(name, func(t *testing.T) {
				a := newImportTestApp(t, podcastServer(t))
				a.prefs = defaultPreferences
				a.refreshComponents()
				a.page, a.settingsTab = pageSettings, settingsTools
				tt := newTester(a, size[0], size[1])
				tt.SetDark(dark)
				tt.Frame()
				tt.Advance(time.Second)
				tt.Frame()
				for _, want := range []string{"文档朗读", "朗读音色", "Kokoro 离线", narrationVoiceLabel("af_heart"), "离线朗读模型", "提前准备全部组件"} {
					if !tt.HasText(want) {
						t.Fatalf("settings missing %q: %v", want, tt.Texts())
					}
				}
				voiceButton, ok := tt.AccessByRole(ui.RoleMenuButton, "朗读音色")
				if !ok || voiceButton.Bounds.W <= 0 || voiceButton.Bounds.H <= 0 {
					t.Fatal("the narration voice menu button is missing")
				}
				saveScreenshot(t, tt, "narration-voice-settings-"+theme, size)

				clickVoiceMenu := func() []string {
					t.Helper()
					button, ok := tt.AccessByRole(ui.RoleMenuButton, "朗读音色")
					if !ok {
						t.Fatal("the narration voice menu button is missing")
					}
					tt.ClickAt(button.Bounds.X+button.Bounds.W/2, button.Bounds.Y+button.Bounds.H/2)
					return tt.Menu()
				}
				menu := clickVoiceMenu()
				for _, voice := range narrationVoiceOrder {
					if !slices.Contains(menu, narrationVoiceLabel(voice)) {
						t.Fatalf("voice menu lacks %q: %v", narrationVoiceLabel(voice), menu)
					}
				}
				saveScreenshot(t, tt, "narration-voice-menu-"+theme, size)
				if err := tt.ChooseMenuItem(narrationVoiceLabel("am_michael")); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if a.prefs.NarrationVoice != "am_michael" || !tt.HasText(narrationVoiceLabel("am_michael")) {
					t.Fatalf("voice choice was not applied: %q, %v", a.prefs.NarrationVoice, tt.Texts())
				}
				saved, err := a.store.Get(preferencesKey)
				if err != nil || !containsSubstring(saved, `"narrationVoice":"am_michael"`) {
					t.Fatalf("voice choice was not saved: %q %v", saved, err)
				}
				clickVoiceMenu()
				if err := tt.ChooseMenuItem("Microsoft Edge 在线"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				if a.prefs.NarrationVoice != "edge" || !tt.HasText("Microsoft Edge 在线") {
					t.Fatalf("online voice was not applied: %q, %v", a.prefs.NarrationVoice, tt.Texts())
				}
			})
		}
	}
}

func containsSubstring(text, part string) bool {
	for i := 0; i+len(part) <= len(text); i++ {
		if text[i:i+len(part)] == part {
			return true
		}
	}
	return false
}

// narrationComponentServer serves plain fake assets and counts each download
// by the asset's path.
func narrationComponentApp(t *testing.T, handler http.HandlerFunc) (*app, map[string]int, func()) {
	t.Helper()
	counts := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		counts[strings.TrimPrefix(r.URL.Path, "/")]++
		if handler != nil {
			handler(w, r)
			return
		}
		w.Write([]byte("component"))
	}))
	sum := sha256.Sum256([]byte("component"))
	assets := map[string]tools.Asset{}
	for i, name := range []string{tools.FFmpeg, tools.CrispASR, "model:small.en", tools.YtDlp, tools.KokoroModel, tools.SherpaRuntime} {
		assets[name] = tools.Asset{
			URLs: []string{srv.URL + "/" + fmt.Sprint(i)}, SHA256: hex.EncodeToString(sum[:]),
			Dir: fmt.Sprintf("asset-%d", i), Entry: "bin", Size: 9,
		}
	}
	a := newImportTestApp(t, podcastServer(t))
	a.model.hasRuntime = func() bool { return false }
	a.prefs.Model = "small.en"
	a.prefs.Region = regionGlobal
	a.tools = &tools.Manager{Dir: t.TempDir(), HTTP: srv.Client(), Assets: assets}
	return a, counts, func() { srv.Close() }
}

func TestStartupPreparesOnlyMissingNarrationComponents(t *testing.T) {
	a, counts, closeServer := narrationComponentApp(t, nil)
	defer closeServer()
	if err := a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	a.refreshComponents()
	steps := a.componentSteps()
	desired := map[string]bool{tools.KokoroModel: true, tools.SherpaRuntime: true}
	targets := map[string]bool{}
	for _, step := range steps {
		if step.name == tools.KokoroModel || step.name == tools.SherpaRuntime {
			targets[step.name] = true
		}
	}
	if !targets[tools.KokoroModel] {
		t.Fatal("Kokoro is not a component on this build")
	}
	a.prepareStartupComponents()
	if a.components.busy || counts["0"] != 0 || counts["1"] != 0 || counts["2"] != 0 || counts["3"] != 0 {
		t.Fatalf("startup downloaded unrelated components: busy=%v counts=%v", a.components.busy, counts)
	}
	for i, name := range []string{tools.FFmpeg, tools.CrispASR, "model:small.en", tools.YtDlp, tools.KokoroModel, tools.SherpaRuntime} {
		if desired[name] {
			if counts[fmt.Sprint(i)] == 0 {
				t.Fatalf("startup did not download %s: counts=%v", name, counts)
			}
		} else if counts[fmt.Sprint(i)] != 0 {
			t.Fatalf("startup downloaded unrelated %s: counts=%v", name, counts)
		}
	}
	if len(a.components.steps) != len(steps) {
		t.Fatalf("startup hid other components: %d steps, want %d", len(a.components.steps), len(steps))
	}
	for _, step := range a.components.steps {
		switch step.name {
		case tools.KokoroModel, tools.SherpaRuntime:
			if !step.ready {
				t.Fatalf("%s is not ready after startup preparation: %+v", step.name, step)
			}
		default:
			if step.ready || step.err != nil {
				t.Fatalf("unrelated component %s changed during startup: %+v", step.name, step)
			}
		}
	}
	// Installed copies are not fetched again.
	before := 0
	for _, n := range counts {
		before += n
	}
	a.prepareStartupComponents()
	after := 0
	for _, n := range counts {
		after += n
	}
	if a.components.busy || after != before {
		t.Fatalf("installed narration components downloaded again: before=%d after=%d busy=%v", before, after, a.components.busy)
	}
}

func TestStartupPrepareAllStillFetchesEveryKnownComponent(t *testing.T) {
	a, counts, closeServer := narrationComponentApp(t, nil)
	defer closeServer()
	a.prefs.PrepareAll = true
	a.prepareStartupComponents()
	if a.components.busy || len(a.components.missing()) != 0 {
		t.Fatalf("prepare all did not finish: %+v", a.components)
	}
	for i := range 6 {
		if counts[fmt.Sprint(i)] == 0 {
			t.Fatalf("prepare all skipped component %d: %v", i, counts)
		}
	}
}

func TestStartupNarrationFailureShowsTaskCentreAndRetriesOnlyIt(t *testing.T) {
	fail := atomic.Bool{}
	fail.Store(true)
	a, counts, closeServer := narrationComponentApp(t, func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("component"))
	})
	defer closeServer()
	// Keep only Kokoro and one unrelated component known so the failure is
	// isolated and the unrelated one must stay missing.
	kokoro := a.tools.Assets[tools.KokoroModel]
	unrelated := a.tools.Assets[tools.CrispASR]
	a.tools.Assets = map[string]tools.Asset{tools.KokoroModel: kokoro, tools.CrispASR: unrelated}
	a.refreshComponents()
	a.prepareStartupComponents()
	if a.components.busy {
		t.Fatal("failed startup stayed busy")
	}
	var failed *learningComponent
	for i := range a.components.steps {
		if a.components.steps[i].name == tools.KokoroModel {
			failed = &a.components.steps[i]
		}
	}
	if failed == nil || failed.err == nil || failed.ready {
		t.Fatalf("Kokoro failure not kept: %+v", a.components.steps)
	}
	groups := a.taskGroups()
	var component *taskGroup
	for i := range groups {
		if groups[i].key == "components" {
			component = &groups[i]
		}
	}
	if component == nil || len(component.stages) != 1 || component.stages[0].state != taskFailed || component.stages[0].retry == nil {
		t.Fatalf("task centre failure stage = %+v", component)
	}
	if !strings.Contains(component.stages[0].detail, "离线朗读模型") {
		t.Fatalf("task centre failure detail = %q", component.stages[0].detail)
	}
	// The settings still list the unrelated missing component.
	a.page, a.settingsTab = pageSettings, settingsTools
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if !tt.HasText("语音识别") || !tt.HasText("准备失败") {
		t.Fatalf("settings hid the unrelated or failed component: %v", tt.Texts())
	}
	// Retrying the failure fetches only Kokoro.
	fail.Store(false)
	component.stages[0].retry()
	var retried *learningComponent
	for i := range a.components.steps {
		if a.components.steps[i].name == tools.KokoroModel {
			retried = &a.components.steps[i]
		}
	}
	if a.components.busy || retried == nil || !retried.ready || retried.err != nil {
		t.Fatalf("retry did not fix Kokoro: %+v", a.components.steps)
	}
	if counts["0"] != 0 || counts["1"] != 0 {
		t.Fatalf("retry fetched an unrelated component: %v", counts)
	}
	if a.taskCount() != 0 {
		t.Fatalf("task count after retry = %d", a.taskCount())
	}
}

func TestRetryingOneFailureKeepsOtherFailuresInTaskCentre(t *testing.T) {
	fail := atomic.Bool{}
	fail.Store(true)
	a, _, closeServer := narrationComponentApp(t, func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("component"))
	})
	defer closeServer()
	_, bundled := bundledSherpaPath()
	if bundled {
		t.Skip("this build bundles the sherpa runtime")
	}
	a.prefs.NarrationVoice = "af_heart"
	a.refreshComponents()
	a.prepareStartupComponents()
	if a.components.busy {
		t.Fatal("startup stayed busy after failures")
	}
	var kokoroErr, runtimeErr error
	for _, step := range a.components.steps {
		switch step.name {
		case tools.KokoroModel:
			kokoroErr = step.err
		case tools.SherpaRuntime:
			runtimeErr = step.err
		}
	}
	if kokoroErr == nil || runtimeErr == nil {
		t.Fatalf("startup failures = kokoro %v, runtime %v", kokoroErr, runtimeErr)
	}
	fail.Store(false)
	a.retryComponent(tools.KokoroModel)
	for _, step := range a.components.steps {
		switch step.name {
		case tools.KokoroModel:
			if !step.ready || step.err != nil {
				t.Fatalf("retry did not fix Kokoro: %+v", step)
			}
		case tools.SherpaRuntime:
			if step.err == nil || step.ready {
				t.Fatalf("retrying Kokoro cleared the runtime failure: %+v", step)
			}
		}
	}
	g, ok := a.componentGroup()
	if !ok || len(g.stages) != 1 || !strings.Contains(g.stages[0].detail, "朗读引擎") || g.stages[0].retry == nil {
		t.Fatalf("remaining failure stage = %+v, ok=%v", g, ok)
	}
}

func TestComponentTaskCentreShowsOnlyQueuedStepsAndCanCancelOne(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	kokoroCanceled, runtimeCanceled := false, false
	a.components = componentSetup{
		busy:   true,
		cancel: func() { runtimeCanceled = true },
		steps: []learningComponent{
			{name: tools.KokoroModel, label: "离线朗读模型", queued: true, status: "正在下载 42%", fraction: .42, cancel: func() { kokoroCanceled = true }},
			{name: tools.CrispASR, label: "语音识别"},
			{name: tools.SherpaRuntime, label: "朗读引擎", err: errors.New("失败")},
		},
	}
	g, ok := a.componentGroup()
	if !ok || len(g.stages) != 2 {
		t.Fatalf("component task group = %+v, ok=%v", g, ok)
	}
	if !strings.Contains(g.stages[0].detail, "离线朗读模型") || g.stages[0].cancel == nil {
		t.Fatalf("queued step stage = %+v", g.stages[0])
	}
	if g.stages[1].state != taskFailed || g.stages[1].retry != nil {
		t.Fatalf("another failure must stay visible without a busy retry: %+v", g.stages[1])
	}
	g.stages[0].cancel()
	if !kokoroCanceled || runtimeCanceled {
		t.Fatalf("cancelling one step stopped the pass: kokoro=%v all=%v", kokoroCanceled, runtimeCanceled)
	}
	a.components.busy = false
	a.components.steps[0].queued = false
	g, ok = a.componentGroup()
	if !ok || g.stages[0].retry == nil {
		t.Fatalf("failed stage has no retry after the pass: %+v", g)
	}
}

func TestSettingsShowsOneNarrationModelRowAndNoDownloadButtonWhileBusy(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.prefs = defaultPreferences
	a.prefs.Region = regionGlobal
	a.tools = &tools.Manager{
		Dir: t.TempDir(),
		Assets: map[string]tools.Asset{
			tools.KokoroModel: {Dir: "kokoro", Entry: "model.onnx", Size: 349886476},
			tools.CrispASR:    {Dir: "crisp", Entry: "bin", Size: 5 << 20, URLs: []string{"http://example.invalid"}},
		},
	}
	a.refreshComponents()
	a.components.busy = true
	a.components.steps[0].queued = true
	a.components.steps[0].status = "正在下载 42%"
	a.components.steps[0].fraction = .42
	a.page, a.settingsTab = pageSettings, settingsTools
	tt := newTester(a, 1120, 760)
	tt.Frame()
	count := 0
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, "离线朗读模型") {
			count++
		}
	}
	if count > 1 {
		t.Fatalf("duplicate narration model row: %v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "下载离线朗读模型"); ok {
		t.Fatal("a downloading model still offered its download button")
	}
	if tt.HasText("正在准备，完成后即可添加素材。") {
		t.Fatal("settings promised adding material waits for components")
	}
	a.components.busy = false
	a.components.steps[0].queued = false
	a.components.steps[0].status = ""
	tt.Frame()
	if !tt.HasText("未安装，约 334 MB") || !tt.HasText("立即下载") {
		t.Fatalf("missing model status or size: %v", tt.Texts())
	}
}

func TestFullPreparationDuringStartupQueuesWithoutLosingState(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.components = componentSetup{
		busy:   true,
		full:   false,
		cancel: func() {},
		steps: []learningComponent{
			{name: tools.KokoroModel, label: "离线朗读模型", queued: true, status: "正在下载 42%", fraction: .42},
		},
	}
	a.prepareComponents()
	if !a.components.pendingAll || !a.components.busy || len(a.components.steps) != 1 ||
		a.components.steps[0].status != "正在下载 42%" || a.components.steps[0].fraction != .42 {
		t.Fatalf("a full request disturbed the running startup pass: %+v", a.components)
	}
	a.components.busy = false
}

func TestNarrationComponentsIncludeKokoroAndSkipBundledRuntime(t *testing.T) {
	steps := learningComponents("small.en", regionGlobal)
	if len(steps) < 4 || steps[3].name != tools.YtDlp || steps[3].hint != videoDownloadHint(regionGlobal) {
		t.Fatalf("the original learning component order changed: %+v", steps)
	}
	names := make([]string, len(steps))
	for i, step := range steps {
		names[i] = step.name
	}
	if !slices.Contains(names, tools.KokoroModel) {
		t.Fatalf("learning components lack the Kokoro model: %v", names)
	}
	_, bundled := bundledSherpaPath()
	hasRuntime := slices.Contains(names, tools.SherpaRuntime)
	if hasRuntime == bundled {
		t.Fatalf("bundled runtime = %v, has runtime step = %v", bundled, hasRuntime)
	}
}

func TestRefreshComponentsReadsOnlyUntilPrepareAhead(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Write([]byte("kokoro"))
	}))
	defer srv.Close()
	sum := sha256.Sum256([]byte("kokoro"))
	a := newImportTestApp(t, podcastServer(t))
	a.model.hasRuntime = func() bool { return false }
	a.tools = &tools.Manager{
		Dir:  t.TempDir(),
		HTTP: srv.Client(),
		Assets: map[string]tools.Asset{
			tools.KokoroModel: {
				URLs: []string{srv.URL + "/kokoro"}, SHA256: hex.EncodeToString(sum[:]),
				Dir: "kokoro", Entry: "model.onnx", Size: 1024,
			},
		},
	}
	a.prefs.Model = "small.en"
	a.refreshComponents()
	if requests.Load() != 0 || a.components.busy {
		t.Fatalf("startup refreshed components with a download: requests=%d busy=%v", requests.Load(), a.components.busy)
	}
	if len(a.components.steps) != 1 || a.components.steps[0].name != tools.KokoroModel || a.components.steps[0].ready {
		t.Fatalf("component steps = %+v", a.components.steps)
	}
	a.prefs.PrepareAll = true
	a.prepareAhead()
	if requests.Load() == 0 || a.components.busy || len(a.components.missing()) != 0 {
		t.Fatalf("prepare ahead did not fetch Kokoro: requests=%d busy=%v steps=%+v", requests.Load(), a.components.busy, a.components.steps)
	}
	if path, ok := a.toolbox().Find(tools.KokoroModel); !ok || filepath.Base(path) != "model.onnx" {
		t.Fatalf("Kokoro install not found: %q %v", path, ok)
	}
	if _, err := os.Stat(filepath.Join(a.tools.Dir, "kokoro")); err != nil {
		t.Fatalf("Kokoro was not installed: %v", err)
	}
}
