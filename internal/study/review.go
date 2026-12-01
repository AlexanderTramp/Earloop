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
