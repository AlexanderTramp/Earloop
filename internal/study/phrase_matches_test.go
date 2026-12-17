package study

import (
	"slices"
	"testing"
)

func TestSpokenMatches(t *testing.T) {
	text := "Pick up, PICK UP! Pickup. Pick. Up. It’s 8."
	for term, want := range map[string][][2]int{
		"pick up": {{0, 2}, {2, 4}},
		"it's 8":  {{7, 9}},
		"ick":     nil, "...": nil,
	} {
		if got := SpokenMatches(text, SpokenWordSpans(text), term); !slices.Equal(got, want) {
			t.Errorf("%s: %v", term, got)
		}
	}
}
