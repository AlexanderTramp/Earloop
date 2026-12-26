package desktop

import (
	"fmt"
	"math"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// AppKit places three native controls 23 points apart. MyGo reports
// their right edge and the symmetric title bar that contains them.
func macTitleBar(diameter float32) ui.TitleBar {
	p := windowOptions(nil).TrafficLightPosition
	return ui.TitleBar{Height: 2*float32(p.Y) + diameter, Left: float32(p.X) + 46 + diameter, Bottom: float32(p.Y) + diameter}
}

var macBar = macTitleBar(14)

func TestMacWindowButtonPlacement(t *testing.T) {
	a := studyApp(t)
	a.page = pageHome
	tt := newTester(a, 1340, 900)
	p := windowOptions(nil).TrafficLightPosition
	if p == nil || p.X != 60 || p.Y != 44 {
		t.Fatalf("window control anchor changed: %+v", p)
	}
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		for _, width := range []int{1120, 1260, 1340, 1728} {
			tt.SetSize(width, 760)
			for _, diameter := range []float32{12, 14} {
				bar := macTitleBar(diameter)
				tt.SetTitleBar(bar)
				settle(tt)
				brand := homeAction(t, tt, "首页").Bounds
				if gap := brand.X - bar.Left; gap < 12 || gap > 18 {
					t.Fatalf("%d: native buttons to brand gap %v", width, gap)
				}
				assertNear(t, "native buttons and brand", centerY(brand), bar.Bottom-diameter/2)
			}
		}
		tt.SetTitleBar(ui.TitleBar{})
		settle(tt)
		full := homeAction(t, tt, "首页").Bounds
		tt.SetTitleBar(macBar)
		settle(tt)
		restored := homeAction(t, tt, "首页").Bounds
		if full.X >= macBar.Left || restored.X < macBar.Left+14 {
			t.Fatalf("stale title bar inset: %v -> %v", full, restored)
		}
	}
}

func TestWindowChromeSafeArea(t *testing.T) {
	for _, kind := range []chromeKind{navigationChrome, studyChrome, subpageChrome, grammarChrome, reviewChrome, wordReviewChrome, detailChrome} {
		for _, bar := range []ui.TitleBar{macBar, macTitleBar(12), {Height: 106, Left: 152, Bottom: 61}, {Height: 32, Right: 138, Bottom: 32}, {}} {
			detail := kind == reviewChrome || kind == wordReviewChrome || kind == detailChrome
			below := detail || kind == studyChrome
			tt := ui.NewTester(func(c *ui.Context) {
				outer := ui.Column(c).Fill()
				if kind == grammarChrome {
					outer.Padding(detailContentTop(c.TitleBar()), space5, 0, space5)
				}
				if detail {
					outer.Padding(detailContentTop(c.TitleBar())+detailHeaderInset(c, 66), space5, 0, space5)
				}
				outer.Children(func() {
					WindowChrome(c.Key("test-chrome"), kind, func() {
						ui.ButtonBase(c.Key("first")).Size(36, 36).Label("first")
						ui.Box(c).Grow(1)
						ui.ButtonBase(c.Key("last")).Size(36, 36).Label("last")
					})
				})
			}, 1120, 760)
			tt.SetTitleBar(bar)
			tt.Frame()
			first := homeAction(t, tt, "first").Bounds
			last := homeAction(t, tt, "last").Bounds
			if first.Y < bar.Bottom && (first.X < bar.Left+12 || right(last) > 1120-bar.Right-12) {
				t.Fatalf("chrome %d overlaps native controls %+v: %v %v", kind, bar, first, last)
			}
			if bar.Left > 0 && !below {
				assertNear(t, "toolbar centre", centerY(first), bar.Height/2)
			}
			if below && first.Y < bar.Bottom {
				t.Fatalf("detail toolbar %d starts above native controls %v: %v", kind, bar, first)
			}
		}
	}
}

// The workbench is always beside the stage, with its tabs and tools aligned in
// the header below the window controls at both supported sizes.
func TestStudySentencePanelTabsAndAnchorAtBothSizes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := docsApp(t)
		ep := &a.items[0].Episode
		ep.SourceURL = bbcEpisodeURL
		a.worksheet = worksheetState{episode: ep.ID}
		a.media = mediaUsable
		a.showStudy()
		tt := newTester(a, size[0], size[1])
		tt.SetTitleBar(macBar)
		settle(tt)
		var first ui.Rect
		lastRight := float32(-1)
		for i, name := range []string{"练习", "字幕"} {
			info, ok := tt.AccessByRole(ui.RoleTab, name)
			if !ok {
				t.Fatalf("%v: the %s tab is missing", size, name)
			}
			tab := info.Bounds
			if tab.X < 0 || right(tab) > float32(size[0])-space5 {
				t.Fatalf("%v: the %s tab is outside the workbench header: %+v", size, name, tab)
			}
			if i == 0 {
				first = tab
			} else if tab.Y != first.Y {
				t.Fatalf("%v: the %s tab %+v is not on the row of 练习 %+v", size, name, tab, first)
			}
			if tab.X <= lastRight {
				t.Fatalf("%v: the tabs run backwards at %s: %.0f then %.0f", size, name, lastRight, tab.X)
			}
			lastRight = right(tab)
		}
		if _, ok := tt.AccessByRole(ui.RoleMenuButton, "更多字幕操作"); !ok {
			t.Fatalf("%v: the subtitle menu is missing", size)
		}
		saveScreenshot(t, tt, "study-tabs-expanded", size)
	}
}

func TestRightWindowControlsKeepSidebarToggleInPlace(t *testing.T) {
	bar := ui.TitleBar{Height: 32, Right: 138, Bottom: 32}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := studyApp(t)
			if vibrantOn {
				// Vibrant mode replaces the left sidebar with the top navigation island.
				a.page = pageHome
				tt := ui.NewTester(a.view, size[0], size[1])
				tt.SetTitleBar(bar)
				tt.Frame()
				for _, node := range tt.AccessAll() {
					b := node.Bounds
					if node.Role == ui.RoleButton && b.W > 0 && b.H > 0 && b.Y < bar.Bottom && b.X+b.W > float32(size[0])-bar.Right {
						t.Fatalf("%q overlaps the Windows caption buttons: %+v", node.Name, b)
					}
				}
				imp, ok := tt.AccessByRole(ui.RoleButton, "添加素材")
				if !ok {
					t.Fatal("missing import button on top island")
				}
				if imp.Bounds.Y < bar.Bottom {
					t.Fatalf("import button should sit below Windows caption buttons: %+v (bar.Bottom=%v)", imp.Bounds, bar.Bottom)
				}
				inset := min(40, max(space5, (float32(size[0])-1040)/7.5))
				wantRight := float32(size[0]) - inset - 18
				if math.Abs(float64(right(imp.Bounds)-wantRight)) > 1 {
					t.Fatalf("import button should align with the island right padding: got %.1f, want %.1f", right(imp.Bounds), wantRight)
				}
				saveScreenshot(t, tt, "chrome-windows-island", size)
				return
			}
			a.studySidebarOpen = true
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetTitleBar(bar)
			tt.Frame()
			fold, ok := tt.AccessByRole(ui.RoleButton, "收起侧边栏")
			if !ok || fold.Bounds.X+fold.Bounds.W > railWidth {
				t.Fatalf("fold button is outside the top of the rail: %+v", fold.Bounds)
			}
			saveScreenshot(t, tt, "chrome-windows-expanded", size)
			x, y := fold.Bounds.X+fold.Bounds.W/2, fold.Bounds.Y+fold.Bounds.H/2
			tt.ClickAt(x, y)
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			expand, ok := tt.AccessByRole(ui.RoleButton, "展开侧边栏")
			if !a.sidebarCompact() || !ok || expand.Bounds.Y != fold.Bounds.Y {
				t.Fatalf("expand button moved out of the title band: %+v", expand.Bounds)
			}
			assertNear(t, "sidebar toggle centre", x, expand.Bounds.X+expand.Bounds.W/2)
			saveScreenshot(t, tt, "chrome-windows-collapsed", size)
			tt.ClickAt(x, y)
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			if a.sidebarCompact() {
				t.Fatal("the same location should reopen the sidebar")
			}
			for _, node := range tt.AccessAll() {
				b := node.Bounds
				if node.Role == ui.RoleButton && b.W > 0 && b.H > 0 && b.Y < bar.Bottom && b.X+b.W > float32(size[0])-bar.Right {
					t.Fatalf("%q overlaps the Windows caption buttons: %+v", node.Name, b)
				}
			}
		})
	}
}

// TestWindowControlsShareTheTopBandWithoutOverlap checks that, with the title
// bar hidden, nothing the app draws sits under the window controls, and that
// the controls, the navigation actions and the page header share one centre line.
func TestWindowControlsShareTheTopBandWithoutOverlap(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, compact := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d/compact=%t", size[0], size[1], compact), func(t *testing.T) {
				a := studyApp(t)
				if vibrantOn {
					a.page = pageHome
					islandBar := macBar
					tt := ui.NewTester(a.view, size[0], size[1])
					tt.SetTitleBar(islandBar)
					tt.Frame()
					lights := func(x, y, w, h float32) bool {
						return x < islandBar.Left && y < islandBar.Bottom && x+w > 0 && y+h > 0
					}
					for _, node := range tt.AccessAll() {
						b := node.Bounds
						if node.Role == ui.RoleButton && b.W > 0 && lights(b.X, b.Y, b.W, b.H) {
							t.Fatalf("%q sits under the window controls: %+v", node.Name, b)
						}
					}
					islandCenterY := islandBar.Height / 2
					for _, label := range []string{"首页", "学习大厅", "设置", "添加素材"} {
						btn, ok := tt.AccessByRole(ui.RoleButton, label)
						if !ok {
							t.Fatalf("missing top island button %q", label)
						}
						assertNear(t, label+" centre line", btn.Bounds.Y+btn.Bounds.H/2, islandCenterY)
					}
					saveScreenshot(t, tt, fmt.Sprintf("chrome-normal-island-%t", compact), size)
					return
				}
				a.setMode(study.Watch)
				a.studySidebarOpen = !compact
				tt := ui.NewTester(a.view, size[0], size[1])
				tt.SetTitleBar(macBar)
				tt.Frame()
				lights := func(x, y, w, h float32) bool {
					return x < macBar.Left && y < macBar.Bottom && x+w > 0 && y+h > 0
				}
				for _, node := range tt.AccessAll() {
					b := node.Bounds
					if node.Role == ui.RoleButton && b.W > 0 && lights(b.X, b.Y, b.W, b.H) {
						t.Fatalf("%q sits under the window controls: %+v", node.Name, b)
					}
				}
				if compact {
					// The icons are centred in the rail, so its width is twice the centre.
					if expand, ok := tt.AccessByRole(ui.RoleButton, "展开侧边栏"); !ok || 2*(expand.Bounds.X+expand.Bounds.W/2) < macBar.Left+space2-2 {
						t.Fatalf("the folded sidebar is narrower than the window controls: %+v", expand.Bounds)
					}
				} else {
					fold, ok := tt.AccessByRole(ui.RoleButton, "收起侧边栏")
					if !ok || fold.Bounds.Y+fold.Bounds.H/2 != topBarHeight/2 {
						t.Fatalf("sidebar fold is not on the controls' centre line: %+v", fold.Bounds)
					}
				}
				saveScreenshot(t, tt, fmt.Sprintf("chrome-normal-compact-%t", compact), size)
			})
		}
	}
}

// TestTopBandTipsOpenBelowTheWindowControls hovers the icons next to the
// window controls: a tip above them would be drawn under the controls.
func TestTopBandTipsOpenBelowTheWindowControls(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(fmt.Sprintf("compact=%t", compact), func(t *testing.T) {
			a := studyApp(t)
			if vibrantOn {
				a.page = pageHome
				tt := ui.NewTester(a.view, 1340, 900)
				tt.SetTitleBar(macBar)
				tt.Frame()
				name := "设置"
				if compact {
					name = "切换夜空暗色"
				}
				icon, ok := tt.AccessByRole(ui.RoleButton, name)
				if !ok {
					t.Fatalf("no %q icon", name)
				}
				tt.Move(icon.Bounds.X+icon.Bounds.W/2, icon.Bounds.Y+icon.Bounds.H/2)
				for range 8 {
					tt.Advance(100 * time.Millisecond)
				}
				tipNode, ok := tt.AccessByRole(ui.RoleTooltip, "")
				if !ok {
					t.Fatal("the tip did not show")
				}
				tip := tipNode.Bounds
				if tip.Y < icon.Bounds.Y+icon.Bounds.H {
					t.Fatalf("the tip opens above its icon, under the window controls: %+v over %+v", tip, icon.Bounds)
				}
				saveScreenshot(t, tt, fmt.Sprintf("chrome-tip-island-%t", compact), [2]int{1340, 900})
				return
			}
			a.setMode(study.Watch)
			a.studySidebarOpen = !compact
			tt := ui.NewTester(a.view, 1340, 900)
			tt.SetTitleBar(macBar)
			tt.Frame()
			name := "收起侧边栏"
			if compact {
				name = "展开侧边栏"
			}
			icon, ok := tt.AccessByRole(ui.RoleButton, name)
			if !ok {
				t.Fatalf("no %q icon", name)
			}
			tt.Move(icon.Bounds.X+icon.Bounds.W/2, icon.Bounds.Y+icon.Bounds.H/2)
			for range 8 {
				tt.Advance(100 * time.Millisecond)
			}
			tipNode, ok := tt.AccessByRole(ui.RoleTooltip, "")
			if !ok {
				t.Fatal("the tip did not show")
			}
			tip := tipNode.Bounds
			if tip.Y < icon.Bounds.Y+icon.Bounds.H {
				t.Fatalf("the tip opens above its icon, under the window controls: %+v over %+v", tip, icon.Bounds)
			}
			saveScreenshot(t, tt, fmt.Sprintf("chrome-tip-compact-%t", compact), [2]int{1340, 900})
		})
	}
}

// On Windows the study top band spans the window and its actions end clear of
// the caption buttons, with the workbench keeping its menu at the window's
// gutter instead of drifting inward on a wide display. macOS keeps its capped,
// centred composition unchanged on the same window.
func TestStudyBandAndWorkbenchMeetTheWindowTrailingEdgeOnWindows(t *testing.T) {
	bar := ui.TitleBar{Height: 32, Right: 138, Bottom: 32}
	for _, size := range [][2]int{{1920, 1032}, {1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := designApp(t, study.Watch)
			a.item().Episode.Title = "BBC Learning English — Real Easy English / Talking about Christmas"
			a.prefs.SidePanelWidth = sidePanelMaxWidth
			tt := newTester(a, size[0], size[1])
			tt.SetTitleBar(bar)
			settle(tt)
			more, ok := tt.AccessByRole(ui.RoleMenuButton, "更多")
			if !ok {
				t.Fatal("the playback more menu is missing")
			}
			subMenu, ok := tt.AccessByRole(ui.RoleMenuButton, "更多字幕操作")
			if !ok {
				t.Fatal("the subtitle menu is missing")
			}
			back, ok := tt.AccessByRole(ui.RoleButton, "返回")
			if !ok {
				t.Fatal("the back button is missing")
			}
			inset := min(40, max(space5, (float32(size[0])-1040)/7.5))
			if got, want := right(more.Bounds), float32(size[0])-bar.Right-space4; math.Abs(float64(got-want)) > 1 {
				t.Fatalf("the top-band actions do not end clear of the caption buttons: more %+v, want right edge %.0f", more.Bounds, want)
			}
			if got, want := right(subMenu.Bounds), float32(size[0])-bar.Right-space4; math.Abs(float64(got-want)) > 1 {
				t.Fatalf("the workbench menu does not sit on the band's trailing line: %+v, want right edge %.0f", subMenu.Bounds, want)
			}
			if math.Abs(float64(right(more.Bounds)-right(subMenu.Bounds))) > 1 {
				t.Fatalf("the two more menus are not aligned: more %+v, subtitle menu %+v", more.Bounds, subMenu.Bounds)
			}
			if got, want := back.Bounds.X, inset+18; math.Abs(float64(got-want)) > 1 {
				t.Fatalf("the top band does not span the window: back %+v, want X %.0f", back.Bounds, want)
			}
		})
	}
	// macOS on a wide window keeps the same geometry it had before: the
	// centred 1760 body with the band inside it.
	a := designApp(t, study.Watch)
	a.item().Episode.Title = "BBC Learning English — Real Easy English / Talking about Christmas"
	a.prefs.SidePanelWidth = sidePanelMaxWidth
	tt := newTester(a, 1920, 1032)
	tt.SetTitleBar(macBar)
	settle(tt)
	more, _ := tt.AccessByRole(ui.RoleMenuButton, "更多")
	subMenu, _ := tt.AccessByRole(ui.RoleMenuButton, "更多字幕操作")
	back, _ := tt.AccessByRole(ui.RoleButton, "返回")
	if back.Bounds.X != 214 || right(more.Bounds) != 1758 || right(subMenu.Bounds) != 1800 {
		t.Fatalf("macOS wide study layout changed: back=%+v more=%+v subMenu=%+v", back.Bounds, more.Bounds, subMenu.Bounds)
	}
}
