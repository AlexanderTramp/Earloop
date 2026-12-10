package study

import (
	"math"
	"slices"
	"sort"
)

// Span is a stretch of media in seconds, From inclusive and To exclusive.
type Span struct {
	From float64 `json:"from"`
	To   float64 `json:"to"`
}

// jumpAhead is how far past the recognised frontier the learner has to be
// before recognition goes to them instead of carrying on in order: nearer than
// this the frontier gets there soon enough.
const jumpAhead = 90.0

// jumpLead is how much sound before the learner's place recognition starts
// with, so that the sentence they land in is whole.
const jumpLead = 8.0

// Missing are the stretches of the media that have no sentences yet, in
// order: those skipped over and the tail after the frontier. The tail runs to
// Total, or is empty when the length is unknown and nothing says where it ends.
func (p Pending) Missing() []Span {
	spans := slices.Clone(p.Skipped)
	if !p.Reached && p.Total > p.Done {
		spans = append(spans, Span{From: p.Done, To: p.Total})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].From < spans[j].From })
	return spans
}

// Covered says that the media at t has sentences, or none are owed there.
func (p Pending) Covered(t float64) bool {
	if !p.Reached && t >= p.Done {
		return false
	}
	for _, s := range p.Skipped {
		if t >= s.From && t < s.To {
			return false
		}
	}
	return true
}

// Jump moves the frontier to where the learner is, when it is far enough
// ahead, and leaves the stretch it skips to be filled in later. It reports
// whether it moved. A learner behind the frontier, or in a skipped stretch,
// needs nothing: the sentence is there, or the stretch is next to be filled.
func (p *Pending) Jump(t float64) bool {
	if p.Reached || t < p.Done+jumpAhead {
		return false
	}
	to := math.Max(p.Done, t-jumpLead)
	p.Skipped = mergeSpans(append(p.Skipped, Span{From: p.Done, To: to}))
	p.Done = to
	return true
}

// Next is the stretch recognition works on now: the frontier until the media
// ends, then the skipped stretches in order. around is where the learner is,
// which a skipped stretch holding it is filled first. It is false when
// nothing is left.
func (p *Pending) Next(around float64) (Span, bool) {
	if !p.Reached {
		return Span{From: p.Done, To: p.Total}, true
	}
	if len(p.Skipped) == 0 {
		return Span{}, false
	}
	spans := slices.Clone(p.Skipped)
	sort.Slice(spans, func(i, j int) bool { return spans[i].From < spans[j].From })
	for _, s := range spans {
		if around >= s.From && around < s.To {
			return s, true
		}
	}
	return spans[0], true
}

// Advance records that a stretch starting at from was recognised up to next,
// and that the media ended there when done is set. It reports whether
// recognition is complete.
func (p *Pending) Advance(from, next float64, done bool) bool {
	if math.Abs(from-p.Done) < 1e-6 && !p.Reached {
		p.Done = next
		if done {
			p.Reached = true
		}
	} else {
		var skipped []Span
		for _, s := range p.Skipped {
			switch {
			case from >= s.From-1e-6 && from < s.To:
				if next < s.To {
					skipped = append(skipped, Span{From: next, To: s.To})
				}
			default:
				skipped = append(skipped, s)
			}
		}
		p.Skipped = skipped
	}
	return p.Reached && len(p.Skipped) == 0
}

func mergeSpans(spans []Span) []Span {
	sort.Slice(spans, func(i, j int) bool { return spans[i].From < spans[j].From })
	var merged []Span
	for _, s := range spans {
		if s.To <= s.From {
			continue
		}
		if n := len(merged); n > 0 && s.From <= merged[n-1].To {
			merged[n-1].To = math.Max(merged[n-1].To, s.To)
			continue
		}
		merged = append(merged, s)
	}
	return merged
}

// MergeChunk puts recognised sentences into a transcript in time order. A
// sentence that lies over one the transcript has (half of it or more) is
// dropped, so a piece that runs past the stretch it was asked for, or two that
// overlap at their edge, never double a sentence.
func MergeChunk(existing, chunk []Segment) []Segment {
	merged := slices.Clone(existing)
	for _, s := range chunk {
		if overlapsExisting(merged, s) {
			continue
		}
		i := sort.Search(len(merged), func(i int) bool { return merged[i].Start > s.Start })
		merged = slices.Insert(merged, i, s)
	}
	return merged
}

func overlapsExisting(segments []Segment, s Segment) bool {
	length := s.End - s.Start
	for _, other := range segments {
		over := math.Min(s.End, other.End) - math.Max(s.Start, other.Start)
		if over > 0 && over >= length/2 {
			return true
		}
	}
	return false
}

// walledAt says that a skipped stretch lies between the end of one sentence
// and the start of the next.
func walledAt(gaps []Span, end, start float64) bool {
	for _, g := range gaps {
		if g.From < start && g.To > end {
			return true
		}
	}
	return false
}

// PracticeUnitsAround is PracticeUnits for a transcript with stretches that
// are not made yet: no sentence joins across one, and the last of each part
// says that something is missing after it (GapAfter).
func PracticeUnitsAround(source []Segment, gaps []Span) []PracticeUnit {
	if len(gaps) == 0 {
		return PracticeUnits(source)
	}
	var units []PracticeUnit
	for first := 0; first < len(source); {
		last := first
		for last+1 < len(source) && !walledAt(gaps, source[last].End, source[last+1].Start) {
			last++
		}
		for _, u := range PracticeUnits(source[first : last+1]) {
			u.First, u.Last = u.First+first, u.Last+first
			units = append(units, u)
		}
		if last+1 < len(source) && len(units) > 0 {
			units[len(units)-1].GapAfter = true
		}
		first = last + 1
	}
	return units
}
