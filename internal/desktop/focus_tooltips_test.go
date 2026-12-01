package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestFocusControlIconsShowHoverHints(t *testing.T) {
	for _, label := range []string{"重听本句", "从这里练一段", "下一句", "语法分析"} {
		t.Run(label, func(t *testing.T) {
			a := focusPageApp(t)
			tt := ui.NewTester(a.view, 1120, 760)
			control, ok := tt.AccessByRole(ui.RoleButton, label)
			if !ok {
				t.Fatalf("missing control %q", label)
			}
			count := func() int {
				n := 0
				for _, text := range tt.Texts() {
					if text == label {
						n++
					}
				}
				return n
			}
			before := count()
			tt.Move(control.Bounds.X+control.Bounds.W/2, control.Bounds.Y+control.Bounds.H/2)
			tt.Advance(2 * time.Second)
			tt.Frame()
			if count() <= before {
				t.Fatalf("hovering %q did not display its hint", label)
			}
		})
	}
}
