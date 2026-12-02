package desktop

import "testing"

func TestSettingsOpenOnTheFirstPageOfTheNavigation(t *testing.T) {
	var a app
	if a.settingsTab != settingsTabs[0].value || settingsTabs[0].value != settingsAppearance {
		t.Fatalf("settings open on %v, the navigation starts with %v", a.settingsTab, settingsTabs[0].value)
	}
	seen := map[settingsTab]bool{}
	for _, tab := range settingsTabs {
		if seen[tab.value] {
			t.Fatalf("page %q listed twice", tab.name)
		}
		seen[tab.value] = true
	}
	if len(seen) != int(settingsAbout)+1 {
		t.Fatalf("%d pages in the navigation, %d exist", len(seen), settingsAbout+1)
	}
}
