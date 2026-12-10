package desktop

import (
	"testing"
	"time"
)

// The settings categories are one band of tabs above the form, not a second
// column beside the sidebar: every tab is inside the window, the form starts
// under them, and choosing a tab swaps the form.
func TestSettingsTabsAreOneBandAboveTheForm(t *testing.T) {
	for _, size := range homeSizes {
		a, _ := newProviderApp(t)
		a.openSettings(settingsAppearance)
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		var bandBottom float32
		for _, name := range []string{"外观", "学习与生词", "快捷键", "订阅更新", "AI 服务", "转写与工具", "数据与缓存", "关于"} {
			tab, ok := tt.Find(name)
			if !ok {
				t.Fatalf("%v: tab %q is missing: %v", size, name, tt.Texts())
			}
			if tab.X < 0 || tab.X+tab.W > float32(size[0]) {
				t.Errorf("%v: tab %q leaves the window: %+v", size, name, tab)
			}
			bandBottom = max(bandBottom, tab.Y+tab.H)
		}
		section, ok := tt.Find("颜色主题")
		if !ok {
			section, ok = tt.Find("外观模式")
		}
		if ok && section.Y < bandBottom {
			t.Errorf("%v: the form starts at %.0f, inside the tab band that ends at %.0f", size, section.Y, bandBottom)
		}
		if err := tt.Click("关于"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if a.settingsTab != settingsAbout || !tt.HasText("应用版本") {
			t.Fatalf("%v: the about tab did not open: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "settings-tabs", size)
	}
}
