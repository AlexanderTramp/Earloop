package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"earloop/internal/library"
	"earloop/internal/providers"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const providersKey = "ai-providers"

// taskDefault names the model every task without its own model uses.
const taskDefault = "default"

// Tabs of the AI settings page.
const (
	aiTabProviders = iota
	aiTabModels
	aiTabUsage
)

// secretStore is the part of the keychain the app uses; tests replace it.
type secretStore interface {
	Get(name string) ([]byte, error)
	Set(name string, value []byte) error
	Delete(name string) error
}

// providerState is everything the AI settings page edits.
type providerState struct {
	settings providers.Settings
	tab      int

	// Editor: the provider being added or changed and its unsaved key.
	editing       string // provider id, "" when the list is shown
	isNew         bool
	draft         providers.Provider
	key           string
	confirmDelete bool
	modelQuery    string
	modelInput    string
	modelList     *ui.ListState

	// Preset chooser and import.
	adding  bool
	imports []providers.Candidate
	scanned bool

	// Model picker for one task.
	pickTask  string
	pickQuery string
	pickList  *ui.ListState

	// busy and status are keyed by the provider id for the connection
	// section and by modelsKey for the model section.
	busy   map[string]string // what it is doing
	status map[string]string // outcome of its last action

	usage     []library.UsageRow
	usageDays int // 0 means all time
}

func (a *app) keychain() secretStore {
	if a.secrets != nil {
		return a.secrets
	}
	return credentials
}

// providerKey reads a provider's key. It blocks on the keychain, so call it
// from a background goroutine. EARLOOP_AI_KEY (or the older MYGO_AI_KEY) overrides the keychain.
func (a *app) providerKey(id string) string {
	if key := firstEnv("EARLOOP_AI_KEY", "MYGO_AI_KEY"); key != "" {
		return key
	}
	if key, ok := a.keys.get(id); ok {
		return key
	}
	secret, err := a.keychain().Get(providers.KeyAccount(id))
	if err != nil {
		return ""
	}
	a.keys.set(id, string(secret))
	return string(secret)
}

// keyCache keeps the keys read from the keychain for the rest of the session.
// The system asks the user before it hands a key over, and every request
// (a translation batch, a word, a sentence's grammar) needs it, so asking
// once per request would be asking all the time. Safe from any goroutine.
type keyCache struct {
	mu   sync.Mutex
	keys map[string]string
}

func (k *keyCache) get(id string) (string, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	key, ok := k.keys[id]
	return key, ok
}

func (k *keyCache) set(id, key string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.keys == nil {
		k.keys = map[string]string{}
	}
	k.keys[id] = key
}

func (k *keyCache) forget(id string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.keys, id)
}

// loadProviders reads the saved services, turning a single-service
// configuration from an earlier version into the first provider.
func (a *app) loadProviders() {
	a.prov.settings = providers.Settings{}
	if saved, err := a.store.Get(providersKey); err == nil && saved != "" {
		_ = json.Unmarshal([]byte(saved), &a.prov.settings)
		return
	}
	old, err := a.store.Get("ai-config")
	if err != nil || old == "" {
		return
	}
	var legacy struct{ BaseURL, Model string }
	if json.Unmarshal([]byte(old), &legacy) != nil || legacy.BaseURL == "" {
		return
	}
	_, keyErr := a.keychain().Get(providers.KeyAccount(providers.LegacyID))
	p := providers.Provider{ID: providers.LegacyID, Name: hostOf(legacy.BaseURL), BaseURL: legacy.BaseURL, HasKey: keyErr == nil}
	if legacy.Model != "" {
		p.Models = []string{legacy.Model}
		a.prov.settings.Default = providers.Ref(p.ID, legacy.Model)
	}
	a.prov.settings.Providers = []providers.Provider{p}
	a.persistProviders()
}

func hostOf(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return u.Host
	}
	return raw
}

func (a *app) persistProviders() {
	data, err := json.Marshal(a.prov.settings)
	if err == nil {
		err = a.store.Set(providersKey, string(data))
	}
	if err != nil {
		a.reportError("AI 设置保存失败：" + err.Error())
	}
}

func (a *app) providerName(id string) string {
	if p, ok := a.prov.settings.Find(id); ok {
		return p.Name
	}
	return id
}

// startAdd opens the editor on a new provider made from a preset, or from
// nothing for a custom address.
func (a *app) startAdd(preset providers.Preset) {
	p := providers.Provider{ID: a.prov.settings.NewID(preset.ID), Name: preset.Name, PresetID: preset.ID, BaseURL: preset.BaseURL}
	a.openEditor(p, true)
}

func (a *app) openEditor(p providers.Provider, isNew bool) {
	pv := &a.prov
	pv.editing, pv.isNew, pv.draft, pv.key = p.ID, isNew, p, ""
	pv.adding, pv.confirmDelete = false, false
	pv.modelQuery, pv.modelInput = "", ""
	pv.modelList = &ui.ListState{}
}

func (a *app) closeEditor() {
	a.prov.editing = ""
	a.prov.key = ""
	a.prov.confirmDelete = false
}

// saveProvider validates the draft and stores it, with its key if one was typed.
func (a *app) saveProvider() bool {
	pv := &a.prov
	d := pv.draft
	d.BaseURL = strings.TrimRight(strings.TrimSpace(d.BaseURL), "/")
	d.Name = strings.TrimSpace(d.Name)
	if err := providers.ValidateBaseURL(d.BaseURL); err != nil {
		a.reportError(err.Error())
		return false
	}
	if d.Name == "" {
		d.Name = hostOf(d.BaseURL)
	}
	key := strings.TrimSpace(pv.key)
	if key != "" {
		d.HasKey = true
		a.storeKey(d.ID, key)
	}
	pv.draft, pv.key = d, ""
	pv.settings.Upsert(d)
	pv.isNew = false
	a.persistProviders()
	return true
}

// storeKey puts a key in the keychain without blocking the UI.
func (a *app) storeKey(id, key string) {
	var err error
	a.keys.forget(id)
	a.background(func() {
		if err = a.keychain().Set(providers.KeyAccount(id), []byte(key)); err == nil {
			a.keys.set(id, key)
		}
	}, func() {
		if err != nil {
			a.reportError("密钥未能存入系统钥匙串：" + err.Error())
		}
	})
}

// deleteProvider forgets a provider, its key and every choice using it.
func (a *app) deleteProvider(id string) {
	a.prov.settings.Remove(id)
	a.persistProviders()
	a.keys.forget(id)
	a.background(func() { _ = a.keychain().Delete(providers.KeyAccount(id)) }, func() {})
	a.closeEditor()
	a.notice = "已删除服务商。"
}

// probeKey is the key to test with: the one just typed, else the saved one.
func (a *app) probeKey(id, typed string) string {
	if typed != "" {
		return typed
	}
	return a.providerKey(id)
}

// fetchModels saves the draft, then asks the service for its model list.
func (a *app) fetchModels() {
	typed := strings.TrimSpace(a.prov.key)
	if !a.saveProvider() {
		return
	}
	p := a.prov.draft
	var models []string
	var err error
	key := modelsKey(p.ID)
	a.startBusy(key, "正在获取模型…")
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		models, err = providers.FetchModels(ctx, nil, p.BaseURL, a.probeKey(p.ID, typed))
	}, func() {
		a.endBusy(key)
		if err != nil {
			a.setFailure(key, "获取失败："+err.Error())
			return
		}
		current, ok := a.prov.settings.Find(p.ID)
		if !ok {
			return
		}
		current.Models = mergeModels(models, current.Models)
		current.ModelsAt = time.Now().Unix()
		a.prov.settings.Upsert(current)
		if a.prov.editing == p.ID {
			a.prov.draft = current
		}
		a.persistProviders()
		a.setStatus(key, fmt.Sprintf("已获取 %d 个模型", len(models)))
		a.flashAnswer("fetch-models", fmt.Sprintf("已获取 %d 个", len(models)))
	})
}

// mergeModels keeps models the user added by hand beside the fetched ones.
func mergeModels(fetched, existing []string) []string {
	seen := map[string]bool{}
	for _, m := range fetched {
		seen[m] = true
	}
	merged := append([]string(nil), fetched...)
	for _, m := range existing {
		if !seen[m] {
			merged = append(merged, m)
		}
	}
	return providers.SortModels(merged)
}

// testModel picks the model a connection test uses: one the provider already
// serves, else its first.
func (a *app) testModel(p providers.Provider) string {
	for _, ref := range []string{a.prov.settings.Default, a.prov.settings.Tasks[providers.TaskTranslate], a.prov.settings.Tasks[providers.TaskExplain], a.prov.settings.Tasks[providers.TaskGrammar], a.prov.settings.Tasks[providers.TaskAsk], a.prov.settings.Tasks[providers.TaskFeedback]} {
		if id, model, ok := providers.SplitRef(ref); ok && id == p.ID {
			return model
		}
	}
	if len(p.Models) > 0 {
		return p.Models[0]
	}
	return ""
}

// testProvider saves the draft and sends one tiny request to prove it works.
func (a *app) testProvider() {
	typed := strings.TrimSpace(a.prov.key)
	if !a.saveProvider() {
		return
	}
	p := a.prov.draft
	model := a.testModel(p)
	if model == "" {
		a.setFailure(p.ID, "请先获取模型，或手动添加一个模型名，再测试。")
		return
	}
	var took time.Duration
	var err error
	a.startBusy(p.ID, "正在测试连接…")
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		took, err = providers.Check(ctx, nil, p.BaseURL, a.probeKey(p.ID, typed), model)
	}, func() {
		a.endBusy(p.ID)
		if err != nil {
			a.setFailure(p.ID, "连接失败："+err.Error())
			return
		}
		a.setStatus(p.ID, fmt.Sprintf("连接正常 · %s · %d ms", model, took.Milliseconds()))
		a.flashAnswer("test-provider", fmt.Sprintf("连接正常 · %d ms", took.Milliseconds()))
	})
}

// modelsKey is the key of the model section of provider id in the maps of
// providerState.
func modelsKey(id string) string { return id + "/models" }

// working reports whether anything is under way for provider id, in either
// of its sections; its buttons then take no clicks.
func (pv *providerState) working(id string) bool {
	return pv.busy[id] != "" || pv.busy[modelsKey(id)] != ""
}

// setStatus records the outcome of the last action.
func (a *app) setStatus(key, text string) {
	if a.prov.status == nil {
		a.prov.status = map[string]string{}
	}
	a.prov.status[key] = text
}

// setFailure records an action that did not work and says so in a notice that
// stays until it is closed.
func (a *app) setFailure(key, text string) {
	a.setStatus(key, text)
	a.reportError(text)
}

func (a *app) startBusy(key, what string) {
	if a.prov.busy == nil {
		a.prov.busy = map[string]string{}
	}
	a.prov.busy[key] = what
	delete(a.prov.status, key)
}

func (a *app) endBusy(key string) { delete(a.prov.busy, key) }

// addModel adds a model name by hand, for services that list none.
func (a *app) addModel() {
	name := strings.TrimSpace(a.prov.modelInput)
	if name == "" || !a.saveProvider() {
		return
	}
	p, _ := a.prov.settings.Find(a.prov.draft.ID)
	p.Models = mergeModels(nil, append(p.Models, name))
	a.prov.settings.Upsert(p)
	a.prov.draft = p
	a.prov.modelInput = ""
	a.persistProviders()
	a.notice = "已添加 " + name
}

// chooseModel assigns ref to a task, or to the default for taskDefault.
func (a *app) chooseModel(task, ref string) {
	if task == taskDefault {
		a.prov.settings.Default = ref
	} else {
		a.prov.settings.SetTask(task, ref)
	}
	a.persistProviders()
}

// scanImports looks for services other tools on this computer use.
func (a *app) scanImports() {
	home, _ := os.UserHomeDir()
	a.prov.imports = nil
	for _, c := range providers.Discover(home, os.Getenv) {
		if !a.hasProviderAt(c.BaseURL) {
			a.prov.imports = append(a.prov.imports, c)
		}
	}
	a.prov.scanned = true
}

func (a *app) hasProviderAt(base string) bool {
	for _, p := range a.prov.settings.Providers {
		if strings.TrimRight(p.BaseURL, "/") == strings.TrimRight(base, "/") {
			return true
		}
	}
	return false
}

// importCandidate adds a discovered service as a provider.
func (a *app) importCandidate(i int) {
	if i < 0 || i >= len(a.prov.imports) {
		return
	}
	c := a.prov.imports[i]
	preset := c.PresetID
	p := providers.Provider{ID: a.prov.settings.NewID(preset), Name: c.Name, PresetID: preset, BaseURL: strings.TrimRight(c.BaseURL, "/"), HasKey: c.Key != ""}
	if c.Key != "" {
		a.storeKey(p.ID, c.Key)
	}
	a.prov.settings.Upsert(p)
	a.prov.imports = append(a.prov.imports[:i:i], a.prov.imports[i+1:]...)
	a.persistProviders()
	a.notice = "已导入「" + p.Name + "」。点开它获取模型。"
}

// reloadUsage loads the totals for the chosen period.
func (a *app) reloadUsage() {
	since := "0000-00-00"
	if a.prov.usageDays > 0 {
		since = time.Now().AddDate(0, 0, -(a.prov.usageDays - 1)).Format("2006-01-02")
	}
	rows, err := a.store.Usage(since)
	if err != nil {
		a.reportError(err.Error())
		return
	}
	a.prov.usage = rows
}

// recordUsage counts a finished generation against its provider and model.
func (a *app) recordUsage(p providers.Provider, model, task string, promptTokens, completionTokens int) {
	if err := a.store.AddUsage(time.Now().Format("2006-01-02"), p.ID, model, task, promptTokens, completionTokens); err != nil {
		a.reportError("用量未记录：" + err.Error())
	}
}

var _ secretStore = mygo.SecretsModule{}

// firstEnv returns the first of the named environment variables that is set.
func firstEnv(names ...string) string {
	for _, name := range names {
		if v := os.Getenv(name); v != "" {
			return v
		}
	}
	return ""
}
