package desktop

import (
	"context"
	"errors"
	"os"
	"runtime"

	"earloop/internal/assistant"
	"earloop/internal/providers"
	"github.com/egoist/mygo"
)

// generateText reuses cached text before reading a key or calling the model.
// Call from a worker: the keychain and model can both block.
func (a *app) generateText(provider providers.Provider, model string, request assistant.Request, tidy func(string) string) (assistant.Result, error) {
	return a.generateTextWithDiag("", provider, model, request, tidy)
}

// generateTextWithDiag is generateText with diagnostic tracking and error
// logging on cache misses. Pure cache hits record nothing.
func (a *app) generateTextWithDiag(diagSource string, provider providers.Provider, model string, request assistant.Request, tidy func(string) string) (assistant.Result, error) {
	config := assistant.Config{BaseURL: provider.BaseURL, Model: model}
	cacheKey := assistant.CacheKey(config, request)
	if cached, err := a.store.AIResult(cacheKey); err == nil && cached != "" {
		return assistant.Result{Text: cached}, nil
	}
	var opID string
	if diagSource != "" {
		opID = a.diagHookStart("other", diagSource)
		a.diagHookStep(opID, "请求中", "running", "", diagHookDepAI, "")
	}
	client := assistant.Client{Config: config, Key: a.providerKey(provider.ID)}
	result, err := client.Generate(context.Background(), request, nil)
	if err == nil {
		result.Text = tidy(result.Text)
		_ = a.store.SaveAIResult(cacheKey, result.Text)
	}
	if diagSource != "" {
		a.diagAIFinish(opID, err)
		if err != nil && !errors.Is(err, context.Canceled) {
			recordError(a.dataDir, diagSource+"失败："+formatAIErrorForLog(err))
		}
	}
	return result, err
}

// legacyKeychainService is the service earlier versions saved API keys under,
// from before the app was called Earloop.
const legacyKeychainService = "org.mygo.english-learning"

// credentials is the system keychain, where API keys live: under the app's own
// identifier, so the system names the app, not its old name, when it asks to
// open them. Keys saved under the old service move over the first time they
// are read.
var credentials secretStore = movingSecrets{current: mygo.Secrets, legacy: mygo.Secrets.Service(legacyKeychainService)}

// activeCredentials picks the development key file only in a development build
// with EARLOOP_DEV_FILE_KEYS=1 on a platform where 0700/0600 POSIX permissions
// are enforced; everything else keeps the system keychain.
func activeCredentials() secretStore {
	return credentialsForPlatform(runtime.GOOS, mygo.IsDev(), os.Getenv, os.UserConfigDir)
}

func credentialsForPlatform(goos string, isDev bool, getenv func(string) string, configDir func() (string, error)) secretStore {
	if isDev && getenv(devFileKeysEnv) == "1" && devFileKeysSupported(goos) {
		return newDevFileSecretsForPlatform(goos, configDir)
	}
	return credentials
}

// movingSecrets is a keychain that moves keys from an old service to the
// current one as they are asked for.
type movingSecrets struct{ current, legacy secretStore }

// Get returns the key from the current service, or moves it there from the
// legacy one.
func (m movingSecrets) Get(name string) ([]byte, error) {
	value, err := m.current.Get(name)
	if !errors.Is(err, mygo.ErrSecretNotFound) {
		return value, err
	}
	old, oldErr := m.legacy.Get(name)
	if oldErr != nil {
		return nil, err
	}
	if m.current.Set(name, old) == nil {
		_ = m.legacy.Delete(name)
	}
	return old, nil
}

// Set saves the key under the current service.
func (m movingSecrets) Set(name string, value []byte) error { return m.current.Set(name, value) }

// Delete removes the key from both services, so a removed key cannot come
// back from the old one.
func (m movingSecrets) Delete(name string) error {
	err := m.current.Delete(name)
	_ = m.legacy.Delete(name)
	return err
}
