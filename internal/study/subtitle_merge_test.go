package study

import "testing"

func TestMergeSegmentRangeKeepsSourceIdsAndCues(t *testing.T) {
	source := []Segment{
		{ID: "a", Start: 0, End: 1, Text: "Hello", Translation: "你好"},
		{ID: "b", Start: 1, End: 2, Text: "world."},
		{ID: "c", Start: 2, End: 3, Text: "Again."},
	}
	merged := MergeSegmentRange(source, 0, 1)
	if merged.ID != "a" || merged.Text != "Hello world." || merged.Start != 0 || merged.End != 2 || len(merged.SourceCues) != 2 {
		t.Fatalf("identity, times or source cues lost: %+v", merged)
	}
	if merged.SourceCues[1].ID != "b" || merged.SourceCues[1].Text != "world." {
		t.Fatalf("source cue identity changed: %+v", merged.SourceCues)
	}
	if single := MergeSegmentRange(source, 2, 2); single.ID != "c" || len(single.SourceCues) != 0 {
		t.Fatalf("a single block must be returned unchanged: %+v", single)
	}
	if got := MergeSegmentRange(source, 1, 5); got.ID != "" {
		t.Fatalf("bad bounds were accepted: %+v", got)
	}
}
