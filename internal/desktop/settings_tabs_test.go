package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The rule between two rows of a settings card stops short of both edges,
// aligned with the rows' text, instead of running into the card's corners.
func TestSettingsCardDividersStopShortOfTheEdges(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(400).Padding(space4).Children(func() {
			settingsSection(c, "测试", func() {
				settingRow(c, "第一项", "", func() { ui.Text(c, "甲") })
				settingRow(c, "第二项", "", func() { ui.Text(c, "乙") })
			})
		})
	}, 480, 300)
	tt.Frame()
	first, okFirst := tt.Find("第一项")
	second, okSecond := tt.Find("第二项")
	control, okControl := tt.Find("甲")
	if !okFirst || !okSecond || !okControl {
		t.Fatalf("settings rows are missing: %v", tt.Texts())
	}
	img := tt.Image()
	best, bestMin, bestMax := 0, 0, 0
	for y := int(first.Y + first.H); y < int(second.Y); y++ {
		count, minX, maxX := 0, 1<<30, -1
		for x := 0; x < img.Bounds().Max.X; x++ {
			if near(img.At(x, y), line, 3) {
				count++
				minX, maxX = min(minX, x), max(maxX, x)
			}
		}
		if count > best {
			best, bestMin, bestMax = count, minX, maxX
		}
	}
	if best < 200 {
		t.Fatalf("no divider between the rows: longest line-coloured run is %d px", best)
	}
	cardRight := control.X + control.W + space4
	if float32(bestMin) < first.X-2 || float32(bestMin) <= first.X-space4+2 {
		t.Fatalf("the divider starts at %d, at the card's edge instead of its text (%.0f)", bestMin, first.X)
	}
	if float32(bestMax) > cardRight-space4+2 || float32(bestMax) >= cardRight-2 {
		t.Fatalf("the divider ends at %d, at the card's edge (%.0f) instead of short of it", bestMax, cardRight)
	}
	saveScreenshot(t, tt, "settings-inset-divider", [2]int{480, 300})
}

// The settings categories are one band of tabs above the form, not a second
// column beside the sidebar: every tab is inside the window, the form starts
// under them, and choosing a tab swaps the form.
func TestSettingsTabsAreOneBandAboveTheForm(t *testing.T) {
	for _, size := range homeSizes {
		a, _ := newProviderApp(t)
		a.openSettings(settingsAppearance)
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		var bandBottom, railRight float32
		for _, name := range []string{"外观", "学习与生词", "快捷键", "订阅更新", "AI 服务", "转写与工具", "数据与缓存", "关于"} {
			tab, ok := tt.Find(name)
			if !ok {
				t.Fatalf("%v: tab %q is missing: %v", size, name, tt.Texts())
			}
			if tab.X < 0 || tab.X+tab.W > float32(size[0]) {
				t.Errorf("%v: tab %q leaves the window: %+v", size, name, tab)
			}
			bandBottom = max(bandBottom, tab.Y+tab.H)
			railRight = max(railRight, tab.X+tab.W)
		}
		section, ok := tt.Find("颜色主题")
		if !ok {
			section, ok = tt.Find("外观模式")
		}
		if ok {
			if vibrantOn {
				if section.X < railRight {
					t.Errorf("%v: the form starts at %.0f, inside the left rail that ends at %.0f", size, section.X, railRight)
				}
			} else if section.Y < bandBottom {
				t.Errorf("%v: the form starts at %.0f, inside the tab band that ends at %.0f", size, section.Y, bandBottom)
			}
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

func TestToolSettingsRowSpacing(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := newImportTestApp(t, podcastServer(t))
		a.prefs = defaultPreferences
		a.refreshComponents()
		for i := range a.components.steps {
			a.components.steps[i].ready = true
		}
		a.page, a.settingsTab = pageSettings, settingsTools
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		tt.Advance(time.Second)
		saveScreenshot(t, tt, "tool-settings-ready", size)
		status, ok := tt.Find("已就绪")
		if !ok || status.H > heightControl {
			t.Fatalf("%v: component status should fit on one line: %+v", size, status)
		}
		for _, group := range [][]string{
			{"提前准备全部组件", "媒体处理", "语音识别", "英语识别模型", "视频下载"},
			{"没有字幕时自动转写", "快速"},
		} {
			// A lower row can sit below the 760-high window until scrolled in.
			if last, ok := tt.Find(group[len(group)-1]); !ok || last.H <= 0 {
				tt.Scroll(float32(size[0])/2, 400, 0, 150)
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
	}
}
