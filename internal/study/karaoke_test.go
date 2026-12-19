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

func TestPersistedWordTimestampsDriveKaraokeAndRange(t *testing.T) {
	heard := []TimedWord{
		{Text: "So,", Start: 10.0, End: 10.2},
		{Text: "what", Start: 10.3, End: 10.5},
		{Text: "other", Start: 10.5, End: 10.75},
		{Text: "people", Start: 10.75, End: 11.1},
		{Text: "say.", Start: 11.5, End: 14.0},
	}
	sentences, _, _ := SentencesFromWords(heard, true)
	if len(sentences) != 1 || len(sentences[0].Words) != 5 {
		t.Fatalf("SentencesFromWords = %+v", sentences)
	}
	seg := sentences[0]
	// At 10.6 s the persisted word is "other" (index 2), even though
	// proportional estimation across 10..14 s would still be at index 0/1.
	if got := SpokenWordIndexForSegment(seg, 10.6); got != 2 {
		t.Fatalf("SpokenWordIndexForSegment(10.6) = %d, want 2", got)
	}
	start, end, exact := WordSpanRange(seg, 1, 3)
	if !exact || start != 10.3 || end != 11.1 {
		t.Fatalf("WordSpanRange(1,3) = (%v, %v, %v), want (10.3, 11.1, true)", start, end, exact)
	}

	// AttachWords copies Words onto parsed SRT segments matching text & start.
	parsed := []Segment{{ID: "s1", Start: 10.0, End: 14.0, Text: seg.Text}}
	AttachWords(parsed, sentences)
	if len(parsed[0].Words) != 5 {
		t.Fatalf("AttachWords copied %d words, want 5", len(parsed[0].Words))
	}

	// Without persisted words, WordSpanRange falls back to proportional estimate.
	estSeg := Segment{ID: "est", Start: 10.0, End: 14.0, Text: seg.Text}
	es, ee, estExact := WordSpanRange(estSeg, 1, 3)
	if estExact || es <= 10.0 || ee >= 14.0 || ee <= es {
		t.Fatalf("estimated WordSpanRange = (%v, %v, %v)", es, ee, estExact)
	}
}

func TestAlignWordsOntoSegmentsPreservesOfficialText(t *testing.T) {
	official := []Segment{
		{ID: "s1", Start: 10.0, End: 15.0, Text: "The magic of Christmas, the spirit of Christmas, hit me yesterday.", Translation: "昨天，圣诞的魔力、圣诞的精神一下子打动了我。"},
	}
	heard := []TimedWord{
		{Text: "The", Start: 10.0, End: 10.15},
		{Text: "magic", Start: 10.15, End: 10.45},
		{Text: "of", Start: 10.45, End: 10.55},
		{Text: "Christmas", Start: 10.55, End: 11.15},
		{Text: "the", Start: 11.55, End: 11.7},
		{Text: "spirit", Start: 11.7, End: 12.1},
		{Text: "of", Start: 12.1, End: 12.25},
		{Text: "Christmas", Start: 12.25, End: 12.85},
		{Text: "hit", Start: 13.3, End: 13.55},
		{Text: "me", Start: 13.55, End: 13.7},
		{Text: "yesterday", Start: 13.7, End: 14.4},
	}
	filled, err := AlignWordsOntoSegments(official, heard)
	if err != nil || filled != 1 {
		t.Fatalf("AlignWordsOntoSegments = (%d, %v), want (1, nil)", filled, err)
	}
	if official[0].Text != "The magic of Christmas, the spirit of Christmas, hit me yesterday." {
		t.Fatalf("official text changed: %q", official[0].Text)
	}
	if official[0].Translation == "" || official[0].ID != "s1" {
		t.Fatalf("official metadata lost: %+v", official[0])
	}
	// Exact range for "the spirit of Christmas" (indices 4..7) stops at 12.85,
	// well before "hit me" (13.30).
	ws, we, exact := WordSpanRange(official[0], 4, 7)
	if !exact || ws != 11.55 || we != 12.85 {
		t.Fatalf("WordSpanRange(4,7) = (%v, %v, %v), want (11.55, 12.85, true)", ws, we, exact)
	}
}
