package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func textNode(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	var found ui.Rect
	ok := false
	for _, node := range tt.AccessAll() {
		if node.Role == ui.RoleText && node.Name == name {
			found, ok = node.Bounds, true
			break
		}
	}
	if !ok {
		t.Fatalf("no text %q: %v", name, tt.Texts())
	}
	return found
}

func TestFormPagesAlignHeadingsAndControls(t *testing.T) {
	for _, size := range homeSizes {
		t.Run("import", func(t *testing.T) {
			a := newImportTestApp(t, podcastServer(t))
			a.prefs = defaultPreferences
			a.page = pageImport
			tt := newTester(a, size[0], size[1])
			tt.Frame()
			title := textNode(t, tt, "添加素材")
			link, ok := tt.AccessByRole(ui.RoleTextField, "链接或 RSS 地址")
			if !ok || link.Bounds.Y <= bottom(title) {
				t.Fatalf("%v: missing link field under heading", size)
			}
			assertNear(t, "import title and field", title.X, link.Bounds.X)
			if size[0] == 1340 {
				assertNear(t, "import title left", title.X, 85)
			}
			saveScreenshot(t, tt, "import-centered", size)
		})
		t.Run("settings", func(t *testing.T) {
			a, _ := newProviderApp(t)
			a.openSettings(settingsAppearance)
			tt := newTester(a, size[0], size[1])
			tt.Frame()
			if vibrantOn {
				left := (float32(size[0]) - 920) / 2
				var last ui.Rect
				for i, tab := range settingsTabs {
					info, ok := tt.AccessByRole(ui.RoleTab, tab.name)
					if !ok || info.Bounds.W <= 0 || info.Selected != (i == 0) {
						t.Fatalf("%v tab %s: %+v", size, tab.name, info)
					}
					if i == 0 {
						assertNear(t, "settings left", info.Bounds.X, left+7)
					} else {
						assertNear(t, "tab centre", centreY(info.Bounds), centreY(last))
						if info.Bounds.X < right(last) {
							t.Fatal("overlapping settings tabs")
						}
					}
					last = info.Bounds
				}
				assertNear(t, "settings right", right(last), left+920-7)
				section := textNode(t, tt, "外观模式")
				if section.Y <= bottom(last) || section.X < left {
					t.Fatalf("settings outside centered form: %v", section)
				}
				saveScreenshot(t, tt, "settings-centered", size)
				return
			}
			title := textNode(t, tt, "设置")
			wantX := (float32(size[0]) + a.sidebarSpan() - formContentWidth) / 2
			assertNear(t, "settings title left", title.X, wantX)
			var last ui.Rect
			var bandY float32
			for i, tab := range settingsTabs {
				info, ok := tt.AccessByRole(ui.RoleTab, tab.name)
				if !ok {
					t.Fatalf("%v: settings tab %q is missing", size, tab.name)
				}
				if info.Bounds.X < 0 || info.Bounds.X+info.Bounds.W > float32(size[0]) {
					t.Fatalf("%v: settings tab %q leaves the window: %+v", size, tab.name, info.Bounds)
				}
				if i == 0 {
					bandY = info.Bounds.Y + info.Bounds.H/2
					assertNear(t, "first tab left", info.Bounds.X, title.X)
				} else if center := info.Bounds.Y + info.Bounds.H/2; center < bandY-1 || center > bandY+1 {
					t.Fatalf("%v: settings tabs wrap: %q centre %.1f, first %.1f", size, tab.name, center, bandY)
				}
				last = info.Bounds
			}

			assertNear(t, "last tab right", last.X+last.W, title.X+formContentWidth)
			section := textNode(t, tt, "外观模式")
			assertNear(t, "settings section left", section.X-space4, title.X)
			for i, theme := range []themeChoice{colorThemes[1], colorThemes[0], colorThemes[2]} {
				chip, ok := tt.AccessByRole(ui.RoleButton, theme.name)
				if !ok {
					t.Fatalf("missing palette %s", theme.name)
				}
				assertNear(t, "palette column", chip.Bounds.X, title.X+float32(i)*244)
				assertNear(t, "palette width", chip.Bounds.W, 232)
				assertNear(t, "palette height", chip.Bounds.H, 98)
			}
			saveScreenshot(t, tt, "settings-centered", size)
		})
	}
}

// The settings text tabs keep the same single-line underlined navigation,
// switch pages by keyboard arrows, and accept clicks.
func TestSettingsTextTabsNavigateByClickAndArrow(t *testing.T) {
	a, _ := newProviderApp(t)
	a.openSettings(settingsAppearance)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	selected, ok := tt.AccessByRole(ui.RoleTab, "外观")
	if !ok || !selected.Selected {
		t.Fatalf("appearance tab is not selected: %+v", selected)
	}
	if err := tt.Click("关于"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settingsTab != settingsAbout || !tt.HasText("应用版本") {
		t.Fatalf("click did not open about: tab %v", a.settingsTab)
	}
	about, ok := tt.AccessByRole(ui.RoleTab, "关于")
	if !ok || !about.Selected {
		t.Fatalf("about tab is not selected after click: %+v", about)
	}
	if err := tt.Click("关于"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	tt.Frame()
	if a.settingsTab != settingsData {
		t.Fatalf("left arrow must move to the previous settings page: %v", a.settingsTab)
	}
	data, ok := tt.AccessByRole(ui.RoleTab, "数据与缓存")
	if !ok || !data.Selected {
		t.Fatalf("data tab is not selected after arrow: %+v", data)
	}
}

// The home practice title is the display heading (28), with the source and
// progress still under it.
func TestHomePracticeTitleUsesDisplaySize(t *testing.T) {
	for _, size := range homeSizes {
		a := homeActionApp(t)
		title := a.items[0].Episode.Title
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		heading := textNode(t, tt, "今日复习")
		name := textNode(t, tt, title)
		if name.H < heading.H*1.2 {
			t.Fatalf("%v: practice title %.1f is not the display heading over %.1f", size, name.H, heading.H)
		}
	}
}
