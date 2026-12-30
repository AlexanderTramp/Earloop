package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestShortcutComboRoundTrips(t *testing.T) {
	for _, text := range []string{"space", "left", "l", "shift+r", "ctrl+alt+k", "super+t", "f5", "0"} {
		combo, ok := parseCombo(text)
		if !ok || encodeCombo(combo) != text {
			t.Fatalf("%q -> %+v, %v", text, combo, ok)
		}
	}
	if _, ok := parseCombo("none"); ok {
		t.Fatal("none must read as no shortcut")
	}
	if _, ok := parseCombo("shift+banana"); ok {
		t.Fatal("an unknown key must not parse")
	}
	a := &app{}
	if combo, ok := a.comboFor(scPlay); !ok || combo.key != ui.KeySpace {
		t.Fatalf("the play default is the space key: %+v", combo)
	}
	if text := comboText(keyCombo{key: ui.KeySpace}); text != "空格键" {
		t.Fatalf("space reads %q", text)
	}
}

func TestPlaybackActionsHaveIcons(t *testing.T) {
	seen := map[string]bool{}
	used := map[keyCombo]string{
		{key: ui.KeyR}: "跟读录音",
		{key: ui.KeyT}: "跟读回放",
	}
	for _, action := range playbackActions {
		if icons[action.icon] == nil {
			t.Fatalf("%s names the missing icon %q", action.id, action.icon)
		}
		if seen[action.id] {
			t.Fatalf("action %s twice", action.id)
		}
		seen[action.id] = true
		combo, ok := parseCombo(action.def)
		if !ok {
			t.Fatalf("%s has invalid default combo %q", action.id, action.def)
		}
		if prev, dup := used[combo]; dup {
			t.Fatalf("%s default %q collides with %s", action.id, action.def, prev)
		}
		used[combo] = action.name
	}
}

func TestAssignShortcutRefusesConflictsAndPersists(t *testing.T) {
	a, _ := newProviderApp(t)
	if conflict := a.assignShortcut(scNext, keyCombo{key: ui.KeySpace}, false); conflict != "播放 / 暂停" {
		t.Fatalf("conflict = %q", conflict)
	}
	if conflict := a.assignShortcut(scNext, keyCombo{key: ui.KeyR}, false); conflict != "跟读录音" {
		t.Fatalf("the fixed 跟读 key must be refused: %q", conflict)
	}
	if conflict := a.assignShortcut(scNext, keyCombo{key: ui.KeyT}, false); conflict != "跟读回放" {
		t.Fatalf("the fixed 跟读回放 key must be refused: %q", conflict)
	}
	if conflict := a.assignShortcut(scNext, keyCombo{mods: ui.Shift, key: ui.KeyN}, false); conflict != "" {
		t.Fatalf("a free combo was refused: %q", conflict)
	}
	a.loadPreferences()
	if combo, ok := a.comboFor(scNext); !ok || combo != (keyCombo{mods: ui.Shift, key: ui.KeyN}) {
		t.Fatalf("the stored combo must survive a reload: %+v", combo)
	}
	if conflict := a.assignShortcut(scNext, keyCombo{}, true); conflict != "" {
		t.Fatal(conflict)
	}
	if _, ok := a.comboFor(scNext); ok {
		t.Fatal("a taken-away shortcut must not press anything")
	}
	a.resetShortcuts()
	if combo, ok := a.comboFor(scNext); !ok || combo.key != ui.KeyRight {
		t.Fatalf("reset must bring the default back: %+v", combo)
	}
}

// The default keys press the seek row's buttons, and a changed key takes
// over from the default at once.
func TestPlaybackShortcutsPressButtons(t *testing.T) {
	a := studyApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	playing := a.player != nil && a.player.Playing()
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if a.player == nil || a.player.Playing() == playing {
		t.Fatal("空格键 must play or pause")
	}
	tt.Key(0, ui.KeyW)
	tt.Frame()
	if open := a.openMenus["rate"]; open == nil || !*open {
		t.Fatal("W must open the 倍速 menu")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Key(0, ui.KeyX)
	tt.Frame()
	if a.subtitleView != subtitleBilingual {
		t.Fatalf("X must toggle 原文 to 双语, got %d", a.subtitleView)
	}
	tt.Key(0, ui.KeyX)
	tt.Frame()
	if a.subtitleView != subtitleOriginal {
		t.Fatalf("X must toggle 双语 back to 原文, got %d", a.subtitleView)
	}
	tt.Key(0, ui.KeyD)
	tt.Frame()
	if !a.item().Session.Loop {
		t.Fatal("D must turn the single-sentence loop on")
	}
	start := a.item().Session.SegmentID
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	next := a.item().Session.SegmentID
	if next == start {
		t.Fatal("→ must move to the next sentence")
	}
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if a.item().Session.SegmentID != start {
		t.Fatalf("← must move back, at %q", a.item().Session.SegmentID)
	}
	if conflict := a.assignShortcut(scNext, keyCombo{mods: ui.Shift, key: ui.KeyN}, false); conflict != "" {
		t.Fatal(conflict)
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if a.item().Session.SegmentID != start {
		t.Fatal("the old key must stop working once the shortcut is changed")
	}
	tt.Key(ui.Shift, ui.KeyN)
	tt.Frame()
	if a.item().Session.SegmentID != next {
		t.Fatalf("the new key must move on, at %q", a.item().Session.SegmentID)
	}
}

// The back button is a labeled pill, and its shortcut leaves the study
// page — but an Escape that closes an open menu leaves the page alone.
func TestBackButtonAndShortcut(t *testing.T) {
	a := studyApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	back, ok := tt.Find("返回")
	if !ok || back.W <= back.H || back.H != 34 {
		t.Fatalf("the back button must be a labeled pill: %+v, %v", back, ok)
	}
	tt.Key(0, ui.KeyW)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.page == pageStudy && a.openMenus["rate"] != nil && *a.openMenus["rate"] {
		t.Fatal("Escape must close the open menu first")
	}
	if a.page != pageStudy {
		t.Fatal("Escape with a menu open must not leave the study page")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.page == pageStudy {
		t.Fatal("Escape must leave the study page")
	}
}

// On the settings page a row's button waits for a key and stores the press;
// a combo in use is refused and said so.
func TestSettingsCaptureShortcut(t *testing.T) {
	a, _ := newProviderApp(t)
	a.openSettings(settingsShortcuts)
	for _, size := range homeSizes {
		initial := newTester(a, size[0], size[1])
		initial.Frame()
		saveScreenshot(t, initial, "shortcuts-initial", size)
		top, ok := initial.AccessByRole(ui.RoleTab, "快捷键")
		if !ok || !top.Selected {
			t.Fatal("shortcut tab not selected")
		}
		initial.Scroll(800, 450, 0, 1000)
		initial.Frame()
		after, ok := initial.AccessByRole(ui.RoleTab, "快捷键")
		if !ok || top.Bounds != after.Bounds {
			t.Fatal("settings tabs scrolled with form")
		}
		saveScreenshot(t, initial, "shortcuts-learning", size)
	}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	for _, name := range []string{"播放 / 暂停", "上一句", "字幕显示", "原文 / 双语", "恢复默认快捷键"} {
		if !tt.HasText(name) {
			t.Fatalf("the shortcuts page is missing %q", name)
		}
	}
	if err := tt.Click("修改快捷键 下一句"); err != nil {
		t.Fatal(err)
	}
	if a.capturing != scNext || !tt.HasText("请按键…") {
		t.Fatalf("the row must wait for a key: capturing %q", a.capturing)
	}
	tt.Key(ui.Shift, ui.KeyN)
	tt.Frame()
	if a.capturing != "" {
		t.Fatal("the press must end the wait")
	}
	if combo, ok := a.comboFor(scNext); !ok || combo != (keyCombo{mods: ui.Shift, key: ui.KeyN}) {
		t.Fatalf("the press must be stored: %+v", combo)
	}
	if err := tt.Click("修改快捷键 上一句"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if a.notice != "该快捷键已用于「播放 / 暂停」" {
		t.Fatalf("a combo in use must be refused and said so: %q", a.notice)
	}
	if combo, _ := a.comboFor(scPrevious); combo.key != ui.KeyLeft {
		t.Fatalf("a refused combo must not be stored: %+v", combo)
	}
	tt.Scroll(800, 450, 0, 1000)
	tt.Frame()
	if err := tt.Click("恢复默认快捷键"); err != nil {
		t.Fatal(err)
	}
	if combo, _ := a.comboFor(scNext); combo.key != ui.KeyRight || len(a.prefs.Shortcuts) != 0 {
		t.Fatalf("reset must restore the defaults: %+v", combo)
	}
	saveScreenshot(t, tt, "settings-shortcuts", [2]int{1340, 900})
	small := newTester(a, 1120, 760)
	small.Frame()
	saveScreenshot(t, small, "settings-shortcuts", [2]int{1120, 760})
}

func TestShortcutKeyboardInteractiveRebindAndLayout(t *testing.T) {
	// Every physical row of the 60% keyboard must sum to 15.0U so edges align.
	for rowIdx, row := range compactKeyboardRows {
		var sum float32
		for _, spec := range row {
			sum += spec.units
		}
		if sum != 15 {
			t.Fatalf("keyboard row %d width = %vU, want 15U", rowIdx, sum)
		}
	}

	a, _ := newProviderApp(t)
	a.openSettings(settingsShortcuts)
	for _, size := range homeSizes {
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		escCap, okEsc := tt.AccessByRole(ui.RoleButton, "键帽 Esc · 返回")
		dCap, okD := tt.AccessByRole(ui.RoleButton, "键帽 D · 单句循环")
		xCap, okX := tt.AccessByRole(ui.RoleButton, "键帽 X · 原文 / 双语")
		spaceCap, okSpace := tt.AccessByRole(ui.RoleButton, "键帽 Space · 播放 / 暂停")
		rightCap, okRight := tt.AccessByRole(ui.RoleButton, "键帽 → · 下一句")
		if !okEsc || !okD || !okX || !okSpace || !okRight {
			t.Fatalf("%v: missing keyboard keycaps: esc=%v d=%v x=%v space=%v right=%v", size, okEsc, okD, okX, okSpace, okRight)
		}
		if escCap.Bounds.X < 0 || right(rightCap.Bounds) > float32(size[0]) {
			t.Fatalf("%v: keyboard overflowed window: esc=%+v right=%+v", size, escCap.Bounds, rightCap.Bounds)
		}
		if !(escCap.Bounds.Y < dCap.Bounds.Y && dCap.Bounds.Y < xCap.Bounds.Y && xCap.Bounds.Y < spaceCap.Bounds.Y) {
			t.Fatalf("%v: keyboard rows out of vertical order: esc=%v d=%v x=%v space=%v", size, escCap.Bounds.Y, dCap.Bounds.Y, xCap.Bounds.Y, spaceCap.Bounds.Y)
		}
	}

	// Clicking a bound keycap enters capture mode; clicking an unbound keycap
	// moves the lit shortcut onto that physical key immediately.
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if err := tt.Click("键帽 D · 单句循环"); err != nil {
		t.Fatal(err)
	}
	if a.capturing != scLoop {
		t.Fatalf("clicking D keycap must start capturing scLoop, got %q", a.capturing)
	}
	if err := tt.Click("键帽 K"); err != nil {
		t.Fatal(err)
	}
	if a.capturing != "" {
		t.Fatalf("clicking target keycap must finish capture, got %q", a.capturing)
	}
	if combo, ok := a.comboFor(scLoop); !ok || combo.key != ui.KeyK {
		t.Fatalf("scLoop must move to K: %+v", combo)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "键帽 K · 单句循环"); !ok {
		t.Fatal("K keycap did not light up for 单句循环 after rebind")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "键帽 D · 单句循环"); ok {
		t.Fatal("old D keycap stayed bound after moving to K")
	}

	// Pressing a physical key while focused on a keycap also rebinds cleanly.
	if err := tt.Click("键帽 K · 单句循环"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyJ)
	tt.Frame()
	if combo, ok := a.comboFor(scLoop); !ok || combo.key != ui.KeyJ {
		t.Fatalf("pressing J while capturing on keyboard did not bind J: %+v", combo)
	}
	saveScreenshot(t, tt, "settings-shortcuts-keyboard", [2]int{1340, 900})
}

func TestStudyPageShortcutPopoverOpensQuietlyByClickOrQuestionMark(t *testing.T) {
	a := studyApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	saveScreenshot(t, tt, "study-shortcuts-closed", [2]int{1340, 900})

	// Quiet shortcut footer sits at the bottom of the practice lane, below the
	// caption area, leaving the top bar clean.
	btn, ok := tt.AccessByRole(ui.RoleButton, "快捷键")
	more, moreOK := tt.AccessByRole(ui.RoleMenuButton, "更多")
	if !ok || !moreOK || btn.Bounds.Y <= bottom(more.Bounds) || bottom(btn.Bounds) > 900 {
		t.Fatalf("study shortcut footer must sit cleanly near the bottom of the practice lane: btn=%+v (%v) more=%+v (%v)", btn.Bounds, ok, more.Bounds, moreOK)
	}

	// ? opens the floating 60% keyboard popover on the study page.
	tt.Key(ui.Shift, ui.KeySlash)
	tt.Frame()
	if !a.shortcutsOpen {
		t.Fatal("pressing ? did not open the study shortcuts popover")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "键帽 D · 单句循环"); !ok {
		t.Fatal("study shortcuts popover did not render the 60% keyboard")
	}
	saveScreenshot(t, tt, "study-shortcuts-open", [2]int{1340, 900})

	// Rebinding directly inside the study popover updates the shortcut live.
	if err := tt.Click("键帽 D · 单句循环"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("键帽 K"); err != nil {
		t.Fatal(err)
	}
	if combo, ok := a.comboFor(scLoop); !ok || combo.key != ui.KeyK {
		t.Fatalf("study popover rebind failed: %+v", combo)
	}

	// Escape closes the popover without leaving the study page.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.shortcutsOpen || a.page != pageStudy {
		t.Fatalf("Escape must close the popover and stay on study page: open=%v page=%d", a.shortcutsOpen, a.page)
	}

	// Clicking the quiet icon opens it again, and 全部设置 jumps to settings.
	if err := tt.Click("快捷键"); err != nil {
		t.Fatal(err)
	}
	if !a.shortcutsOpen {
		t.Fatal("clicking 快捷键 did not open the popover")
	}
	if err := tt.Click("全部设置"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageSettings || a.settingsTab != settingsShortcuts || a.shortcutsOpen {
		t.Fatalf("全部设置 did not open shortcut settings: page=%d tab=%d open=%v", a.page, a.settingsTab, a.shortcutsOpen)
	}
}
