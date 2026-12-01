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

// TestWindowControlsShareTheTopBandWithoutOverlap checks that, with the title
// bar hidden, nothing the app draws sits under the window controls, and that
// the controls, the sidebar actions and the page header share one centre line.
func TestWindowControlsShareTheTopBandWithoutOverlap(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, compact := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d/compact=%t", size[0], size[1], compact), func(t *testing.T) {
				a := focusTransportApp(t)
				a.exitFocus()
				a.setMode(study.Watch)
				a.prefs.CompactSidebar = compact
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
				focusVideoScreenshot(t, tt, fmt.Sprintf("chrome-normal-compact-%t", compact), size)
				if err := tt.Click("专注"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				tt.Advance(300 * time.Millisecond)
				for _, node := range tt.AccessAll() {
					b := node.Bounds
					if node.Role == ui.RoleButton && b.W > 0 && lights(b.X, b.Y, b.W, b.H) {
						t.Fatalf("focus page: %q sits under the window controls: %+v", node.Name, b)
					}
				}
				if title, ok := tt.Find("专注练习"); !ok || title.X < macBar.Left {
					t.Fatalf("focus title is not to the right of the window controls: %+v", title)
				}
				focusVideoScreenshot(t, tt, "chrome-focus", size)
			})
		}
	}
}

// TestTopBandTipsOpenBelowTheWindowControls hovers the icons next to the
// window controls: a tip above them would be drawn under the controls.
func TestTopBandTipsOpenBelowTheWindowControls(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(fmt.Sprintf("compact=%t", compact), func(t *testing.T) {
			a := focusTransportApp(t)
			a.exitFocus()
			a.setMode(study.Watch)
			a.prefs.CompactSidebar = compact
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
			focusVideoScreenshot(t, tt, fmt.Sprintf("chrome-tip-compact-%t", compact), [2]int{1340, 900})
		})
	}
}
