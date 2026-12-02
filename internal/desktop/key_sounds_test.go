package desktop

import "testing"

func TestEverySwitchHasRecordedPresses(t *testing.T) {
	for _, sw := range keySwitches {
		set := loadKeySwitch(sw.id)
		if set == nil || len(set.rows) != 5 {
			t.Fatalf("%s must have five recorded presses: %+v", sw.id, set)
		}
	}
	if keySwitchName(keySwitchDefault) == "关闭" {
		t.Fatal("the default switch must be one of the switches")
	}
}

func TestKeySwitchChoiceDefaultsAndTurnsOff(t *testing.T) {
	a := &app{}
	if a.keySwitchChoice() != keySwitchDefault {
		t.Fatal("an empty preference picks the default switch")
	}
	a.prefs.KeySwitch = keySwitchOff
	played := 0
	saved := playKeySound
	playKeySound = func(string, bool) { played++ }
	t.Cleanup(func() { playKeySound = saved })
	a.typingClick(false)
	if played != 0 {
		t.Fatal("off must be silent")
	}
}
