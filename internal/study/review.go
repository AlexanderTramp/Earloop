package study

import (
	"slices"
	"time"
)

type ReviewStatus string

const (
	ReviewPending ReviewStatus = "pending"
	ReviewHard    ReviewStatus = "hard"
	ReviewDone    ReviewStatus = "done"
	ReviewRemoved ReviewStatus = "removed"
)

const (
	ReviewArchiveDays = 14
	ReviewHardDays    = 3
)

type ReviewKey struct {
	EpisodeID, Version, SegmentID string
}

type SentenceReview struct {
	ReviewKey
	Prompt     Segment
	SourceIDs  []string
	Baseline   *Grade
	Status     ReviewStatus
	Due        int
	Seen       int
	StuckDays  int
	Manual     bool
	HardRetest bool
	Activity   int64
}

// ReviewDay numbers civil days so adding a day works across clock changes.
func ReviewDay(t time.Time) int {
	year, month, day := t.Date()
	return int(time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// ReviewBucket is the one thing a sentence asks of the learner on a given day.
type ReviewBucket int

const (
	// BucketGone is a sentence that is removed or was never scheduled.
	BucketGone ReviewBucket = iota
	// BucketDue is a sentence to be heard in today's review.
	BucketDue
	// BucketWaiting is scheduled for a later day, or already heard today.
	BucketWaiting
	// BucketHard is a sentence that failed several review days.
	BucketHard
	// BucketArchived is an automatic sentence left unreviewed for too long.
	BucketArchived
	// BucketMastered is a sentence written independently and finished.
	BucketMastered
)

// Bucket sorts the sentence by what it asks of the learner on day.
func (r SentenceReview) Bucket(day int) ReviewBucket {
	switch {
	case r.Status == ReviewDone:
		return BucketMastered
	case r.Status == ReviewHard:
		return BucketHard
	case r.Status != ReviewPending:
		return BucketGone
	case r.Archived(day):
		return BucketArchived
	case r.Ready(day):
		return BucketDue
	}
	return BucketWaiting
}

// NextDay is the first day after day on which the sentence can be reviewed.
func (r SentenceReview) NextDay(day int) int {
	return max(r.Due, day+1)
}

// ReviewSummary counts a set of sentences by bucket and tells when the next
// ones come due, so the review page can say what today and tomorrow hold.
type ReviewSummary struct {
	Due, Waiting, Hard, Archived, Mastered int
	// NextDay is the earliest day a waiting sentence is reviewed again and
	// NextCount how many sentences share it; both are zero with none waiting.
	NextDay, NextCount int
}

// Add counts one sentence of the set.
func (s *ReviewSummary) Add(card SentenceReview, day int) {
	switch card.Bucket(day) {
	case BucketDue:
		s.Due++
	case BucketHard:
		s.Hard++
	case BucketArchived:
		s.Archived++
	case BucketMastered:
		s.Mastered++
	case BucketWaiting:
		s.Waiting++
		next := card.NextDay(day)
		switch {
		case s.NextDay == 0 || next < s.NextDay:
			s.NextDay, s.NextCount = next, 1
		case next == s.NextDay:
			s.NextCount++
		}
	}
}

func (r SentenceReview) Archived(day int) bool {
	return r.Status == ReviewPending && !r.Manual && day >= r.Due+ReviewArchiveDays
}

func (r SentenceReview) Ready(day int) bool {
	return r.Status == ReviewPending && day >= r.Due && day != r.Seen && !r.Archived(day)
}

func (r *SentenceReview) Schedule(now time.Time) {
	r.Status = ReviewPending
	r.Due = ReviewDay(now) + 1
	r.Activity = now.Unix()
}

// FinishDaily scores the first blind submission or records that the answer
// was opened. Either event finishes this sentence for the current day.
func (r *SentenceReview) FinishDaily(now time.Time, grade *Grade) {
	day := ReviewDay(now)
	if !r.Ready(day) {
		return
	}
	r.Seen = day
	r.Activity = now.Unix()
	if grade != nil && grade.Passed() {
		r.Status = ReviewDone
		r.StuckDays = 0
		r.HardRetest = false
		return
	}
	if grade != nil {
		r.Baseline = grade
	}
	r.StuckDays++
	if r.HardRetest || r.StuckDays >= ReviewHardDays {
		r.Status = ReviewHard
		r.HardRetest = false
	} else {
		r.Due = day + 1
	}
}

func (g Grade) Passed() bool {
	return !g.Limited && g.Expected > 0 && g.Correct == g.Expected && !slices.ContainsFunc(g.Changes, func(change WordChange) bool {
		return change.Kind == "extra" || change.Kind == "missing"
	})
}

// RecoveredWords matches positions in the original sentence, including when a
// word occurs more than once. An extra word does not advance that position.
func RecoveredWords(before, after Grade) []string {
	var corrected []string
	for _, change := range after.Changes {
		if change.Kind == "extra" {
			continue
		}
		for len(before.Changes) > 0 && before.Changes[0].Kind == "extra" {
			before.Changes = before.Changes[1:]
		}
		if len(before.Changes) == 0 {
			break
		}
		old := before.Changes[0]
		before.Changes = before.Changes[1:]
		if change.Kind == "correct" && old.Kind == "missing" && old.Text == change.Text {
			corrected = append(corrected, change.Text)
		}
	}
	return corrected
}

// ReviewPrompt resolves the exact span represented by the saved transcript IDs.
func ReviewPrompt(ep Episode, key ReviewKey, ids []string) (Segment, bool) {
	if ep.ID != key.EpisodeID || ep.TranscriptVersion != key.Version {
		return Segment{}, false
	}
	if len(ids) == 0 {
		ids = []string{key.SegmentID}
	}
	first := slices.IndexFunc(ep.Segments, func(s Segment) bool { return s.ID == ids[0] })
	if first < 0 || len(ids) > len(ep.Segments)-first {
		return Segment{}, false
	}
	for offset, id := range ids {
		if ep.Segments[first+offset].ID != id {
			return Segment{}, false
		}
	}
	prompt := practiceUnit(ep.Segments, first, first+len(ids)-1).Segment
	return prompt, prompt.ID == key.SegmentID && prompt.End > prompt.Start
}
