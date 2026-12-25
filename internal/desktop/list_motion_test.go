package desktop

import (
	"testing"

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
			tt.Advance(listEntryTotal)
			tt.Frame()
			if tt.FramePending() {
				t.Fatal("settled list still requests frames")
			}
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tab++
			tt.Frame()
			if tt.FramePending() {
				t.Fatal("reduced motion retained an entrance animation")
			}
		})
	}
}
