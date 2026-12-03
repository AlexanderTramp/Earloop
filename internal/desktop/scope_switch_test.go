package desktop

import (
	"fmt"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestScopeSwitchMovesBetweenNormalAndFocusAtTheSamePlace(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := focusTransportApp(t)
			a.exitFocus()
			a.setMode(study.Watch)
			a.scopeSwitched = false
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.Frame()
			if !tt.HasText("普通") || !tt.HasText("专注") {
				t.Fatal("the normal page must offer the scope switch")
			}
			if _, ok := tt.AccessByRole(ui.RoleButton, "进入聚焦练习"); ok {
				t.Fatal("the primary enter-focus button is replaced by the switch")
			}
			normal, _ := tt.Find("专注")
			if err := tt.Click("专注"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			if !a.practiceActive() || a.page != pageFocus || !tt.HasText(a.practicePositionLabel()) {
				t.Fatal("the switch did not open focus practice")
			}
			if focus, _ := tt.Find("专注"); focus.X != normal.X || focus.Y != normal.Y {
				t.Fatalf("the switch moved between pages: %+v -> %+v", normal, focus)
			}
			focusVideoScreenshot(t, tt, "scope-focus", size)
			if err := tt.Click("普通"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			if a.practiceActive() || a.page != pageStudy || !tt.HasText("语法") {
				t.Fatal("the switch did not return to the normal page")
			}
			if back, _ := tt.Find("专注"); back.X != normal.X || back.Y != normal.Y {
				t.Fatalf("the switch moved back: %+v -> %+v", normal, back)
			}
			focusVideoScreenshot(t, tt, "scope-normal", size)
		})
	}
}
