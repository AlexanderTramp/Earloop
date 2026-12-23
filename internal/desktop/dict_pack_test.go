package desktop

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"earloop/internal/dict"
	"earloop/internal/tools"
	"github.com/egoist/mygo/ui"
)

func tinyExtDictPack(t *testing.T, meaning string) ([]byte, string) {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"v": 1,
		"entries": map[string]any{
			"santa": []any{"'sæntə", meaning},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:])
}

// A missing word guides the learner to the optional extended dictionary in
// settings, opens the exact row, downloads and loads the pack, and the same
// word resolves afterwards.
func TestMissingWordGuidesToExtendedDictionaryAndResolvesAfterDownload(t *testing.T) {
	t.Cleanup(dict.UnloadExtension)
	dict.UnloadExtension()
	if _, err := dict.Load(); err != nil {
		t.Fatal(err)
	}
	pack, sum := tinyExtDictPack(t, "n. 圣诞老人")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ext.json.gz" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/gzip")
		w.Write(pack)
	}))
	t.Cleanup(server.Close)

	a := lookupApp(t)
	a.prefs.WordAI = false
	a.prefs.Lookup = true
	a.items[0].Episode.Segments[0].Text = "A Santa arrived."
	a.invalidatePracticeUnits()
	a.tools = &tools.Manager{
		Dir:  filepath.Join(a.dataDir, "tools"),
		HTTP: server.Client(),
		Assets: map[string]tools.Asset{
			tools.ExtDict: {
				URLs: []string{server.URL + "/ext.json.gz"}, SHA256: sum,
				Dir: "dict", Entry: "ext.json.gz", Size: int64(len(pack)),
			},
		},
	}

	tt := newTester(a, 1120, 760)
	tt.Frame()
	if err := tt.Click("Santa"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("词典里没有这个词") {
		t.Fatalf("missing word card: %v", tt.Texts())
	}
	if err := tt.Click("下载扩展词库"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.page != pageSettings || a.settingsTab != settingsLearn {
		t.Fatalf("download link opened page %v tab %v, want settings/学习与生词", a.page, a.settingsTab)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.settingsReveal != "" {
		t.Fatal("settings reveal was not consumed")
	}
	if !tt.HasText("扩展词库") || !tt.HasText("未下载，约 0.0 MB") {
		t.Fatalf("extended dictionary row is missing: %v", tt.Texts())
	}
	download, ok := tt.AccessByRole(ui.RoleButton, "立即下载")
	if !ok || download.Bounds.Y < 0 || download.Bounds.Y+download.Bounds.H > 760 {
		t.Fatalf("download row is not revealed in the minimum window: %+v %v", download.Bounds, ok)
	}
	if err := tt.Click("立即下载"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if !dict.ExtensionReady() {
		t.Fatal("extended pack was not loaded after download")
	}
	if !tt.HasText("已下载") || !tt.HasText("扩展词库已下载。") {
		t.Fatalf("settings did not show the downloaded pack: %v", tt.Texts())
	}

	a.page = pageStudy
	a.settingsReveal = ""
	study := newTester(a, 1340, 900)
	study.Frame()
	study.Advance(300 * time.Millisecond)
	study.Frame()
	if err := study.Click("Santa"); err != nil {
		t.Fatal(err)
	}
	study.Frame()
	if !study.HasText("圣诞老人") || study.HasText("词典里没有这个词") {
		t.Fatalf("extended word card did not resolve Santa: %v", study.Texts())
	}
}
