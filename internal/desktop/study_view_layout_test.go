package desktop

import (
	"fmt"
	"math"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// Every task of the playback page lays itself out the same way: its lines and
// buttons are centred on the card, and a short task sits in the middle of the
// area under the controls.
func TestStudyTasksAreCentredInTheirArea(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := studyApp(t)
			a.setMode(study.Dictation)
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.Frame()
			prompt, ok := tt.Find("听原声，写下你听到的句子。")
			editor, editorOK := tt.Find("第 1 个词")
			left, right := editor.X, editor.X+editor.W
			for i := 2; ; i++ {
				box, found := tt.Find(fmt.Sprintf("第 %d 个词", i))
				if !found {
					break
				}
				left, right = min(left, box.X), max(right, box.X+box.W)
			}
			editor.X, editor.W = left, right-left
			check, checkOK := tt.Find("检查答案")
			if !ok || !editorOK || !checkOK {
				t.Fatalf("missing dictation parts: %v %v %v", ok, editorOK, checkOK)
			}
			centre := func(r ui.Rect) float32 { return r.X + r.W/2 }
			if math.Abs(float64(centre(prompt)-centre(editor))) > 2 {
				t.Fatalf("the instruction must be centred on the editor: %+v %+v", prompt, editor)
			}
			a.setMode(study.Watch)
			a.listening.Blind = blindHidden
			tt.Frame()
			// The switch between tasks fades and lifts; wait for it to settle.
			tt.Advance(time.Second)
			tt.Frame()
			hidden, hiddenOK := tt.Find("字幕已隐藏")
			speed, speedOK := tt.Find("1×")
			if !hiddenOK || !speedOK || hidden.Y+hidden.H/2 < speed.Y+speed.H+60 {
				t.Fatalf("a short task must sit in the middle of its area, not under the controls: %+v %+v", hidden, speed)
			}
			// Exactly in the middle of the area under the controls, which
			// reaches down to the card's end.
			var area ui.Rect
			for _, node := range tt.AccessAll() {
				if node.Role == ui.RoleScroll && node.Bounds.Y > speed.Y && node.Bounds.W > 300 {
					area = node.Bounds
				}
			}
			if area.H == 0 {
				t.Fatal("the task's area was not found")
			}
			// The task has more room below than above by its bottom padding.
			assertNear(t, "a short task's middle", hidden.Y+hidden.H/2, area.Y+(area.H-space3)/2)
			a.setMode(study.Dictation)
			tt.Frame()
			actions, _ := tt.Find("加入复习")
			if row := (centre(check) + centre(actions)) / 2; math.Abs(float64(row-centre(editor))) > 40 {
				t.Fatalf("the action row must be centred under the editor: %v %v", row, centre(editor))
			}
		})
	}
}

// The sentence list is as wide as the page bar's controls above it, and their
// outer edges line up.
func TestStudySideListMatchesThePageBarWidth(t *testing.T) {
	// The smallest window keeps the task's width instead.
	for _, size := range [][2]int{{1340, 900}, {1280, 800}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := docsApp(t)
			a.media = mediaUsable
			a.showStudy()
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetTitleBar(macBar)
			tt.Frame()
			toggle, ok := tt.AccessByRole(ui.RoleButton, "收起句子列表")
			modes := offeredModes()
			lastMode, lastOK := tt.AccessByRole(ui.RoleButton, modes[len(modes)-1].name)
			search, searchOK := tt.AccessByRole(ui.RoleTextField, "字幕搜索")
			if !ok || !lastOK || !searchOK {
				t.Fatalf("missing controls: %v %v %v", ok, lastOK, searchOK)
			}
			barRight := lastMode.Bounds.X + lastMode.Bounds.W + 2
			// The panel's border and padding stand between its edge and the field.
			inset := space3 + 1
			assertNear(t, "left edges", search.Bounds.X-inset, toggle.Bounds.X)
			assertNear(t, "right edges", search.Bounds.X+search.Bounds.W+inset, barRight)
		})
	}
}

// The page bar carries no 普通 / 专注 switch: the study page is the only
// practice page.
func TestStudyBarHasNoFocusSwitch(t *testing.T) {
	a := studyApp(t)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	for _, label := range []string{"普通", "专注"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("the page bar must not offer %q", label)
		}
	}
}

// The controls under the seek bar keep to one line in the practice modes
// that have fewer buttons, in both window sizes; the watching mode has the
// most and only has to do so in the wide one.
func TestStudyControlsStayOnOneLine(t *testing.T) {
	cases := []struct {
		mode study.Mode
		size [2]int
	}{
		{study.Watch, [2]int{1340, 900}},
		{study.Shadow, [2]int{1340, 900}}, {study.Shadow, [2]int{1120, 760}},
		{study.Dictation, [2]int{1340, 900}}, {study.Dictation, [2]int{1120, 760}},
	}
	for _, tc := range cases {
		a := studyApp(t)
		a.setMode(tc.mode)
		tt := ui.NewTester(a.view, tc.size[0], tc.size[1])
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		loop, ok := tt.AccessByRole(ui.RoleButton, "单句循环")
		if !ok {
			loop, ok = tt.AccessByRole(ui.RoleButton, "循环本句")
		}
		captions, found := tt.AccessByRole(ui.RoleButton, "双语")
		if !ok || !found || loop.Bounds.Y != captions.Bounds.Y {
			t.Fatalf("%s at %v: the controls wrap: %+v %+v", tc.mode, tc.size, loop.Bounds, captions.Bounds)
		}
	}
}
