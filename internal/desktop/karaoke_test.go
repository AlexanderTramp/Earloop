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

// Moving the karaoke highlight across every word must never shift word
// positions or change the wrapped line count.
func TestKaraokeHighlightDoesNotReflowCaption(t *testing.T) {
	const sample = "We can practise one short passage carefully today."
	spans := study.SpokenWordSpans(sample)
	if len(spans) < 5 {
		t.Fatalf("sample needs multiple words, got %d", len(spans))
	}
	for _, width := range []float32{180, 210, 240, 260, 280, 300} {
		active := -1
		var box ui.Handle
		words := make([]ui.Handle, len(spans))
		var boxRect ui.Rect
		wordRects := make([]ui.Rect, len(spans))
		tt := ui.NewTester(func(c *ui.Context) {
			boxRect = box.Bounds(c)
			for i := range words {
				wordRects[i] = words[i].Bounds(c)
			}
			row := ui.RichText(c.Key("wrap-row")).Width(width).Bind(&box)
			row.Children(func() {
				last := 0
				for i, sp := range spans {
					start, end := sp[0], sp[1]
					prevGap := sample[last:start]
					if prevGap != "" {
						ui.Text(c, prevGap)
					}
					last = end
					text := sample[start:end]
					w := ui.Text(c.Key(text), text).Bind(&words[i])
					karaokeWord(w, i, active, false)
				}
				if last < len(sample) {
					ui.Text(c, sample[last:])
				}
			})
		}, 400, 300)
		// Commit initial idle bounds.
		tt.Frame()
		tt.Frame()
		baseBox := boxRect
		baseWords := append([]ui.Rect(nil), wordRects...)
		if baseBox.H <= 0 {
			t.Fatalf("width=%.0f idle RichText has zero height", width)
		}
		for cur := range spans {
			active = cur
			tt.Frame()
			tt.Frame()
			if boxRect.H != baseBox.H {
				t.Fatalf("width=%.0f active=%d line height changed: got %.1f, want %.1f", width, cur, boxRect.H, baseBox.H)
			}
			for i := range spans {
				if wordRects[i] != baseWords[i] {
					t.Fatalf("width=%.0f active=%d word %d shifted: got %+v, want %+v", width, cur, i, wordRects[i], baseWords[i])
				}
			}
		}
	}
}
