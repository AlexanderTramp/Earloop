package desktop

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFocusPageFlatControlsOperateOnCurrentTask(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := focusPageApp(t)
			tt := ui.NewTester(a.view, size[0], size[1])
			bar, ok := tt.AccessByRole(ui.RoleToolbar, "练习控制")
			toggle, toggleOK := tt.AccessByRole(ui.RoleToggleButton, "显示译文")
			rate, rateOK := tt.AccessByRole(ui.RoleMenuButton, "播放速度 1×")
			if !ok || !toggleOK || !rateOK || toggle.Bounds.X >= float32(size[0])/2 || rate.Bounds.X <= float32(size[0])/2 {
				t.Fatal("translation and playback options must flank the transport")
			}
			if rate.Bounds.H != toggle.Bounds.H || rate.Bounds.H != heightLarge {
				t.Fatalf("left and right toolbar controls must share one height: %v and %v", toggle.Bounds.H, rate.Bounds.H)
			}
			for _, label := range []string{"语法分析"} {
				control, ok := tt.AccessByRole(ui.RoleButton, label)
				if !ok {
					t.Fatalf("%q must be available without opening a menu", label)
				}
				focusPageNear(t, label+" alignment", control.Bounds.Y+control.Bounds.H/2, toggle.Bounds.Y+toggle.Bounds.H/2)
			}
			if bar.Bounds.Y+bar.Bounds.H > float32(size[1]) {
				t.Fatal("control bar is outside the first screen")
			}
			focusPageClick(t, tt, "显示译文")
			focusTranslationScreenshot(t, tt, "toolbar-flat", size)
			focusPageClick(t, tt, "播放速度 1×")
			tt.Frame()
			for _, rate := range []string{"0.75×", "1.25×", "1.5×"} {
				if !tt.HasText(rate) {
					t.Fatalf("the speed menu must list %s at once", rate)
				}
			}
			focusPageClick(t, tt, "1.5×")
			tt.Frame()
			if a.item().Session.Rate != 1.5 {
				t.Fatalf("choosing a speed must set it in one step, got %v", a.item().Session.Rate)
			}
			saved := a.focusBookmarked()
			label := "收藏本句"
			if saved {
				label = "取消收藏"
			}
			focusPageClick(t, tt, label)
			if a.focusBookmarked() == saved {
				t.Fatal("direct bookmark control did not update the current source sentence")
			}
			focusTranslationScreenshot(t, tt, "toolbar-selected", size)
			for _, tool := range []struct{ label, view string }{
				{"语法分析", "grammar"},
			} {
				focusPageClick(t, tt, tool.label)
				if a.focus.Auxiliary != tool.view {
					t.Fatalf("%q did not open its real tool view", tool.label)
				}
				focusPageClick(t, tt, "返回练习")
				if !a.focus.Translation {
					t.Fatal("tool navigation lost the translation setting")
				}
			}
		})
	}
}
