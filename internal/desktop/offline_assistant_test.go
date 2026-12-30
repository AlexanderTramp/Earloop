package desktop

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"earloop/internal/assistant"
	"earloop/internal/library"
	"earloop/internal/study"
	"earloop/internal/translate"
)

func TestLegacyASRPreferencesMigrateToSmall(t *testing.T) {
	store, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	for _, legacy := range []string{"", "base", "base.en", "small.en", "unknown"} {
		if err := store.Set(preferencesKey, `{"model":"`+legacy+`"}`); err != nil {
			t.Fatal(err)
		}
		a := &app{store: store}
		a.loadPreferences()
		if a.prefs.Model != "small" {
			t.Fatalf("legacy model %q loaded as %q, want small", legacy, a.prefs.Model)
		}
	}

	if err := store.Set(preferencesKey, `{"model":"large-v3-turbo"}`); err != nil {
		t.Fatal(err)
	}
	a := &app{store: store}
	a.loadPreferences()
	if a.prefs.Model != "large-v3-turbo" {
		t.Fatalf("large-v3-turbo loaded as %q", a.prefs.Model)
	}
}

func TestOfflineAssistantServesAndCachesWordLookup(t *testing.T) {
	store, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		chunk, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{{
				"delta": map[string]string{"content": "“在此句中指改过自新的人。”"},
			}},
		})
		_, _ = w.Write([]byte("data: " + string(chunk) + "\n\ndata: [DONE]\n\n"))
	}))
	defer srv.Close()

	a := &app{store: store}
	a.offlineAI = offlineAssistant{
		running: true,
		model:   "/tmp/Qwen3.5-2B-Q4_K_M.gguf",
		client: assistant.Client{
			Config: assistant.Config{BaseURL: srv.URL, Model: "earloop-offline"},
			HTTP:   srv.Client(),
		},
		stop: func() {},
	}
	defer a.offlineAI.close()

	req := assistant.Request{Kind: "word", Word: "reformed", Segment: study.Segment{Text: "I'm a reformed winter hater."}}
	res, err := a.generateOfflineTextWithDiag("", translate.Bundled{}, "/tmp/Qwen3.5-2B-Q4_K_M.gguf", req, tidyNote)
	if err != nil {
		t.Fatalf("first offline generate: %v", err)
	}
	if res.Text != "在此句中指改过自新的人。" {
		t.Fatalf("got %q", res.Text)
	}
	// Second call must hit the local cache without hitting the local server again.
	res2, err := a.generateOfflineTextWithDiag("", translate.Bundled{}, "/tmp/Qwen3.5-2B-Q4_K_M.gguf", req, tidyNote)
	if err != nil || res2.Text != res.Text {
		t.Fatalf("cached generate = %q, %v", res2.Text, err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 server call with cache hit, got %d", calls)
	}
	a.offlineAI.close()
	if _, err := a.offlineAI.generate(context.Background(), translate.Bundled{}, "/tmp/Qwen3.5-2B-Q4_K_M.gguf", req); err != context.Canceled {
		t.Fatalf("closed offline assistant returned %v, want context.Canceled", err)
	}
}
