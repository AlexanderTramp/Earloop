package desktop

import (
	"embed"
	"strings"

	"earloop/internal/providers"
	"github.com/egoist/mygo/ui"
)

// Brand logos of the AI services come from Lobe Icons (MIT, see
// logos/LICENSE), the same set magpie ships. Unlike the interface icons they
// keep their own colours: a logo is recognised by its colours.

//go:embed logos/*.svg
var logoFiles embed.FS

// logoByPreset names the logo of each preset service.
var logoByPreset = map[string]string{
	"deepseek": "deepseek-color", "moonshot": "kimi-color", "zhipu": "zhipu-color",
	"qwen": "qwen-color", "volcengine": "volcengine-color", "minimax": "minimax-color",
	"siliconflow": "siliconcloud-color", "openai": "openai", "gemini": "gemini-color",
	"xai": "xai", "mistral": "mistral-color", "groq": "groq", "together": "together-color",
	"openrouter": "openrouter", "ollama": "ollama", "lmstudio": "lmstudio",
}

// logoByKeyword recognises a service that was not added from a preset (found
// on this machine, or typed in) by words in its name or address. The first
// match wins.
var logoByKeyword = []struct{ keyword, logo string }{
	{"deepseek", "deepseek-color"}, {"moonshot", "kimi-color"}, {"kimi", "kimi-color"},
	{"bigmodel", "zhipu-color"}, {"zhipu", "zhipu-color"}, {"glm", "zhipu-color"},
	{"dashscope", "qwen-color"}, {"qwen", "qwen-color"}, {"volces", "volcengine-color"},
	{"doubao", "doubao-color"}, {"minimax", "minimax-color"}, {"siliconflow", "siliconcloud-color"},
	{"openrouter", "openrouter"}, {"openai", "openai"}, {"anthropic", "claude-color"},
	{"claude", "claude-color"}, {"codex", "codex-color"}, {"googleapis", "gemini-color"},
	{"gemini", "gemini-color"}, {"x.ai", "xai"}, {"grok", "xai"}, {"mistral", "mistral-color"},
	{"groq", "groq"}, {"together", "together-color"}, {"ollama", "ollama"}, {"lmstudio", "lmstudio"},
	{"lm studio", "lmstudio"},
}

// logoName picks the logo of a service, or "" when it has none.
func logoName(presetID, name, baseURL string) string {
	if logo, ok := logoByPreset[presetID]; ok {
		return logo
	}
	text := strings.ToLower(name + " " + hostOf(baseURL))
	for _, k := range logoByKeyword {
		if strings.Contains(text, k.keyword) {
			return k.logo
		}
	}
	return ""
}

// logoCache holds parsed logos. It is touched on the UI thread only.
var logoCache = map[string]*ui.SVG{}

func logoSVG(name string) *ui.SVG {
	if svg, ok := logoCache[name]; ok {
		return svg
	}
	var svg *ui.SVG
	if data, err := logoFiles.ReadFile("logos/" + name + ".svg"); err == nil {
		svg, _ = ui.ParseSVG(data)
	}
	logoCache[name] = svg
	return svg
}

// serviceLogo draws the logo of a service on a rounded tile, size pixels
// square. A service without a logo gets its first letter instead.
func serviceLogo(c *ui.Context, presetID, name, baseURL string, size float32) {
	tile := ui.Box(c).Size(size, size).Radius(radiusControl).Border(1, line).Background(canvas).Center()
	var svg *ui.SVG
	if logo := logoName(presetID, name, baseURL); logo != "" {
		svg = logoSVG(logo)
	}
	tile.Children(func() {
		if svg != nil {
			ui.Image(c, svg).Size(size*0.6, size*0.6)
			return
		}
		ui.Text(c, firstLetter(name)).FontSize(fontBody).Bold().TextColor(muted)
	})
}

func firstLetter(name string) string {
	for _, r := range strings.TrimSpace(name) {
		return strings.ToUpper(string(r))
	}
	return "?"
}

// presetLogo draws the logo of a preset service.
func presetLogo(c *ui.Context, preset providers.Preset, size float32) {
	serviceLogo(c, preset.ID, preset.Name, preset.BaseURL, size)
}
