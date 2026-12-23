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
	for _, kind := range []chromeKind{navigationChrome, studyChrome, resultChrome, grammarChrome, reviewChrome, wordReviewChrome, detailChrome} {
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

func TestWideWindowsStudyAudioLaneGrowsWithFoldedPanel(t *testing.T) {
	a := laneApp(t, study.Watch, audioLaneVariants["plain"])
	a.prefs.Workbench = workbenchFolded
	a.hideSidebar = true
	var previousWidth, previousY float32
	for _, size := range [][2]int{{1120, 760}, {1340, 900}, {1920, 1032}} {
		tt := newTester(a, size[0], size[1])
		tt.SetTitleBar(ui.TitleBar{Height: 32, Right: 138, Bottom: 32})
		settle(tt)
		play, ok := tt.AccessByRole(ui.RoleButton, "播放")
		if !ok || play.Bounds.W < 44 || play.Bounds.H < 44 {
			t.Fatalf("%v: play target is smaller than 44 DIP: %+v", size, play.Bounds)
		}
		seek, ok := tt.Find("播放位置")
		if !ok || seek.W <= previousWidth || seek.Y <= previousY {
			t.Fatalf("%v: expected the seek bar below %.0f and wider than %.0f, got %+v", size, previousY, previousWidth, seek)
		}
		previousWidth, previousY = seek.W, seek.Y
		saveScreenshot(t, tt, "study-responsive-windows", size)
	}
}

func TestStudyPanelToolsStayFixedAcrossToggle(t *testing.T) {
	for _, bar := range []ui.TitleBar{macBar, {Height: 32, Right: 138, Bottom: 32}} {
		for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
			a := laneApp(t, study.Watch, audioLaneVariants["plain"])
			a.prefs.Workbench = workbenchOpen
			tt := newTester(a, size[0], size[1])
			tt.SetTitleBar(bar)
			settle(tt)
			for i, fold := range []string{"收起句子列表", "展开句子列表", "收起句子列表"} {
				settle(tt)
				for _, label := range []string{fold} {
					r, found := tt.Find(label)
					if !found || right(r) > float32(size[0])-space5 || r.Y < bar.Bottom || bottom(r) > studyChromeTop(bar)+topBarHeight {
						t.Fatalf("%v %v %s outside title safe area: %v", size, bar, label, r)
					}
					if a.hideSidebar {
						if r.W <= 40 {
							t.Fatalf("%v %v %s has no room for the panel icon and 工作台: %v", size, bar, label, r)
						}
						text, shown := tt.Find("工作台")
						if !shown || text.X < r.X || right(text) > right(r) || text.Y < r.Y || bottom(text) > bottom(r) {
							t.Fatalf("%v %v: the folded toggle does not show 工作台 beside its icon: %v in %v", size, bar, text, r)
						}
					} else if r.W != 36 || r.H != 36 {
						t.Fatalf("%v %v %s should be a 36x36 icon button when expanded: %v", size, bar, label, r)
					}
				}
				saveScreenshot(t, tt, fmt.Sprintf("panel-anchor-%v-%d", bar.Right, i), size)
				if i < 2 {
					studyClick(t, tt, fold)
				}
			}
		}
	}
}

// The expanded workbench offers 练习, 字幕, 总结 (and 课后题 when available) as
// segmented tabs alongside the workbench controls below the traffic lights, while the
// folded page shows a single minimal top bar with the 工作台 toggle.
func TestStudySentencePanelTabsAndAnchorAtBothSizes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := docsApp(t)
		ep := &a.items[0].Episode
		ep.SourceURL = bbcEpisodeURL
		a.worksheet = worksheetState{episode: ep.ID}
		a.media = mediaUsable
		a.prefs.Workbench = workbenchOpen
		a.showStudy()
		tt := newTester(a, size[0], size[1])
		tt.SetTitleBar(macBar)
		settle(tt)
		toggle, ok := tt.AccessByRole(ui.RoleButton, "收起句子列表")
		if !ok || toggle.Bounds.W != 36 || toggle.Bounds.H != 36 {
			t.Fatalf("%v: the expanded toggle should be a 36x36 icon button: %+v %v", size, toggle.Bounds, ok)
		}
		var first ui.Rect
		lastRight := float32(-1)
		for i, name := range []string{"练习", "字幕", "总结"} {
			info, ok := tt.AccessByRole(ui.RoleTab, name)
			if !ok {
				t.Fatalf("%v: the %s tab is missing", size, name)
			}
			tab := info.Bounds
			if tab.X < 0 || right(tab) >= toggle.Bounds.X || math.Abs(float64(centreY(tab)-centreY(toggle.Bounds))) > 1 {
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
		studyClick(t, tt, "收起句子列表")
		settle(tt)
		if fold, ok := tt.AccessByRole(ui.RoleButton, "展开句子列表"); !ok || fold.Bounds.W <= 40 || fold.Bounds.Y < macBar.Bottom || bottom(fold.Bounds) > studyChromeTop(macBar)+topBarHeight {
			t.Fatalf("%v: the folded toggle is misplaced or lost its label: %+v", size, fold.Bounds)
		}
		if !tt.HasText("工作台") {
			t.Fatalf("%v: the folded toggle does not say 工作台", size)
		}
		saveScreenshot(t, tt, "study-tabs-folded", size)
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
