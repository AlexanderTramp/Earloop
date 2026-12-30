package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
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
		for _, name := range []string{"外观", "学习与生词", "快捷键", "订阅与平台", "AI 与模型", "数据与组件", "关于"} {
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
		if !ok || section.Y < bandBottom {
			t.Fatalf("%v: section missing or beneath tabs: %v, %v", size, section, bandBottom)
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

func TestAboutQQGroupCopyAndDialog(t *testing.T) {
	a, _ := newProviderApp(t)
	a.openSettings(settingsAbout)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if !tt.HasText("交流与反馈") || !tt.HasText(qqGroupNumber) {
		t.Fatalf("QQ group row missing on About page: %v", tt.Texts())
	}
	if err := tt.Click("复制群号"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != qqGroupNumber {
		t.Fatalf("clipboard = %q, want %q", got, qqGroupNumber)
	}
	if err := tt.Click("查看二维码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.qqGroupOpen || !tt.HasText("Earloop QQ 交流群") {
		t.Fatalf("QQ QR dialog did not open: open=%v texts=%v", a.qqGroupOpen, tt.Texts())
	}
	if qqGroupQR() == nil {
		t.Fatal("embedded QQ group QR image failed to decode")
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.qqGroupOpen {
		t.Fatal("QQ QR dialog did not close")
	}
}

func TestToolSettingsRowSpacing(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := newImportTestApp(t, podcastServer(t))
		a.prefs = defaultPreferences
		a.refreshComponents()
		for i := range a.components.steps {
			a.components.steps[i].ready = true
		}
		a.page, a.settingsTab = pageSettings, settingsData
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		tt.Advance(time.Second)
		saveScreenshot(t, tt, "tool-settings-ready", size)
		status, ok := tt.Find("已就绪")
		if !ok || status.H > heightControl {
			t.Fatalf("%v: component status should fit on one line: %+v", size, status)
		}
		checkSpacing := func(tt *ui.Tester, group []string) {
			if last, ok := tt.Find(group[len(group)-1]); !ok || last.H <= 0 {
				tt.Scroll(float32(size[0])/2, 400, 0, 260)
				tt.Frame()
			}
			var prev float32
			for i, label := range group {
				box, ok := tt.Find(label)
				if !ok {
					t.Fatalf("%v: missing %s", size, label)
				}
				center := box.Y + box.H/2
				if delta := center - prev - (heightLarge + 2*space2 + 1); i > 0 && (delta < -2 || delta > 2) {
					t.Errorf("%v: row spacing before %s = %.1f", size, label, center-prev)
				}
				prev = center
			}
		}
		checkSpacing(tt, []string{"提前准备全部组件", "媒体处理", "语音识别", "英语识别模型", "视频下载"})

		a.openLocalModels()
		tt = newTester(a, size[0], size[1])
		tt.Frame()
		checkSpacing(tt, []string{"没有字幕时自动转写", "均衡"})
	}
}
