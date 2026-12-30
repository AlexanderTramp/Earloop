package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// Playback action ids, as stored in preferences.Shortcuts.
const (
	scBack            = "back"
	scPlay            = "play"
	scPrevious        = "previous"
	scNext            = "next"
	scLoop            = "loop"
	scReplay          = "replay"
	scRewind          = "rewind"
	scSlowReplay      = "slow-replay"
	scReveal          = "reveal"
	scRange           = "range"
	scMethod          = "method"
	scRecognize       = "recognize"
	scDifficulty      = "difficulty"
	scRate            = "rate"
	scSubtitles       = "subtitles"
	scToggleSubtitles = "toggle-subtitles"
	scToggleBilingual = "toggle-bilingual"
)

// playbackAction is one function button of the playback area that a
// shortcut can press.
type playbackAction struct {
	id, name string
	// icon is the icon of the button in the playback area, or the icon of
	// what the button does for the text and menu buttons that have none.
	icon string
	def  string // the default combo, encoded as in encodeCombo
}

// playbackActions are the function buttons of the playback page, arranged in
// the left-hand piano layout (home row ASDF G for listening rhythm, bottom row
// ZXCV for subtitles, top row QWE + Y for mode/speed/aids, with Space and
// Left/Right for transport). 口语跟读 keeps its fixed R (录音) and T (回放) on
// the top row beside QWE.
var playbackActions = []playbackAction{
	{scBack, "返回", "back", "escape"},
	{scPrevious, "上一句", "previous", "left"},
	{scPlay, "播放 / 暂停", "play", "space"},
	{scNext, "下一句", "next", "right"},
	{scRewind, "句内微退 1.5s", "replay", "a"},
	{scSlowReplay, "慢速回听 1.5s", "gauge", "s"},
	{scLoop, "单句循环", "repeat-one", "d"},
	{scReplay, "重听本句", "replay", "f"},
	{scRange, "AB 循环", "repeat-range", "g"},
	{scReveal, "查看原句", "eye", "z"},
	{scToggleBilingual, "原文 / 双语", "captions", "x"},
	{scToggleSubtitles, "显示 / 隐藏字幕", "captions", "c"},
	{scSubtitles, "字幕显示", "captions", "v"},
	{scMethod, "练习方式", "tasks", "q"},
	{scRate, "倍速", "gauge", "w"},
	{scDifficulty, "难点", "level-fit", "e"},
	{scRecognize, "继续转写", "wave", "y"},
}

// keyCombo is one shortcut: modifiers held with a key.
type keyCombo struct {
	mods ui.Modifiers
	key  ui.Key
}

// shortcutKeys are the keys a shortcut may use, by their stored name.
var shortcutKeys = func() map[string]ui.Key {
	m := map[string]ui.Key{
		"escape": ui.KeyEscape,
		"space":  ui.KeySpace, "enter": ui.KeyEnter, "left": ui.KeyLeft, "right": ui.KeyRight,
		"up": ui.KeyUp, "down": ui.KeyDown, "minus": ui.KeyMinus, "equal": ui.KeyEqual,
		"comma": ui.KeyComma, "period": ui.KeyPeriod, "slash": ui.KeySlash,
		"semicolon": ui.KeySemicolon, "quote": ui.KeyQuote, "bracketleft": ui.KeyBracketLeft,
		"bracketright": ui.KeyBracketRight, "backslash": ui.KeyBackslash, "backquote": ui.KeyBackquote,
		"home": ui.KeyHome, "end": ui.KeyEnd, "pageup": ui.KeyPageUp, "pagedown": ui.KeyPageDown,
	}
	for r := 'a'; r <= 'z'; r++ {
		m[string(r)] = ui.KeyA + ui.Key(r-'a')
	}
	for r := '0'; r <= '9'; r++ {
		m[string(r)] = ui.Key0 + ui.Key(r-'0')
	}
	for i := 1; i <= 12; i++ {
		m[fmt.Sprintf("f%d", i)] = ui.KeyF1 + ui.Key(i-1)
	}
	return m
}()

// shortcutKeyNames is shortcutKeys turned around.
var shortcutKeyNames = func() map[ui.Key]string {
	m := make(map[ui.Key]string, len(shortcutKeys))
	for name, key := range shortcutKeys {
		m[key] = name
	}
	return m
}()

// encodeCombo writes a combo as it is stored: modifiers and the key name
// joined with "+", as "shift+r"; "" for no combo.
func encodeCombo(combo keyCombo) string {
	if combo.key == ui.KeyUnknown {
		return ""
	}
	var parts []string
	if combo.mods&ui.Ctrl != 0 {
		parts = append(parts, "ctrl")
	}
	if combo.mods&ui.Alt != 0 {
		parts = append(parts, "alt")
	}
	if combo.mods&ui.Shift != 0 {
		parts = append(parts, "shift")
	}
	if combo.mods&ui.Super != 0 {
		parts = append(parts, "super")
	}
	name, ok := shortcutKeyNames[combo.key]
	if !ok {
		return ""
	}
	return strings.Join(append(parts, name), "+")
}

// parseCombo reads a stored combo. The second result is false for "none"
// (the learner took the shortcut away) and for text that names no combo.
func parseCombo(s string) (keyCombo, bool) {
	if s == "none" {
		return keyCombo{}, false
	}
	parts := strings.Split(s, "+")
	key, ok := shortcutKeys[parts[len(parts)-1]]
	if !ok {
		return keyCombo{}, false
	}
	combo := keyCombo{key: key}
	for _, mod := range parts[:len(parts)-1] {
		switch mod {
		case "ctrl":
			combo.mods |= ui.Ctrl
		case "alt":
			combo.mods |= ui.Alt
		case "shift":
			combo.mods |= ui.Shift
		case "super":
			combo.mods |= ui.Super
		default:
			return keyCombo{}, false
		}
	}
	return combo, true
}

// comboFor is the combo of an action: the learner's own, or the default
// when none was stored. False when the learner took it away.
func (a *app) comboFor(id string) (keyCombo, bool) {
	if stored, ok := a.prefs.Shortcuts[id]; ok {
		return parseCombo(stored)
	}
	for _, action := range playbackActions {
		if action.id == id {
			return parseCombo(action.def)
		}
	}
	return keyCombo{}, false
}

// comboText writes a combo as the platform writes it in menus, with the
// space key named as the settings page names it.
func comboText(combo keyCombo) string {
	if combo.key == ui.KeySpace {
		if combo.mods == 0 {
			return "空格键"
		}
		return ui.ShortcutText(combo.mods, combo.key)
	}
	if text := ui.ShortcutText(combo.mods, combo.key); text != "" {
		return text
	}
	return shortcutKeyNames[combo.key]
}

// shortcutConflict is the name of what a combo already does: another
// playback action, or the fixed 跟读 keys. Empty when the combo is free.
func (a *app) shortcutConflict(id string, combo keyCombo) string {
	if combo.mods == 0 {
		switch combo.key {
		case ui.KeyR:
			return "跟读录音"
		case ui.KeyT:
			return "跟读回放"
		}
	}
	for _, action := range playbackActions {
		if action.id == id {
			continue
		}
		if other, ok := a.comboFor(action.id); ok && other == combo {
			return action.name
		}
	}
	return ""
}

// assignShortcut stores a combo for an action, or takes it away when none
// is set. It reports what the combo already does instead of storing it
// then, and "" once stored.
func (a *app) assignShortcut(id string, combo keyCombo, none bool) string {
	if !none {
		if conflict := a.shortcutConflict(id, combo); conflict != "" {
			return conflict
		}
	}
	if a.prefs.Shortcuts == nil {
		a.prefs.Shortcuts = map[string]string{}
	}
	if none {
		a.prefs.Shortcuts[id] = "none"
	} else {
		a.prefs.Shortcuts[id] = encodeCombo(combo)
	}
	a.savePreferences()
	return ""
}

// resetShortcuts drops every stored combo, back to the defaults.
func (a *app) resetShortcuts() {
	a.prefs.Shortcuts = nil
	a.savePreferences()
}

// shortcutPressed reports a press of an action's combo in this frame: not
// while text is being typed, and not a repeat of a held key.
func (a *app) shortcutPressed(c *ui.Context, id string) bool {
	combo, ok := a.comboFor(id)
	return ok && !c.FocusTakesText() && c.Shortcut(combo.mods, combo.key) && !c.ShortcutRepeated()
}

// withShortcut tells assistive technology the combo of the action a button
// stands for, and adds it to the button's tooltip when label is given.
func (a *app) withShortcut(el ui.Element, id, label string) ui.Element {
	combo, ok := a.comboFor(id)
	if !ok {
		return el
	}
	el = el.KeyShortcuts(combo.mods, combo.key)
	if label != "" {
		el = el.Tooltip(label + " · " + comboText(combo))
	}
	return el
}

// menuOpen is the open state of a playback menu, as PopoverMenuButtonOptions
// wants it: setting it to true before the button is built opens the menu.
func (a *app) menuOpen(id string) *bool {
	if a.openMenus == nil {
		a.openMenus = map[string]*bool{}
	}
	if a.openMenus[id] == nil {
		a.openMenus[id] = new(bool)
	}
	return a.openMenus[id]
}

// openMenuByShortcut opens the menu of an action whose combo was pressed.
func (a *app) openMenuByShortcut(c *ui.Context, id, menu string, available bool) {
	if available && a.shortcutPressed(c, id) {
		*a.menuOpen(menu) = true
	}
}

// anyMenuOpen reports whether a menu a shortcut opened is showing, so
// that the back shortcut closes nothing it did not open: the menu takes
// the Escape that would otherwise leave the page.
func (a *app) anyMenuOpen() bool {
	for _, open := range a.openMenus {
		if *open {
			return true
		}
	}
	return false
}

// handlePlaybackShortcuts presses the playback area's function buttons by
// their combos, each under the same conditions that enable its button. It
// runs on the study page before the page is built, so a menu it opens is
// open when its button is built.
func (a *app) handlePlaybackShortcuts(c *ui.Context) {
	item := a.item()
	if item == nil {
		return
	}
	if a.shortcutsOpen && a.capturing != "" {
		return
	}
	if !c.FocusTakesText() && c.Shortcut(ui.Shift, ui.KeySlash) && !c.ShortcutRepeated() {
		a.shortcutsOpen = !a.shortcutsOpen
		if !a.shortcutsOpen {
			a.capturing = ""
		}
		return
	}
	if a.shortcutPressed(c, scPlay) && a.player != nil && a.player.Ready() && a.media == mediaUsable {
		a.togglePlay()
	}
	if a.shortcutPressed(c, scPrevious) {
		if first, _ := a.sentenceBounds(); first > 0 {
			a.seek(first-1, true)
		}
	}
	if a.shortcutPressed(c, scNext) && !a.dictationHasNextAction() && a.canAdvanceSentence() {
		a.advanceSentence(true)
	}
	if a.shortcutPressed(c, scLoop) {
		a.toggleLoop()
	}
	if a.shortcutPressed(c, scReplay) && item.Session.Mode != study.Watch && a.player != nil && !item.Session.Loop {
		a.seek(a.index(), true)
	}
	if a.shortcutPressed(c, scRewind) {
		a.rewindInSentence(false)
	}
	if a.shortcutPressed(c, scSlowReplay) {
		a.rewindInSentence(true)
	}
	if a.shortcutPressed(c, scReveal) && a.blindListeningActive() {
		a.toggleBlindReveal()
	}
	if a.shortcutPressed(c, scRange) && item.Session.Mode == study.Watch && !a.blindListeningActive() {
		a.toggleRange()
	}
	_, methodOK := a.practiceMethod()
	a.openMenuByShortcut(c, scMethod, "practice-method", methodOK)
	if a.shortcutPressed(c, scRecognize) && recognitionLabel(item.Episode, a.recognizing(item.Episode.ID)) != "" && !a.recognizing(item.Episode.ID) {
		a.queueRecognition(item.Episode.ID)
	}
	_, difficultyOK := a.difficultyOf(item.Episode)
	a.openMenuByShortcut(c, scDifficulty, "difficulty", difficultyOK)
	a.openMenuByShortcut(c, scRate, "rate", a.player != nil)
	a.openMenuByShortcut(c, scSubtitles, "subtitle-display", !a.concealsPracticeAnswer())
	if a.shortcutPressed(c, scToggleSubtitles) && !a.concealsPracticeAnswer() && item.Session.Mode != study.Shadow {
		a.toggleSubtitles()
	}
	if a.shortcutPressed(c, scToggleBilingual) && !a.concealsPracticeAnswer() && item.Session.Mode != study.Shadow {
		a.toggleBilingual()
	}
}
