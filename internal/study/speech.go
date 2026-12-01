package study

import (
	"math"
	"strings"
)

// Word states of a spoken sentence.
const (
	WordCorrect = "correct" // said as written
	WordWrong   = "wrong"   // another word was said in its place
	WordMissing = "missing" // not said at all
	WordPlain   = "plain"   // has no word in it, such as a dash
)

// WordMark is one word of the sentence, as written, and how it was said.
type WordMark struct {
	Text  string `json:"text"`
	State string `json:"state"`
}

// TimedWord is something the recogniser heard and when. It may be a word or a
// phrase.
type TimedWord struct {
	Text       string
	Start, End float64
}

// Speech is how well a recording of a sentence matched it.
type Speech struct {
	Grade Grade
	// Marks has every word of the sentence, in order, as written.
	Marks []WordMark
	// Extra are the words said that the sentence does not have.
	Extra []string
	// Accuracy is how closely the words said match the sentence; extra words
	// count against it. Completeness is the share of the sentence's words that
	// were said at all, rightly or wrongly. Fluency is how close the pace was to
	// the original's, less a tenth for each long pause. All are 0-100.
	Accuracy, Completeness, Fluency int
}

// Clear is how many words were said as written.
func (s Speech) Clear() int { return s.Grade.Correct }

// pauseSeconds is the silence between two words that counts as a pause.
const pauseSeconds = 0.7

// GradeSpeech compares what was heard in a recording with the sentence it was
// meant to be. original is how long the sentence lasts in the media, which the
// pace is judged against; 0 leaves the pace out.
func GradeSpeech(expected string, heard []TimedWord, original float64) Speech {
	var said []string
	for _, h := range heard {
		said = append(said, h.Text)
	}
	grade := GradeDictation(expected, strings.Join(said, " "))
	marks, extra, missing := markWords(expected, grade)
	sp := Speech{Grade: grade, Marks: marks, Extra: extra, Accuracy: grade.Accuracy}
	if grade.Expected > 0 {
		sp.Completeness = 100 * (grade.Expected - missing) / grade.Expected
	}
	sp.Fluency = fluency(heard, grade.Expected, original)
	return sp
}

// markWords says how each word of the sentence was said, from the alignment in
// grade. missing counts the words that were left out, as against replaced.
func markWords(expected string, grade Grade) (marks []WordMark, extra []string, missing int) {
	tokens := strings.Fields(expected)
	type tally struct{ total, correct, wrong, missing int }
	tallies := make([]tally, len(tokens))
	var owner []int
	for i, token := range tokens {
		n := len(words(token))
		tallies[i].total = n
		for range n {
			owner = append(owner, i)
		}
	}
	next := 0
	changes := grade.Changes
	for k := 0; k < len(changes); k++ {
		switch changes[k].Kind {
		case "correct":
			tallies[owner[next]].correct++
			next++
		case "missing":
			// A replaced word is a missing one followed by the extra one.
			if k+1 < len(changes) && changes[k+1].Kind == "extra" {
				tallies[owner[next]].wrong++
				k++
			} else {
				tallies[owner[next]].missing++
				missing++
			}
			next++
		case "extra":
			extra = append(extra, changes[k].Text)
		}
	}
	for i, token := range tokens {
		t := tallies[i]
		state := WordWrong
		switch {
		case t.total == 0:
			state = WordPlain
		case t.correct == t.total:
			state = WordCorrect
		case t.missing == t.total:
			state = WordMissing
		}
		marks = append(marks, WordMark{Text: token, State: state})
	}
	return marks, extra, missing
}

// fluency scores the pace and the pauses of a recording.
func fluency(heard []TimedWord, expected int, original float64) int {
	spoken := 0
	for _, h := range heard {
		spoken += len(words(h.Text))
	}
	if spoken == 0 {
		return 0
	}
	score := 100.0
	if original > 0 && expected > 0 {
		span := heard[len(heard)-1].End - heard[0].Start
		if span > 0 {
			ratio := (span / float64(spoken)) / (original / float64(expected))
			// Twice as slow or twice as fast is the worst there is.
			score = 100 * (1 - math.Min(1, math.Abs(math.Log(ratio))/math.Ln2))
		}
	}
	for i := 1; i < len(heard); i++ {
		if heard[i].Start-heard[i-1].End > pauseSeconds {
			score -= 10
		}
	}
	return int(math.Round(math.Max(0, score)))
}
