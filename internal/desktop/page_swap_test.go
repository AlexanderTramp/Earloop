package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func barApp(t *testing.T) (*app, *ui.Tester) {
	a := focusTransportApp(t)
	a.page = pageHome
	tt := newTester(a, 1340, 900)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	return a, tt
}

func TestOpeningTheStudyPageFromTheBarMovesInAndTheBarSlidesAway(t *testing.T) {
	a, tt := barApp(t)
	bar, ok := tt.AccessByRole(ui.RoleButton, "继续学习 "+a.item().Episode.Title)
	if !ok {
		t.Fatal("the player bar offers the way into the study page")
	}
	if err := tt.Click(bar.Name); err != nil {
		t.Fatal(err)
	}
	if a.page != pageStudy {
		t.Fatal("the bar opens the study page")
	}
	tt.Frame()
	early, found := tt.Find("返回")
	if !found {
		t.Fatal("the study page has a way back")
	}
	tt.Advance(400 * time.Millisecond)
	late, _ := tt.Find("返回")
	if early.Y <= late.Y {
		t.Fatalf("the study page must lift into place: first frame y=%v, settled y=%v", early.Y, late.Y)
	}
	if _, gone := tt.AccessByRole(ui.RoleButton, bar.Name); gone {
		t.Fatal("once settled the study page has no player bar")
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	if _, back := tt.AccessByRole(ui.RoleButton, bar.Name); !back || a.page == pageStudy {
		t.Fatal("leaving the study page brings the bar back")
	}
}
