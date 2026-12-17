package desktop

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"earloop/internal/providers"
	"github.com/egoist/mygo"
)

func newTestDevSecrets(t *testing.T, base string) *devFileSecrets {
	t.Helper()
	if !devFileKeysSupported(runtime.GOOS) {
		t.Skipf("dev key file is unsupported on %s", runtime.GOOS)
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	return newDevFileSecretsForPlatform(runtime.GOOS, func() (string, error) { return base, nil })
}

func TestDevFileSecretsReadWriteReopenDelete(t *testing.T) {
	base := filepath.Join(t.TempDir(), "config")
	s := newTestDevSecrets(t, base)
	idA, idB := providers.KeyAccount("deepseek"), providers.KeyAccount("openrouter")
	if _, err := s.Get(idA); !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Fatalf("missing key: %v", err)
	}
	if err := s.Set(idA, []byte("fake-key-a")); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(idB, []byte("fake-key-b")); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(idA, []byte("fake-key-a2")); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(base, devFileKeysDir, devFileKeysName)
	if info, err := os.Stat(filepath.Dir(path)); err != nil || info.Mode().Perm() != 0700 {
		t.Fatalf("directory permissions: %v %v", info, err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("file permissions: %v %v", info, err)
	}

	reopened := newTestDevSecrets(t, base)
	if got, err := reopened.Get(idA); err != nil || string(got) != "fake-key-a2" {
		t.Fatalf("reopened key A = %q, %v", got, err)
	}
	if got, err := reopened.Get(idB); err != nil || string(got) != "fake-key-b" {
		t.Fatalf("reopened key B = %q, %v", got, err)
	}
	if err := reopened.Delete(idA); err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.Get(idA); !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Fatalf("deleted key must be gone: %v", err)
	}
	if got, err := reopened.Get(idB); err != nil || string(got) != "fake-key-b" {
		t.Fatalf("other provider's key must remain: %q %v", got, err)
	}
	if err := reopened.Delete(idB); err != nil {
		t.Fatal(err)
	}
	again := newTestDevSecrets(t, base)
	if _, err := again.Get(idB); !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Fatalf("all keys must be gone: %v", err)
	}
	if err := again.Set(idA, []byte("fake-key-new")); err != nil {
		t.Fatal(err)
	}
	if got, err := again.Get(idA); err != nil || string(got) != "fake-key-new" {
		t.Fatalf("set after empty = %q %v", got, err)
	}
}

func TestDevFileSecretsRejectWidePermissionsAndSymlinks(t *testing.T) {
	t.Run("wide directory", func(t *testing.T) {
		base := t.TempDir()
		dir := filepath.Join(base, devFileKeysDir)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0755); err != nil {
			t.Fatal(err)
		}
		s := newTestDevSecrets(t, base)
		if err := s.Set("ai-key-p", []byte("fake")); !errors.Is(err, errDevSecretsDirPerms) {
			t.Fatalf("Set error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, devFileKeysName)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("no secret file may be created in a wide directory: %v", err)
		}
	})

	t.Run("wide file", func(t *testing.T) {
		base := t.TempDir()
		dir := filepath.Join(base, devFileKeysDir)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, devFileKeysName)
		const original = "{}\n"
		if err := os.WriteFile(path, []byte(original), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0644); err != nil {
			t.Fatal(err)
		}
		s := newTestDevSecrets(t, base)
		if _, err := s.Get("ai-key-p"); !errors.Is(err, errDevSecretsFilePerms) {
			t.Fatalf("Get error = %v", err)
		}
		if err := s.Set("ai-key-p", []byte("fake")); !errors.Is(err, errDevSecretsFilePerms) {
			t.Fatalf("Set error = %v", err)
		}
		if err := s.Delete("ai-key-p"); !errors.Is(err, errDevSecretsFilePerms) {
			t.Fatalf("Delete error = %v", err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != original {
			t.Fatalf("wide file must stay untouched: %q %v", got, err)
		}
	})

	t.Run("symlink directory", func(t *testing.T) {
		base := t.TempDir()
		target := filepath.Join(t.TempDir(), "elsewhere")
		if err := os.MkdirAll(target, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(base, devFileKeysDir)); err != nil {
			t.Fatal(err)
		}
		s := newTestDevSecrets(t, base)
		if _, err := s.Get("ai-key-p"); !errors.Is(err, errDevSecretsSymlink) {
			t.Fatalf("Get error = %v", err)
		}
		if err := s.Set("ai-key-p", []byte("fake")); !errors.Is(err, errDevSecretsSymlink) {
			t.Fatalf("Set error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(target, devFileKeysName)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("symlink target must stay untouched: %v", err)
		}
	})

	t.Run("symlink file", func(t *testing.T) {
		base := t.TempDir()
		dir := filepath.Join(base, devFileKeysDir)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(t.TempDir(), "real.json")
		const original = `{"ai-key-p":"ZmFrZQ=="}` + "\n"
		if err := os.WriteFile(target, []byte(original), 0600); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(dir, devFileKeysName)
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		s := newTestDevSecrets(t, base)
		if _, err := s.Get("ai-key-p"); !errors.Is(err, errDevSecretsSymlink) {
			t.Fatalf("Get error = %v", err)
		}
		if err := s.Set("ai-key-p", []byte("fake")); !errors.Is(err, errDevSecretsSymlink) {
			t.Fatalf("Set error = %v", err)
		}
		if err := s.Delete("ai-key-p"); !errors.Is(err, errDevSecretsSymlink) {
			t.Fatalf("Delete error = %v", err)
		}
		if got, err := os.ReadFile(target); err != nil || string(got) != original {
			t.Fatalf("symlink target must stay untouched: %q %v", got, err)
		}
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("symlink must remain a symlink: %v %v", info, err)
		}
	})
}

func TestDevFileSecretsCorruptFileIsNotOverwritten(t *testing.T) {
	base := t.TempDir()
	s := newTestDevSecrets(t, base)
	if err := s.Set("ai-key-p", []byte("fake")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(base, devFileKeysDir, devFileKeysName)
	const damaged = "{not json"
	if err := os.WriteFile(path, []byte(damaged), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("ai-key-p"); !errors.Is(err, errDevSecretsCorrupt) {
		t.Fatalf("Get error = %v", err)
	}
	if err := s.Set("ai-key-q", []byte("fake-q")); !errors.Is(err, errDevSecretsCorrupt) {
		t.Fatalf("Set error = %v", err)
	}
	if err := s.Delete("ai-key-p"); !errors.Is(err, errDevSecretsCorrupt) {
		t.Fatalf("Delete error = %v", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != damaged {
		t.Fatalf("damaged file must stay untouched: %q %v", got, err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != devFileKeysName {
		t.Fatalf("no temporary file may remain: %v", entries)
	}
}

func TestDevFileSecretsConcurrentUpdates(t *testing.T) {
	base := t.TempDir()
	s := newTestDevSecrets(t, base)
	const n = 16
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := string(rune('a' + i))
			name := providers.KeyAccount(id)
			if err := s.Set(name, []byte("fake-"+id)); err != nil {
				errs <- err
				return
			}
			if _, err := s.Get(name); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	reopened := newTestDevSecrets(t, base)
	for i := range n {
		id := string(rune('a' + i))
		if got, err := reopened.Get(providers.KeyAccount(id)); err != nil || string(got) != "fake-"+id {
			t.Fatalf("key %s = %q %v", id, got, err)
		}
	}
}

func TestDevFileKeysEnabledOnlyInDevOnSupportedPlatforms(t *testing.T) {
	base := t.TempDir()
	configDir := func() (string, error) { return base, nil }
	envOn := func(name string) string {
		if name == devFileKeysEnv {
			return "1"
		}
		return ""
	}
	if _, ok := credentialsForPlatform("darwin", true, envOn, configDir).(*devFileSecrets); !ok {
		t.Fatal("dev build with the switch on must use the dev file store")
	}
	for _, tc := range []struct {
		name  string
		goos  string
		isDev bool
		env   string
	}{
		{"production build", "darwin", false, "1"},
		{"switch off", "darwin", true, ""},
		{"switch not 1", "darwin", true, "true"},
		{"windows unsupported", "windows", true, "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			got := credentialsForPlatform(tc.goos, tc.isDev, func(string) string { return tc.env }, func() (string, error) {
				called = true
				return base, nil
			})
			if _, ok := got.(*devFileSecrets); ok {
				t.Fatal("must not use the dev file store")
			}
			if called {
				t.Fatal("must not look up the dev secrets directory")
			}
		})
	}
	unsupported := newDevFileSecretsForPlatform("windows", func() (string, error) {
		t.Fatal("configDir must not be called on an unsupported platform")
		return "", nil
	})
	if err := unsupported.Set("ai-key-p", []byte("fake")); !errors.Is(err, errDevSecretsUnsupported) {
		t.Fatalf("windows Set error = %v", err)
	}
	if _, err := unsupported.Get("ai-key-p"); !errors.Is(err, errDevSecretsUnsupported) {
		t.Fatalf("windows Get error = %v", err)
	}
}

func persistProviderSettingsForTest(t *testing.T, a *app, settings providers.Settings) {
	t.Helper()
	data, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.store.Set(providersKey, string(data)); err != nil {
		t.Fatal(err)
	}
}

func TestDevFileStoreDoesNotShowMissingKeyAsSaved(t *testing.T) {
	base := t.TempDir()
	s := newTestDevSecrets(t, base)
	a, _ := newProviderApp(t)
	a.secrets = s
	p := providers.Provider{ID: "p", Name: "P", BaseURL: "https://x/v1", HasKey: true}
	persistProviderSettingsForTest(t, a, providers.Settings{Providers: []providers.Provider{p}})
	a.loadProviders()
	if a.hasStoredKey(p) {
		t.Fatal("an empty dev store must not report a saved key")
	}
	tt := newTester(a, 1340, 900)
	if !tt.HasText("未设置密钥") || tt.HasText("已保存密钥") {
		t.Fatal("the list must not show a missing dev key as saved")
	}
	a.storeKey("p", "fake")
	if !a.hasStoredKey(p) {
		t.Fatal("a saved key in the dev store must count as saved")
	}
	tt = newTester(a, 1340, 900)
	if !tt.HasText("已保存密钥") {
		t.Fatal("the list must show the key after it is written")
	}
	// Rendering only reads memory: changing the file on disk must not change
	// the saved state until the next load or callback.
	path := filepath.Join(base, devFileKeysDir, devFileKeysName)
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.hasStoredKey(p) || !tt.HasText("已保存密钥") {
		t.Fatal("rendering must not read the key file from disk")
	}
}

func TestDevFileStoreLoadReportsReadableErrorsWithoutLeakingKey(t *testing.T) {
	const secret = "sk-fake-do-not-print-123456"
	cases := []struct {
		name    string
		damage  func(t *testing.T, path string)
		wantMsg string
	}{
		{
			name: "corrupt",
			damage: func(t *testing.T, path string) {
				if err := os.WriteFile(path, []byte(`{"ai-key-p":"`+secret+`"`), 0600); err != nil {
					t.Fatal(err)
				}
			},
			wantMsg: "损坏",
		},
		{
			name: "permissions",
			damage: func(t *testing.T, path string) {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(path, 0644); err != nil {
					t.Fatal(err)
				}
			},
			wantMsg: "权限",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			s := newTestDevSecrets(t, base)
			if err := s.Set(providers.KeyAccount("p"), []byte(secret)); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(base, devFileKeysDir, devFileKeysName)
			tc.damage(t, path)
			a, _ := newProviderApp(t)
			a.secrets = s
			p := providers.Provider{ID: "p", Name: "P", BaseURL: "https://x/v1"}
			persistProviderSettingsForTest(t, a, providers.Settings{Providers: []providers.Provider{p}})
			a.loadProviders()
			if a.err == "" || !strings.Contains(a.err, "开发版密钥文件") || !strings.Contains(a.err, tc.wantMsg) {
				t.Fatalf("load error = %q", a.err)
			}
			if strings.Contains(a.err, secret) {
				t.Fatalf("load error leaked the stored key: %q", a.err)
			}
			if a.hasStoredKey(p) {
				t.Fatal("an unreadable key file must not report saved keys")
			}
			tt := newTester(a, 1340, 900)
			if !tt.HasText("未设置密钥") || tt.HasText(secret) {
				t.Fatal("the page must show no saved key or secret value")
			}
			a.openEditor(p, false)
			a.prov.key = "sk-typed-not-printed"
			if !a.saveProvider() {
				t.Fatal("saving settings should still be possible")
			}
			if a.err == "" || !strings.Contains(a.err, "密钥未能保存") || !strings.Contains(a.err, tc.wantMsg) {
				t.Fatalf("save error = %q", a.err)
			}
			if strings.Contains(a.err, secret) || strings.Contains(a.err, "sk-typed-not-printed") {
				t.Fatalf("save error leaked a key: %q", a.err)
			}
			if a.hasStoredKey(p) {
				t.Fatal("a failed save must not mark the key as saved")
			}
		})
	}
}

func TestDevFileStoreKeepsProviderEditingAndDeleteFlows(t *testing.T) {
	base := t.TempDir()
	s := newTestDevSecrets(t, base)
	a, _ := newProviderApp(t)
	a.secrets = s
	persistProviderSettingsForTest(t, a, providers.Settings{Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: "https://x/v1"}, {ID: "q", Name: "Q", BaseURL: "https://y/v1"}}})
	a.loadProviders()
	if err := s.Set(providers.KeyAccount("q"), []byte("fake-q")); err != nil {
		t.Fatal(err)
	}
	// A restart loads the account written before it.
	a.loadProviders()
	p, _ := a.prov.settings.Find("p")
	if a.hasStoredKey(p) {
		t.Fatal("p has no key yet")
	}
	q, _ := a.prov.settings.Find("q")
	if !a.hasStoredKey(q) {
		t.Fatal("q's key must be loaded from the file")
	}
	a.openEditor(p, false)
	a.prov.key = "fake-p"
	if !a.saveProvider() {
		t.Fatal("saving a new key failed")
	}
	if !a.hasStoredKey(p) {
		t.Fatal("a successful save must mark the key in memory")
	}
	if got := a.providerKey("p"); got != "fake-p" {
		t.Fatalf("stored key = %q", got)
	}
	a.openEditor(p, false)
	a.prov.key = ""
	if !a.saveProvider() {
		t.Fatal("saving with an empty key failed")
	}
	a.keys.forget("p")
	if got := a.providerKey("p"); got != "fake-p" {
		t.Fatalf("empty edit must keep the key: %q", got)
	}
	a.deleteProvider("p")
	if a.hasStoredKey(p) {
		t.Fatal("a successful delete must clear the key from memory")
	}
	if got := a.providerKey("p"); got != "" {
		t.Fatalf("deleted key must be gone: %q", got)
	}
	if got := a.providerKey("q"); got != "fake-q" {
		t.Fatalf("another provider's key must remain: %q", got)
	}
	if _, err := s.Get(providers.KeyAccount("p")); !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Fatalf("deleted provider key still in file: %v", err)
	}
	if !a.hasStoredKey(q) {
		t.Fatal("deleting one key must keep the other account in memory")
	}
}

func TestDevFileStorePreservesKeychainMetadataAcrossModeSwitchesAndRestarts(t *testing.T) {
	base := t.TempDir()
	keychain := fakeSecrets{}
	a, _ := newProviderApp(t)
	a.secrets = keychain
	a.loadProviders()

	add := func(target *app, p providers.Provider, key string) {
		t.Helper()
		target.openEditor(p, true)
		target.prov.key = key
		if !target.saveProvider() {
			t.Fatalf("save %s failed", p.ID)
		}
	}
	editExisting := func(target *app, id, key string) {
		t.Helper()
		p, ok := target.prov.settings.Find(id)
		if !ok {
			t.Fatalf("provider %s missing", id)
		}
		target.openEditor(p, false)
		target.prov.key = key
		if !target.saveProvider() {
			t.Fatalf("edit %s failed", id)
		}
	}
	restart := func(secrets secretStore) *app {
		t.Helper()
		b := &app{store: a.store, current: -1, secrets: secrets, bookmarks: map[string]bool{}, prefs: defaultPreferences, page: pageSettings, settingsTab: settingsAI}
		b.loadProviders()
		return b
	}
	provider := func(id string) providers.Provider {
		return providers.Provider{ID: id, Name: strings.ToUpper(id), BaseURL: "https://" + id + ".example/v1"}
	}

	// Keychain mode: A has a keychain key, B does not.
	add(a, provider("a"), "keychain-a")
	add(a, provider("b"), "")
	if p, _ := a.prov.settings.Find("a"); !p.HasKey || string(keychain[providers.KeyAccount("a")]) != "keychain-a" {
		t.Fatalf("keychain provider A = %+v %v", p, keychain)
	}
	if p, _ := a.prov.settings.Find("b"); p.HasKey {
		t.Fatalf("keychain provider B without key = %+v", p)
	}

	// Restart with the development key file enabled.
	fileStore := newTestDevSecrets(t, base)
	fileApp := restart(fileStore)
	if !fileApp.prov.localKeys {
		t.Fatal("restart with the dev file store must use local keys")
	}
	if p, _ := fileApp.prov.settings.Find("a"); !p.HasKey {
		t.Fatal("file mode must preserve A's keychain HasKey metadata")
	}
	if p, _ := fileApp.prov.settings.Find("a"); fileApp.hasStoredKey(p) {
		t.Fatal("A has no file key yet")
	}
	// Save new file keys for A (old keychain metadata true) and B (false).
	editExisting(fileApp, "a", "file-a")
	editExisting(fileApp, "b", "file-b")
	// Add C and import D in file mode.
	add(fileApp, provider("c"), "file-c")
	fileApp.prov.imports = []providers.Candidate{{Source: "test", Name: "D", PresetID: "custom", BaseURL: "https://d.example/v1", Key: "file-d"}}
	fileApp.importCandidate(0)
	importedID := "custom"
	if _, ok := fileApp.prov.settings.Find(importedID); !ok {
		t.Fatalf("imported provider id missing: %+v", fileApp.prov.settings)
	}
	if !fileApp.hasStoredKey(provider("a")) || !fileApp.hasStoredKey(provider("b")) || !fileApp.hasStoredKey(provider("c")) || !fileApp.hasStoredKey(provider(importedID)) {
		t.Fatal("saved and imported file keys must update memory")
	}
	if p, _ := fileApp.prov.settings.Find("a"); !p.HasKey {
		t.Fatalf("saving a file key must leave A's keychain metadata true: %+v", p)
	}
	for _, id := range []string{"b", "c", importedID} {
		if p, _ := fileApp.prov.settings.Find(id); p.HasKey {
			t.Fatalf("saving/importing a file key must not set %s HasKey=true: %+v", id, p)
		}
	}
	// Editing A with an empty key also keeps the metadata.
	pA, _ := fileApp.prov.settings.Find("a")
	fileApp.openEditor(pA, false)
	fileApp.prov.key = ""
	if !fileApp.saveProvider() {
		t.Fatal("empty edit failed")
	}
	if p, _ := fileApp.prov.settings.Find("a"); !p.HasKey {
		t.Fatalf("empty edit changed A's keychain metadata: %+v", p)
	}

	// Restart in file mode: saved accounts load from disk without clearing metadata.
	fileAgain := restart(newTestDevSecrets(t, base))
	if !fileAgain.prov.localKeys {
		t.Fatal("second file-mode restart must still use local keys")
	}
	for _, id := range []string{"a", "b", "c", importedID} {
		p, _ := fileAgain.prov.settings.Find(id)
		if !fileAgain.hasStoredKey(p) {
			t.Fatalf("%s must have a saved file key after restart", id)
		}
	}
	if got := fileAgain.providerKey("a"); got != "file-a" {
		t.Fatalf("file key A after restart = %q", got)
	}
	if p, _ := fileAgain.prov.settings.Find("a"); !p.HasKey {
		t.Fatal("A's keychain metadata must survive the file-mode restart")
	}

	// Restart back in keychain mode: file-only keys must not look saved.
	keychainAgain := restart(keychain)
	if keychainAgain.prov.localKeys {
		t.Fatal("keychain restart must not use local keys")
	}
	for _, id := range []string{"a", "b", "c", importedID} {
		p, _ := keychainAgain.prov.settings.Find(id)
		want := id == "a"
		if keychainAgain.hasStoredKey(p) != want {
			t.Fatalf("keychain mode %s saved=%v, want %v (provider %+v)", id, keychainAgain.hasStoredKey(p), want, p)
		}
	}
	for _, id := range []string{"b", "c", importedID} {
		if _, ok := keychain[providers.KeyAccount(id)]; ok {
			t.Fatalf("file-mode key %s leaked into the keychain", id)
		}
	}
}

func TestDevFileModeLegacyConfigDoesNotMarkFileKeyAsKeychainMetadata(t *testing.T) {
	base := t.TempDir()
	fileStore := newTestDevSecrets(t, base)
	if err := fileStore.Set(providers.KeyAccount(providers.LegacyID), []byte("legacy-file-key")); err != nil {
		t.Fatal(err)
	}
	a, _ := newProviderApp(t)
	if err := a.store.Set("ai-config", `{"baseURL":"https://api.example.com/v1","model":"old-model"}`); err != nil {
		t.Fatal(err)
	}
	a.secrets = fileStore
	a.loadProviders()
	p, model, err := a.prov.settings.Resolve(providers.TaskExplain)
	if err != nil || p.ID != providers.LegacyID || model != "old-model" {
		t.Fatalf("migration: %+v %q %v", p, model, err)
	}
	if p.HasKey {
		t.Fatalf("legacy file key must not set shared keychain metadata: %+v", p)
	}
	if !a.hasStoredKey(p) {
		t.Fatal("legacy file key must still be listed as present in file mode")
	}
	if got := a.providerKey(p.ID); got != "legacy-file-key" {
		t.Fatalf("legacy file key = %q", got)
	}
	// Restart back in keychain mode with an empty keychain: no false saved key.
	keychain := fakeSecrets{}
	keychainApp := &app{store: a.store, current: -1, secrets: keychain, bookmarks: map[string]bool{}, prefs: defaultPreferences, page: pageSettings, settingsTab: settingsAI}
	keychainApp.loadProviders()
	migrated, _ := keychainApp.prov.settings.Find(providers.LegacyID)
	if keychainApp.hasStoredKey(migrated) {
		t.Fatalf("legacy file key must not look saved in keychain mode: %+v", migrated)
	}
}
