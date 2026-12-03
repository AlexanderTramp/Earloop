package desktop

import (
	"strings"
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
	if !tt.HasText("practise") || !tt.HasText("passage") {
		t.Fatal("a paused sentence keeps showing how far it was read")
	}
	a.player.Seek(seconds(seg.Start))
	tt.Frame()
	if !tt.HasText(seg.Text) {
		t.Fatal("a sentence not yet started is one plain line")
	}
}

// While the sentence plays, the words already said and the words still to come
// look clearly different.
func TestKaraokeReadAndUnreadWordsDiffer(t *testing.T) {
	a := focusTransportApp(t)
	a.exitFocus()
	a.prefs.Lookup = true // each word is its own element
	a.setMode(study.Watch)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	seg := a.segment()
	// Half way through: the first word is said, the last is to come.
	half := seconds(seg.Start + (seg.End-seg.Start)/2)
	a.player.Seek(half)
	a.player.Play()
	// The player applies a seek asynchronously, so wait until it has reached
	// the middle, then freeze it: a slow run (race detector) would otherwise
	// play on to the end of the sentence while the frames are drawn, and every
	// word would count as read. A paused sentence keeps how far it was read.
	for deadline := time.Now().Add(5 * time.Second); a.player.Position() < half && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	a.player.Pause()
	a.seekSettles = time.Time{}
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	words := strings.Fields(seg.Text)
	first, firstOK := tt.Find(words[0])
	last, lastOK := tt.Find(strings.TrimRight(words[len(words)-1], ".,!?"))
	if !firstOK || !lastOK {
		t.Fatalf("missing words: %v %v; %q in %q", firstOK, lastOK, seg.Text, tt.Texts())
	}
	// strongest is the darkest the text gets inside r, as a sum of channels.
	img := tt.Image()
	strongest := func(r ui.Rect) uint32 {
		lowest := uint32(3 * 0xffff)
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				cr, cg, cb, _ := img.At(x, y).RGBA()
				lowest = min(lowest, cr+cg+cb)
			}
		}
		return lowest
	}
	said, upcoming := strongest(first), strongest(last)
	if upcoming < said+3*0x1800 {
		t.Fatalf("an unread word must look clearly lighter than a read one: said %d, upcoming %d", said, upcoming)
	}
}

// The sentence list and the focus prompt follow the voice too, and a paused
// sentence keeps how far it was read.
func TestKaraokeShowsInTheListAndTheFocusPrompt(t *testing.T) {
	count := func(tt *ui.Tester, word string) int {
		n := 0
		for _, text := range tt.Texts() {
			if text == word {
				n++
			}
		}
		return n
	}
	a := focusTransportApp(t)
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
	if n := count(tt, "practise"); n != 1 {
		t.Fatalf("the focus prompt must show the paused sentence word by word, found %d", n)
	}
	focusVideoScreenshot(t, tt, "karaoke-paused-focus", [2]int{1340, 900})
	a.exitFocus()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	focusVideoScreenshot(t, tt, "karaoke-paused-list", [2]int{1340, 900})
	if n := count(tt, "practise"); n != 2 {
		t.Fatalf("the caption and the sentence list must both show word by word, found %d", n)
	}
}
