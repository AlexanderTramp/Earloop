package desktop

import (
	"context"
	"errors"
	"path/filepath"
	"sync"

	"earloop/internal/assistant"
	"earloop/internal/translate"
	"github.com/egoist/mygo"
)

// offlineAssistant keeps one reusable local llama-server (Qwen3.5-2B) for
// lightweight offline study helpers (word/phrase context notes and sentence
// analysis) when no remote AI provider is configured.
type offlineAssistant struct {
	mu      sync.Mutex
	model   string
	client  assistant.Client
	stop    func()
	running bool
	closed  bool
}

func (o *offlineAssistant) generate(ctx context.Context, bundled translate.Bundled, modelPath string, req assistant.Request) (assistant.Result, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return assistant.Result{}, context.Canceled
	}
	if !o.running || o.model != modelPath {
		o.stopLocked()
		client, stop, err := bundled.StartClient(context.Background())
		if err != nil {
			return assistant.Result{}, err
		}
		o.client, o.stop, o.model, o.running = client, stop, modelPath, true
	}
	res, err := o.client.Generate(ctx, req, nil)
	if err != nil && ctx.Err() == nil && !o.closed {
		// Retry once in case the local llama-server exited unexpectedly.
		o.stopLocked()
		client, stop, startErr := bundled.StartClient(context.Background())
		if startErr != nil {
			return assistant.Result{}, err
		}
		o.client, o.stop, o.model, o.running = client, stop, modelPath, true
		res, err = o.client.Generate(ctx, req, nil)
	}
	return res, err
}

func (o *offlineAssistant) stopLocked() {
	if o.stop != nil {
		o.stop()
		o.stop = nil
	}
	o.running = false
	o.model = ""
}

func (o *offlineAssistant) close() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.closed = true
	o.stopLocked()
}

// offlineAssistantEngine returns the local Qwen3.5-2B engine when both the
// bundled llama-server runtime and the downloaded model are already present on
// disk. It never triggers a background download.
func (a *app) offlineAssistantEngine() (translate.Bundled, string, bool) {
	if !a.offlineRuntime() {
		return translate.Bundled{}, "", false
	}
	modelPath, ok := a.offlineModelPath()
	if !ok {
		return translate.Bundled{}, "", false
	}
	resources, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		return translate.Bundled{}, "", false
	}
	bundled, ok := translate.FindBundled(resources, modelPath)
	return bundled, modelPath, ok
}

func offlineAssistantConfig(modelPath string) assistant.Config {
	return assistant.Config{
		BaseURL: "earloop://offline-assistant",
		Model:   filepath.Base(modelPath),
	}
}

func (a *app) generateOfflineTextWithDiag(diagSource string, bundled translate.Bundled, modelPath string, request assistant.Request, tidy func(string) string) (assistant.Result, error) {
	cacheKey := assistant.CacheKey(offlineAssistantConfig(modelPath), request)
	if cached, err := a.store.AIResult(cacheKey); err == nil && cached != "" {
		return assistant.Result{Text: cached}, nil
	}
	var opID string
	if diagSource != "" {
		opID = a.diagHookStart("other", diagSource)
		a.diagHookStep(opID, "离线分析中", "running", "", diagHookDepAI, "")
	}
	result, err := a.offlineAI.generate(context.Background(), bundled, modelPath, request)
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
