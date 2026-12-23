package outcome

import (
	"testing"
	"time"
)

func localDay(day int) string {
	return DayOf(time.Date(2026, time.November, day, 12, 0, 0, 0, time.Local))
}

func TestSummaryDeduplicatesUnitsAndOnlyCountsFirstIndependentAnswer(t *testing.T) {
	e1 := Event{Day: localDay(20), Kind: KindListen, EpisodeID: "ep", Version: "v", UnitID: "u1", EpisodeTitle: "Talk", CreatedAt: 1}
	d1 := Event{Day: localDay(20), Kind: KindDictation, EpisodeID: "ep", Version: "v", UnitID: "u1", EpisodeTitle: "Talk", Independence: IndependenceIndependent, Correct: false, CreatedAt: 2}
	d2 := Event{Day: localDay(20), Kind: KindDictation, EpisodeID: "ep", Version: "v", UnitID: "u1", EpisodeTitle: "Talk", Independence: IndependenceIndependent, Correct: true, CreatedAt: 3}
	d3 := Event{Day: localDay(20), Kind: KindDictation, EpisodeID: "ep", Version: "v", UnitID: "u2", EpisodeTitle: "Talk", Independence: IndependenceAssisted, Correct: true, CreatedAt: 4}
	r1 := Event{Day: localDay(19), Kind: KindReview, EpisodeID: "ep", Version: "v", UnitID: "u3", EpisodeTitle: "Talk", Independence: IndependenceIndependent, Correct: true, CreatedAt: 1}
	w1 := Event{Day: localDay(20), Kind: KindWord, EpisodeID: "ep", UnitID: "tide", EpisodeTitle: "Talk", CreatedAt: 5}
	now := time.Date(2026, time.November, 20, 18, 0, 0, 0, time.Local)
	s := Summarize([]Event{e1, d1, d2, d3, r1, w1}, now, 3)

	if s.LearningDays != 2 || s.PracticeUnits != 3 || s.MasteredWords != 3 {
		t.Fatalf("summary = %+v", s)
	}
	// u1's first answer was wrong; the later right retry must not improve it.
	// u2 was assisted and is not in the independent denominator.
	if s.Accuracy != (Accuracy{Correct: 1, Total: 2}) || s.Accuracy.Percent() != 50 {
		t.Fatalf("accuracy = %+v", s.Accuracy)
	}
	day := s.DayOf(localDay(20))
	if day.Units != 2 || day.Listening != 1 || day.Dictation != 2 || day.Review != 0 || day.Words != 1 || day.Accuracy != (Accuracy{Correct: 0, Total: 1}) {
		t.Fatalf("day = %+v", day)
	}
	if len(day.Materials) != 1 || day.Materials[0].Title != "Talk" || day.Materials[0].Units != 2 {
		t.Fatalf("materials = %+v", day.Materials)
	}
	if got := day.Materials[0].Segments; len(got) != 2 || got[0] != "u1" || got[1] != "u2" {
		t.Fatalf("material segments = %v, want [u1 u2]", got)
	}
	if s.DayOf(localDay(19)).Review != 1 || s.DayOf(localDay(19)).Accuracy != (Accuracy{Correct: 1, Total: 1}) {
		t.Fatalf("review day = %+v", s.DayOf(localDay(19)))
	}
	if len(s.Trend) != 30 || s.Trend[29].Day != localDay(20) || s.Trend[28].Day != localDay(19) {
		t.Fatalf("trend ends = %+v", s.Trend[27:])
	}
}

func TestUnknownIndependenceStaysOutOfAccuracyAndNoDataIsExplicit(t *testing.T) {
	now := time.Date(2026, time.November, 20, 12, 0, 0, 0, time.Local)
	s := Summarize([]Event{
		{Day: localDay(20), Kind: KindDictation, EpisodeID: "ep", Version: "v", UnitID: "u1", Independence: IndependenceUnknown, Correct: true, CreatedAt: 1},
	}, now, 0)
	if s.LearningDays != 1 || s.PracticeUnits != 1 {
		t.Fatalf("practice counted: %+v", s)
	}
	if s.Accuracy.Has() {
		t.Fatalf("unknown independence counted in accuracy: %+v", s.Accuracy)
	}
	if got := s.DayOf(localDay(20)).Accuracy; got.Has() {
		t.Fatalf("day accuracy = %+v", got)
	}
	if s.HasLastMonth {
		t.Fatal("an empty last month must have no comparison")
	}
}

func TestComparisonUsesTheSameDateSpanOfLastMonth(t *testing.T) {
	// November 20 compares with October 1-20, not all of October.
	now := time.Date(2026, time.November, 20, 12, 0, 0, 0, time.Local)
	oct := func(day int) string { return DayOf(time.Date(2026, time.October, day, 12, 0, 0, 0, time.Local)) }
	s := Summarize([]Event{
		{Day: localDay(20), Kind: KindDictation, EpisodeID: "ep", Version: "v", UnitID: "now", Independence: IndependenceIndependent, Correct: true, CreatedAt: 1},
		{Day: oct(5), Kind: KindDictation, EpisodeID: "ep", Version: "v", UnitID: "old1", Independence: IndependenceIndependent, Correct: false, CreatedAt: 2},
		{Day: oct(6), Kind: KindDictation, EpisodeID: "ep", Version: "v", UnitID: "old2", Independence: IndependenceIndependent, Correct: true, CreatedAt: 3},
		{Day: oct(25), Kind: KindDictation, EpisodeID: "ep", Version: "v", UnitID: "late", Independence: IndependenceIndependent, Correct: true, CreatedAt: 4},
	}, now, 0)
	if !s.HasLastMonth || s.ThisMonth.Units != 1 || s.LastMonth.Units != 2 || s.LastMonth.ActiveDays != 2 {
		t.Fatalf("periods: this=%+v last=%+v", s.ThisMonth, s.LastMonth)
	}
	if s.LastMonth.Accuracy != (Accuracy{Correct: 1, Total: 2}) || s.ThisMonth.Accuracy != (Accuracy{Correct: 1, Total: 1}) {
		t.Fatalf("accuracy periods: %+v %+v", s.ThisMonth.Accuracy, s.LastMonth.Accuracy)
	}
}

func TestWordReviewMakesADayActiveWithoutTouchingSentenceOrMasteryCounts(t *testing.T) {
	now := time.Date(2026, time.November, 20, 12, 0, 0, 0, time.Local)
	day := localDay(20)
	s := Summarize([]Event{
		{Day: day, Kind: KindWordReview, EpisodeID: "ep1", UnitID: "tide", CreatedAt: 1},
		{Day: day, Kind: KindWordReview, EpisodeID: "ep2", UnitID: "tide", CreatedAt: 2},
		{Day: day, Kind: KindWordReview, EpisodeID: "ep1", UnitID: "dock", Correct: false, CreatedAt: 3},
		{Day: day, Kind: KindDictation, EpisodeID: "ep1", Version: "v", UnitID: "u1", Independence: IndependenceIndependent, Correct: true, CreatedAt: 4},
	}, now, 2)
	d := s.DayOf(day)
	if !d.Active || d.ReviewedWords != 2 {
		t.Fatalf("day = %+v", d)
	}
	if d.Units != 1 || d.Dictation != 1 || d.Words != 0 || d.Review != 0 || d.Listening != 0 || d.Shadowing != 0 {
		t.Fatalf("word reviews leaked into other day counts: %+v", d)
	}
	if d.Accuracy != (Accuracy{Correct: 1, Total: 1}) {
		t.Fatalf("word reviews leaked into accuracy: %+v", d.Accuracy)
	}
	if s.PracticeUnits != 1 || s.LearningDays != 1 || s.MasteredWords != 2 || s.Accuracy != (Accuracy{Correct: 1, Total: 1}) {
		t.Fatalf("summary = %+v", s)
	}

	only := Summarize([]Event{{Day: localDay(19), Kind: KindWordReview, UnitID: "tide", CreatedAt: 1}}, now, 0)
	od := only.DayOf(localDay(19))
	if !od.Active || od.ReviewedWords != 1 || only.LearningDays != 1 || only.PracticeUnits != 0 || od.Words != 0 || od.Accuracy.Has() {
		t.Fatalf("review-only day = %+v summary = %+v", od, only)
	}
}

func TestWordMasteryStillCountsSeparatelyFromReview(t *testing.T) {
	now := time.Date(2026, time.November, 20, 12, 0, 0, 0, time.Local)
	day := localDay(20)
	s := Summarize([]Event{
		{Day: day, Kind: KindWordReview, EpisodeID: "ep", UnitID: "tide", CreatedAt: 1},
		{Day: day, Kind: KindWord, EpisodeID: "ep", UnitID: "tide", CreatedAt: 2},
		{Day: day, Kind: KindWord, EpisodeID: "other", UnitID: "tide", CreatedAt: 3},
	}, now, 1)
	d := s.DayOf(day)
	if d.Words != 1 || d.ReviewedWords != 1 || d.Units != 0 || d.Accuracy.Has() {
		t.Fatalf("day = %+v", d)
	}
	if s.MasteredWords != 1 {
		t.Fatalf("mastered = %d", s.MasteredWords)
	}
}
