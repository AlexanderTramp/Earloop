package wordbook

import (
	"testing"
	"time"

	"earloop/internal/study"
)

func TestWordsAreAskedOnGrowingIntervalsAndMasteredAfterTheLast(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	day := study.ReviewDay(now)
	b := New()
	b.Save(Word{ID: "abandon", Word: "abandoned"}, now)
	if len(b.Due(day)) != 0 || len(b.Due(day+1)) != 1 {
		t.Fatal("a saved word is first asked the next day")
	}
	at := day + 1
	for i, gap := range []int{3, 7, 14, 30} {
		b.Answer("abandon", now.AddDate(0, 0, at-day), true)
		w := b.Words["abandon"]
		if w.Due != at+gap || w.Mastered || w.Step != i+1 {
			t.Fatalf("after answer %d: %+v", i+1, w)
		}
		at += gap
	}
	b.Answer("abandon", now.AddDate(0, 0, at-day), true)
	if w := b.Words["abandon"]; !w.Mastered || len(b.Due(at+100)) != 0 {
		t.Fatalf("the answer after the last interval should master the word: %+v", w)
	}
	if p := b.Progress(at); p.Mastered != 1 || p.Due != 0 || p.Waiting != 0 {
		t.Fatalf("progress = %+v", p)
	}
}

func TestWrongAnswerSendsWordBackToTomorrow(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	day := study.ReviewDay(now)
	b := New()
	b.Save(Word{ID: "tide"}, now)
	b.Answer("tide", now.AddDate(0, 0, 1), true)
	b.Answer("tide", now.AddDate(0, 0, 4), false)
	if w := b.Words["tide"]; w.Step != 0 || w.Due != day+5 {
		t.Fatalf("word = %+v", w)
	}
	if b.Answer("missing", now, true) {
		t.Fatal("an unknown word has no schedule")
	}
}

func TestProgressCountsAndNamesTheNextBatch(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	day := study.ReviewDay(now)
	b := New()
	b.Words["old"] = Word{ID: "old", Added: now.AddDate(0, 0, -5).Unix()}
	b.Words["new"] = Word{ID: "new", Added: now.Unix()}
	b.Words["later"] = Word{ID: "later", Due: day + 3}
	b.Words["done"] = Word{ID: "done", Mastered: true}
	p := b.Progress(day)
	if p != (Progress{Due: 1, Waiting: 2, Mastered: 1, NextDay: day + 1, NextCount: 1}) {
		t.Fatalf("progress = %+v", p)
	}
	if due := b.Due(day); len(due) != 1 || due[0].ID != "old" {
		t.Fatalf("due = %+v", due)
	}
}
