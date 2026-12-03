package wordbook

import (
	"cmp"
	"slices"
	"time"

	"earloop/internal/study"
)

// ReviewIntervals are the days until a word is asked again, by how many times
// in a row it was answered: a word saved today is asked tomorrow, then after
// 3, 7, 14 and 30 days. The answer after the last interval masters it.
var ReviewIntervals = []int{1, 3, 7, 14, 30}

// NextDue is the day the word is next asked, as a study.ReviewDay.
func (w Word) NextDue() int {
	if w.Due > 0 {
		return w.Due
	}
	return study.ReviewDay(time.Unix(w.Added, 0)) + ReviewIntervals[0]
}

// Ready reports whether the word is asked on day.
func (w Word) Ready(day int) bool { return !w.Mastered && day >= w.NextDue() }

// Answer records an answer on now. A right answer moves the word to the next
// interval, or masters it after the last; a wrong one, or giving up, brings it
// back from the start, tomorrow.
func (w *Word) Answer(now time.Time, correct bool) {
	day := study.ReviewDay(now)
	if !correct {
		w.Step, w.Due, w.Mastered = 0, day+ReviewIntervals[0], false
		return
	}
	w.Step++
	if w.Step >= len(ReviewIntervals) {
		w.Mastered = true
		return
	}
	w.Due = day + ReviewIntervals[w.Step]
}

// Answer records an answer for a saved word and reports whether it was saved.
func (b *Book) Answer(id string, now time.Time, correct bool) bool {
	w, ok := b.Words[id]
	if !ok {
		return false
	}
	w.Answer(now, correct)
	b.Words[id] = w
	return true
}

// Due lists the words asked on day, the longest waiting first.
func (b *Book) Due(day int) []Word {
	var due []Word
	for _, w := range b.Words {
		if w.Ready(day) {
			due = append(due, w)
		}
	}
	slices.SortFunc(due, func(left, right Word) int {
		return cmp.Or(cmp.Compare(left.NextDue(), right.NextDue()), cmp.Compare(left.Added, right.Added), cmp.Compare(left.ID, right.ID))
	})
	return due
}

// Progress counts the saved words by what they ask of the learner on a day.
type Progress struct {
	Due, Waiting, Mastered int
	// NextDay is the earliest day a waiting word is asked and NextCount how
	// many share it; both are zero with none waiting.
	NextDay, NextCount int
}

// Progress counts the book's words on day.
func (b *Book) Progress(day int) Progress {
	var p Progress
	for _, w := range b.Words {
		switch next := w.NextDue(); {
		case w.Mastered:
			p.Mastered++
		case next <= day:
			p.Due++
		default:
			p.Waiting++
			if p.NextDay == 0 || next < p.NextDay {
				p.NextDay, p.NextCount = next, 1
			} else if next == p.NextDay {
				p.NextCount++
			}
		}
	}
	return p
}
