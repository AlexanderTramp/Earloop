package desktop

import (
	"fmt"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// macBar is the room the traffic lights take at trafficLights.
var macBar = ui.TitleBar{Height: topBarHeight, Left: 72, Bottom: topBarHeight/2 + 6}

func TestWideWindowsStudyAudioLaneGrowsWithFoldedPanel(t *testing.T) {
	a := laneApp(t, study.Watch, audioLaneVariants["plain"])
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
			tt := newTester(a, size[0], size[1])
			tt.SetTitleBar(bar)
			settle(tt)
			var initial [2]ui.Rect
			for i, fold := range []string{"收起句子列表", "展开句子列表", "收起句子列表"} {
				for _, elapsed := range []time.Duration{0, 80 * time.Millisecond, 200 * time.Millisecond} {
					tt.Advance(elapsed)
					tt.Frame()
					for j, label := range []string{"本轮练习", fold} {
						r, found := tt.Find(label)
						if !found || right(r) > float32(size[0])-bar.Right || r.Y < 0 || bottom(r) > topBarHeight {
							t.Fatalf("%v %v %s outside title safe area: %v", size, bar, label, r)
						}
						if label != "本轮练习" {
							if r.W <= 40 {
								t.Fatalf("%v %v %s has no room for the panel icon and 字幕: %v", size, bar, label, r)
							}
							if a.hideSidebar {
								text, shown := tt.Find("字幕")
								if !shown || text.X < r.X || right(text) > right(r) || text.Y < r.Y || bottom(text) > bottom(r) {
									t.Fatalf("%v %v: the folded toggle does not show 字幕 beside its icon: %v in %v", size, bar, text, r)
								}
							}
						}
						if i == 0 {
							initial[j] = r
						} else if r != initial[j] {
							t.Fatalf("%s moved %v to %v", label, initial[j], r)
						}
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

// The expanded sentence panel offers 字幕, 总结 and 练习 as tabs on one row
// while the folded page keeps the 字幕 toggle at the same anchor; both sizes
// are rendered for the visual check.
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
		toggle, ok := tt.AccessByRole(ui.RoleButton, "收起句子列表")
		if !ok || toggle.Bounds.W <= 40 {
			t.Fatalf("%v: the expanded toggle lacks room for 字幕 and the icon: %+v %v", size, toggle.Bounds, ok)
		}
		var first ui.Rect
		lastRight := float32(-1)
		for i, name := range []string{"字幕", "总结", "练习"} {
			info, ok := tt.AccessByRole(ui.RoleTab, name)
			if !ok {
				t.Fatalf("%v: the %s tab is missing", size, name)
			}
			tab := info.Bounds
			if tab.X < 0 || right(tab) > float32(size[0]) || tab.Y < 0 || bottom(tab) > float32(size[1]) {
				t.Fatalf("%v: the %s tab is outside the window: %+v", size, name, tab)
			}
			if i == 0 {
				first = tab
			} else if tab.Y != first.Y {
				t.Fatalf("%v: the %s tab %+v is not on the row of 字幕 %+v", size, name, tab, first)
			}
			if tab.X <= lastRight {
				t.Fatalf("%v: the tabs run backwards at %s: %.0f then %.0f", size, name, lastRight, tab.X)
			}
			lastRight = right(tab)
		}
		more, ok := tt.AccessByRole(ui.RoleMenuButton, "更多字幕操作")
		if !ok || more.Bounds.Y+more.Bounds.H/2 != first.Y+first.H/2 {
			t.Fatalf("%v: the subtitle menu %+v is not on the tab row %+v", size, more.Bounds, first)
		}
		saveScreenshot(t, tt, "study-tabs-expanded", size)
		studyClick(t, tt, "收起句子列表")
		settle(tt)
		if fold, ok := tt.AccessByRole(ui.RoleButton, "展开句子列表"); !ok || fold.Bounds.W <= 40 || right(fold.Bounds) != right(toggle.Bounds) {
			t.Fatalf("%v: the folded toggle moved or lost its label: %+v (was %+v)", size, fold.Bounds, toggle.Bounds)
		}
		if !tt.HasText("字幕") {
			t.Fatalf("%v: the folded toggle does not say 字幕", size)
		}
		saveScreenshot(t, tt, "study-tabs-folded", size)
	}
}

func TestRightWindowControlsKeepSidebarToggleInPlace(t *testing.T) {
	bar := ui.TitleBar{Height: 32, Right: 138, Bottom: 32}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := studyApp(t)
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
// the controls, the sidebar actions and the page header share one centre line.
func TestWindowControlsShareTheTopBandWithoutOverlap(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, compact := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d/compact=%t", size[0], size[1], compact), func(t *testing.T) {
				a := studyApp(t)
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
