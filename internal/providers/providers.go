// Package providers manages the AI services the app can talk to: which are
// configured, which models they offer and which model serves which task. It
// holds no secrets; keys live in the system keychain under KeyAccount.
package providers

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// Tasks the assistant performs. A task without its own model follows Default.
const (
	TaskTranslate = "translate"
	TaskExplain   = "explain"
	TaskGrammar   = "grammar"
	TaskAsk       = "ask"
	TaskFeedback  = "feedback"
	TaskShadow    = "shadow"
	TaskOverview  = "overview"
)

// TaskNames lists the tasks in display order with their labels.
var TaskNames = []struct{ ID, Name, Hint string }{
	{TaskTranslate, "翻译", "逐句翻译，适合速度快、价格低的模型"},
	{TaskExplain, "查词释义", "点词时说明这个词在句子里的意思，一句话，用便宜的模型即可"},
	{TaskGrammar, "语法分析", "一句一句分析字幕的句子结构，要写得准，用够聪明的模型"},
	{TaskAsk, "节目摘要", "把订阅单集的简介概括成一句话"},
	{TaskFeedback, "回答点评", "给口头回答打分、指出问题，要写得准，用够聪明的模型"},
	{TaskShadow, "跟读点评", "点评跟读录音并给出改法；支持音频输入的模型（如 Gemini、GPT-4o-audio）可直接听音校准评分"},
	{TaskOverview, "精听", "整理整集的重点词汇、难点词汇、专业词汇、长难句、表达和听音难点，要写得准，用够聪明的模型"},
}

// Provider is one configured AI service speaking OpenAI Chat Completions.
type Provider struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	PresetID string   `json:"preset,omitempty"`
	BaseURL  string   `json:"baseURL"`
	HasKey   bool     `json:"hasKey,omitempty"`
	Models   []string `json:"models,omitempty"`
	// ModelsAt is when Models was last fetched (Unix seconds).
	ModelsAt int64 `json:"modelsAt,omitempty"`
}

// Settings is everything persisted about AI services. Model references are
// "provider/model" strings, as magpie writes them.
type Settings struct {
	Providers []Provider        `json:"providers"`
	Default   string            `json:"default,omitempty"`
	Tasks     map[string]string `json:"tasks,omitempty"`
}

// LegacyID is the provider migrated from the single-service configuration.
const LegacyID = "legacy"

// KeyAccount is the keychain account holding a provider's API key.
func KeyAccount(id string) string {
	if id == LegacyID {
		return "ai-api-key"
	}
	return "ai-key-" + id
}

// Ref builds a "provider/model" reference.
func Ref(providerID, model string) string { return providerID + "/" + model }

// SplitRef splits a reference at its first slash: model names may contain
// slashes (OpenRouter's), provider ids never do.
func SplitRef(ref string) (providerID, model string, ok bool) {
	providerID, model, ok = strings.Cut(ref, "/")
	return providerID, model, ok && providerID != "" && model != ""
}

// Find returns the provider with the id.
func (s Settings) Find(id string) (Provider, bool) {
	for _, p := range s.Providers {
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}

// RefFor is the reference serving task: its own, else the default.
func (s Settings) RefFor(task string) string {
	if ref := s.Tasks[task]; ref != "" {
		return ref
	}
	return s.Default
}

// Resolve finds the provider and model serving task, or says what is missing.
func (s Settings) Resolve(task string) (Provider, string, error) {
	ref := s.RefFor(task)
	if ref == "" {
		return Provider{}, "", fmt.Errorf("还没有选择模型")
	}
	id, model, ok := SplitRef(ref)
	if !ok {
		return Provider{}, "", fmt.Errorf("模型设置无效：%s", ref)
	}
	p, ok := s.Find(id)
	if !ok {
		return Provider{}, "", fmt.Errorf("服务商「%s」已被删除，请重新选择模型", id)
	}
	return p, model, nil
}

// Upsert adds or replaces the provider with the same id.
func (s *Settings) Upsert(p Provider) {
	for i := range s.Providers {
		if s.Providers[i].ID == p.ID {
			s.Providers[i] = p
			return
		}
	}
	s.Providers = append(s.Providers, p)
}

// Remove deletes a provider and every model choice that pointed at it.
func (s *Settings) Remove(id string) {
	kept := s.Providers[:0:0]
	for _, p := range s.Providers {
		if p.ID != id {
			kept = append(kept, p)
		}
	}
	s.Providers = kept
	stale := func(ref string) bool { got, _, _ := SplitRef(ref); return got == id }
	if stale(s.Default) {
		s.Default = ""
	}
	for task, ref := range s.Tasks {
		if stale(ref) {
			delete(s.Tasks, task)
		}
	}
}

// SetTask assigns a model to a task; an empty ref makes it follow Default.
func (s *Settings) SetTask(task, ref string) {
	if ref == "" {
		delete(s.Tasks, task)
		return
	}
	if s.Tasks == nil {
		s.Tasks = map[string]string{}
	}
	s.Tasks[task] = ref
}

// NewID makes an unused, slash-free provider id from a preset id.
func (s Settings) NewID(base string) string {
	if base == "" {
		base = "custom"
	}
	id := base
	for n := 2; ; n++ {
		if _, taken := s.Find(id); !taken && id != LegacyID {
			return id
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
}

// ModelRef is a selectable model across all providers.
type ModelRef struct {
	Provider Provider
	Model    string
}

// Ref is the "provider/model" reference.
func (m ModelRef) Ref() string { return Ref(m.Provider.ID, m.Model) }

// AllModels lists every known model of every provider that matches query,
// by provider then name. The query matches the reference case-insensitively.
func (s Settings) AllModels(query string) []ModelRef {
	query = strings.ToLower(strings.TrimSpace(query))
	var out []ModelRef
	for _, p := range s.Providers {
		for _, m := range p.Models {
			ref := ModelRef{p, m}
			if query == "" || strings.Contains(strings.ToLower(ref.Ref()+" "+p.Name), query) {
				out = append(out, ref)
			}
		}
	}
	return out
}

// ValidateBaseURL reports whether raw is an http(s) address.
func ValidateBaseURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("请填写有效的服务地址，例如 https://api.example.com/v1")
	}
	return nil
}

// SortModels orders model names for display.
func SortModels(models []string) []string {
	out := append([]string(nil), models...)
	sort.Strings(out)
	return out
}
