package study

import "testing"

func seg(id string, start, end float64, text string) Segment {
	return Segment{ID: id, Start: start, End: end, Text: text}
}

// A learner who jumps far ahead gets sentences there first; the stretch left
// behind is owed, and is filled in after the tail.
func TestPendingJumpLeavesAStretchToFillLater(t *testing.T) {
	p := Pending{Done: 100, Total: 1000}
	if p.Jump(150) {
		t.Fatal("a place a little ahead is reached in order")
	}
	if !p.Jump(600) {
		t.Fatal("a place far ahead must move the frontier")
	}
	if p.Done != 592 || len(p.Skipped) != 1 || p.Skipped[0] != (Span{100, 592}) {
		t.Fatalf("pending = %+v", p)
	}
	if p.Covered(300) || p.Covered(700) || !p.Covered(50) {
		t.Fatal("coverage does not follow the skipped stretch and the tail")
	}
	missing := p.Missing()
	if len(missing) != 2 || missing[0] != (Span{100, 592}) || missing[1] != (Span{592, 1000}) {
		t.Fatalf("missing = %v", missing)
	}
	// Work: the frontier first, then the skipped stretch.
	span, ok := p.Next(0)
	if !ok || span.From != 592 {
		t.Fatalf("next = %v", span)
	}
	if p.Advance(592, 1000, true) {
		t.Fatal("the stretch left behind is still owed")
	}
	if !p.Reached || p.Covered(300) {
		t.Fatalf("pending = %+v", p)
	}
	span, ok = p.Next(0)
	if !ok || span != (Span{100, 592}) {
		t.Fatalf("next = %v", span)
	}
	if p.Advance(100, 300, false) || len(p.Skipped) != 1 || p.Skipped[0] != (Span{300, 592}) {
		t.Fatalf("pending = %+v", p)
	}
	if !p.Advance(300, 600, false) || len(p.Skipped) != 0 {
		t.Fatalf("pending = %+v", p)
	}
}

// A learner in a skipped stretch gets it filled first, and a jump behind the
// frontier or after the media was reached does nothing.
func TestPendingFillsTheStretchTheLearnerIsIn(t *testing.T) {
	p := Pending{Done: 900, Total: 1000, Reached: true, Skipped: []Span{{100, 200}, {400, 500}}}
	if span, _ := p.Next(450); span != (Span{400, 500}) {
		t.Fatalf("next = %v", span)
	}
	if span, _ := p.Next(10); span != (Span{100, 200}) {
		t.Fatalf("next = %v", span)
	}
	if p.Jump(950) {
		t.Fatal("nothing to jump to once the media was reached")
	}
	q := Pending{Done: 500, Total: 1000}
	if q.Jump(300) {
		t.Fatal("a place behind the frontier needs no jump")
	}
}

// Recognised pieces join the transcript in time order; a sentence over one
// that is there is dropped, and identities of the others stay.
func TestMergeChunkKeepsOrderAndDropsOverlap(t *testing.T) {
	existing := []Segment{seg("a", 0, 5, "one"), seg("c", 20, 25, "three")}
	chunk := []Segment{seg("b1", 5, 10, "two"), seg("b2", 10, 15, "two b"), seg("dup", 19, 24, "three again"), seg("late", 24.5, 30, "four")}
	got := MergeChunk(existing, chunk)
	ids := ""
	for _, s := range got {
		ids += s.ID + ","
	}
	if ids != "a,b1,b2,c,late," {
		t.Fatalf("merged = %s", ids)
	}
	if len(existing) != 2 {
		t.Fatal("the transcript was changed in place")
	}
}

// No sentence joins across a stretch that is not made yet, a round stops at
// it, and the last sentence before it says so.
func TestPracticeUnitsAroundAGap(t *testing.T) {
	source := []Segment{
		seg("1", 0, 3, "First sentence here."), seg("2", 3.1, 6, "Second sentence here."),
		seg("3", 6.2, 8, "And this one"), seg("4", 8.1, 11, "goes on after the gap."),
		seg("5", 12, 14, "Last one."),
	}
	plain := PracticeUnits(source)
	walled := PracticeUnitsAround(source, []Span{{8.05, 8.09}})
	if len(walled) != len(plain)+1 {
		t.Fatalf("a wall must split a sentence: %d units against %d", len(walled), len(plain))
	}
	var gaps int
	for _, u := range walled {
		if u.GapAfter {
			gaps++
		}
	}
	if gaps != 1 {
		t.Fatalf("units with a gap after = %d", gaps)
	}
	first, last, ok := RoundSpan(walled, 0, 10)
	if !ok || first != 0 || !walled[last].GapAfter {
		t.Fatalf("round = %d..%d must stop at the gap", first, last)
	}
}
