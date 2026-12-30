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

// Pause records a noticeable gap between two spoken words.
type Pause struct {
	AfterWord string  `json:"afterWord"`
	Before    string  `json:"before"`
	Duration  float64 `json:"duration"`
	AtPunct   bool    `json:"atPunct,omitempty"`
}

// SpeechTiming summarises pace and pauses of a shadowing recording, both for
// scoring fluency and for giving concrete rhythm feedback to the AI coach.
type SpeechTiming struct {
	OriginalSeconds float64 `json:"originalSeconds,omitempty"`
	SpokenSeconds   float64 `json:"spokenSeconds,omitempty"`
	PaceRatio       float64 `json:"paceRatio,omitempty"`
	Pauses          []Pause `json:"pauses,omitempty"`
}

// PhoneScore is one aligned phoneme inside a word with its 0–100 GOP score.
type PhoneScore struct {
	Phone   string `json:"phone"`
	Score   int    `json:"score"`
	HeardAs string `json:"heardAs,omitempty"`
}

// WordPronounce is the phoneme-level pronunciation diagnosis of one word.
type WordPronounce struct {
	Word   string       `json:"word"`
	Score  int          `json:"score"`
	Phones []PhoneScore `json:"phones,omitempty"`
}

// ProsodyPoint is one DTW-aligned pitch comparison point along [0, 1].
type ProsodyPoint struct {
	T            float32 `json:"t"`
	OriginalSemi float32 `json:"orig"`
	UserSemi     float32 `json:"user"`
	BreakBefore  bool    `json:"break,omitempty"`
}

// StressDiff records a word whose prominence differed between original and user.
type StressDiff struct {
	Word      string `json:"word"`
	Direction string `json:"direction"` // "missed" or "over"
}

// LinkingDiff records a connected-speech pair that the original linked while
// the learner broke apart.
type LinkingDiff struct {
	Pair      string `json:"pair"`
	Rule      string `json:"rule"` // "cv" or "same"
	OrigGapMS int    `json:"origGapMs"`
	UserGapMS int    `json:"userGapMs"`
}

// SpeechCompare summarises original-vs-user pitch, stress, and linking comparison.
type SpeechCompare struct {
	IntonationScore int            `json:"intonationScore,omitempty"`
	Contour         []ProsodyPoint `json:"-"`
	StressDiffs     []StressDiff   `json:"stressDiffs,omitempty"`
	LinkingDiffs    []LinkingDiff  `json:"linkingDiffs,omitempty"`
	PitchNote       string         `json:"pitchNote,omitempty"`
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
	// were said at all, rightly or wrongly. Fluency reflects speaking pace and
	// hesitation pauses. All are 0-100.
	Accuracy, Completeness, Fluency int
	// Timing summarises pace ratio and pauses measured from word timestamps.
	Timing SpeechTiming
	// Phonemes holds per-word phoneme GOP diagnostics when local ONNX phoneme
	// scoring ran on the recording.
	Phonemes []WordPronounce
	// GOPUsed reports whether local ONNX phoneme scoring contributed to Accuracy.
	GOPUsed bool
	// Compare holds original-vs-user intonation, stress and linking comparison.
	Compare *SpeechCompare
}

// Clear is how many words were said as written.
func (s Speech) Clear() int { return s.Grade.Correct }

const (
	// midClausePause is a hesitation gap between words without punctuation.
	midClausePause = 0.75
	// punctPause is a pause after sentence/clause punctuation before it counts
	// as a hesitation.
	punctPause = 1.15
)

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
	sp.Fluency, sp.Timing = fluency(heard, grade.Expected, sp.Completeness, original)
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

// endsWithPunct reports whether a spoken token ends with a clause or sentence
// boundary mark where a brief breath pause is natural.
func endsWithPunct(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return false
	}
	return strings.ContainsAny(t[len(t)-1:], ",.;:?!—")
}

// effectiveSpan estimates the active speaking duration from word timestamps,
// trimming leading/trailing silence that word-level ASR often folds into the
// first or last token.
func effectiveSpan(heard []TimedWord) float64 {
	if len(heard) == 0 {
		return 0
	}
	start := heard[0].Start
	end := heard[len(heard)-1].End
	if len(heard) >= 2 {
		if firstDur := heard[0].End - heard[0].Start; firstDur > 0.9 && len(words(heard[0].Text)) <= 1 {
			start = heard[0].End - 0.7
		}
		last := heard[len(heard)-1]
		if lastDur := last.End - last.Start; lastDur > 1.0 && len(words(last.Text)) <= 1 {
			end = last.Start + 0.8
		}
	}
	if end <= start {
		return heard[len(heard)-1].End - heard[0].Start
	}
	return end - start
}

// paceScore maps the ratio of (learner sec/word) to (original sec/word) onto
// 0–100. Ratios inside [0.85, 1.25] stay in 95–100; slower or faster delivery
// decays smoothly instead of dropping to zero at 2x.
func paceScore(ratio float64) float64 {
	if ratio <= 0 {
		return 100
	}
	dev := math.Abs(math.Log(ratio))
	const plateau = 0.22314355 // ln(1.25)
	if dev <= plateau {
		return 100 - 5*(dev/plateau)
	}
	// Smooth decay past the plateau: 1.5x -> ~83, 2.0x -> ~64, 3.0x -> ~36, 4.0x -> ~17.
	excess := dev - plateau
	return math.Max(0, 95*math.Exp(-0.85*excess))
}

// fluency scores the pace and the pauses of a recording and returns timing
// details for feedback.
func fluency(heard []TimedWord, expected, completeness int, original float64) (int, SpeechTiming) {
	spoken := 0
	for _, h := range heard {
		spoken += len(words(h.Text))
	}
	timing := SpeechTiming{OriginalSeconds: original}
	if spoken == 0 {
		return 0, timing
	}
	span := effectiveSpan(heard)
	timing.SpokenSeconds = math.Round(span*100) / 100
	score := 100.0
	if original > 0 && expected > 0 && span > 0 {
		ratio := (span / float64(spoken)) / (original / float64(expected))
		timing.PaceRatio = math.Round(ratio*100) / 100
		score = paceScore(ratio)
	}
	for i := 1; i < len(heard); i++ {
		gap := heard[i].Start - heard[i-1].End
		if gap <= 0 {
			continue
		}
		atPunct := endsWithPunct(heard[i-1].Text)
		threshold := midClausePause
		if atPunct {
			threshold = punctPause
		}
		if gap > threshold {
			timing.Pauses = append(timing.Pauses, Pause{
				AfterWord: strings.TrimSpace(heard[i-1].Text),
				Before:    strings.TrimSpace(heard[i].Text),
				Duration:  math.Round(gap*100) / 100,
				AtPunct:   atPunct,
			})
			over := gap - threshold
			if atPunct {
				score -= math.Min(12, over*10)
			} else {
				score -= math.Min(18, over*14)
			}
		}
	}
	if completeness > 0 && completeness < 70 {
		score *= 0.4 + 0.6*float64(completeness)/100
	}
	return int(math.Round(math.Max(0, math.Min(100, score)))), timing
}
