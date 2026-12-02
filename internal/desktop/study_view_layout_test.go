package desktop

import (
	"fmt"
	"math"
	"testing"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// Every task of the playback page lays itself out the same way: its lines and
// buttons are centred on the card, and a short task sits in the middle of the
// area under the controls.
func TestStudyTasksAreCentredInTheirArea(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := focusTransportApp(t)
			a.exitFocus()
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
			hidden, hiddenOK := tt.Find("字幕已隐藏")
			speed, speedOK := tt.Find("1×")
			if !hiddenOK || !speedOK || hidden.Y+hidden.H/2 < speed.Y+speed.H+60 {
				t.Fatalf("a short task must sit in the middle of its area, not under the controls: %+v %+v", hidden, speed)
			}
			a.setMode(study.Dictation)
			tt.Frame()
			actions, _ := tt.Find("加入复习")
			if row := (centre(check) + centre(actions)) / 2; math.Abs(float64(row-centre(editor))) > 40 {
				t.Fatalf("the action row must be centred under the editor: %v %v", row, centre(editor))
			}
		})
	}
}
