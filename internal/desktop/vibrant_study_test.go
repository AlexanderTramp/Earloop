package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The playback page wears the same high-energy buttons as the rest of the
// app: the coral-rose gradient for the primary actions and the chosen tab,
// and the lavender pill for every secondary control, with no second flat set
// of gray buttons.
func TestPlaybackControlsUseTheHighEnergyTheme(t *testing.T) {
	a := studyApp(t)
	tt := newTester(a, 1340, 900)
	settle(tt)
	img := tt.Image()
	pill := ui.Hex("#F5F1FF")
	control := func(role ui.Role, name string) ui.Rect {
		t.Helper()
		info, ok := tt.AccessByRole(role, name)
		if !ok {
			t.Fatalf("missing %q", name)
		}
		return info.Bounds
	}
	for _, c := range []struct {
		role ui.Role
		name string
	}{
		{ui.RoleButton, "循环本句"},
		{ui.RoleMenuButton, "更多"},
		{ui.RoleMenuButton, "更多字幕操作"},
		{ui.RoleMenuButton, "聆听方式：带字幕听"},
		{ui.RoleMenuButton, "1×"},
		{ui.RoleMenuButton, "双语"},
	} {
		b := control(c.role, c.name)
		if got := img.At(int(b.X+b.W/2), int(b.Y+5)); !near(got, pill, 16) {
			t.Fatalf("%s is not the shared lavender secondary pill: %v", c.name, got)
		}
	}
	// The back pill is the floating surface pill of the page's top band, with
	// its soft lavender hairline, not the old flat well button.
	back := control(ui.RoleButton, "返回")
	if got := img.At(int(back.X+back.W/2), int(back.Y+4)); !near(got, surface, 8) {
		t.Fatalf("the back pill does not sit on the floating surface: %v", got)
	}
	// The chosen mode and tab carry the coral-to-rose gradient, not a flat
	// accent fill: their two sides differ. Sample the horizontal padding of
	// each control so font hinting cannot land on the white label text.
	for _, c := range []struct {
		role ui.Role
		name string
	}{
		{ui.RoleRadio, "观看聆听"},
		{ui.RoleTab, "字幕"},
	} {
		b := control(c.role, c.name)
		left := img.At(int(b.X+6), int(b.Y+b.H/2))
		rightSide := img.At(int(b.X+b.W-6), int(b.Y+b.H/2))
		if left == rightSide {
			t.Fatalf("%s is filled flat instead of the high-energy gradient: %v %v", c.name, left, rightSide)
		}
	}
	play := control(ui.RoleButton, "播放")
	left := img.At(int(play.X+play.W/2-10), int(play.Y+play.H/2+10))
	rightSide := img.At(int(play.X+play.W/2+10), int(play.Y+play.H/2+10))
	if left == rightSide {
		t.Fatalf("the play disc is filled flat instead of the coral-rose gradient: %v %v", left, rightSide)
	}
}
