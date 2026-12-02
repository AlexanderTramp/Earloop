package desktop

import (
	"fmt"
	"strings"
	"testing"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestDictationHasOneBoxPerWordAndTicksWhileTyping(t *testing.T) {
	clicks := 0
	saved := playKeySound
	playKeySound = func(string, bool) { clicks++ }
	t.Cleanup(func() { playKeySound = saved })
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			clicks = 0
			a := focusTransportApp(t)
			a.exitFocus()
			a.setMode(study.Dictation)
			a.prefs.KeySwitch = "mxblack"
			words := len(strings.Fields(a.segment().Text))
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.Frame()
			if _, ok := tt.Find(fmt.Sprintf("第 %d 个词", words)); !ok {
				t.Fatalf("the sentence has %d words and needs a box for each", words)
			}
			if _, ok := tt.Find(fmt.Sprintf("第 %d 个词", words+1)); ok {
				t.Fatal("there must be no box beyond the last word")
			}
			if err := tt.Click("第 2 个词"); err != nil {
				t.Fatal(err)
			}
			tt.Type("we")
			if clicks == 0 {
				t.Fatal("typing must tick")
			}
			if a.answer != "we" || a.slots.words[0] != "" || a.slots.words[1] != "we" {
				t.Fatalf("a word typed after a gap must stay in its box: %q %q", a.answer, a.slots.words)
			}
			focusVideoScreenshot(t, tt, "dictation-boxes", size)
			ticks := clicks
			a.prefs.KeySwitch = keySwitchOff
			tt.Type("x")
			if clicks != ticks {
				t.Fatal("the tick must follow the setting")
			}
		})
	}
}

func TestFocusDictationOffersRetryBeforeAnyAnswer(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := focusTransportApp(t)
			a.setMode(study.Dictation)
			a.enterFocus()
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.Frame()
			retry, ok := tt.Find("重新听写")
			if !ok {
				t.Fatal("focus dictation needs 重新听写 before the first check, as the playback page has")
			}
			if b := retry; b.X < 0 || b.X+b.W > float32(size[0]) {
				t.Fatalf("重新听写 is off the window: %+v", b)
			}
		})
	}
}
