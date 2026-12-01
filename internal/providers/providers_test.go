package providers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveFollowsDefaultAndTaskOverrides(t *testing.T) {
	s := Settings{Providers: []Provider{{ID: "deepseek", Name: "DeepSeek", BaseURL: "https://a/v1"}, {ID: "openrouter", Name: "OpenRouter", BaseURL: "https://b/v1"}}, Default: "deepseek/deepseek-chat"}
	s.SetTask(TaskTranslate, "openrouter/anthropic/claude-haiku")
	p, model, err := s.Resolve(TaskTranslate)
	if err != nil || p.ID != "openrouter" || model != "anthropic/claude-haiku" {
		t.Fatalf("a model name may contain slashes: %v %v %v", p.ID, model, err)
	}
	if p, model, _ = s.Resolve(TaskAsk); p.ID != "deepseek" || model != "deepseek-chat" {
		t.Fatalf("a task without its own model must follow the default: %v %v", p.ID, model)
	}
	s.Remove("openrouter")
	if _, ok := s.Tasks[TaskTranslate]; ok {
		t.Fatal("removing a provider must clear the choices pointing at it")
	}
	s.Remove("deepseek")
	if _, _, err = s.Resolve(TaskAsk); err == nil {
		t.Fatal("resolving with no model must say so")
	}
}

func TestTaskModelAssignment(t *testing.T) {
	s := Settings{Providers: []Provider{{ID: "a"}, {ID: "b"}}, Default: "a/default"}
	if p, m, err := s.Resolve(TaskAsk); err != nil || p.ID != "a" || m != "default" {
		t.Fatalf("%+v %s %v", p, m, err)
	}
	s.SetTask(TaskAsk, "b/special")
	if p, m, err := s.Resolve(TaskAsk); err != nil || p.ID != "b" || m != "special" {
		t.Fatalf("%+v %s %v", p, m, err)
	}
	s.SetTask(TaskAsk, "")
	if s.RefFor(TaskAsk) != s.Default {
		t.Fatal("did not restore default")
	}
	s.SetTask(TaskAsk, "b/special")
	s.Remove("b")
	if _, ok := s.Tasks[TaskAsk]; ok {
		t.Fatal("removed provider retained assignment")
	}
	s.SetTask(TaskAsk, "invalid")
	if _, _, err := s.Resolve(TaskAsk); err == nil {
		t.Fatal("invalid model accepted")
	}
	s.SetTask(TaskAsk, "missing/model")
	if _, _, err := s.Resolve(TaskAsk); err == nil {
		t.Fatal("missing provider accepted")
	}
	found := false
	for _, task := range TaskNames {
		if task.ID == TaskAsk {
			found = task.Name == "节目摘要"
		}
	}
	if !found {
		t.Fatal("ask task absent")
	}
}

func TestNewIDIsUniqueAndNeverLegacy(t *testing.T) {
	s := Settings{Providers: []Provider{{ID: "custom"}, {ID: "custom-2"}}}
	if id := s.NewID("custom"); id != "custom-3" {
		t.Fatal(id)
	}
	if id := s.NewID(LegacyID); id == LegacyID {
		t.Fatal("the legacy id is reserved for the migrated provider")
	}
}

func TestFetchModelsAndCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":{"message":"invalid key: bad"}}`))
			return
		}
		switch r.URL.Path {
		case "/v1/models":
			w.Write([]byte(`{"data":[{"id":"models/b"},{"id":"a"},{"id":"a"}]}`))
		case "/v1/chat/completions":
			w.Write([]byte(`{"choices":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	models, err := FetchModels(context.Background(), nil, srv.URL+"/v1/", "good")
	if err != nil || strings.Join(models, ",") != "a,b" {
		t.Fatalf("models must be de-duplicated, unprefixed and sorted: %v %v", models, err)
	}
	if _, err = FetchModels(context.Background(), nil, srv.URL+"/v1", "bad"); err == nil || !strings.Contains(err.Error(), "密钥被拒绝") || !strings.Contains(err.Error(), "invalid key: [redacted]") || strings.Contains(err.Error(), "bad") {
		t.Fatalf("a rejected key must be named as such: %v", err)
	}
	if _, err = Check(context.Background(), nil, srv.URL+"/v1/chat/completions", "good", "a"); err != nil {
		t.Fatalf("a base that already ends in the path must still work: %v", err)
	}
	if _, err = Check(context.Background(), nil, srv.URL+"/nope", "good", "a"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("a wrong address must report 404: %v", err)
	}
}

func TestDiscoverReadsCodexClaudeCodeAndEnvironment(t *testing.T) {
	home := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(".codex/config.toml", "model = \"x\"\n[model_providers.acme]\nname = \"Acme AI\"\nbase_url = \"https://acme.example/v1\"\nexperimental_bearer_token = \"acme-secret-token\"\n[projects.\"/tmp\"]\ntrust = \"trusted\"\n")
	write(".codex/auth.json", `{"OPENAI_API_KEY":"sk-openai-123456"}`)
	write(".claude/settings.json", `{"env":{"ANTHROPIC_BASE_URL":"https://api.moonshot.cn/anthropic","ANTHROPIC_AUTH_TOKEN":"sk-kimi-abcdef"}}`)
	env := map[string]string{"OPENAI_BASE_URL": "https://acme.example/v1/", "OPENAI_API_KEY": "from-env"}
	got := Discover(home, func(k string) string { return env[k] })
	byName := map[string]Candidate{}
	for _, c := range got {
		byName[c.Name] = c
	}
	if len(got) != 3 {
		t.Fatalf("the same address from two sources must collapse: %+v", got)
	}
	if c := byName["Acme AI"]; c.Key != "acme-secret-token" || c.Source != "Codex 配置" {
		t.Fatalf("codex provider: %+v", c)
	}
	if c := byName["OpenAI"]; c.PresetID != "openai" || c.Key != "sk-openai-123456" {
		t.Fatalf("codex login: %+v", c)
	}
	if c := byName["Kimi（月之暗面）"]; c.BaseURL != "https://api.moonshot.cn/v1" || c.Key != "sk-kimi-abcdef" {
		t.Fatalf("an Anthropic-style vendor address must become its OpenAI-style preset: %+v", c)
	}
	if m := byName["OpenAI"].MaskedKey(); strings.Contains(m, "openai-12") || !strings.HasSuffix(m, "3456") {
		t.Fatalf("keys must be masked: %s", m)
	}
}

func TestDiscoverIgnoresAnthropicOnlyAddresses(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(`{"env":{"ANTHROPIC_BASE_URL":"https://api.anthropic.com","ANTHROPIC_API_KEY":"k"}}`), 0600)
	if got := Discover(home, func(string) string { return "" }); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}
