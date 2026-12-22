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
	for _, action := range playbackActions {
		if icons[action.icon] == nil {
			t.Fatalf("%s names the missing icon %q", action.id, action.icon)
		}
		if seen[action.id] {
			t.Fatalf("action %s twice", action.id)
		}
		seen[action.id] = true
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
	tt.Key(0, ui.KeyP)
	tt.Frame()
	if open := a.openMenus["rate"]; open == nil || !*open {
		t.Fatal("P must open the 倍速 menu")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Key(0, ui.KeyL)
	tt.Frame()
	if !a.item().Session.Loop {
		t.Fatal("L must turn the single-sentence loop on")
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
	tt.Key(0, ui.KeyP)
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
	for _, name := range []string{"播放 / 暂停", "上一句", "字幕显示", "恢复默认快捷键"} {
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
