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

func TestWindowsStudyToolsSitBelowWindowControls(t *testing.T) {
	bar := ui.TitleBar{Height: 32, Right: 138, Bottom: 32}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := laneApp(t, study.Watch, audioLaneVariants["plain"])
			tt := newTester(a, size[0], size[1])
			tt.SetTitleBar(bar)
			settle(tt)
			check := func(fold string) {
				t.Helper()
				back, ok := tt.Find("返回")
				if !ok {
					t.Fatal("missing study header")
				}
				for _, label := range []string{"本轮练习", fold} {
					r, found := tt.Find(label)
					if !found || r.Y < bar.Bottom || r.X+r.W > float32(size[0]) {
						t.Fatalf("%s does not clear the window controls: %+v", label, r)
					}
					assertNear(t, label, back.Y+back.H/2, r.Y+r.H/2)
				}
			}
			check("收起句子列表")
			saveScreenshot(t, tt, "study-windows-panel", size)
			studyClick(t, tt, "收起句子列表")
			settle(tt)
			check("展开句子列表")
			studyClick(t, tt, "展开句子列表")
			settle(tt)
			check("收起句子列表")
		})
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
