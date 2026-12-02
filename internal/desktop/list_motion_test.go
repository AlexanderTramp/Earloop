package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestListsEnterInOrderOnReturnAndRespectReducedMotion(t *testing.T) {
	for _, grid := range []bool{false, true} {
		name := "rows"
		if grid {
			name = "grid"
		}
		t.Run(name, func(t *testing.T) {
			show := false
			var tab uint64
			var state ui.ListState
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Background(ui.RGB(255, 255, 255)).Children(func() {
					if !show {
						return
					}
					if grid {
						staggeredList(c, "entries", &state, 1, tab, func(row int, entry listEntry) {
							ui.Grid(c).Columns(2).FillWidth().Children(func() {
								for column := range 2 {
									entry.apply(ui.Box(c).Height(40).Background(ui.RGB(0, 0, 0)), row, column, 2)
								}
							})
						}).Fill()
					} else {
						staggeredRows(c, "entries", &state, 2, tab, func(int) {
							ui.Box(c).FillWidth().Height(40).Background(ui.RGB(0, 0, 0))
						}).Fill()
					}
				})
			}, 200, 120)
			show = true
			tt.Frame()
			tt.Advance(18 * time.Millisecond)
			x, y := 20, 60
			if grid {
				x, y = 150, 20
			}
			im := tt.Image()
			first, _, _, _ := im.At(20, 20).RGBA()
			second, _, _, _ := im.At(x, y).RGBA()
			if first >= second || second != 0xffff {
				t.Fatalf("expected the first entry to fade before the second: %x, %x", first, second)
			}
			tt.Advance(listEntryTotal)
			settled, _, _, _ := tt.Image().At(x, y).RGBA()
			if settled != 0 {
				t.Fatalf("second entry did not settle: %x", settled)
			}
			if tt.FramePending() {
				t.Fatal("settled list still requests frames")
			}
			tab++
			tt.Frame()
			tt.Advance(18 * time.Millisecond)
			switched, _, _, _ := tt.Image().At(x, y).RGBA()
			if switched != 0xffff {
				t.Fatalf("switching tabs did not restart the stagger: %x", switched)
			}
			show = false
			tt.Frame()
			show = true
			tt.Frame()
			reopened, _, _, _ := tt.Image().At(x, y).RGBA()
			if reopened != 0xffff {
				t.Fatalf("entrance did not replay on return: %x", reopened)
			}
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			reduced, _, _, _ := tt.Image().At(x, y).RGBA()
			if reduced != 0 {
				t.Fatalf("reduced motion retained an entrance delay: %x", reduced)
			}
		})
	}
}
