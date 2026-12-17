package desktop

import (
	"testing"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// Large Latin type is tightened by 2% to 4% of its size; small type and Han
// text keep the font's spacing.
func TestTrackingTightensLargeLatinTypeOnly(t *testing.T) {
	for _, size := range []float32{fontCaption, fontSmall, fontBody, fontTitle} {
		if got := trackingFor(size, "Headline"); got != 0 {
			t.Fatalf("type of %v is tightened by %v", size, got)
		}
	}
	for _, tc := range []struct{ size, share float32 }{{fontHeading, .02}, {30, .03}, {40, .04}, {64, .04}} {
		got := trackingFor(tc.size, "Headline")
		if want := -tc.size * tc.share; got > want+.001 || got < want-.001 {
			t.Fatalf("type of %v is tightened by %v, want %v", tc.size, got, want)
		}
		if share := -got / tc.size; share < .02-.0001 || share > .04+.0001 {
			t.Fatalf("type of %v is tightened by %.3f of its size, outside 2%%–4%%", tc.size, share)
		}
	}
	if got := trackingFor(fontDisplay, "复习清单"); got != 0 {
		t.Fatalf("Han text is tightened by %v", got)
	}
	if got := trackingFor(fontDisplay, "欢迎使用 Earloop"); got != 0 {
		t.Fatalf("mixed text with Han is tightened by %v", got)
	}
	// The tightening grows with the size.
	if trackingFor(fontDisplay, "A")/fontDisplay >= trackingFor(fontHeading, "A")/fontHeading {
		t.Fatal("a larger size is not tightened by a larger share")
	}
}

// The English sentence of the watching page is set tighter than the font's own
// spacing, by the share of its size that trackingFor gives.
func TestCaptionSentenceIsTracked(t *testing.T) {
	a := studyApp(t)
	a.setMode(study.Watch)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	word, ok := tt.Find("passage")
	if !ok {
		a.items[0].Episode.Segments[1].Text = "We can practise one short passage."
		t.Fatalf("the caption word is missing: %v", tt.Texts())
	}
	size := captionSize(a.segment().Text, false)
	measure := func(spacing float32) float32 {
		ref := ui.NewTester(func(c *ui.Context) {
			ui.Row(c).Children(func() {
				ui.Box(c).Label("ref").Children(func() {
					ui.Text(c, "passage").FontSize(size).FontWeight(500).LetterSpacing(spacing).SingleLine()
				})
			})
		}, 600, 200)
		ref.Frame()
		r, _ := ref.Find("ref")
		return r.W
	}
	loose, tight := measure(0), measure(trackingFor(size, "passage"))
	if tight >= loose-1 {
		t.Fatalf("tracking does not narrow a word: %.1f against %.1f", tight, loose)
	}
	if word.W > tight+1.5 || word.W < tight-1.5 {
		t.Fatalf("the caption word is %.1f wide, want the tracked %.1f (untracked %.1f)", word.W, tight, loose)
	}
}
