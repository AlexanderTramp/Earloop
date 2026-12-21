package study

import (
	"math"
	"strings"
)

// PracticeUnit is a derived prompt and its inclusive indices in Episode.Segments.
// SourceCues retains original caption metadata, including nested import groups.
type PracticeUnit struct {
	Segment Segment
	First   int
	Last    int
	// GapAfter says that sentences are still missing after this one, so it is
	// the last of its part, not of the episode.
	GapAfter bool
}

// PracticeUnits joins adjacent English captions up to a sentence boundary. A
// trustworthy ending allows a long dependent sentence to stay whole; without
// punctuation the conservative duration/word budget prevents a run-on prompt.
// Speaker changes, overlapping audio, rolling captions and pauses always win.
// Neither the source transcript nor its identities are changed.
func PracticeUnits(source []Segment) []PracticeUnit {
	units := make([]PracticeUnit, 0, len(source))
	english := false
	for _, segment := range source {
		if subtitleEnglish(segment.Text) {
			english = true
			break
		}
	}
	previousEnd := math.Inf(-1)
	ending := -1
	for first := 0; first < len(source); {
		last := first
		words := subtitleWordCount(source[first].Text)
		// Look ahead once within this unbroken speech run. Punctuation is
		// evidence, not a requirement to truncate after an arbitrary cue count.
		if first > ending {
			ending = first
			dependent := practiceDependent(source[first].Text)
			for ending+1 < len(source) && source[first].Start >= previousEnd &&
				practiceAdjacent(source, ending) && practiceTextContinues(source[ending], source[ending+1], dependent, english) {
				if strings.HasSuffix(strings.TrimSpace(source[ending].Text), ",") && practiceFiniteClause(source[ending+1].Text) {
					dependent = false
				}
				ending++
			}
		}
		reliable := practiceSentenceEnd(source[ending].Text, "")
		for last < ending {
			next := source[last+1]
			count := subtitleWordCount(next.Text)
			if !reliable && (next.End-source[first].Start > defaultMaxUnitSeconds || words+count > defaultMaxUnitWords) {
				break
			}
			words += count
			last++
		}
		units = append(units, practiceUnit(source, first, last))
		for _, s := range source[first : last+1] {
			previousEnd = max(previousEnd, s.End)
		}
		first = last + 1
	}
	return units
}

func practiceAdjacent(source []Segment, i int) bool {
	a, b := source[i], source[i+1]
	gap := b.Start - a.End
	return a.End > a.Start && b.End > b.Start &&
		!math.IsNaN(a.Start) && !math.IsNaN(a.End) && !math.IsNaN(b.Start) && !math.IsNaN(b.End) &&
		!math.IsInf(a.Start, 0) && !math.IsInf(a.End, 0) && !math.IsInf(b.Start, 0) && !math.IsInf(b.End, 0) &&
		gap >= 0 && gap <= defaultTightGapSeconds &&
		(i+2 >= len(source) || source[i+2].Start >= b.End) &&
		a.Speaker == b.Speaker && !strings.ContainsAny(a.Speaker, "\r\n")
}

func practiceTextContinues(left, right Segment, dependent, english bool) bool {
	a, b := strings.TrimSpace(left.Text), strings.TrimSpace(right.Text)
	if a == "" || b == "" || subtitleHasDialogue(a) || subtitleHasDialogue(b) ||
		strings.Contains(a, "…") || strings.Contains(b, "…") || strings.Contains(a, "..") || strings.Contains(b, "..") ||
		!subtitleLatin(a) || !subtitleLatin(b) || (!english && !subtitleEnglish(a) && !subtitleEnglish(b)) || subtitleRolling(a, b) ||
		practiceSentenceEnd(a, b) || practiceReply(a) {
		return false
	}
	// Do not turn adjacent independent replies into one exercise merely
	// because an ASR omitted punctuation. Preserve the old lexical safeguards.
	if practiceFiniteClause(b) {
		return strings.HasSuffix(a, ",") && dependent ||
			subtitleOneOf(strings.Trim(subtitleLastWord(a), `"'“”‘’(),`), "that", "whether", "because", "although", "if", "when", "while", "unless")
	}
	if strings.ContainsAny(a[len(a)-1:], ";:") {
		return false
	}
	return true
}

func practiceFiniteClause(text string) bool {
	return hasFiniteClause(text, true)
}

func practiceDependent(text string) bool {
	return isDependentOpener(text)
}

func practiceReply(text string) bool {
	return isShortReply(text)
}

func practiceSentenceEnd(text, next string) bool {
	return isSentenceEnd(text, sentenceEndOptions{ellipsisEnds: true, next: next})
}

func practiceUnit(source []Segment, first, last int) PracticeUnit {
	unit := PracticeUnit{First: first, Last: last, Segment: source[first]}
	if last == first {
		return unit
	}
	unit.Segment = mergeSubtitleCues(source[first : last+1])
	// The prefix is part of the persisted identity of drafts and attempts for
	// merged sentences; keep it so earlier records stay attached.
	unit.Segment.ID = "focus-v1-" + unit.Segment.ID
	// A partly translated source is not a translation of the complete prompt.
	// Keep the available translations in SourceCues until every block is ready.
	for _, segment := range source[first : last+1] {
		if strings.TrimSpace(segment.Translation) == "" {
			unit.Segment.Translation = ""
			break
		}
	}
	return unit
}

// PracticeTailReady keeps a still-arriving ASR sentence out of the practice
// until it has an ending. The raw tail remains available for browsing.
func PracticeTailReady(unit PracticeUnit) bool {
	return practiceSentenceEnd(unit.Segment.Text, "") || practiceReply(unit.Segment.Text)
}
