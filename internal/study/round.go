package study

import "fmt"

// Round is a short run of consecutive sentences practised in one sitting, with
// a stop at the end. It belongs to a session: leaving the page keeps its place,
// and the sentences it covers are those of the practice units that follow Start.
type Round struct {
	// Start is the ID of the first subtitle block of the round's first
	// sentence; the sentences are found again from it whatever the mode.
	Start string `json:"start"`
	// Size is how many sentences the round holds.
	Size int `json:"size"`
	// Done is set once the learner has gone through the last sentence.
	Done bool `json:"done,omitempty"`
	// Independent and Assisted hold the sentences whose first dictation answer
	// was right without looking at the original, and those whose was not.
	Independent map[string]bool `json:"independent,omitempty"`
	Assisted    map[string]bool `json:"assisted,omitempty"`
	// Looked holds the sentences whose original was shown at some point of
	// the round, even if it was hidden again before the answer was checked.
	Looked map[string]bool `json:"looked,omitempty"`
	// Heard holds the sentences whose audio was played through to its end.
	Heard map[string]bool `json:"heard,omitempty"`
	// Added holds the sentences put into review during the round.
	Added map[string]bool `json:"added,omitempty"`
}

// RoundSizes are the lengths a round may have.
var RoundSizes = []int{5, 10}

// DefaultRoundSize is the length of a round when the learner has not chosen.
const DefaultRoundSize = 10

// RoundSizeOf returns size if it is an offered length, else the default.
func RoundSizeOf(size int) int {
	for _, s := range RoundSizes {
		if s == size {
			return size
		}
	}
	return DefaultRoundSize
}

// RoundSummary is what a round came to.
type RoundSummary struct {
	// Answered is how many sentences were checked, Independent how many of
	// them were right at the first try without the original, Heard how many
	// were played through, and Added how many went into review.
	Answered, Independent, Heard, Added int
}

// Note records how the first answer to a sentence went; later answers to the
// same sentence change nothing. An answer is independent only if the original
// was not shown at any time before it, whether or not it is shown now.
func (r *Round) Note(sentenceID string, independent bool) {
	if r.Independent[sentenceID] || r.Assisted[sentenceID] {
		return
	}
	if independent && !r.Looked[sentenceID] {
		r.Independent = setOf(r.Independent, sentenceID)
	} else {
		r.Assisted = setOf(r.Assisted, sentenceID)
	}
}

// NoteLooked records that the original of a sentence was shown.
func (r *Round) NoteLooked(sentenceID string) {
	r.Looked = setOf(r.Looked, sentenceID)
}

// NoteHeard records that a sentence was played through.
func (r *Round) NoteHeard(sentenceID string) {
	r.Heard = setOf(r.Heard, sentenceID)
}

// NoteAdded records that a sentence went into review, or came out of it.
func (r *Round) NoteAdded(sentenceID string, added bool) {
	if added {
		r.Added = setOf(r.Added, sentenceID)
		return
	}
	delete(r.Added, sentenceID)
}

// Summary counts the round's results.
func (r *Round) Summary() RoundSummary {
	return RoundSummary{
		Answered:    len(r.Independent) + len(r.Assisted),
		Independent: len(r.Independent),
		Heard:       len(r.Heard),
		Added:       len(r.Added),
	}
}

func setOf(set map[string]bool, id string) map[string]bool {
	if set == nil {
		set = map[string]bool{}
	}
	set[id] = true
	return set
}

// RoundSpan returns the first and last practice unit of a round of size
// sentences that begins at unit start, cut short at the end of the episode.
func RoundSpan(units []PracticeUnit, start, size int) (first, last int, ok bool) {
	if start < 0 || start >= len(units) || size <= 0 {
		return 0, 0, false
	}
	last = min(start+size, len(units)) - 1
	// A round stops where sentences are missing, which it must not run past.
	for i := start; i < last; i++ {
		if units[i].GapAfter {
			return start, i, true
		}
	}
	return start, last, true
}

// Text says what the round came to in one line: the sentences answered right
// without the original when dictation was used, or else the sentences played
// through, out of the size of the round, then those put into review.
func (s RoundSummary) Text(size int) string {
	var text string
	switch {
	case s.Answered > 0:
		text = fmt.Sprintf("%d 句独立写对", s.Independent)
	case s.Heard >= size:
		text = fmt.Sprintf("听完 %d 句", size)
	case s.Heard > 0:
		text = fmt.Sprintf("听了 %d / %d 句", s.Heard, size)
	default:
		text = "已到本轮最后一句"
	}
	if s.Added > 0 {
		text += fmt.Sprintf("，%d 句已加入复习", s.Added)
	}
	return text
}
