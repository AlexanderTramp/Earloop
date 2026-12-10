package study

import "testing"

func TestRoundSpanStopsAtTheEndOfTheEpisode(t *testing.T) {
	units := make([]PracticeUnit, 12)
	if first, last, ok := RoundSpan(units, 2, 5); !ok || first != 2 || last != 6 {
		t.Fatalf("span = %d %d %t", first, last, ok)
	}
	if first, last, ok := RoundSpan(units, 9, 10); !ok || first != 9 || last != 11 {
		t.Fatalf("a round near the end is cut short: %d %d %t", first, last, ok)
	}
	if _, _, ok := RoundSpan(units, 12, 5); ok {
		t.Fatal("no round starts after the last sentence")
	}
}

func TestRoundKeepsTheFirstAnswerOfASentence(t *testing.T) {
	var r Round
	r.Note("a", false)
	r.Note("a", true) // a retry does not make the sentence independent
	r.Note("b", true)
	r.NoteAdded("a", true)
	r.NoteAdded("c", true)
	r.NoteAdded("c", false)
	got := r.Summary()
	if got.Answered != 2 || got.Independent != 1 || got.Added != 1 {
		t.Fatalf("summary = %+v", got)
	}
}

func TestRoundSizeOfOnlyOffersTheListedLengths(t *testing.T) {
	for in, want := range map[int]int{0: 10, 5: 5, 7: 10, 10: 10} {
		if got := RoundSizeOf(in); got != want {
			t.Fatalf("RoundSizeOf(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestRoundSummaryText(t *testing.T) {
	for _, tc := range []struct {
		sum  RoundSummary
		want string
	}{
		{RoundSummary{Heard: 10}, "听完 10 句"},
		{RoundSummary{Heard: 10, Added: 2}, "听完 10 句，2 句已加入复习"},
		{RoundSummary{Heard: 6}, "听了 6 / 10 句"},
		{RoundSummary{}, "已到本轮最后一句"},
		{RoundSummary{Answered: 10, Independent: 7, Added: 3}, "7 句独立写对，3 句已加入复习"},
		{RoundSummary{Answered: 4, Independent: 0}, "0 句独立写对"},
	} {
		if got := tc.sum.Text(10); got != tc.want {
			t.Fatalf("%+v: %q, want %q", tc.sum, got, tc.want)
		}
	}
}

// An original that was shown stays shown for the round: hiding it again
// before the answer does not make the answer independent.
func TestRoundRemembersThatTheOriginalWasShown(t *testing.T) {
	var r Round
	r.NoteLooked("a")
	r.Note("a", true)
	r.Note("b", true)
	if r.Independent["a"] || !r.Assisted["a"] || !r.Independent["b"] {
		t.Fatalf("round = %+v", r)
	}
	if got := r.Summary(); got.Independent != 1 || got.Answered != 2 {
		t.Fatalf("summary = %+v", got)
	}
}

func TestRoundCountsSentencesHeardOnce(t *testing.T) {
	var r Round
	r.NoteHeard("a")
	r.NoteHeard("a")
	r.NoteHeard("b")
	if got := r.Summary().Heard; got != 2 {
		t.Fatalf("heard %d, want 2", got)
	}
}
