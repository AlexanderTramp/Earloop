package desktop

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"earloop/internal/tools"
)

func TestComponentPreparationRetriesOnlyMissingComponentsBeforeImporting(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	installFakeTools(t, a)
	a.prefs.Model = "base.en"
	var modelCalls, engineCalls atomic.Int32
	var failEngine atomic.Bool
	failEngine.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/engine" {
			engineCalls.Add(1)
		} else {
			modelCalls.Add(1)
		}
		if r.URL.Path == "/engine" && failEngine.Load() {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("component"))
	}))
	defer srv.Close()
	a.tools.HTTP = srv.Client()
	sum := sha256.Sum256([]byte("component"))
	for name, path := range map[string]string{tools.CrispASR: "/engine", "model:base.en": "/model"} {
		installed, _ := a.tools.Find(name)
		if err := os.Remove(installed); err != nil {
			t.Fatal(err)
		}
		a.tools.Assets[name] = tools.Asset{URLs: []string{srv.URL + path}, Dir: name, Entry: "bin", SHA256: hex.EncodeToString(sum[:])}
	}
	started := 0
	a.components.after = func() { started++ }
	a.prepareComponents()
	if a.components.busy || started != 0 || len(a.components.missing()) == 0 {
		t.Fatalf("a failed component must defer what waits for it: %+v, started=%d", a.components, started)
	}
	if engineCalls.Load() != 1 || modelCalls.Load() != 2 {
		t.Fatalf("other components should still be prepared after one fails: engine=%d, model=%d", engineCalls.Load(), modelCalls.Load())
	}
	a.openSettings(settingsTools)
	tt := newTester(a, 1120, 760)
	tt.Frame()
	for _, want := range []string{"学习组件", "准备失败", "准备学习组件"} {
		if !tt.HasText(want) {
			t.Fatalf("settings must show %q: %v", want, tt.Texts())
		}
	}
	data, err := os.ReadFile(errorLogPath(a.dataDir))
	if err != nil || !strings.Contains(string(data), "503") {
		t.Fatalf("the download error must be logged: %s, %v", data, err)
	}
	failEngine.Store(false)
	a.prepareComponents()
	if a.components.busy || started != 1 || a.components.after != nil {
		t.Fatalf("successful setup must start imports once: %+v, started=%d", a.components, started)
	}
	if engineCalls.Load() != 2 || modelCalls.Load() != 2 {
		t.Fatalf("retry must reuse the downloaded model: engine=%d, model=%d", engineCalls.Load(), modelCalls.Load())
	}
	a.prepareComponents()
	if engineCalls.Load() != 2 || modelCalls.Load() != 2 || started != 1 {
		t.Fatalf("installed components must not download again: engine=%d, model=%d, started=%d", engineCalls.Load(), modelCalls.Load(), started)
	}
}

func TestChoosingRegionWaitsForComponentPreparation(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.needsSetup = true
	a.components.after = func() {}
	a.chooseRegion(regionGlobal)
	if a.needsSetup || a.prefs.Region != regionGlobal || len(a.jobs) != 0 {
		t.Fatal("the region should be saved without starting imports before components are ready")
	}
	if seeded, _ := a.store.Get(seededKey(defaultShowsOf(regionGlobal)[0].Link)); seeded != "" {
		t.Fatal("subscription initialization must wait until components are ready")
	}
}
