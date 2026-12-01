package desktop

import (
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestCaptionFollowsTheVoiceWordByWord(t *testing.T) {
	a := focusTransportApp(t)
	a.exitFocus()
	a.prefs.Lookup = false
	a.setMode(study.Watch)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	seg := a.segment()
	a.player.Seek(seconds(seg.Start + (seg.End-seg.Start)/2))
	a.player.Play()
	a.seekSettles = time.Time{}
	tt.Frame()
	if !a.player.Playing() || !tt.HasText("practise") {
		t.Fatal("the playing caption must still show its words")
	}
	focusVideoScreenshot(t, tt, "karaoke-caption", [2]int{1340, 900})
	if a.lookup.target != nil {
		t.Fatal("karaoke words without lookup must not open a word card")
	}
	a.player.Pause()
	tt.Frame()
	if !tt.HasText(seg.Text) {
		t.Fatal("a paused sentence returns to one plain line")
	}
}
