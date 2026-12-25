package desktop

import (
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestCaptionFollowsTheVoiceWordByWord(t *testing.T) {
	a := studyApp(t)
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
	saveScreenshot(t, tt, "karaoke-caption", [2]int{1340, 900})
	if a.lookup.target != nil {
		t.Fatal("karaoke words without lookup must not open a word card")
	}
	a.player.Pause()
	tt.Frame()
	if !tt.HasText("practise") || !tt.HasText("passage") {
		t.Fatal("a paused sentence keeps showing how far it was read")
	}
	a.player.Seek(seconds(seg.Start))
	tt.Frame()
	if !tt.HasText(seg.Text) {
		t.Fatal("a sentence not yet started is one plain line")
	}
}

// The sentence list and the caption follow the voice too, and a paused
// sentence keeps how far it was read.
func TestKaraokeShowsInTheListAndTheCaption(t *testing.T) {
	count := func(tt *ui.Tester, word string) int {
		n := 0
		for _, text := range tt.Texts() {
			if text == word {
				n++
			}
		}
		return n
	}
	a := studyApp(t)
	a.prefs.Lookup = true
	a.setMode(study.Watch)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	seg := a.segment()
	a.player.Seek(seconds(seg.Start + (seg.End-seg.Start)/2))
	a.player.Play()
	a.seekSettles = time.Time{}
	tt.Frame()
	a.player.Pause()
	tt.Frame()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	saveScreenshot(t, tt, "karaoke-paused-list", [2]int{1340, 900})
	if n := count(tt, "practise"); n != 2 {
		t.Fatalf("the caption and the sentence list must both show word by word, found %d", n)
	}
}
