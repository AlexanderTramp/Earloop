package desktop

import (
	"fmt"
	"math"
	"testing"
	"time"

	"earloop/internal/library"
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
			// The task has more room below than above by its bottom padding,
			// and is centred in no more than studyTaskStageMax of the area.
			assertNear(t, "a short task's middle", hidden.Y+hidden.H/2, area.Y+(min(area.H, studyTaskStageMax)-space3)/2)
			a.setMode(study.Dictation)
			tt.Frame()
			actions, _ := tt.Find("加入复习")
			if row := (centre(check) + centre(actions)) / 2; math.Abs(float64(row-centre(editor))) > 40 {
				t.Fatalf("the action row must be centred under the editor: %v %v", row, centre(editor))
			}
		})
	}
}

// The sentence list's right edge is the right edge of the button above it that
// folds it away, at the end of the bar.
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
			if !ok {
				t.Fatal("the button of the sentence list is missing")
			}
			search, searchOK := tt.AccessByRole(ui.RoleTextField, "字幕搜索")
			if !searchOK {
				t.Fatal("the search is missing")
			}
			assertNear(t, "right edges", search.Bounds.X+search.Bounds.W, toggle.Bounds.X+toggle.Bounds.W)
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
		first := "重听本句"
		if tc.mode == study.Watch {
			first = "聆听方式：带字幕听"
		}
		loop, ok := tt.AccessByRole(ui.RoleButton, first)
		if !ok {
			loop, ok = tt.AccessByRole(ui.RoleMenuButton, first)
		}
		captions, found := tt.AccessByRole(ui.RoleMenuButton, "双语")
		if !ok || !found || loop.Bounds.Y != captions.Bounds.Y {
			t.Fatalf("%s at %v: the controls wrap: %+v %+v", tc.mode, tc.size, loop.Bounds, captions.Bounds)
		}
	}
}

// The study modes are three tabs in the study page's top band, always in view
// whether the list is open or folded; the method menu stays in the control row
// under the picture.
func TestStudyModesAreTabsInTheTopBandAndTheMethodMenuStaysInTheControls(t *testing.T) {
	for _, folded := range []bool{false, true} {
		for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
			a := docsApp(t)
			a.media = mediaUsable
			a.showStudy()
			a.hideSidebar = folded
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetTitleBar(macBar)
			tt.Frame()
			tt.Advance(time.Second)
			var last float32
			for _, name := range []string{"观看聆听", "口语跟读", "听写练习"} {
				tab, ok := tt.Find(name)
				if !ok {
					t.Fatalf("%v folded %v: the %s tab is missing", size, folded, name)
				}
				if tab.Y > topBarHeight+2*space3 || tab.X < last || tab.X+tab.W > float32(size[0]) {
					t.Fatalf("%v folded %v: %s tab %+v is not in the top band, in order and in the window", size, folded, name, tab)
				}
				last = tab.X + tab.W
			}
			method, ok := tt.AccessByRole(ui.RoleMenuButton, "聆听方式：带字幕听")
			if !ok || method.Bounds.Y < 100 {
				t.Fatalf("%v folded %v: the method menu %+v belongs in the control row under the picture", size, folded, method.Bounds)
			}
			if _, ok := tt.AccessByRole(ui.RoleMenuButton, "学习方式"); ok {
				t.Fatalf("%v folded %v: the study mode must not also be a menu", size, folded)
			}
			saveScreenshot(t, tt, fmt.Sprintf("study-mode-tabs-folded-%v", folded), size)
		}
	}
}

// While the list is folded the controls under the picture are no wider than
// the picture, and stay on their lines.
func TestStudyControlsFollowThePictureWidthWhileTheListIsFolded(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := docsApp(t)
		a.media = mediaUsable
		ep := a.item().Episode
		a.imported = map[string]library.RecentItem{ep.ID: {ShowID: nceShowID, Item: library.ShowItem{GUID: "nce:NCE1:001&002.Excuse Me"}}}
		a.showStudy()
		a.hideSidebar = true
		tt := newTester(a, size[0], size[1])
		for range 200 {
			tt.Frame()
			if bmp, _ := a.illustrationOf(a.item().Episode); bmp != nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		tt.Advance(time.Second)
		tt.Frame()
		play, playOK := tt.AccessByRole(ui.RoleButton, "播放")
		last, lastOK := tt.AccessByRole(ui.RoleMenuButton, "双语")
		if !playOK || !lastOK {
			t.Fatalf("%v: missing controls: %v %v", size, playOK, lastOK)
		}
		limit := max(stageMaxHeight(float32(size[1]))*sceneRatio, studyControlsMinWidth)
		if width := last.Bounds.X + last.Bounds.W - play.Bounds.X; width > limit+2 {
			t.Fatalf("%v: the controls are %.0f wide, the picture allows %.0f", size, width, limit)
		}
		saveScreenshot(t, tt, "study-folded", size)
	}
}
