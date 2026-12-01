package desktop

import (
	"testing"

	"earloop/internal/providers"
)

func TestEveryLogoNamedIsShippedAndParses(t *testing.T) {
	names := map[string]bool{}
	for _, logo := range logoByPreset {
		names[logo] = true
	}
	for _, k := range logoByKeyword {
		names[k.logo] = true
	}
	for name := range names {
		if logoSVG(name) == nil {
			t.Errorf("logo %q is missing or is not a valid SVG", name)
		}
	}
}

func TestEveryPresetHasALogoExceptMagpie(t *testing.T) {
	for _, p := range providers.Presets {
		if got := logoName(p.ID, p.Name, p.BaseURL); got == "" && p.ID != "magpie" {
			t.Errorf("preset %s has no logo", p.ID)
		}
	}
}

func TestLogoIsRecognisedFromTheNameOrAddress(t *testing.T) {
	cases := []struct{ preset, name, url, want string }{
		{"", "My proxy", "https://api.deepseek.com/v1", "deepseek-color"},
		{"", "Claude Code", "", "claude-color"},
		{"", "OpenAI", "https://api.openai.com/v1", "openai"},
		{"", "OpenRouter", "https://openrouter.ai/api/v1", "openrouter"},
		{"openai", "anything", "http://gateway", "openai"},
		{"", "Home server", "http://192.168.1.2:8000/v1", ""},
	}
	for _, tc := range cases {
		if got := logoName(tc.preset, tc.name, tc.url); got != tc.want {
			t.Errorf("%+v: got %q, want %q", tc, got, tc.want)
		}
	}
}
