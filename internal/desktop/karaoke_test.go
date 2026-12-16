package desktop

import (
	"strings"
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

// While the sentence plays, the words already said and the words still to come
// look clearly different.
func TestKaraokeReadAndUnreadWordsDiffer(t *testing.T) {
	a := studyApp(t)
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

// The word being read wears a rounded accent capsule: it fills behind the
// word, wider than the glyphs, with its corners cut, so it has a clear edge
// on the canvas and on the current sentence's tint.
func TestKaraokeCurrentWordWearsARoundedCapsule(t *testing.T) {
	a := studyApp(t)
	a.prefs.Lookup = true // each word is its own element
	a.setMode(study.Watch)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	seg := a.segment()
	half := seconds(seg.Start + (seg.End-seg.Start)/2)
	a.player.Seek(half)
	a.player.Play()
	for deadline := time.Now().Add(5 * time.Second); a.player.Position() < half && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	a.player.Pause()
	a.seekSettles = time.Time{}
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	index := a.karaokeWordIndex(seg)
	words := strings.Fields(seg.Text)
	if index < 0 || index >= len(words) {
		t.Fatalf("no word is being read: index %d of %q", index, seg.Text)
	}
	word, ok := tt.Find(strings.TrimRight(words[index], ".,!?"))
	if !ok {
		t.Fatalf("the word being read is missing: %v", tt.Texts())
	}
	img := tt.Image()
	minX, minY, maxX, maxY, count := 1<<30, 1<<30, -1, -1, 0
	for y := max(int(word.Y)-8, 0); y < min(int(word.Y+word.H)+8, img.Bounds().Max.Y); y++ {
		for x := max(int(word.X)-10, 0); x < min(int(word.X+word.W)+10, img.Bounds().Max.X); x++ {
			if !near(img.At(x, y), accent, 8) {
				continue
			}
			count++
			minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
		}
	}
	if count < 40 {
		t.Fatalf("the word being read has no accent capsule: %d accent pixels around %q", count, words[index])
	}
	if float32(maxX-minX+1) < word.W-2 {
		t.Fatalf("the capsule is %d px wide, narrower than the word's reserved %.0f px", maxX-minX+1, word.W)
	}
	// The capsule keeps clear of its neighbours: every word of the sentence
	// reserves the same side room, so a gap remains on both sides.
	if index+1 < len(words) {
		if next, ok := tt.Find(strings.TrimRight(words[index+1], ".,!?")); ok && float32(maxX) > next.X-3 {
			t.Fatalf("the capsule ends at %d, touching the next word at %.0f", maxX, next.X)
		}
	}
	if index > 0 {
		if prev, ok := tt.Find(strings.TrimRight(words[index-1], ".,!?")); ok && float32(minX) < prev.X+prev.W+3 {
			t.Fatalf("the capsule starts at %d, touching the previous word ending at %.0f", minX, prev.X+prev.W)
		}
	}
	midY := (minY + maxY) / 2
	if !near(img.At(minX+1, midY), accent, 8) {
		t.Fatal("the capsule's left edge is not filled at its middle")
	}
	if near(img.At(minX, minY), accent, 8) || near(img.At(maxX, minY), accent, 8) {
		t.Fatal("the capsule's top corners are square, not rounded")
	}
	saveScreenshot(t, tt, "karaoke-capsule", [2]int{1340, 900})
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

func TestKaraokeNumberAndFinalWord(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := studyApp(t)
		a.prefs.Lookup = size[0] == 1340
		a.items[0].Episode.Segments[1].Text = "We are launching a brand new podcast series on our channel called 8 Minute English."
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		seg := a.segment()
		var previous ui.Rect
		for _, target := range []struct {
			word  string
			pos   float64
			index int
		}{{"8", 7.9, 12}, {"Minute", 8.3, 13}, {"English", 8.8, 14}} {
			a.player.Seek(seconds(target.pos))
			a.seekSettles = time.Time{}
			tt.Frame()
			tt.Advance(time.Second)
			if got := a.karaokeWordIndex(seg); got != target.index {
				t.Fatalf("expected %s, got index %d", target.word, got)
			}
			line, ok := tt.Find(seg.Text)
			if !ok || (previous.W != 0 && previous != line) {
				t.Fatalf("%v: caption moved or disappeared: %v -> %v", size, previous, line)
			}
			previous = line
			saveScreenshot(t, tt, "karaoke-"+target.word, size)
			// Non-clickable digits have no individual tester label. Measure
			// the accent fill within the caption instead.
			img := tt.Image()
			left, right := size[0], -1
			for y := int(line.Y); y < int(line.Y+line.H); y++ {
				for x := int(line.X); x < int(line.X+line.W); x++ {
					if near(img.At(x, y), accent, 8) {
						left, right = min(left, x), max(right, x)
					}
				}
			}
			if target.word == "8" {
				if width := right - left + 1; width < 15 || width > 35 {
					t.Fatalf("%v: expected a single-digit capsule, width %d", size, width)
				}
			} else if a.prefs.Lookup {
				word, ok := tt.Find(target.word)
				if !ok || float32(left) > word.X-3 || float32(right+1) < word.X+word.W+3 {
					t.Fatalf("%v: capsule %d..%d lacks padding around %s %v", size, left, right, target.word, word)
				}
			}
		}
	}
}
