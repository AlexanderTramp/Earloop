package library

import (
	"path/filepath"
	"testing"
	"time"

	"earloop/internal/outcome"
	"earloop/internal/study"
)

func TestLearningEventsPersistDeduplicateAndClearWithDeleteAndReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ep := study.Episode{ID: "ep1", Title: "First talk", TranscriptVersion: "v1", Segments: []study.Segment{{ID: "u1", Start: 0, End: 2, Text: "Hello there."}}}
	if err := s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	ev := outcome.Event{Day: "2026-11-20", Kind: outcome.KindDictation, EpisodeID: "ep1", Version: "v1", UnitID: "u1", EpisodeTitle: "First talk", Independence: outcome.IndependenceIndependent, Correct: true, CreatedAt: 1700000000}
	fresh, err := s.RecordOutcome(ev)
	if err != nil || !fresh {
		t.Fatalf("first event: %v %v", fresh, err)
	}
	if fresh, err = s.RecordOutcome(ev); err != nil || fresh {
		t.Fatalf("duplicate event must not be accepted: %v %v", fresh, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	events, err := s.LearningEvents()
	if err != nil || len(events) != 1 || events[0] != ev {
		t.Fatalf("reopened events = %+v, %v", events, err)
	}
	if err := s.DeleteEpisode("ep1"); err != nil {
		t.Fatal(err)
	}
	if events, _ = s.LearningEvents(); len(events) != 0 {
		t.Fatalf("deleting an episode must remove its outcome events: %+v", events)
	}
	if _, err := s.RecordOutcome(ev); err != nil {
		t.Fatal(err)
	}
	if err := s.Reset(); err != nil {
		t.Fatal(err)
	}
	if events, _ = s.LearningEvents(); len(events) != 0 {
		t.Fatalf("reset must clear outcome events: %+v", events)
	}
	s.Close()
}

func TestOldAttemptsImportWithCreatedAtAndSemantics(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ep := study.Episode{ID: "ep1", Title: "Old talk", TranscriptVersion: "v1", Segments: []study.Segment{{ID: "u1", Start: 0, End: 2, Text: "Hello there."}}}
	if err := s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	ts := time.Date(2026, time.October, 12, 9, 30, 0, 0, time.Local).Unix()
	attempts := []Attempt{
		{EpisodeID: "ep1", Version: "v1", SegmentID: "review-1", Answer: "Hello there", Grade: study.GradeDictation("Hello there", "Hello there"), ReviewResult: "independent"},
		{EpisodeID: "ep1", Version: "v1", SegmentID: "review-2", Answer: "Hello", Grade: study.GradeDictation("Hello there", "Hello"), ReviewResult: "practice"},
		{EpisodeID: "ep1", Version: "v1", SegmentID: "review-3", Answer: "", Grade: study.Grade{}, ReviewResult: "revealed"},
		{EpisodeID: "ep1", Version: "v1", SegmentID: "dict-1", Answer: "Hello there", Grade: study.GradeDictation("Hello there", "Hello there")},
	}
	for i := range attempts {
		if err := s.SaveReviews(nil, &attempts[i]); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Execute(t.Context(), `UPDATE attempts SET created_at=? WHERE segment_id=?`, ts+int64(i), attempts[i].SegmentID); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	events, err := s.LearningEvents()
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 {
		t.Fatalf("events = %+v", events)
	}
	byUnit := map[string]outcome.Event{}
	for _, e := range events {
		byUnit[e.UnitID] = e
		if e.Day != "2026-10-12" || e.EpisodeTitle != "Old talk" {
			t.Fatalf("event day/title = %+v", e)
		}
	}
	if e := byUnit["review-1"]; e.Kind != outcome.KindReview || e.Independence != outcome.IndependenceIndependent || !e.Correct {
		t.Fatalf("independent review = %+v", e)
	}
	if e := byUnit["review-2"]; e.Kind != outcome.KindReview || e.Independence != outcome.IndependenceAssisted || e.Correct {
		t.Fatalf("assisted review = %+v", e)
	}
	if e := byUnit["dict-1"]; e.Kind != outcome.KindDictation || e.Independence != outcome.IndependenceUnknown {
		t.Fatalf("old dictation must keep unknown independence = %+v", e)
	}
	if _, ok := byUnit["review-3"]; ok {
		t.Fatal("a revealed original is not an answer")
	}
	// Reopening again is idempotent.
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if events, _ = s.LearningEvents(); len(events) != 3 {
		t.Fatalf("reimport duplicated events: %+v", events)
	}
}
