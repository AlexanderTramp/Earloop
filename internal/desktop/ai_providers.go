package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"slices"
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

// Tabs of the AI & models settings page.
const (
	aiTabProviders = iota
	aiTabModels
	aiTabLocal
	aiTabUsage
)

// secretStore is the part of the keychain the app uses; tests replace it.
type secretStore interface {
	Get(name string) ([]byte, error)
	Set(name string, value []byte) error
	Delete(name string) error
}

// localKeyStore is a secret store whose keys can be listed and read locally
// without a system keychain prompt, such as the development key file.
type localKeyStore interface {
	secretStore
	keyAccounts() (map[string]bool, error)
}

// providerState is everything the AI settings page edits.
type providerState struct {
	settings providers.Settings
	tab      int

	// localKeys is true when the active store is the development key file;
	// storedKeys is that file's accounts as of loadProviders or the last
	// save/delete callback, so rendering never reads disk.
	localKeys  bool
	storedKeys map[string]bool

	// Editor: the provider being added or changed and its unsaved key.
	editing          string // provider id, "" when the list is shown
	isNew            bool
	editingConn      bool // true when editing connection fields of an existing provider
	showAdvanced     bool // true when preset name/URL fields are expanded during setup
	draft            providers.Provider
	key              string
	confirmDelete    bool
	addingModel      bool
	modelQuery       string
	modelInput       string
	modelInputHandle ui.Handle
	modelList        *ui.ListState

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
	return activeCredentials()
}

// hasStoredKey reports whether the provider has a key in the active store,
// using the provider's keychain metadata or the loaded development key-file
// account set. It never touches disk.
func (a *app) hasStoredKey(p providers.Provider) bool {
	if a.prov.localKeys {
		return a.prov.storedKeys[providers.KeyAccount(p.ID)]
	}
	return p.HasKey
}

// loadStoredKeys reads the development key file once and records which
// accounts exist. Other stores keep using the saved provider metadata.
func (a *app) loadStoredKeys() {
	if local, ok := a.keychain().(localKeyStore); ok {
		accounts, err := local.keyAccounts()
		a.prov.localKeys = true
		a.prov.storedKeys = accounts
		if err != nil {
			a.prov.storedKeys = map[string]bool{}
			a.reportError("无法读取开发版密钥文件：" + devSecretsNotice(err))
		}
		return
	}
	a.prov.localKeys = false
	a.prov.storedKeys = nil
}

// markStoredKey updates the in-memory file account set after a successful
// save or delete; keychain metadata stays in provider settings.
func (a *app) markStoredKey(id string, present bool) {
	if !a.prov.localKeys {
		return
	}
	if present {
		if a.prov.storedKeys == nil {
			a.prov.storedKeys = map[string]bool{}
		}
		a.prov.storedKeys[providers.KeyAccount(id)] = true
		return
	}
	delete(a.prov.storedKeys, providers.KeyAccount(id))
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
	a.loadStoredKeys()
	if saved, err := a.store.Get(providersKey); err == nil && saved != "" {
		_ = json.Unmarshal([]byte(saved), &a.prov.settings)
		if a.ensureDefaultModel("") {
			a.persistProviders()
		}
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
	p := providers.Provider{ID: providers.LegacyID, Name: hostOf(legacy.BaseURL), BaseURL: legacy.BaseURL}
	if !a.prov.localKeys {
		_, keyErr := a.keychain().Get(providers.KeyAccount(providers.LegacyID))
		p.HasKey = keyErr == nil
	}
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
	id := a.prov.settings.NewID(preset.ID)
	name := preset.Name
	if name != "" && id != preset.ID {
		if suffix, ok := strings.CutPrefix(id, preset.ID+"-"); ok {
			name = name + " " + suffix
		}
	}
	p := providers.Provider{ID: id, Name: name, PresetID: preset.ID, BaseURL: preset.BaseURL}
	a.openEditor(p, true)
}

func (a *app) openEditor(p providers.Provider, isNew bool) {
	pv := &a.prov
	pv.editing, pv.isNew, pv.draft, pv.key = p.ID, isNew, p, ""
	pv.adding, pv.confirmDelete, pv.addingModel = false, false, false
	pv.editingConn = false
	_, isPreset := providers.PresetByID(p.PresetID)
	pv.showAdvanced = !isPreset
	pv.modelQuery, pv.modelInput = "", ""
	pv.modelList = &ui.ListState{}
}

func (a *app) closeEditor() {
	a.prov.editing = ""
	a.prov.key = ""
	a.prov.confirmDelete = false
	a.prov.addingModel = false
	a.prov.editingConn = false
	a.prov.showAdvanced = false
}

// cancelConnectionEdit discards unsaved changes to an existing provider's
// connection fields and collapses the edit form.
func (a *app) cancelConnectionEdit() {
	pv := &a.prov
	if saved, ok := pv.settings.Find(pv.draft.ID); ok {
		pv.draft = saved
	}
	pv.key = ""
	pv.editingConn = false
}

// saveProviderAndClose saves the current editor draft, collapses the inline
// connection edit form, and reports the save.
func (a *app) saveProviderAndClose() {
	if a.saveProvider() {
		a.prov.editingConn = false
		a.notice = "已保存连接配置"
	}
}

// providerNeedsSetup reports whether the provider editor should show the
// guided first-time setup flow instead of the ready-to-pick model view.
func (a *app) providerNeedsSetup(p providers.Provider, preset providers.Preset) bool {
	if a.prov.isNew {
		return true
	}
	return !preset.Local && !a.hasStoredKey(p) && len(p.Models) == 0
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
		// File-mode keys are tracked in memory and on disk; only the system
		// keychain updates the shared HasKey metadata.
		if !a.prov.localKeys {
			d.HasKey = true
		}
		a.storeKey(d.ID, key)
	}
	pv.draft, pv.key = d, ""
	pv.settings.Upsert(d)
	pv.isNew = false
	a.persistProviders()
	return true
}

// storeKey puts a key in the active store without blocking the UI.
func (a *app) storeKey(id, key string) {
	var err error
	local := a.prov.localKeys
	a.keys.forget(id)
	a.background(func() {
		err = a.keychain().Set(providers.KeyAccount(id), []byte(key))
	}, func() {
		if err != nil {
			if local {
				a.reportError("密钥未能保存：" + devSecretsNotice(err))
			} else {
				a.reportError("密钥未能保存：" + err.Error())
			}
			return
		}
		a.keys.set(id, key)
		if local {
			a.markStoredKey(id, true)
		}
	})
}

// ensureDefaultModel keeps a valid default model selected whenever any
// configured provider has models, preferring preferProviderID first. It
// returns true if Default changed.
func (a *app) ensureDefaultModel(preferProviderID string) bool {
	if id, model, ok := providers.SplitRef(a.prov.settings.Default); ok {
		if p, found := a.prov.settings.Find(id); found && slices.Contains(p.Models, model) {
			return false
		}
	}
	if preferProviderID != "" {
		if p, found := a.prov.settings.Find(preferProviderID); found && len(p.Models) > 0 {
			a.prov.settings.Default = providers.Ref(p.ID, p.Models[0])
			return true
		}
	}
	for _, p := range a.prov.settings.Providers {
		if len(p.Models) > 0 {
			a.prov.settings.Default = providers.Ref(p.ID, p.Models[0])
			return true
		}
	}
	if a.prov.settings.Default != "" {
		a.prov.settings.Default = ""
		return true
	}
	return false
}

// deleteProvider forgets a provider, its key and every choice using it.
func (a *app) deleteProvider(id string) {
	a.prov.settings.Remove(id)
	a.ensureDefaultModel("")
	a.persistProviders()
	a.keys.forget(id)
	local := a.prov.localKeys
	var err error
	a.background(func() {
		err = a.keychain().Delete(providers.KeyAccount(id))
	}, func() {
		if err != nil {
			if local {
				a.reportError("密钥未能删除：" + devSecretsNotice(err))
			} else {
				a.reportError("密钥未能删除：" + err.Error())
			}
			return
		}
		if local {
			a.markStoredKey(id, false)
		}
	})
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
	opID := a.diagHookStart("other", diagAISourceModels)
	a.diagHookStep(opID, "请求中", "running", "", diagHookDepAI, "")
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		models, err = providers.FetchModels(ctx, nil, p.BaseURL, a.probeKey(p.ID, typed))
	}, func() {
		a.endBusy(key)
		a.diagAIFinish(opID, err)
		if err != nil {
			recordError(a.dataDir, "获取模型列表失败："+err.Error())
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
		a.ensureDefaultModel(current.ID)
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
	refs := []string{a.prov.settings.Default}
	for _, task := range providers.TaskNames {
		refs = append(refs, a.prov.settings.Tasks[task.ID])
	}
	for _, ref := range refs {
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
// When the provider has no models yet, it fetches the model list first so the
// user can verify a new provider in a single click. When adding a brand-new
// provider, the verified model is also selected as the active default.
func (a *app) testProvider() {
	typed := strings.TrimSpace(a.prov.key)
	wasNew := a.prov.isNew
	if !a.saveProvider() {
		return
	}
	p := a.prov.draft
	model := a.testModel(p)
	var fetched []string
	var took time.Duration
	var err error
	a.startBusy(p.ID, "正在测试连接…")
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		key := a.probeKey(p.ID, typed)
		if model == "" {
			fetched, err = providers.FetchModels(ctx, nil, p.BaseURL, key)
			if err != nil {
				return
			}
			if len(fetched) == 0 {
				err = fmt.Errorf("未获取到可用模型，请手动添加一个模型名后再测试")
				return
			}
			model = fetched[0]
		}
		took, err = providers.Check(ctx, nil, p.BaseURL, key, model)
	}, func() {
		a.endBusy(p.ID)
		if len(fetched) > 0 {
			if current, ok := a.prov.settings.Find(p.ID); ok {
				current.Models = mergeModels(fetched, current.Models)
				current.ModelsAt = time.Now().Unix()
				a.prov.settings.Upsert(current)
				if wasNew && model != "" {
					a.prov.settings.Default = providers.Ref(current.ID, model)
				} else {
					a.ensureDefaultModel(current.ID)
				}
				if a.prov.editing == p.ID {
					a.prov.draft = current
				}
				a.persistProviders()
			}
		}
		if err != nil {
			a.setFailure(p.ID, "连接失败："+err.Error())
			if len(a.prov.draft.Models) == 0 && a.prov.editing == p.ID {
				a.prov.addingModel = true
			}
			return
		}
		if (wasNew || a.prov.settings.Default == "") && model != "" {
			a.prov.settings.Default = providers.Ref(p.ID, model)
			a.persistProviders()
		}
		a.prov.editingConn = false
		a.setStatus(p.ID, fmt.Sprintf("连接正常 · %s · %d ms", model, took.Milliseconds()))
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
	if a.prov.settings.Default == "" {
		a.prov.settings.Default = providers.Ref(p.ID, name)
	}
	a.prov.draft = p
	a.prov.modelInput = ""
	a.prov.addingModel = false
	a.persistProviders()
	a.notice = "已添加 " + name
}

// removeModel removes a model from the provider being edited and clears any
// default or task assignments pointing to it.
func (a *app) removeModel(name string) {
	p, ok := a.prov.settings.Find(a.prov.draft.ID)
	if !ok {
		return
	}
	kept := make([]string, 0, len(p.Models))
	for _, m := range p.Models {
		if m != name {
			kept = append(kept, m)
		}
	}
	if len(kept) == len(p.Models) {
		return
	}
	p.Models = kept
	a.prov.settings.Upsert(p)
	ref := providers.Ref(p.ID, name)
	if a.prov.settings.Default == ref {
		a.prov.settings.Default = ""
	}
	a.ensureDefaultModel(p.ID)
	for task, assigned := range a.prov.settings.Tasks {
		if assigned == ref {
			delete(a.prov.settings.Tasks, task)
		}
	}
	a.prov.draft = p
	a.persistProviders()
	a.notice = "已移除 " + name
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
	p := providers.Provider{ID: a.prov.settings.NewID(preset), Name: c.Name, PresetID: preset, BaseURL: strings.TrimRight(c.BaseURL, "/"), HasKey: c.Key != "" && !a.prov.localKeys}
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
