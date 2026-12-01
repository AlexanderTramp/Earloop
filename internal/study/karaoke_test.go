package study

import "testing"

func TestSpokenWordIndexFollowsTheSentenceClock(t *testing.T) {
	text := "We practise one short passage."
	// Words: We, practise, one, short, passage.
	if got := SpokenWordIndex(text, 10, 14, 9.9); got != -1 {
		t.Fatalf("before the sentence: %d", got)
	}
	if got := SpokenWordIndex(text, 10, 14, 10); got != 0 {
		t.Fatalf("first word: %d", got)
	}
	if got := SpokenWordIndex(text, 10, 14, 10.7); got != 1 {
		t.Fatalf("second word: %d", got)
	}
	if got := SpokenWordIndex(text, 10, 14, 13.99); got != 4 {
		t.Fatalf("last word: %d", got)
	}
	if got := SpokenWordIndex(text, 10, 14, 14); got != -1 {
		t.Fatalf("at the end: %d", got)
	}
	if got := SpokenWordIndex("...", 0, 1, 0.5); got != -1 {
		t.Fatalf("punctuation only: %d", got)
	}
}
