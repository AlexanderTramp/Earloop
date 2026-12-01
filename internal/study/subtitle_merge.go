package study

// MergeSegmentRange builds one subtitle from contiguous source segments.
// The first source block keeps its ID so the merged sentence has a stable
// identity; every original block stays in SourceCues with its text and time.
// A single-block range is returned unchanged.
func MergeSegmentRange(source []Segment, first, last int) Segment {
	if first < 0 || last < first || last >= len(source) {
		return Segment{}
	}
	if first == last {
		return source[first]
	}
	merged := mergeSubtitleCues(source[first : last+1])
	merged.ID = source[first].ID
	return merged
}
