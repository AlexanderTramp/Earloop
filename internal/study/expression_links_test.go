package study

import "testing"

func TestExpressionLinksMatchWholeWordsInOtherLocalEpisodes(t *testing.T) {
	segments := []Segment{
		{ID: "match", Text: "IT turns out, I was wrong.", Start: 1, End: 2},
		{ID: "substring", Text: "It turns outside.", Start: 2, End: 3},
		{ID: "apart", Text: "It turns right out.", Start: 3, End: 4},
		{ID: "unfinished", Text: "It turns out", Start: 4, End: 4},
	}
	links := ExpressionLinks("it turns out", "original", []Episode{
		{ID: "original", MediaPath: "original.wav", Segments: segments},
		{ID: "no-media", Segments: segments},
		{ID: "other", MediaPath: "other.wav", TranscriptVersion: "2", Segments: segments},
	})
	if len(links) != 1 || links[0].EpisodeID != "other" || links[0].Version != "2" || links[0].Segment.ID != "match" {
		t.Fatalf("unexpected links: %+v", links)
	}
}
