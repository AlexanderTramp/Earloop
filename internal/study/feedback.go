package study

// WordState is how one word of a sentence went in a graded answer.
type WordState int

const (
	// WordRight was written right, and was not missed last time.
	WordRight WordState = iota
	// WordMissed was left out or written as another word.
	WordMissed
	// WordRecovered was missed in the earlier answer and is right now.
	WordRecovered
)

// expectedWords lists the words of the original sentence in order, as the
// grade saw them: the extra words the learner typed belong to no position.
func expectedWords(g Grade) []WordChange {
	var words []WordChange
	for _, change := range g.Changes {
		if change.Kind != "extra" {
			words = append(words, change)
		}
	}
	return words
}

// WordStates says, for every word of the original sentence in order, how the
// answer went. before is the earlier answer to the same sentence, or nil: a
// word it missed that the answer has right is recovered. Words are matched by
// position, so a word that occurs twice is told apart. A limited grade, or an
// earlier answer to a different sentence, tells nothing about recovery.
func WordStates(after Grade, before *Grade) []WordState {
	if after.Limited {
		return nil
	}
	now := expectedWords(after)
	states := make([]WordState, len(now))
	var earlier []WordChange
	if before != nil && !before.Limited {
		earlier = expectedWords(*before)
		if len(earlier) != len(now) {
			earlier = nil
		}
		for i := range earlier {
			if earlier[i].Text != now[i].Text {
				earlier = nil
				break
			}
		}
	}
	for i, word := range now {
		switch {
		case word.Kind == "missing":
			states[i] = WordMissed
		case earlier != nil && earlier[i].Kind == "missing":
			states[i] = WordRecovered
		}
	}
	return states
}

// ExtraWords lists the words the answer has that the sentence does not, in the
// order they were typed.
func ExtraWords(g Grade) []string {
	var extra []string
	for _, change := range g.Changes {
		if change.Kind == "extra" {
			extra = append(extra, change.Text)
		}
	}
	return extra
}
