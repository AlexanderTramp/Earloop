package study

import "slices"

// ExpressionLinks finds whole consecutive words in individual subtitles. It
// matches spelling, not meaning, and does not join text across subtitle gaps.
// The caller supplies a read-only snapshot of the local transcripts.
func ExpressionLinks(expression, origin string, episodes []Episode) []ExpressionLink {
	phrase := Words(expression)
	if len(phrase) == 0 || slices.Contains(phrase, "") {
		return nil
	}
	var links []ExpressionLink
	for _, ep := range episodes {
		if ep.ID == origin || ep.MediaPath == "" {
			continue
		}
		for _, seg := range ep.Segments {
			if seg.Start < 0 || seg.End <= seg.Start {
				continue
			}
			words := Words(seg.Text)
			for i := 0; i+len(phrase) <= len(words); i++ {
				if slices.Equal(words[i:i+len(phrase)], phrase) {
					links = append(links, ExpressionLink{EpisodeID: ep.ID, Version: ep.TranscriptVersion, Segment: seg})
					break
				}
			}
		}
	}
	return links
}

// ExpressionLink identifies one occurrence in a particular transcript version.
type ExpressionLink struct {
	EpisodeID, Version string
	Segment            Segment
}
