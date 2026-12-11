package desktop

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/providers"
	"github.com/egoist/mygo/ui"
)

func newProviderApp(t *testing.T) (*app, fakeSecrets) {
	t.Helper()
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	secrets := fakeSecrets{}
	a := &app{store: s, current: -1, secrets: secrets, bookmarks: map[string]bool{}, prefs: defaultPreferences, page: pageSettings, settingsTab: settingsAI}
	return a, secrets
}

func TestProviderKeyLinkOpensThePresetPage(t *testing.T) {
	a, _ := newProviderApp(t)
	tester := newTester(a, 1340, 900)
	const keyURL = "https://platform.deepseek.com/api_keys"
	for _, label := range []string{"添加服务商", "DeepSeek", keyURL} {
		if err := tester.Click(label); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
	}
	if opened := tester.OpenedURLs(); len(opened) != 1 || opened[0] != keyURL {
		t.Fatalf("opened URLs = %v", opened)
	}
	if !tester.HasText("API Key") {
		t.Fatal("the provider editor should stay open")
	}
}

func TestAddProviderFetchModelsTestAndAssign(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/v1/models" {
			w.Write([]byte(`{"data":[{"id":"fast"},{"id":"smart"}]}`))
			return
		}
		w.Write([]byte(`{"choices":[]}`))
	}))
	defer srv.Close()
	a, secrets := newProviderApp(t)
	tt := newTester(a, 1340, 900)
	for _, step := range []string{"添加服务商", "preset-custom"} {
		if step == "preset-custom" {
			step = "自定义地址"
		}
		if err := tt.Click(step); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	for _, in := range []struct{ label, text string }{{"服务商名称", "Local"}, {"服务商地址", srv.URL + "/v1"}, {"服务商密钥", "sk-secret"}} {
		if err := tt.Click(in.label); err != nil {
			t.Fatal(err)
		}
		tt.Type(in.text)
	}
	if err := tt.Click("获取模型"); err != nil {
		t.Fatal(err)
	}
	p, ok := a.prov.settings.Find("custom")
	if !ok || len(p.Models) != 2 || !p.HasKey || p.BaseURL != srv.URL+"/v1" {
		t.Fatalf("provider after fetching: %+v", p)
	}
	if string(secrets[providers.KeyAccount("custom")]) != "sk-secret" {
		t.Fatal("the key must be stored in the keychain")
	}
	if saved, _ := a.store.Get(providersKey); saved == "" || containsAny(saved, "sk-secret") {
		t.Fatalf("settings must persist without the key: %s", saved)
	}
	if err := tt.Click("模型 smart"); err != nil {
		t.Fatal(err)
	}
	if a.prov.settings.Default != "custom/smart" {
		t.Fatalf("default = %q", a.prov.settings.Default)
	}
	if err := tt.Click("测试连接"); err != nil {
		t.Fatal(err)
	}
	if got := a.prov.status["custom"]; !strings.HasPrefix(got, "连接正常") {
		t.Fatalf("status = %q", got)
	}
	// A rejected key is reported, not swallowed.
	secrets[providers.KeyAccount("custom")] = []byte("wrong")
	a.keys.forget("custom")              // the session remembers the key it read
	tt.Advance(answerLife + time.Second) // the button shows 连接正常 until then
	tt.Frame()
	if err := tt.Click("测试连接"); err != nil {
		t.Fatal(err)
	}
	if got := a.prov.status["custom"]; !containsAny(got, "密钥被拒绝") {
		t.Fatalf("status = %q", got)
	}
	if err := tt.Click("返回服务商列表"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("模型分配"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("选择翻译的模型"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("选用 custom/fast"); err != nil {
		t.Fatal(err)
	}
	if got, _, err := a.prov.settings.Resolve(providers.TaskTranslate); err != nil || got.ID != "custom" || a.prov.settings.Tasks[providers.TaskTranslate] != "custom/fast" {
		t.Fatalf("translate must use its own model: %v", err)
	}
	if got, model, _ := a.prov.settings.Resolve(providers.TaskAsk); model != "smart" || got.ID != "custom" {
		t.Fatal("other tasks follow the default")
	}
}

func TestAssignOfflineTranslationWithoutChangingDefault(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, _ := newProviderApp(t)
		a.model.hasRuntime = func() bool { return true }
		a.prov.settings.Upsert(providers.Provider{ID: "test", Name: "Test", Models: []string{"cloud"}})
		a.prov.settings.Default = "test/cloud"
		tt := newTester(a, size[0], size[1])
		studyClick(t, tt, "模型分配")
		studyClick(t, tt, "选择默认模型的模型")
		if tt.HasText(offlineTranslationName) {
			t.Fatal("the general default cannot use a translation-only model")
		}
		studyClick(t, tt, "取消")
		studyClick(t, tt, "选择翻译的模型")
		wantTexts(t, tt, offlineTranslationName)
		settle(tt)
		saveScreenshot(t, tt, "offline-translation-picker", size)
		studyClick(t, tt, "选用"+offlineTranslationName)
		if a.model.running || a.componentAsk != nil {
			t.Fatal("assigning the model must not start a download or open a consent prompt")
		}
		a.loadProviders()
		if !a.prefersOfflineTranslation() || a.hasTranslationProvider() || a.prov.settings.Default != "test/cloud" {
			t.Fatalf("offline choice did not survive reload independently of the default: %+v", a.prov.settings)
		}
		if tr, _, err := a.translatorFor(); tr != nil || err == nil || !a.wantsOfflineModel() {
			t.Fatal("explicit offline assignment must bypass the online model and allow offline preparation")
		}
		tt.Frame()
		studyClick(t, tt, "跟随默认")
		if a.prefersOfflineTranslation() || !a.hasTranslationProvider() {
			t.Fatal("following the default must restore online translation")
		}
	}
}

func containsAny(s string, parts ...string) bool {
	for _, p := range parts {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

func TestDeleteProviderClearsKeyAndChoices(t *testing.T) {
	a, secrets := newProviderApp(t)
	a.prov.settings = providers.Settings{Providers: []providers.Provider{{ID: "deepseek", Name: "DeepSeek", BaseURL: "https://x/v1", HasKey: true, Models: []string{"m"}}}, Default: "deepseek/m", Tasks: map[string]string{providers.TaskAsk: "deepseek/m"}}
	secrets[providers.KeyAccount("deepseek")] = []byte("k")
	tt := newTester(a, 1340, 900)
	for _, step := range []string{"编辑服务商 DeepSeek", "删除", "确认删除并清除密钥"} {
		if err := tt.Click(step); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	if len(a.prov.settings.Providers) != 0 || a.prov.settings.Default != "" || a.prov.settings.Tasks[providers.TaskAsk] != "" || len(secrets) != 0 {
		t.Fatalf("provider, default model and key must all be gone: %+v %v", a.prov.settings, secrets)
	}
}

func TestLoadProvidersMigratesTheSingleServiceConfiguration(t *testing.T) {
	a, secrets := newProviderApp(t)
	if err := a.store.Set("ai-config", `{"baseURL":"https://api.example.com/v1","model":"old-model"}`); err != nil {
		t.Fatal(err)
	}
	secrets["ai-api-key"] = []byte("old-key")
	a.loadProviders()
	p, model, err := a.prov.settings.Resolve(providers.TaskExplain)
	if err != nil || p.ID != providers.LegacyID || model != "old-model" || !p.HasKey || p.Name != "api.example.com" {
		t.Fatalf("migration: %+v %q %v", p, model, err)
	}
	if string(a.providerKey(p.ID)) != "old-key" {
		t.Fatal("the old key must stay reachable under the legacy provider")
	}
	b, _ := newProviderApp(t)
	b.store = a.store
	b.loadProviders()
	if len(b.prov.settings.Providers) != 1 {
		t.Fatal("migrated settings must be saved")
	}
}

func TestImportCandidateCopiesServiceAndKey(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte("[model_providers.acme]\nname = \"Acme\"\nbase_url = \"https://acme.example/v1\"\nexperimental_bearer_token = \"tok-123456789\"\n"), 0600)
	t.Setenv("HOME", home)
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("OPENAI_BASE_URL", "")
	a, secrets := newProviderApp(t)
	tt := newTester(a, 1340, 900)
	if err := tt.Click("从本机导入"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("tok…6789") || tt.HasText("tok-123456789") {
		t.Fatal("the candidate's key must be shown masked")
	}
	if err := tt.Click("导入 Acme"); err != nil {
		t.Fatal(err)
	}
	p, ok := a.prov.settings.Find("custom")
	if !ok || p.BaseURL != "https://acme.example/v1" || !p.HasKey || string(secrets[providers.KeyAccount("custom")]) != "tok-123456789" {
		t.Fatalf("imported provider: %+v %v", p, secrets)
	}
	if err := tt.Click("从本机导入"); err != nil {
		t.Fatal(err)
	}
	if len(a.prov.imports) != 0 {
		t.Fatal("an address already added must not be offered again")
	}
}

// TestConnectionWithoutModelsSaysSo is the click that used to crash: testing
// a provider before any model was fetched wrote its message to a status map
// that did not exist yet.
func TestConnectionWithoutModelsSaysSo(t *testing.T) {
	a, _ := newProviderApp(t)
	a.prov.settings = providers.Settings{Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: "https://x/v1"}}}
	tt := newTester(a, 1340, 900)
	for _, step := range []string{"编辑服务商 P", "测试连接"} {
		if err := tt.Click(step); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	if got := a.prov.status["p"]; !strings.HasPrefix(got, "请先获取模型") {
		t.Fatalf("status = %q", got)
	}
}

// Every action of the provider editor answers on its own button, or in a
// notice, and none of them takes a line of the form: saving turns the button
// into 已保存 for a moment, a fetch in flight shows on the fetch button, and a
// failed fetch is an error notice.
func TestProviderEditorAnswersEachClick(t *testing.T) {
	a, _ := newProviderApp(t)
	a.prov.settings = providers.Settings{Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: "http://127.0.0.1:1/v1", Models: []string{"fast", "smart"}}}}
	tt := newTester(a, 1340, 900)
	if err := tt.Click("编辑服务商 P"); err != nil {
		t.Fatal(err)
	}
	form, _ := tt.Find("API Key")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "已保存"); !ok {
		t.Fatal("saving must show on the save button")
	}
	if again, _ := tt.Find("API Key"); again.Y != form.Y {
		t.Fatalf("the answer must not move the form: %v -> %v", form.Y, again.Y)
	}
	tt.Advance(answerLife + time.Second)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "保存"); !ok {
		t.Fatal("the save button must go back to its label")
	}
	if err := tt.Click("模型 smart"); err != nil {
		t.Fatal(err)
	}
	if a.prov.settings.Default != "p/smart" || a.notice != "默认模型：smart" {
		t.Fatalf("choosing a model must say so: %q %q", a.prov.settings.Default, a.notice)
	}

	a.startBusy(modelsKey("p"), "正在获取模型…")
	tt.Frame()
	if fetch, ok := tt.AccessByRole(ui.RoleButton, "获取中…"); !ok || !fetch.Disabled {
		t.Fatalf("a fetch in flight must show on its button and take no clicks: %+v", fetch)
	}
	if save, ok := tt.AccessByRole(ui.RoleButton, "保存"); !ok || !save.Disabled {
		t.Fatal("the other buttons of the editor wait for the fetch")
	}
	a.endBusy(modelsKey("p"))
	a.setFailure(modelsKey("p"), "获取失败：服务商拒绝了请求")
	if a.err != "获取失败：服务商拒绝了请求" {
		t.Fatalf("a failed fetch must be an error notice: %q", a.err)
	}
}
