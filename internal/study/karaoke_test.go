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

func TestCollapsedPersistedWordsFallBackToEstimate(t *testing.T) {
	// Reproduces an episode where Whisper drifted ahead during intro music and
	// clamped the first 8 words onto seg.Start (45.68 -> 45.68).
	seg := Segment{
		ID:    "s12",
		Start: 45.68,
		End:   48.64,
		Text:  "So, Neil, you said you're in the Christmas spirit.",
		Words: []TimedWord{
			{Text: "So,", Start: 45.68, End: 45.68},
			{Text: "Neil,", Start: 45.68, End: 45.68},
			{Text: "you", Start: 45.68, End: 45.68},
			{Text: "said", Start: 45.68, End: 45.68},
			{Text: "you're", Start: 45.68, End: 45.68},
			{Text: "in", Start: 45.68, End: 45.68},
			{Text: "the", Start: 45.68, End: 45.68},
			{Text: "Christmas", Start: 45.68, End: 45.68},
			{Text: "spirit.", Start: 45.68, End: 46.88},
		},
	}
	if _, exact := AlignWordSpans(seg); exact {
		t.Fatal("AlignWordSpans treated collapsed word timestamps as exact")
	}
	if got := SpokenWordIndexForSegment(seg, 45.75); got != 0 {
		t.Fatalf("SpokenWordIndexForSegment(45.75) = %d, want 0 (So)", got)
	}
}

func TestAlignWordsOntoSegmentsSkipsDriftedAndCollapsedSegments(t *testing.T) {
	official := []Segment{
		{ID: "s1", Start: 29.68, End: 35.0, Text: "But people need to remember that they can get a free worksheet."},
		{ID: "s2", Start: 45.68, End: 48.64, Text: "So, Neil, you said you're in the Christmas spirit."},
	}
	// First segment matches well; second segment drifted into preceding music
	// (39..45s) so only "spirit." falls inside the alignment window.
	heard := []TimedWord{
		{Text: "But", Start: 29.7, End: 29.9},
		{Text: "people", Start: 29.9, End: 30.2},
		{Text: "need", Start: 30.2, End: 30.4},
		{Text: "to", Start: 30.4, End: 30.6},
		{Text: "remember", Start: 30.6, End: 31.1},
		{Text: "that", Start: 31.1, End: 31.3},
		{Text: "they", Start: 31.3, End: 31.6},
		{Text: "can", Start: 31.6, End: 31.9},
		{Text: "get", Start: 31.9, End: 32.2},
		{Text: "a", Start: 32.2, End: 32.3},
		{Text: "free", Start: 32.3, End: 32.6},
		{Text: "worksheet.", Start: 32.6, End: 33.4},
		// Drifted segment 2 words
		{Text: "So", Start: 38.76, End: 39.13},
		{Text: "Neil,", Start: 39.13, End: 40.24},
		{Text: "you", Start: 40.24, End: 40.79},
		{Text: "said", Start: 40.79, End: 41.53},
		{Text: "you're", Start: 41.53, End: 42.63},
		{Text: "in", Start: 42.63, End: 43.00},
		{Text: "the", Start: 43.00, End: 43.58},
		{Text: "Christmas", Start: 43.58, End: 45.22},
		{Text: "spirit.", Start: 45.22, End: 46.88},
	}
	filled, err := AlignWordsOntoSegments(official, heard)
	if err != nil {
		t.Fatalf("AlignWordsOntoSegments err = %v", err)
	}
	if filled != 1 {
		t.Fatalf("filled = %d, want 1", filled)
	}
	if len(official[0].Words) == 0 {
		t.Fatal("healthy segment 0 was not populated")
	}
	if len(official[1].Words) != 0 {
		t.Fatalf("drifted segment 1 should be left empty, got %+v", official[1].Words)
	}
}

func TestSpeechSpansSplitsAcrossMusicGapAndPadsSafely(t *testing.T) {
	segs := []Segment{
		{Start: 0.08, End: 1.10, Text: "Hi Georgie."},
		{Start: 1.10, End: 2.54, Text: "Hi Neil."},
		{Start: 29.68, End: 39.62, Text: "Before music."},
		{Start: 45.68, End: 48.64, Text: "After music."},
		{Start: 48.64, End: 51.68, Text: "Follow up."},
	}
	spans := SpeechSpans(segs, 1.5, 0.2)
	if len(spans) != 3 {
		t.Fatalf("got %d spans %+v, want 3", len(spans), spans)
	}
	if spans[0].Start != 0 || spans[0].End < 2.73 || spans[0].End > 2.75 {
		t.Fatalf("span[0] = %+v, want [0, ~2.74]", spans[0])
	}
	if spans[1].Start < 29.47 || spans[1].Start > 29.49 || spans[1].End < 39.81 || spans[1].End > 39.83 {
		t.Fatalf("span[1] = %+v, want [~29.48, ~39.82]", spans[1])
	}
	if spans[2].Start < 45.47 || spans[2].Start > 45.49 || spans[2].End < 51.87 || spans[2].End > 51.89 {
		t.Fatalf("span[2] = %+v, want [~45.48, ~51.88]", spans[2])
	}
	// Small gap between two segments should pad only up to the midpoint.
	tight := []Segment{
		{Start: 10.0, End: 12.0, Text: "One."},
		{Start: 13.6, End: 15.0, Text: "Two."},
	}
	ts := SpeechSpans(tight, 1.5, 1.0)
	if len(ts) != 2 || ts[0].End > ts[1].Start {
		t.Fatalf("padded spans overlapped: %+v", ts)
	}
}
