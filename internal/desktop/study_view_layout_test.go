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
			// Dictation prompt and underline slots live in the right workbench and share the left edge.
			if editor.X < prompt.X || editor.X-prompt.X > 16 || right > prompt.X+prompt.W {
				t.Fatalf("the instruction and editor must fit the padded workbench: %+v %+v", prompt, editor)
			}
			a.setMode(study.Watch)
			a.listening.Blind = blindHidden
			tt.Frame()
			// The switch between tasks fades and lifts; wait for it to settle.
			tt.Advance(time.Second)
			tt.Frame()
			hidden, hiddenOK := tt.Find("字幕已隐藏")
			speed, speedOK := tt.Find("1×")
			if !hiddenOK || !speedOK || hidden.Y+hidden.H/2 < speed.Y+speed.H {
				t.Fatalf("a short task must sit below the controls: %+v %+v", hidden, speed)
			}
			a.setMode(study.Dictation)
			tt.Frame()
			actions, _ := tt.Find("加入复习")
			if actions.W == 0 || check.Y+check.H > float32(size[1]) {
				t.Fatalf("the action row must be visible inside the workbench: check=%+v review=%+v", check, actions)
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
			more, ok := tt.AccessByRole(ui.RoleMenuButton, "更多")
			if !ok {
				t.Fatal("the top-right more button is missing")
			}
			subMenu, menuOK := tt.AccessByRole(ui.RoleMenuButton, "更多字幕操作")
			if !menuOK {
				t.Fatal("the subtitle menu is missing")
			}
			assertNear(t, "right edges", subMenu.Bounds.X+subMenu.Bounds.W, more.Bounds.X+more.Bounds.W)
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
		loop, ok := tt.AccessByRole(ui.RoleButton, "循环本句")
		rightLabel := "双语"
		if tc.mode == study.Dictation {
			rightLabel = "1×"
		}
		rightMenu, found := tt.AccessByRole(ui.RoleMenuButton, rightLabel)
		if !ok || !found || math.Abs(float64(centreY(loop.Bounds)-centreY(rightMenu.Bounds))) > 1 {
			t.Fatalf("%s at %v: the controls wrap: %+v %+v", tc.mode, tc.size, loop.Bounds, rightMenu.Bounds)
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
				if tab.Y < 14 || bottom(tab) > 76 || tab.X < last || tab.X+tab.W > float32(size[0]) {
					t.Fatalf("%v folded %v: %s tab %+v is not in the top band, in order and in the window", size, folded, name, tab)
				}
				last = tab.X + tab.W
			}
			loop, loopOK := tt.Find("循环本句")
			method, ok := tt.AccessByRole(ui.RoleMenuButton, "聆听方式：带字幕听")
			if !ok || !loopOK || loop.Y < 76 || math.Abs(float64(centreY(method.Bounds)-centreY(loop))) > 2 {
				t.Fatalf("%v folded %v: the method menu %+v must align with the loop button", size, folded, method.Bounds)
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
