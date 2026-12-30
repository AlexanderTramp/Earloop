package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// keycapSpec describes one physical key of the compact 60% keyboard shown in
// 设置 → 快捷键. Every row totals 15.0 units so all five rows align flush.
type keycapSpec struct {
	key    ui.Key  // ui.KeyUnknown for decorative modifier/unmapped keys
	legend string  // printed key cap legend
	units  float32 // width in standard 1U keycap units
	homing bool    // tactile homing bar on F and J
}

// compactKeyboardRows is a 60%-style 5-row physical layout (15U per row) with
// a compact bottom-right arrow cluster so every playback shortcut — including
// Esc, Space, ← / → and any rebound letter, digit or punctuation key — lights
// up in its real keyboard position.
var compactKeyboardRows = [][]keycapSpec{
	{
		{ui.KeyEscape, "Esc", 1.25, false},
		{ui.Key1, "1", 1, false}, {ui.Key2, "2", 1, false}, {ui.Key3, "3", 1, false},
		{ui.Key4, "4", 1, false}, {ui.Key5, "5", 1, false}, {ui.Key6, "6", 1, false},
		{ui.Key7, "7", 1, false}, {ui.Key8, "8", 1, false}, {ui.Key9, "9", 1, false},
		{ui.Key0, "0", 1, false}, {ui.KeyMinus, "-", 1, false}, {ui.KeyEqual, "=", 1, false},
		{ui.KeyUnknown, "⌫", 1.75, false},
	},
	{
		{ui.KeyUnknown, "Tab", 1.5, false},
		{ui.KeyQ, "Q", 1, false}, {ui.KeyW, "W", 1, false}, {ui.KeyE, "E", 1, false},
		{ui.KeyR, "R", 1, false}, {ui.KeyT, "T", 1, false}, {ui.KeyY, "Y", 1, false},
		{ui.KeyU, "U", 1, false}, {ui.KeyI, "I", 1, false}, {ui.KeyO, "O", 1, false},
		{ui.KeyP, "P", 1, false}, {ui.KeyBracketLeft, "[", 1, false}, {ui.KeyBracketRight, "]", 1, false},
		{ui.KeyBackslash, `\`, 1.5, false},
	},
	{
		{ui.KeyUnknown, "Caps", 1.75, false},
		{ui.KeyA, "A", 1, false}, {ui.KeyS, "S", 1, false}, {ui.KeyD, "D", 1, false},
		{ui.KeyF, "F", 1, true}, {ui.KeyG, "G", 1, false}, {ui.KeyH, "H", 1, false},
		{ui.KeyJ, "J", 1, true}, {ui.KeyK, "K", 1, false}, {ui.KeyL, "L", 1, false},
		{ui.KeySemicolon, ";", 1, false}, {ui.KeyQuote, "'", 1, false},
		{ui.KeyEnter, "↵", 2.25, false},
	},
	{
		{ui.KeyUnknown, "⇧", 2.25, false},
		{ui.KeyZ, "Z", 1, false}, {ui.KeyX, "X", 1, false}, {ui.KeyC, "C", 1, false},
		{ui.KeyV, "V", 1, false}, {ui.KeyB, "B", 1, false}, {ui.KeyN, "N", 1, false},
		{ui.KeyM, "M", 1, false}, {ui.KeyComma, ",", 1, false}, {ui.KeyPeriod, ".", 1, false},
		{ui.KeySlash, "/", 1, false},
		{ui.KeyUnknown, "⇧", 2.75, false},
	},
	{
		{ui.KeyUnknown, "⌃", 1.25, false},
		{ui.KeyUnknown, "⌥", 1.25, false},
		{ui.KeyUnknown, "⌘", 1.25, false},
		{ui.KeySpace, "Space", 6.25, false},
		{ui.KeyUnknown, "⌘", 1, false},
		{ui.KeyUnknown, "⌥", 1, false},
		{ui.KeyLeft, "←", 1, false},
		{ui.KeyUp, "↑", 1, false},
		{ui.KeyRight, "→", 1, false},
	},
}

// shortcutShortNames are 2-character labels printed inside a 1U keycap on the
// 60% keyboard map so bound keys read cleanly without clipping at 1120×760.
var shortcutShortNames = map[string]string{
	scBack:            "返回",
	scPrevious:        "上句",
	scPlay:            "播放 / 暂停",
	scNext:            "下句",
	scRewind:          "微退",
	scSlowReplay:      "慢听",
	scLoop:            "循环",
	scReplay:          "重听",
	scRange:           "AB",
	scReveal:          "原句",
	scToggleBilingual: "双语",
	scToggleSubtitles: "隐显",
	scSubtitles:       "菜单",
	scMethod:          "方式",
	scRate:            "倍速",
	scDifficulty:      "难点",
	scRecognize:       "转写",
}

// keycapBinding describes the action currently assigned to a physical key.
type keycapBinding struct {
	actionID string // empty for fixed shadowing keys
	name     string // full accessible/tooltip name
	short    string // concise keycap sub-label
	mods     ui.Modifiers
	fixed    bool
}

// keycapBindings indexes every active shortcut by its base key so the 60%
// keyboard reflects both default bindings and live user reassignments.
func (a *app) keycapBindings() map[ui.Key]keycapBinding {
	m := make(map[ui.Key]keycapBinding, len(playbackActions)+2)
	if shadowSupported {
		m[ui.KeyR] = keycapBinding{name: "口语跟读：开始 / 停止录音", short: "录音", fixed: true}
		m[ui.KeyT] = keycapBinding{name: "口语跟读：回放录音", short: "回放", fixed: true}
	}
	for _, action := range playbackActions {
		combo, ok := a.comboFor(action.id)
		if !ok {
			continue
		}
		short := shortcutShortNames[action.id]
		if short == "" {
			short = action.name
		}
		// Keep an unmodified binding ahead of a modified one on the same key.
		if prev, exists := m[combo.key]; exists && prev.mods == 0 && combo.mods != 0 {
			continue
		}
		m[combo.key] = keycapBinding{
			actionID: action.id,
			name:     action.name,
			short:    short,
			mods:     combo.mods,
		}
	}
	return m
}

func modPrefix(mods ui.Modifiers) string {
	var s string
	if mods&ui.Ctrl != 0 {
		s += "⌃"
	}
	if mods&ui.Alt != 0 {
		s += "⌥"
	}
	if mods&ui.Shift != 0 {
		s += "⇧"
	}
	if mods&ui.Super != 0 {
		s += "⌘"
	}
	return s
}

func actionNameByID(id string) string {
	for _, action := range playbackActions {
		if action.id == id {
			return action.name
		}
	}
	return ""
}

// shortcutKeyboardSection renders the interactive 60% compact keyboard card
// above the editable shortcut rows in 设置 → 快捷键. Clicking a bound keycap
// enters capture mode for that action; while capturing, pressing a physical
// key or clicking an unbound keycap reassigns it immediately.
func (a *app) shortcutKeyboardSection(c *ui.Context) {
	var trailing func()
	if a.capturing != "" {
		name := actionNameByID(a.capturing)
		trailing = func() {
			ui.Text(c, fmt.Sprintf("正在修改「%s」· 请按键，Esc 取消", name)).FontSize(fontCaption).Bold().TextColor(accentText()).SingleLine()
		}
	}
	settingsSectionWith(c, "键位图", trailing, func() {
		ui.Column(c.Key("shortcut-keyboard")).FillWidth().Padding(space3).Gap(space2).Children(func() {
			a.shortcutKeyboardDeck(c, "settings", 46)
			a.shortcutKeyboardLegend(c, "点击亮起键帽改键 · ⌫ 清除")
		})
	})
}

// studyShortcutFooter sits quietly at the bottom edge of the practice lane,
// keeping the top bar clean and pushing the visual weight to the bottom of the
// page. Clicking it (or pressing ?) floats the 60% keyboard popover upward
// from the bottom of the stage without interrupting playback.
func (a *app) studyShortcutFooter(c *ui.Context) {
	if !a.shortcutsOpen && a.page == pageStudy && a.capturing != "" {
		a.capturing = ""
	}
	ui.Row(c.Key("study-shortcuts-footer")).FillWidth().Shrink(0).Justify(ui.Start).AlignItems(ui.Center).Children(func() {
		b := ui.ButtonBase(c.Key("study-shortcuts")).Label("快捷键").Tooltip("快捷键 · ?").
			Height(24).Padding(0, space2).Gap(5).Radius(999).Shrink(0).AlignItems(ui.Center).Transition(colorTransition)
		fg := withAlpha(muted, .62)
		switch {
		case a.shortcutsOpen:
			b.Background(accentSoft)
			fg = accentText()
		case b.Hovered():
			b.Background(well)
			fg = ink
		}
		b.TextColor(fg).Children(func() {
			ui.Icon(c, icons["keyboard"]).Size(13, 13).TextColor(fg)
			ui.Text(c, "快捷键").FontSize(fontCaption).TextColor(fg).SingleLine()
			ui.Text(c, "?").FontSize(fontCaption).Bold().TextColor(withAlpha(fg, .75)).SingleLine()
		})
		if b.Clicked() {
			a.shortcutsOpen = !a.shortcutsOpen
			if !a.shortcutsOpen {
				a.capturing = ""
			}
		}
		ui.Popover(c.Key("study-shortcuts-popover"), b, &a.shortcutsOpen, func() {
			ui.Column(c.Key("study-shortcuts-card")).Width(700).Padding(space3).Gap(space2).Children(func() {
				ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "快捷键").FontSize(fontBody).Bold().SingleLine()
					if a.capturing != "" {
						ui.Text(c, fmt.Sprintf("正在修改「%s」· 请按键，Esc 取消", actionNameByID(a.capturing))).FontSize(fontCaption).Bold().TextColor(accentText()).SingleLine()
					}
					ui.Box(c).Grow(1)
					if button(c, "study-shortcuts-settings", "全部设置", "", groupedButton).Height(26).Padding(0, space2).Clicked() {
						a.shortcutsOpen = false
						a.capturing = ""
						a.openSettings(settingsShortcuts)
					}
				})
				a.shortcutKeyboardDeck(c, "study", 40)
				a.shortcutKeyboardLegend(c, "点键帽改键 · 按 ? 或 Esc 收起")
			})
		})
	})
}

func (a *app) shortcutKeyboardDeck(c *ui.Context, scope string, keyHeight float32) {
	bindings := a.keycapBindings()
	// Recessed keyboard deck tray with concentric corner radius.
	deck := ui.Column(c.Key(scope + "-keyboard-deck")).FillWidth().Padding(space2 + 2).Gap(5).Radius(radiusControl + 4).Background(well)
	if appDark {
		deck.Border(1, line)
	}
	deck.Children(func() {
		for rowIdx, row := range compactKeyboardRows {
			ui.Row(c.Key(fmt.Sprintf("%s-kb-row-%d", scope, rowIdx))).FillWidth().Gap(5).Children(func() {
				for colIdx, spec := range row {
					binding, bound := bindings[spec.key]
					a.renderKeyboardCap(c, fmt.Sprintf("%s-kb-%d-%d", scope, rowIdx, colIdx), spec, binding, bound, keyHeight)
				}
			})
		}
	})
}

func (a *app) shortcutKeyboardLegend(c *ui.Context, hint string) {
	ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
		a.keyboardLegendDot(c, accent, "可自定义")
		if shadowSupported {
			a.keyboardLegendDot(c, muted, "跟读固定")
		}
		ui.Box(c).Grow(1)
		ui.Text(c, hint).FontSize(fontCaption).TextColor(muted).SingleLine()
	})
}

func (a *app) keyboardLegendDot(c *ui.Context, tone ui.Color, text string) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(8, 8).Radius(4).Background(tone)
		ui.Text(c, text).FontSize(fontCaption).TextColor(muted).SingleLine()
	})
}

func (a *app) renderKeyboardCap(c *ui.Context, key string, spec keycapSpec, binding keycapBinding, bound bool, keyHeight float32) {
	capturingThis := bound && !binding.fixed && binding.actionID != "" && a.capturing == binding.actionID
	editableBound := bound && !binding.fixed && binding.actionID != ""
	canAssignByClick := a.capturing != "" && spec.key != ui.KeyUnknown && !bound

	// Every keycap uses a native ButtonBase when interactive, or a quiet Box
	// when purely decorative, keeping keyboard tab order focused on real keys.
	interactive := editableBound || canAssignByClick
	legend := spec.legend
	if bound && binding.mods != 0 {
		legend = modPrefix(binding.mods) + legend
	}

	var el ui.Element
	if interactive {
		accessLabel := "键帽 " + spec.legend
		if bound {
			accessLabel = "键帽 " + spec.legend + " · " + binding.name
		}
		el = ui.ButtonBase(c.Key(key)).Label(accessLabel).Tooltip(accessLabel)
	} else {
		el = ui.Box(c.Key(key))
		if bound && binding.fixed {
			el.Tooltip(spec.legend + " · " + binding.name + "（固定）")
		}
	}

	el.Grow(spec.units).Basis(0).MinWidth(0).Height(keyHeight).Radius(radiusControl).
		Padding(4, 2).Justify(ui.Center).AlignItems(ui.Center).Gap(2).Transition(colorTransition)

	legendColor := muted
	subColor := muted
	homingColor := line

	switch {
	case capturingThis:
		el.Background(accent).Border(1.5, accent)
		legendColor = onAccent
		subColor = onAccent
		homingColor = onAccent
	case editableBound:
		bg := surface
		border := withAlpha(accent, .45)
		if !branded {
			border = withAlpha(ink, .35)
		}
		if el.Hovered() {
			bg = accentSoft
			border = accent
		}
		el.Background(bg).Border(1.5, border).Shadow(0, 1, 0, 0, shadowOf(.12))
		legendColor = accentText()
		subColor = ink
		homingColor = accentText()
	case bound && binding.fixed:
		el.Background(accentSoft).Border(1, line)
		legendColor = ink
		subColor = muted
		homingColor = muted
	case canAssignByClick:
		bg := canvas
		border := line
		if el.Hovered() {
			bg = surface
			border = accent
		}
		el.Background(bg).Border(1, border)
		legendColor = muted
	default:
		el.Background(withAlpha(surface, .55)).Border(1, withAlpha(line, .6))
		legendColor = withAlpha(muted, .65)
	}

	if spec.homing {
		barColor := homingColor
		el.DrawOver(func(p *ui.Painter, r ui.Rect) {
			barW := float32(10)
			if r.W < 18 {
				barW = r.W * .4
			}
			p.Fill(ui.Rect{X: r.X + (r.W-barW)/2, Y: r.Y + r.H - 4, W: barW, H: 1.5}, barColor, 1)
		})
	}

	el.Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(2).Children(func() {
			legendText := ui.Text(c, legend).FontSize(fontCaption).Bold().TextColor(legendColor).SingleLine()
			if !bound {
				legendText.FontWeight(500)
			}
			if bound {
				sub := binding.short
				if capturingThis {
					sub = "按键…"
				}
				ui.Text(c, sub).FontSize(10).TextColor(subColor).SingleLine()
			}
		})
	})

	if !interactive {
		return
	}
	el.HandleInput(func(ev ui.InputEvent) bool {
		if a.capturing == "" {
			return false
		}
		return a.handleShortcutCaptureInput(a.capturing, ev)
	})
	if el.Clicked() {
		switch {
		case capturingThis:
			a.capturing = ""
		case editableBound:
			a.capturing = binding.actionID
		case canAssignByClick:
			if conflict := a.assignShortcut(a.capturing, keyCombo{key: spec.key}, false); conflict != "" {
				a.notice = "该快捷键已用于「" + conflict + "」"
			}
			a.capturing = ""
		}
	}
}
