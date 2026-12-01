// Package progress decides how far a learner has got through an episode: how
// much of it was really watched, how many sentences were shadowed and
// dictated well, which abilities are unlocked and which stars are earned. It
// has no dependency on a UI or a database.
package progress

import (
	"math"
	"slices"

	"earloop/internal/study"
)

const (
	// WatchGoal is the share of the media that counts as watched completely.
	// The last seconds of an episode are often skipped, so it is not 1.
	WatchGoal = 0.98
	// SentenceGoal is the share of sentences that unlocks the next ability and
	// earns the star of shadowing and dictation.
	SentenceGoal = 0.6
	// PassScore is the accuracy (0-100) a sentence needs to count as done.
	PassScore = 70
	// mergeGap joins two spans that are closer than this many seconds, so the
	// jitter between two playback ticks does not leave holes.
	mergeGap = 0.05
)

// Abilities are the three things an episode teaches, in the order they unlock.
var Abilities = []study.Mode{study.Watch, study.Shadow, study.Dictation}

// Span is a stretch of media, in seconds, that was played through.
type Span struct {
	From float64 `json:"from"`
	To   float64 `json:"to"`
}

// Record is what the learner has done in one episode.
type Record struct {
	// Length is the length of the media in seconds, when it was last known.
	Length float64 `json:"length,omitempty"`
	// Watched is the media that was played through, sorted and merged.
	Watched []Span `json:"watched,omitempty"`
	// Shadowed and Dictated are the IDs of the sentences done well.
	Shadowed map[string]bool `json:"shadowed,omitempty"`
	Dictated map[string]bool `json:"dictated,omitempty"`
}

// AddWatched records that the media from..to was played through. Seeking over
// a stretch must not be reported here, only playing it.
func (r *Record) AddWatched(from, to float64) {
	if to <= from {
		return
	}
	spans := append(r.Watched, Span{from, to})
	slices.SortFunc(spans, func(a, b Span) int {
		switch {
		case a.From < b.From:
			return -1
		case a.From > b.From:
			return 1
		}
		return 0
	})
	merged := spans[:1]
	for _, s := range spans[1:] {
		last := &merged[len(merged)-1]
		if s.From <= last.To+mergeGap {
			last.To = max(last.To, s.To)
			continue
		}
		merged = append(merged, s)
	}
	r.Watched = merged
}

// MarkSentence records that a sentence was done well in a practice mode, and
// reports whether it was news.
func (r *Record) MarkSentence(mode study.Mode, id string) bool {
	set := &r.Shadowed
	if mode == study.Dictation {
		set = &r.Dictated
	}
	if *set == nil {
		*set = map[string]bool{}
	}
	fresh := !(*set)[id]
	(*set)[id] = true
	return fresh
}

// WatchedFraction is the share of the media that was played through.
func (r Record) WatchedFraction() float64 {
	if r.Length <= 0 {
		return 0
	}
	covered := 0.
	for _, s := range r.Watched {
		covered += min(s.To, r.Length) - min(s.From, r.Length)
	}
	return min(covered/r.Length, 1)
}

// SentenceFraction is the share of the sentences that were done well in a
// practice mode.
func (r Record) SentenceFraction(mode study.Mode, segments []study.Segment) float64 {
	if len(segments) == 0 {
		return 0
	}
	done := r.Shadowed
	if mode == study.Dictation {
		done = r.Dictated
	}
	n := 0
	for _, s := range segments {
		if done[s.ID] {
			n++
		}
	}
	return float64(n) / float64(len(segments))
}

// Fraction is how far the learner is in an ability, in [0, 1].
func (r Record) Fraction(mode study.Mode, segments []study.Segment) float64 {
	if mode == study.Watch {
		return r.WatchedFraction()
	}
	return r.SentenceFraction(mode, segments)
}

// Goal is the fraction an ability must reach to unlock the next one and to
// earn its star.
func Goal(mode study.Mode) float64 {
	if mode == study.Watch {
		return WatchGoal
	}
	return SentenceGoal
}

// Completion is how close a fraction is to completing an ability, in [0, 1]:
// what a progress ring shows, so that it is full exactly when the ability is
// done.
func Completion(mode study.Mode, fraction float64) float64 {
	return min(fraction/Goal(mode), 1)
}

// Needed is how many of n sentences must be done well to complete a practice
// mode.
func Needed(n int) int { return int(math.Ceil(SentenceGoal*float64(n) - 1e-9)) }

// Reached reports whether a fraction completes an ability.
func Reached(mode study.Mode, fraction float64) bool { return fraction >= Goal(mode) }

// Earned is the set of abilities whose star an episode has.
type Earned map[study.Mode]bool

// Prerequisite is the ability that must be earned before mode opens, among the
// abilities offered in their order; it is empty for the first.
func Prerequisite(mode study.Mode, offered []study.Mode) study.Mode {
	i := slices.Index(offered, mode)
	if i <= 0 {
		return ""
	}
	return offered[i-1]
}

// Unlocked reports whether the learner may practise mode, given the stars of
// the episode. Once earned a star unlocks for good.
func Unlocked(mode study.Mode, earned Earned, offered []study.Mode) bool {
	need := Prerequisite(mode, offered)
	return need == "" || earned[need]
}
