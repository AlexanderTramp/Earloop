package study

import "math"

// PracticeRange identifies an inclusive, frozen range of existing practice units.
// Appending transcript units does not change its boundaries or their identities.
type PracticeRange struct {
	StartID   string `json:"startId"`
	EndID     string `json:"endId"`
	Started   bool   `json:"started,omitempty"`
	Completed bool   `json:"completed,omitempty"`
}

const (
	practiceTargetSeconds = 120.0
	practiceMaxSeconds    = 150.0
	// This conservative silence threshold is provisional, not a topic boundary.
	practiceGapSeconds = 10.0
)

// SelectPracticeRange selects consecutive complete units nearest two minutes,
// stopping before a long silence or the 150-second limit. A first unit longer
// than the limit is kept whole. Empty input and out-of-bounds starts return nil.
// Times and IDs come from the source, which is never changed.
func SelectPracticeRange(segments []Segment, start int) *PracticeRange {
	if start < 0 || start >= len(segments) {
		return nil
	}

	first := segments[start]
	end := start
	extent := first.End
	bestDistance := math.Abs(extent - first.Start - practiceTargetSeconds)
	for i := start + 1; i < len(segments); i++ {
		segment := segments[i]
		if segment.Start-extent >= practiceGapSeconds {
			break
		}
		// Overlapping units may end earlier than their predecessors. Neither
		// the range duration nor the covered audio can shrink when adding one.
		extent = math.Max(extent, segment.End)
		duration := extent - first.Start
		if duration > practiceMaxSeconds {
			break
		}
		distance := math.Abs(duration - practiceTargetSeconds)
		// Strict comparison keeps the earlier boundary on ties. Any candidate
		// in 90–150 seconds is closer than one below 90 seconds.
		if distance < bestDistance {
			end = i
			bestDistance = distance
		}
	}
	return &PracticeRange{StartID: first.ID, EndID: segments[end].ID}
}

// PracticeIndices resolves inclusive boundaries by their existing unit IDs.
// A nil range means the whole episode, preserving sessions saved before ranges
// existed. Empty input, missing IDs and reversed boundaries return (-1, -1, false).
func PracticeIndices(segments []Segment, practice *PracticeRange) (start, end int, ok bool) {
	if len(segments) == 0 {
		return -1, -1, false
	}
	if practice == nil {
		return 0, len(segments) - 1, true
	}
	start = -1
	for i := range segments {
		if start == -1 && segments[i].ID == practice.StartID {
			start = i
		}
		if segments[i].ID == practice.EndID {
			if start == -1 {
				break
			}
			return start, i, true
		}
	}
	return -1, -1, false
}
