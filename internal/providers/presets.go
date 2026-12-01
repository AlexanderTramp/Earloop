package providers

// Preset is a well-known OpenAI-compatible service: pick it, paste a key.
type Preset struct {
	ID      string
	Name    string
	BaseURL string
	// Local services need no key.
	Local bool
	// KeyURL is where a key is created.
	KeyURL string
}

// Presets lists the services in display order. Addresses speak Chat
// Completions; any other compatible address is added as a custom provider.
var Presets = []Preset{
	{ID: "deepseek", Name: "DeepSeek", BaseURL: "https://api.deepseek.com/v1", KeyURL: "https://platform.deepseek.com/api_keys"},
	{ID: "moonshot", Name: "Kimi（月之暗面）", BaseURL: "https://api.moonshot.cn/v1", KeyURL: "https://platform.moonshot.cn/console/api-keys"},
	{ID: "zhipu", Name: "智谱 GLM", BaseURL: "https://open.bigmodel.cn/api/paas/v4", KeyURL: "https://open.bigmodel.cn/usercenter/apikeys"},
	{ID: "qwen", Name: "通义千问（百炼）", BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", KeyURL: "https://bailian.console.aliyun.com/"},
	{ID: "volcengine", Name: "火山方舟（豆包）", BaseURL: "https://ark.cn-beijing.volces.com/api/v3", KeyURL: "https://console.volcengine.com/ark"},
	{ID: "minimax", Name: "MiniMax", BaseURL: "https://api.minimax.chat/v1", KeyURL: "https://platform.minimaxi.com/"},
	{ID: "siliconflow", Name: "硅基流动", BaseURL: "https://api.siliconflow.cn/v1", KeyURL: "https://cloud.siliconflow.cn/account/ak"},
	{ID: "openai", Name: "OpenAI", BaseURL: "https://api.openai.com/v1", KeyURL: "https://platform.openai.com/api-keys"},
	{ID: "gemini", Name: "Google Gemini", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", KeyURL: "https://aistudio.google.com/apikey"},
	{ID: "xai", Name: "xAI", BaseURL: "https://api.x.ai/v1", KeyURL: "https://console.x.ai/"},
	{ID: "mistral", Name: "Mistral", BaseURL: "https://api.mistral.ai/v1", KeyURL: "https://console.mistral.ai/api-keys"},
	{ID: "groq", Name: "Groq", BaseURL: "https://api.groq.com/openai/v1", KeyURL: "https://console.groq.com/keys"},
	{ID: "together", Name: "Together", BaseURL: "https://api.together.xyz/v1", KeyURL: "https://api.together.ai/settings/api-keys"},
	{ID: "openrouter", Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1", KeyURL: "https://openrouter.ai/keys"},
	{ID: "magpie", Name: "magpie 本地网关", BaseURL: "http://127.0.0.1:3425/v1", Local: true},
	{ID: "ollama", Name: "Ollama", BaseURL: "http://localhost:11434/v1", Local: true},
	{ID: "lmstudio", Name: "LM Studio", BaseURL: "http://localhost:1234/v1", Local: true},
}

// PresetByID finds a preset.
func PresetByID(id string) (Preset, bool) {
	for _, p := range Presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}
