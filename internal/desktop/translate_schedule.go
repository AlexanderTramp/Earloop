package desktop

import (
	"sort"

	"earloop/internal/study"
	"earloop/internal/transcribe"
)

// translationFocus is where the learner is in an episode, as indexes into its
// sentences, read by the translation worker to decide what comes next. A field
// that is unknown is -1.
type translationFocus struct {
	current                   int
	roundFirst, roundLast     int
	visibleFirst, visibleLast int
}

// translationLine is a sentence waiting for its Chinese: its place in the
// episode, its ID and its English.
type translationLine struct {
	index int
	id    string
	text  string
}

const (
	// nearbyLines are the sentences after the current one that follow it
	// right after the round.
	nearbyLines = 10
	// urgentBatch is the size of a batch for what the learner is looking at,
	// small so that it comes back quickly.
	urgentBatch = 6
)

// priority ranks a sentence for translation, smaller first: the current
// sentence, then the current round, then the next sentences and what the
// list shows, then the rest from the learner onward before what lies behind
// them.
func (f translationFocus) priority(index int) (tier, rank int) {
	switch {
	case index == f.current:
		return 0, 0
	case f.roundFirst >= 0 && index >= f.roundFirst && index <= f.roundLast:
		return 1, index
	case f.current >= 0 && index > f.current && index <= f.current+nearbyLines,
		f.visibleFirst >= 0 && index >= f.visibleFirst && index <= f.visibleLast:
		return 2, index
	case f.current >= 0 && index > f.current:
		return 3, index - f.current
	case f.current >= 0:
		return 4, f.current - index
	}
	return 3, index
}

// nextTranslations picks the positions in lines of the next batch: it starts
// at the most urgent line that is not done, and takes the lines that follow
// it so that they are translated together, with the context of one another.
// A batch for the current sentence or round is kept small.
func nextTranslations(lines []translationLine, done []bool, f translationFocus, size int) []int {
	best, bestTier, bestRank := -1, 0, 0
	for p, line := range lines {
		if done[p] {
			continue
		}
		tier, rank := f.priority(line.index)
		if best < 0 || tier < bestTier || tier == bestTier && rank < bestRank {
			best, bestTier, bestRank = p, tier, rank
		}
	}
	if best < 0 {
		return nil
	}
	if bestTier <= 1 {
		size = min(size, urgentBatch)
	}
	batch := []int{best}
	for p := best + 1; p < len(lines) && len(batch) < size; p++ {
		if !done[p] {
			batch = append(batch, p)
		}
	}
	sort.Ints(batch)
	return batch
}

// translationLines lists the sentences of an episode that need Chinese, or,
// with all set, every sentence that has English to translate again.
func translationLines(ep study.Episode, all bool) []translationLine {
	var lines []translationLine
	for i, s := range ep.Segments {
		if all && s.Text != "" && needsTranslationAgain(s) || !all && needsTranslation(s) {
			lines = append(lines, translationLine{index: i, id: s.ID, text: s.Text})
		}
	}
	return lines
}

// needsTranslationAgain reports whether a sentence is English, translated
// before or not, for a request to translate it again.
func needsTranslationAgain(s study.Segment) bool {
	return s.Text != "" && !transcribe.HasHan(s.Text)
}

// uniqueTexts lists the different lines of a batch in order, with, for each
// line, where its text is in the list, so that a repeated sentence is asked
// once.
func uniqueTexts(lines []translationLine, positions []int) (texts []string, at []int) {
	seen := map[string]int{}
	for _, p := range positions {
		text := lines[p].text
		i, ok := seen[text]
		if !ok {
			i = len(texts)
			seen[text] = i
			texts = append(texts, text)
		}
		at = append(at, i)
	}
	return texts, at
}
