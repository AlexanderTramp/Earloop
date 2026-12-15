package desktop

import (
	"testing"
	"time"

	outcomepkg "earloop/internal/outcome"
	"earloop/internal/study"
	"earloop/internal/wordbook"
)

func wordOutcomeEvents(t *testing.T, a *app, kind string) []outcomepkg.Event {
	t.Helper()
	events, err := a.store.LearningEvents()
	if err != nil {
		t.Fatal(err)
	}
	var out []outcomepkg.Event
	for _, e := range events {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func addDueWord(t *testing.T, a *app, id string) {
	t.Helper()
	now := time.Now()
	a.words().Save(wordbook.Word{
		ID: id, Word: id, Meaning: "n. 测试", Sentence: "The " + id + " came in.",
		EpisodeID: a.item().Episode.ID,
	}, now.AddDate(0, 0, -2))
	a.saveWords()
}

func TestWordReviewOutcomesRecordSubmittedAnswersOnlyOncePerDay(t *testing.T) {
	a := studyApp(t)
	addDueWord(t, a, "tide")
	addDueWord(t, a, "dock")
	addDueWord(t, a, "wave")
	addDueWord(t, a, "reef")
	a.startWordReview([]string{"tide", "dock", "wave", "reef"})
	r := a.review.words

	// A wrong, non-empty answer counts as a reviewed word, but not mastered.
	r.answer = "wrong"
	a.finishWordAnswer(r, false)
	a.finishWordAnswer(r, false) // second check does nothing
	a.nextWord(r)

	// Reveal does not count, even if an answer was typed.
	r.answer = "dock"
	a.finishWordAnswer(r, true)
	a.nextWord(r)

	// Skip does not count.
	a.nextWord(r)

	// A correct answer counts both as review and, when it crosses the threshold,
	// as mastery; both are deduplicated separately per day.
	r.answer = "reef"
	a.finishWordAnswer(r, false)

	reviews := wordOutcomeEvents(t, a, outcomepkg.KindWordReview)
	if len(reviews) != 2 {
		t.Fatalf("word review events = %+v", reviews)
	}
	seen := map[string]outcomepkg.Event{}
	for _, e := range reviews {
		seen[e.UnitID] = e
	}
	if _, ok := seen["tide"]; !ok || seen["tide"].Correct {
		t.Fatalf("wrong reviewed word = %+v", seen["tide"])
	}
	if _, ok := seen["reef"]; !ok || !seen["reef"].Correct {
		t.Fatalf("right reviewed word = %+v", seen["reef"])
	}
	if _, ok := seen["dock"]; ok {
		t.Fatalf("revealed word was recorded: %+v", seen["dock"])
	}
	if _, ok := seen["wave"]; ok {
		t.Fatalf("skipped word was recorded: %+v", seen["wave"])
	}

	// Repeating the same word on the same day stays one check.
	r.answer = "tide"
	a.recordOutcomeWordReview(a.words().Words["tide"], true)
	reviews = wordOutcomeEvents(t, a, outcomepkg.KindWordReview)
	if len(reviews) != 2 {
		t.Fatalf("duplicate same-day review recorded: %+v", reviews)
	}

	s := a.outcomeSummary()
	day := s.DayOf(todayOutcome())
	if !day.Active || day.ReviewedWords != 2 || day.Words != 0 || day.Units != 0 || day.Accuracy.Has() || s.PracticeUnits != 0 {
		t.Fatalf("word-only summary polluted = %+v day = %+v", s, day)
	}
	if s.LearningDays != 1 || s.MasteredWords != 0 {
		t.Fatalf("summary = %+v", s)
	}
}

func TestEmptyWordSubmissionAndMasteryReviewCoexist(t *testing.T) {
	a := studyApp(t)
	addDueWord(t, a, "tide")
	now := time.Now()
	book := a.words()
	w := book.Words["tide"]
	w.Step, w.Due = len(wordbook.ReviewIntervals)-1, study.ReviewDay(now)-1
	book.Words["tide"] = w
	a.saveWords()
	a.startWordReview([]string{"tide"})
	r := a.review.words
	r.answer = "   "
	a.finishWordAnswer(r, false)
	if got := wordOutcomeEvents(t, a, outcomepkg.KindWordReview); len(got) != 0 {
		t.Fatalf("empty submission recorded: %+v", got)
	}

	w = a.words().Words["tide"]
	w.Step, w.Due = len(wordbook.ReviewIntervals)-1, study.ReviewDay(now)-1
	a.words().Words["tide"] = w
	a.saveWords()
	a.startWordReview([]string{"tide"})
	r = a.review.words
	r.answer = "tide"
	a.finishWordAnswer(r, false)
	if !a.words().Words["tide"].Mastered {
		t.Fatal("word was not mastered")
	}
	if got := wordOutcomeEvents(t, a, outcomepkg.KindWordReview); len(got) != 1 || !got[0].Correct {
		t.Fatalf("review event = %+v", got)
	}
	if got := wordOutcomeEvents(t, a, outcomepkg.KindWord); len(got) != 1 || got[0].UnitID != "tide" {
		t.Fatalf("mastery event = %+v", got)
	}
	s := a.outcomeSummary()
	day := s.DayOf(todayOutcome())
	if day.ReviewedWords != 1 || day.Words != 1 || day.Units != 0 || day.Accuracy.Has() || s.MasteredWords != 1 {
		t.Fatalf("summary = %+v day = %+v", s, day)
	}
}
