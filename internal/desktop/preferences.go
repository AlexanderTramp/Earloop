package desktop

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"earloop/internal/dict"
	"earloop/internal/tools"
)

const preferencesKey = "preferences"

// preferences are the user's choices for automatic behaviour. The zero value
// turns everything off, which keeps tests and fresh code paths quiet; Run
// starts from defaultPreferences.
type preferences struct {
	// AutoUpdateHours is how often subscriptions are checked; 0 turns it off.
	AutoUpdateHours int `json:"autoUpdateHours"`
	// Transcribe enables speech recognition for media without subtitles.
	Transcribe bool `json:"transcribe"`
	// Model is the id of the Whisper model, one of asrModels.
	Model string `json:"model"`
	// AutoTranslate translates the English subtitles of every imported
	// episode into Chinese.
	AutoTranslate bool `json:"autoTranslate"`
	// Browser names the browser whose YouTube login yt-dlp may borrow.
	Browser string `json:"youtubeBrowser,omitempty"`
	// Lookup turns the words of English subtitles into buttons that open a
	// word card.
	Lookup bool `json:"lookup"`
	// Level is how much English the learner knows, one of dict.Levels; words
	// above it are marked as new.
	Level string `json:"level"`
	// StepHints lets the app suggest an easier or harder way of practising from
	// how the latest sentences went.
	StepHints bool `json:"stepHints"`
	// RoundSize is how many sentences the learner's last round had, 5 or 10.
	RoundSize int `json:"roundSize,omitempty"`
	// MarkNew underlines the words above Level.
	MarkNew bool `json:"markNew"`
	// WordAI asks the model what a word means in the sentence it was met in.
	WordAI bool `json:"wordAi"`
	// ShadowCoachAI automatically asks the AI coach for pronunciation advice
	// after each shadowing recording finishes.
	ShadowCoachAI  bool   `json:"shadowCoachAi"`
	NarrationVoice string `json:"narrationVoice,omitempty"`
	// KeySwitch is the keyboard switch whose sound is made as the answer of a
	// dictation is typed: an id of keySwitches, keySwitchOff, or "" for the
	// default.
	KeySwitch string `json:"keySwitch"`
	// ReviewSounds plays a short soft cue when a reviewed sentence is checked
	// and when a round comes to something.
	ReviewSounds bool `json:"reviewSounds"`
	// PrepareAll fetches every component the app may need ahead of time,
	// instead of when a task needs it.
	PrepareAll bool `json:"prepareAll"`
	// SidePanelWidth is the width the learner dragged the sentence list of
	// the study page to, 0 for the default.
	SidePanelWidth         float32 `json:"sidePanelWidth,omitempty"`
	CollapsedSubscriptions uint16  `json:"collapsedSubscriptions,omitempty"`
	// CompactSidebar folds the left sidebar into a narrow rail of icons.
	CompactSidebar bool `json:"compactSidebar"`
	// GrammarAI shows the model's analysis of a sentence in the 语法 tab of the
	// sentence list. It costs a request per sentence, so it is off until the
	// learner asks.
	GrammarAI bool `json:"grammarAi"`
	// StarMode unlocks the abilities one after another and earns stars. Off,
	// every ability is open from the start and nothing is counted.
	StarMode bool `json:"starMode"`
	// StarModeOptIn distinguishes an explicit choice from the former on-by-default setting.
	StarModeOptIn bool `json:"starModeOptIn,omitempty"`
	// RainbowTheme dresses the interface in the colours of the rainbow, the
	// prize of the greatest level. It has no effect before that level.
	RainbowTheme bool `json:"rainbowTheme"`
	// Appearance is "" to follow the system's light or dark mode, or "light" or
	// "dark" to stay in one.
	Appearance string `json:"appearance,omitempty"`
	// ColorTheme names the palette of the interface: "classic" is the grayscale,
	// empty the default (the grayscale), else the id of a palette in colorPalettes.
	ColorTheme string `json:"colorTheme,omitempty"`
	// Region is where the learner is, regionChina or regionGlobal, which picks
	// the recommended subscriptions. Empty until the learner has chosen.
	Region string `json:"region,omitempty"`
	// Shortcuts are the learner's own combos for the playback actions, by
	// action id and encoded as in encodeCombo; "none" takes one away, and a
	// missing id keeps the default of playbackActions.
	Shortcuts map[string]string `json:"shortcuts,omitempty"`
}

var defaultPreferences = preferences{AutoUpdateHours: 6, Transcribe: true, AutoTranslate: true, Model: "small", Lookup: true, Level: string(dict.CET4), MarkNew: true, StepHints: true, WordAI: true, ShadowCoachAI: true, ReviewSounds: true}

var asrModels = []struct{ id, name, size string }{
	{"small", "均衡", "约 190 MB"},
	{"large-v3-turbo", "高精度", "约 570 MB"},
}

// normalizeASRModel collapses retired or English-only Whisper presets onto the
// two supported models (small and large-v3-turbo) so upgrades keep working and
// English/multilingual transcription never downloads duplicate copies.
func normalizeASRModel(model string) string {
	switch strings.TrimSpace(model) {
	case "large-v3-turbo":
		return "large-v3-turbo"
	default:
		return "small"
	}
}

var browsers = []struct{ id, name string }{
	{"", "不使用"}, {"safari", "Safari"}, {"chrome", "Chrome"}, {"firefox", "Firefox"}, {"edge", "Edge"}, {"brave", "Brave"},
}

var updateIntervals = []struct {
	hours int
	name  string
}{{0, "关闭"}, {6, "每 6 小时"}, {12, "每 12 小时"}, {24, "每天"}}

// loadPreferences reads saved choices over the defaults, so settings added in
// later versions start with their default.
func (a *app) loadPreferences() {
	a.prefs = defaultPreferences
	if saved, err := a.store.Get(preferencesKey); err == nil && saved != "" {
		_ = json.Unmarshal([]byte(saved), &a.prefs)
	}
	a.prefs.Model = normalizeASRModel(a.prefs.Model)
	if a.prefs.NarrationVoice != "" {
		a.prefs.NarrationVoice = narrationVoiceChoice(a.prefs.NarrationVoice)
	}
	if !a.prefs.StarModeOptIn {
		a.prefs.StarMode = false
	}
}

func (a *app) savePreferences() {
	encoded, err := json.Marshal(a.prefs)
	if err == nil {
		err = a.store.Set(preferencesKey, string(encoded))
	}
	if err != nil {
		a.reportError("设置未保存：" + err.Error())
	}
}

// toolbox returns the manager of downloadable tools, created on first use.
func (a *app) toolbox() *tools.Manager {
	a.toolsOnce.Do(func() {
		if a.tools == nil {
			a.tools = tools.NewManager(filepath.Join(a.dataDir, "tools"))
		}
	})
	return a.tools
}
