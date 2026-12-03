package study

import (
	"slices"
	"testing"
	"time"
)

func TestSentenceReviewCivilDaysAndArchive(t *testing.T) {
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 7, 23, 30, 0, 0, location)
	var r SentenceReview
	r.Schedule(now)
	day := ReviewDay(now)
	if r.Ready(day) || !r.Ready(ReviewDay(now.AddDate(0, 0, 1))) || !r.Ready(day+8) {
		t.Fatal("a skipped date should leave one eligible review from the next civil day")
	}
	if r.Archived(r.Due+13) || !r.Archived(r.Due+14) || r.Ready(r.Due+14) {
		t.Fatal("automatic cards should archive at 14 overdue days")
	}
	r.Manual = true
	if !r.Ready(r.Due + 90) {
		t.Fatal("manually collected cards should remain eligible")
	}
}

func TestSentenceReviewHardRetestAndFirstSubmission(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	missed := GradeDictation("we ran out of time", "we ran out time")
	passed := GradeDictation("we ran out of time", "We ran out of time!")
	var r SentenceReview
	r.Schedule(now)
	for _, offset := range []int{1, 4, 8} {
		date := now.AddDate(0, 0, offset)
		if offset == 4 {
			r.FinishDaily(date, nil)
		} else {
			r.FinishDaily(date, &missed)
		}
		r.FinishDaily(date, &passed)
	}
	if r.Status != ReviewHard || r.StuckDays != 3 || r.Ready(ReviewDay(now)+9) {
		t.Fatalf("review after three days = %+v", r)
	}
	r.HardRetest = true
	r.Schedule(now.AddDate(0, 0, 8))
	r.FinishDaily(now.AddDate(0, 0, 9), &missed)
	if r.Status != ReviewHard {
		t.Fatalf("retry should return to difficult sentences: %+v", r)
	}
	r.HardRetest = true
	r.Schedule(now.AddDate(0, 0, 9))
	r.FinishDaily(now.AddDate(0, 0, 10), &passed)
	if r.Status != ReviewDone || r.StuckDays != 0 {
		t.Fatalf("review after passing = %+v", r)
	}
}

func TestRecoveredWordsUsesTheOriginalPosition(t *testing.T) {
	prompt := "You can make tea and you can make coffee."
	before := GradeDictation(prompt, "you make tea and you can make coffee")
	after := GradeDictation(prompt, "you can make tea and you really make coffee")
	if words := RecoveredWords(before, after); !slices.Equal(words, []string{"can"}) || after.Passed() {
		t.Fatalf("recovery = %v, answer = %+v", words, after)
	}
}

func TestReviewPromptRequiresTheExactSourceSpan(t *testing.T) {
	ep := Episode{ID: "episode", TranscriptVersion: "v1", Segments: []Segment{
		{ID: "a", Start: 1, End: 2, Text: "We ran out"},
		{ID: "b", Start: 2, End: 3, Text: "of time."},
	}}
	unit := practiceUnit(ep.Segments, 0, 1)
	key := ReviewKey{EpisodeID: ep.ID, Version: ep.TranscriptVersion, SegmentID: unit.Segment.ID}
	if prompt, ok := ReviewPrompt(ep, key, []string{"a", "b"}); !ok || prompt.Text != "We ran out of time." {
		t.Fatalf("review source = %+v, %v", prompt, ok)
	}
	if _, ok := ReviewPrompt(ep, key, []string{"b", "a"}); ok {
		t.Fatal("reversed source IDs must not resolve")
	}
	ep.TranscriptVersion = "v2"
	if _, ok := ReviewPrompt(ep, key, []string{"a", "b"}); ok {
		t.Fatal("another transcript version must not resolve")
	}
}

func TestSentenceReviewBucketsAndSummary(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	day := ReviewDay(now)
	scheduled := func(offset int) SentenceReview {
		var r SentenceReview
		r.Schedule(now.AddDate(0, 0, offset))
		return r
	}
	due := scheduled(-1)
	tomorrow := scheduled(0)
	later := scheduled(2)
	heard := scheduled(-1)
	heard.Seen = day
	hard := SentenceReview{Status: ReviewHard}
	archived := scheduled(-20)
	mastered := SentenceReview{Status: ReviewDone}
	removed := SentenceReview{Status: ReviewRemoved}
	want := map[*SentenceReview]ReviewBucket{
		&due: BucketDue, &tomorrow: BucketWaiting, &later: BucketWaiting, &heard: BucketWaiting,
		&hard: BucketHard, &archived: BucketArchived, &mastered: BucketMastered, &removed: BucketGone,
	}
	for card, bucket := range want {
		if got := card.Bucket(day); got != bucket {
			t.Errorf("bucket of %+v = %d, want %d", *card, got, bucket)
		}
	}
	var summary ReviewSummary
	for _, card := range []SentenceReview{due, tomorrow, later, heard, hard, archived, mastered, removed} {
		summary.Add(card, day)
	}
	// A sentence heard today comes back tomorrow, like one scheduled for it.
	want3 := ReviewSummary{Due: 1, Waiting: 3, Hard: 1, Archived: 1, Mastered: 1, NextDay: day + 1, NextCount: 2}
	if summary != want3 {
		t.Fatalf("summary = %+v, want %+v", summary, want3)
	}
}
