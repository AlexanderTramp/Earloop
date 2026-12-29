package desktop

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	for _, label := range []string{"添加服务商", "DeepSeek", "获取 API Key"} {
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
	if err := tt.Click("保存并连接"); err != nil {
		t.Fatal(err)
	}
	p, ok := a.prov.settings.Find("custom")
	if !ok || len(p.Models) != 2 || !p.HasKey || p.BaseURL != srv.URL+"/v1" {
		t.Fatalf("provider after connecting: %+v", p)
	}
	if string(secrets[providers.KeyAccount("custom")]) != "sk-secret" {
		t.Fatal("the key must be stored in the keychain")
	}
	if saved, _ := a.store.Get(providersKey); saved == "" || containsAny(saved, "sk-secret") {
		t.Fatalf("settings must persist without the key: %s", saved)
	}
	if got := a.prov.status["custom"]; !strings.HasPrefix(got, "连接正常") {
		t.Fatalf("status = %q", got)
	}
	if err := tt.Click("模型 smart"); err != nil {
		t.Fatal(err)
	}
	if a.prov.settings.Default != "custom/smart" {
		t.Fatalf("default = %q", a.prov.settings.Default)
	}
	// A rejected key is reported, not swallowed.
	secrets[providers.KeyAccount("custom")] = []byte("wrong")
	a.keys.forget("custom") // the session remembers the key it read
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
	for _, step := range []string{"编辑服务商 DeepSeek", "更多服务商操作", "删除服务商", "确认删除并清除密钥"} {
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

// TestConnectionWithoutModelsAutoFetches verifies that clicking 保存并连接 on a
// provider with no models yet fetches models automatically and runs the check
// in one step, and reports a clear error when /models is unavailable.
func TestConnectionWithoutModelsAutoFetches(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			w.Write([]byte(`{"data":[{"id":"deepseek-flash"},{"id":"deepseek-v4-pro"}]}`))
			return
		}
		w.Write([]byte(`{"choices":[]}`))
	}))
	defer srv.Close()

	a, _ := newProviderApp(t)
	a.prov.settings = providers.Settings{Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: srv.URL + "/v1"}}}
	tt := newTester(a, 1340, 900)
	for _, step := range []string{"编辑服务商 P", "保存并连接"} {
		if err := tt.Click(step); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	if got := a.prov.status["p"]; !strings.HasPrefix(got, "连接正常") {
		t.Fatalf("status = %q", got)
	}
	p, _ := a.prov.settings.Find("p")
	if len(p.Models) != 2 || a.prov.settings.Default == "" {
		t.Fatalf("expected auto-fetched models and default, got models=%v default=%q", p.Models, a.prov.settings.Default)
	}

	// When /models is not supported, testing fails cleanly without crashing
	// and opens the manual model input so the user knows the next step.
	emptySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer emptySrv.Close()
	b, _ := newProviderApp(t)
	b.prov.settings = providers.Settings{Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: emptySrv.URL + "/v1", HasKey: true}}}
	tt2 := newTester(b, 1340, 900)
	for _, step := range []string{"编辑服务商 P", "测试连接"} {
		if err := tt2.Click(step); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	if got := b.prov.status["p"]; !strings.HasPrefix(got, "连接失败") {
		t.Fatalf("status = %q", got)
	}
	if !b.prov.addingModel {
		t.Fatal("failed fetch with no models should open manual model entry")
	}
}

func TestProviderEditorProgressiveDisclosureAndRemove(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		// 1. First-time preset setup shows only API Key + one primary CTA.
		setupApp, _ := newProviderApp(t)
		ttSetup := newTester(setupApp, size[0], size[1])
		for _, step := range []string{"添加服务商", "DeepSeek"} {
			if err := ttSetup.Click(step); err != nil {
				t.Fatalf("%v %s: %v", size, step, err)
			}
		}
		ttSetup.Frame()
		if _, ok := ttSetup.Find("服务商地址"); ok {
			t.Fatalf("%v: preset setup should keep name/URL collapsed by default", size)
		}
		if _, ok := ttSetup.Find("保存并连接"); !ok {
			t.Fatalf("%v: setup must show single primary CTA 保存并连接", size)
		}
		settle(ttSetup)
		saveScreenshot(t, ttSetup, "provider-setup-light", size)

		// 2. Configured provider starts in calm ready state focusing on default model.
		a, _ := newProviderApp(t)
		a.prov.settings = providers.Settings{
			Providers: []providers.Provider{{
				ID:       "deepseek",
				Name:     "DeepSeek",
				PresetID: "deepseek",
				BaseURL:  "https://api.deepseek.com/v1",
				HasKey:   true,
				Models:   []string{"deepseek-flash", "deepseek-v4-pro"},
			}},
		}
		a.prov.status = map[string]string{"deepseek": "连接正常 · deepseek-flash · 247 ms"}
		tt := newTester(a, size[0], size[1])
		if err := tt.Click("编辑服务商 DeepSeek"); err != nil {
			t.Fatalf("%v: %v", size, err)
		}
		tt.Frame()
		if _, ok := tt.Find("保存"); ok {
			t.Fatalf("%v: configured provider should not show a red 保存 button until 修改配置 is clicked", size)
		}
		if !tt.HasText("未选择") || !tt.HasText("设为默认") {
			t.Fatalf("%v: unselected models should clearly show 未选择 and 设为默认: %v", size, tt.Texts())
		}
		if _, ok := tt.Find("搜索模型"); ok {
			t.Fatalf("%v: search input should stay hidden for short model lists", size)
		}
		if _, ok := tt.Find("手动添加模型"); ok {
			t.Fatalf("%v: manual model input should stay hidden until toggled", size)
		}
		if tt.HasText("AI 生成缓存") {
			t.Fatalf("%v: global cache section should not appear inside provider editor", size)
		}
		settle(tt)
		saveScreenshot(t, tt, "provider-ready-unselected", size)

		// Click a model to make it default immediately.
		if err := tt.Click("模型 deepseek-flash"); err != nil {
			t.Fatalf("%v: %v", size, err)
		}
		tt.Frame()
		if !tt.HasText("当前默认") {
			t.Fatalf("%v: chosen model should show 当前默认", size)
		}
		settle(tt)
		saveScreenshot(t, tt, "provider-ready-selected", size)

		tt.SetDark(true)
		settle(tt)
		saveScreenshot(t, tt, "provider-ready-dark", size)
		tt.SetDark(false)
		settle(tt)

		// Expand connection edit form from the 更多 menu and collapse on save.
		if err := tt.Click("更多服务商操作"); err != nil {
			t.Fatalf("%v: %v", size, err)
		}
		if err := tt.Click("修改配置"); err != nil {
			t.Fatalf("%v: %v", size, err)
		}
		tt.Frame()
		if _, ok := tt.Find("服务商地址"); !ok {
			t.Fatalf("%v: 修改配置 must expand connection form", size)
		}
		settle(tt)
		saveScreenshot(t, tt, "provider-edit-conn", size)
		if err := tt.Click("保存"); err != nil {
			t.Fatalf("%v: %v", size, err)
		}
		tt.Frame()
		if a.prov.editingConn {
			t.Fatalf("%v: saving connection edits must collapse back to summary bar", size)
		}

		// Open manual add from the 更多 menu, type a model name, and add it.
		if err := tt.Click("更多服务商操作"); err != nil {
			t.Fatalf("%v: %v", size, err)
		}
		if err := tt.Click("手动添加模型"); err != nil {
			t.Fatalf("%v: %v", size, err)
		}
		if err := tt.Click("手动添加模型"); err != nil {
			t.Fatalf("%v: %v", size, err)
		}
		tt.Type("deepseek-reasoner")
		if err := tt.Click("添加"); err != nil {
			t.Fatalf("%v: %v", size, err)
		}
		tt.Frame()
		if a.prov.addingModel {
			t.Fatalf("%v: manual add row should collapse after adding", size)
		}
		if !tt.HasText("deepseek-reasoner") {
			t.Fatalf("%v: newly added model should appear", size)
		}

		// Removing the default model removes it and automatically falls back to
		// another available model so the user is never left without a default.
		a.removeModel("deepseek-flash")
		tt.Frame()
		if a.prov.settings.Default != "deepseek/deepseek-reasoner" {
			t.Fatalf("%v: removing default model must fall back to remaining model, got %q", size, a.prov.settings.Default)
		}
		if _, ok := tt.Find("模型 deepseek-flash"); ok {
			t.Fatalf("%v: removed model row must disappear", size)
		}
		if cur, _ := a.prov.settings.Find("deepseek"); len(cur.Models) != 2 {
			t.Fatalf("%v: expected 2 remaining models, got %v", size, cur.Models)
		}

		// With more than 5 models, the search field appears and filters.
		p, _ := a.prov.settings.Find("deepseek")
		p.Models = []string{"m1", "m2", "m3", "m4", "m5", "m6-special"}
		a.prov.settings.Upsert(p)
		a.prov.draft = p
		tt.Frame()
		if err := tt.Click("搜索模型"); err != nil {
			t.Fatalf("%v: search field should appear with >5 models: %v", size, err)
		}
		tt.Type("special")
		tt.Frame()
		if !tt.HasText("m6-special") || tt.HasText("m1") {
			t.Fatalf("%v: search must filter model list: %v", size, tt.Texts())
		}
	}
}

// Every action of the provider editor answers directly without duplicate
// status lines: editing connection saves and folds cleanly, choosing a model
// sets default immediately, and a fetch in flight disables sibling actions.
func TestProviderEditorAnswersEachClick(t *testing.T) {
	a, _ := newProviderApp(t)
	a.prov.settings = providers.Settings{Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: "http://127.0.0.1:1/v1", Models: []string{"fast", "smart"}}}}
	tt := newTester(a, 1340, 900)
	if err := tt.Click("编辑服务商 P"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("更多服务商操作"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("修改配置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.prov.editingConn || a.notice != "已保存连接配置" {
		t.Fatalf("saving must collapse the form and report: editingConn=%v notice=%q", a.prov.editingConn, a.notice)
	}
	if err := tt.Click("模型 smart"); err != nil {
		t.Fatal(err)
	}
	if a.prov.settings.Default != "p/smart" || a.notice != "默认模型：smart" {
		t.Fatalf("choosing a model must say so: %q %q", a.prov.settings.Default, a.notice)
	}

	a.startBusy(modelsKey("p"), "正在获取模型…")
	tt.Frame()
	if !tt.HasText("获取中…") {
		t.Fatal("a fetch in flight must show status in the model header")
	}
	if testBtn, ok := tt.AccessByRole(ui.RoleButton, "测试连接"); !ok || !testBtn.Disabled {
		t.Fatal("the other buttons of the editor wait for the fetch")
	}
	a.endBusy(modelsKey("p"))
	a.setFailure(modelsKey("p"), "获取失败：服务商拒绝了请求")
	if a.err != "获取失败：服务商拒绝了请求" {
		t.Fatalf("a failed fetch must be an error notice: %q", a.err)
	}
}

func TestEnsureDefaultModelOnLoadTestAndDelete(t *testing.T) {
	// Loading saved settings that have models but no Default selects the first model.
	a, _ := newProviderApp(t)
	a.prov.settings = providers.Settings{
		Providers: []providers.Provider{
			{ID: "deepseek", Name: "DeepSeek", BaseURL: "https://api.deepseek.com/v1", HasKey: true, Models: []string{"deepseek-flash", "deepseek-v4-pro"}},
			{ID: "openai", Name: "OpenAI", BaseURL: "https://api.openai.com/v1", HasKey: true, Models: []string{"gpt-4o-mini"}},
		},
	}
	a.persistProviders()
	a.loadProviders()
	if a.prov.settings.Default != "deepseek/deepseek-flash" {
		t.Fatalf("loadProviders must pick a default model when empty, got %q", a.prov.settings.Default)
	}

	// Deleting the default provider falls back to the next provider with models.
	a.deleteProvider("deepseek")
	if a.prov.settings.Default != "openai/gpt-4o-mini" {
		t.Fatalf("deleteProvider must fall back to remaining provider's model, got %q", a.prov.settings.Default)
	}

	// Testing a provider whose models already exist sets Default when empty.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"choices":[]}`))
	}))
	defer srv.Close()
	b, _ := newProviderApp(t)
	b.prov.settings = providers.Settings{
		Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: srv.URL + "/v1", HasKey: true, Models: []string{"m1", "m2"}}},
	}
	b.openEditor(b.prov.settings.Providers[0], false)
	b.testProvider()
	if b.prov.settings.Default != "p/m1" {
		t.Fatalf("testProvider must select the verified model when Default is empty, got %q", b.prov.settings.Default)
	}

	// Adding a second provider with the same preset disambiguates its name and
	// immediately selects its verified model as the default when connected.
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			w.Write([]byte(`{"data":[{"id":"deepseek-flash"},{"id":"deepseek-v4-pro"}]}`))
			return
		}
		w.Write([]byte(`{"choices":[]}`))
	}))
	defer srv2.Close()
	c, _ := newProviderApp(t)
	c.prov.settings = providers.Settings{
		Providers: []providers.Provider{{ID: "deepseek", Name: "DeepSeek", PresetID: "deepseek", BaseURL: "https://api.deepseek.com/v1", HasKey: true, Models: []string{"deepseek-flash"}}},
		Default:   "deepseek/deepseek-flash",
	}
	preset, _ := providers.PresetByID("deepseek")
	preset.BaseURL = srv2.URL + "/v1"
	c.startAdd(preset)
	if c.prov.draft.ID != "deepseek-2" || c.prov.draft.Name != "DeepSeek 2" {
		t.Fatalf("duplicate preset must get distinct name: id=%q name=%q", c.prov.draft.ID, c.prov.draft.Name)
	}
	c.prov.key = "sk-new"
	c.testProvider()
	if c.prov.settings.Default != "deepseek-2/deepseek-flash" {
		t.Fatalf("newly added and connected provider must select its model as default, got %q", c.prov.settings.Default)
	}
}
