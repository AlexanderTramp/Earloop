package study

import (
	"fmt"
	"strings"
	"unicode"
)

// Difficulty is how hard an episode is to listen to for the learner.
type Difficulty string

const (
	Easy    Difficulty = "easy"
	Fitting Difficulty = "fit"
	Hard    Difficulty = "hard"
)

// Label is the name shown to the learner.
func (d Difficulty) Label() string {
	switch d {
	case Easy:
		return "简单"
	case Fitting:
		return "合适"
	case Hard:
		return "难"
	}
	return ""
}

// Estimate is the difficulty worked out from an episode's transcript.
type Estimate struct {
	Level Difficulty
	// Score runs from 0 (easy) to 1 (hard); Level is cut from it.
	Score float64
	// WordsPerMinute is the words spoken per minute of caption time; it counts
	// the pauses inside a caption, so it reads lower than the real pace.
	WordsPerMinute float64
	// SentenceWords is the average number of words in a caption sentence.
	SentenceWords float64
	// RareShare is the share of words that are uncommon (0 to 1).
	RareShare float64
	// Reason is one line that says why, from the three numbers above.
	Reason string
}

// Transcripts shorter than this are too small to say anything about.
const (
	minEstimateSentences = 12
	minEstimateWords     = 100
)

// The weights and the ends of each scale were fitted by hand to 20 episodes
// that the learner (or the author) called easy, fitting or hard; 17 of them
// come out as called. It was fitted on those same episodes, so it is a rough
// guide and not a measurement: topic decides a lot and is not in a transcript,
// so the learner's own verdict always replaces the estimate. Each measure is
// turned into 0 to 1 between its two ends, then they are added up.
const (
	rareWeight, rareFrom, rareTo       = .2, .10, .16
	lengthWeight, lengthFrom, lengthTo = .3, 10, 15
	paceWeight, paceFrom, paceTo       = .5, 130, 190

	// A picture shows what is talked about, which makes the same words easier
	// to follow, so it takes this much off the score.
	pictureEase = .2

	easyBelow = .18
	hardFrom  = .62
)

// EstimateDifficulty reads the English transcript of an episode. picture says
// whether the episode has a video. isRare says whether a word is uncommon (not
// among the learner's everyday words); ok is false when the transcript is too
// short to judge.
func EstimateDifficulty(segments []Segment, picture bool, isRare func(word string) bool) (Estimate, bool) {
	var words, rare int
	var spoken float64
	for _, s := range segments {
		spoken += max(0, s.End-s.Start)
		for _, w := range wordsOf(s.Text) {
			words++
			if isRare(w) {
				rare++
			}
		}
	}
	if len(segments) < minEstimateSentences || words < minEstimateWords || spoken <= 0 {
		return Estimate{}, false
	}
	e := Estimate{
		WordsPerMinute: float64(words) / spoken * 60,
		SentenceWords:  float64(words) / float64(len(segments)),
		RareShare:      float64(rare) / float64(words),
	}
	e.Score = rareWeight*scale(e.RareShare, rareFrom, rareTo) +
		lengthWeight*scale(e.SentenceWords, lengthFrom, lengthTo) +
		paceWeight*scale(e.WordsPerMinute, paceFrom, paceTo)
	if picture {
		e.Score = max(0, e.Score-pictureEase)
	}
	switch {
	case e.Score >= hardFrom:
		e.Level = Hard
	case e.Score < easyBelow:
		e.Level = Easy
	default:
		e.Level = Fitting
	}
	e.Reason = e.reason()
	if picture {
		e.Reason = "有画面，" + e.Reason
	}
	return e, true
}

// scale maps v from the range [from, to] to [0, 1], clamped.
func scale(v, from, to float64) float64 {
	return min(1, max(0, (v-from)/(to-from)))
}

// reason names what stands out: the measures that are near the ends of their
// scales. A transcript with nothing standing out has plain numbers.
func (e Estimate) reason() string {
	var parts []string
	switch pace := scale(e.WordsPerMinute, paceFrom, paceTo); {
	case pace >= .7:
		parts = append(parts, "语速偏快")
	case pace == 0:
		parts = append(parts, "语速偏慢")
	}
	switch length := scale(e.SentenceWords, lengthFrom, lengthTo); {
	case length >= .7:
		parts = append(parts, "句子偏长")
	case length == 0:
		parts = append(parts, "句子偏短")
	}
	switch rare := scale(e.RareShare, rareFrom, rareTo); {
	case rare >= .7:
		parts = append(parts, "生僻词偏多")
	case rare == 0:
		parts = append(parts, "用词常见")
	}
	if len(parts) == 0 {
		parts = append(parts, "语速、句长和用词都适中")
	}
	return fmt.Sprintf("%s（约 %d 词/分，句均 %.0f 词，生僻词 %.0f%%）", strings.Join(parts, "，"), int(e.WordsPerMinute+.5), e.SentenceWords, e.RareShare*100)
}

// wordsOf splits text into its words: runs of letters that may hold an
// apostrophe or a hyphen inside. Numbers are not words.
func wordsOf(text string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	runes := []rune(strings.ReplaceAll(text, "’", "'"))
	for i, r := range runes {
		switch {
		case unicode.IsLetter(r):
			cur = append(cur, r)
		case (r == '\'' || r == '-') && len(cur) > 0 && i+1 < len(runes) && unicode.IsLetter(runes[i+1]):
			cur = append(cur, r)
		default:
			flush()
		}
	}
	flush()
	return words
}
