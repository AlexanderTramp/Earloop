package providers

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Candidate is a service another tool on this computer is set up with.
type Candidate struct {
	Source   string // where it was found, for display
	Name     string
	PresetID string
	BaseURL  string
	Key      string
}

// MaskedKey shows enough of the key to recognise it and nothing more.
func (c Candidate) MaskedKey() string {
	switch r := []rune(c.Key); {
	case len(r) == 0:
		return "无密钥"
	case len(r) <= 8:
		return "••••"
	default:
		return string(r[:3]) + "…" + string(r[len(r)-4:])
	}
}

// anthropicHosts maps the Anthropic-style endpoints of vendors, and of the
// local magpie gateway, to the preset speaking the same service in OpenAI
// style. Other Anthropic-only addresses cannot be used here.
var anthropicHosts = map[string]string{
	"api.moonshot.cn":  "moonshot",
	"api.deepseek.com": "deepseek",
	"open.bigmodel.cn": "zhipu",
	"127.0.0.1:3425":   "magpie",
	"localhost:3425":   "magpie",
}

// Discover reads the settings of Codex and Claude Code under home, and the
// OpenAI environment variables, and returns the services they use that this
// app can talk to. It never writes anything.
func Discover(home string, getenv func(string) string) []Candidate {
	var found []Candidate
	found = append(found, fromCodex(home)...)
	found = append(found, fromClaudeCode(home)...)
	if key := getenv("OPENAI_API_KEY"); key != "" || getenv("OPENAI_BASE_URL") != "" {
		base := getenv("OPENAI_BASE_URL")
		if base == "" {
			base = "https://api.openai.com/v1"
		}
		found = append(found, Candidate{Source: "环境变量", Name: nameFor(base, "OpenAI"), BaseURL: base, Key: key})
	}
	return dedupe(found)
}

func nameFor(base, fallback string) string {
	for _, p := range Presets {
		if strings.TrimRight(p.BaseURL, "/") == strings.TrimRight(base, "/") {
			return p.Name
		}
	}
	if u, err := url.Parse(base); err == nil && u.Host != "" {
		return u.Host
	}
	return fallback
}

// dedupe keeps the first candidate for each address, preferring one with a key.
func dedupe(in []Candidate) []Candidate {
	var out []Candidate
	index := map[string]int{}
	for _, c := range in {
		k := strings.TrimRight(c.BaseURL, "/")
		if i, ok := index[k]; ok {
			if out[i].Key == "" {
				out[i].Key = c.Key
			}
			continue
		}
		index[k] = len(out)
		out = append(out, c)
	}
	return out
}

func fromCodex(home string) []Candidate {
	var out []Candidate
	if data, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml")); err == nil {
		for _, p := range modelProviders(string(data)) {
			if p["base_url"] == "" {
				continue
			}
			key := p["experimental_bearer_token"]
			if key == "" && p["env_key"] != "" {
				key = os.Getenv(p["env_key"])
			}
			name := p["name"]
			if name == "" {
				name = p["id"]
			}
			out = append(out, Candidate{Source: "Codex 配置", Name: name, BaseURL: p["base_url"], Key: key})
		}
	}
	if data, err := os.ReadFile(filepath.Join(home, ".codex", "auth.json")); err == nil {
		var auth struct {
			Key string `json:"OPENAI_API_KEY"`
		}
		if json.Unmarshal(data, &auth) == nil && auth.Key != "" {
			out = append(out, Candidate{Source: "Codex 登录", Name: "OpenAI", PresetID: "openai", BaseURL: "https://api.openai.com/v1", Key: auth.Key})
		}
	}
	return out
}

// modelProviders reads the [model_providers.<id>] tables of a Codex
// config.toml: the string values of each, plus the id. It understands only
// what that file uses, plain `key = "value"` lines.
func modelProviders(toml string) []map[string]string {
	var out []map[string]string
	var current map[string]string
	for _, line := range strings.Split(toml, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			current = nil
			header := strings.Trim(line, "[] ")
			if id, ok := strings.CutPrefix(header, "model_providers."); ok {
				current = map[string]string{"id": strings.Trim(id, `"'`)}
				out = append(out, current)
			}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if current == nil || !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			current[strings.TrimSpace(key)] = value[1 : len(value)-1]
		}
	}
	return out
}

func fromClaudeCode(home string) []Candidate {
	data, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	if err != nil {
		return nil
	}
	var settings struct {
		Env map[string]string `json:"env"`
	}
	if json.Unmarshal(data, &settings) != nil {
		return nil
	}
	u, err := url.Parse(settings.Env["ANTHROPIC_BASE_URL"])
	if err != nil || u.Host == "" {
		return nil
	}
	preset, ok := PresetByID(anthropicHosts[u.Host])
	if !ok {
		return nil
	}
	key := settings.Env["ANTHROPIC_AUTH_TOKEN"]
	if key == "" {
		key = settings.Env["ANTHROPIC_API_KEY"]
	}
	if preset.Local {
		// A local gateway's placeholder token is not worth carrying over.
		key = ""
	}
	return []Candidate{{Source: "Claude Code 配置", Name: preset.Name, PresetID: preset.ID, BaseURL: preset.BaseURL, Key: key}}
}
