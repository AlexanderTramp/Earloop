package study

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// PracticeSpan freezes a focus sentence against persisted transcript IDs. It
// never replaces those IDs or the source cues used by ordinary browsing.
type PracticeSpan struct {
	StartID string `json:"startId"`
	EndID   string `json:"endId"`
}

// PracticeUnit is a derived prompt and its inclusive indices in Episode.Segments.
// SourceCues retains original caption metadata, including nested import groups.
type PracticeUnit struct {
	Segment Segment
	First   int
	Last    int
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
			if !reliable && (next.End-source[first].Start > 12 || words+count > 40) {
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
		gap >= 0 && gap <= 0.45 &&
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

// Recognize an overt finite predicate after a short noun subject as well as a
// pronoun. A relative/object clause inside that noun phrase is not an independent
// reply, so relative markers and intervening pronouns stop this narrow scan.
func practiceFiniteClause(text string) bool {
	if subtitleFiniteClause(text) {
		return true
	}
	n := 0
	for word := range strings.FieldsSeq(text) {
		word = strings.Trim(word, `"'“”‘’(),.!?;:`)
		if n == 0 {
			if !subtitleOneOf(word, "the", "a", "an", "this", "that", "these", "those", "my", "your", "our", "their", "his", "her") {
				return false
			}
		} else {
			if subtitleOneOf(word, "I", "you", "he", "she", "it", "we", "they", "who", "whom", "which", "that", "whose") {
				return false
			}
			if subtitleOneOf(word, "am", "is", "are", "was", "were", "has", "have", "had", "can", "could", "will", "would", "should", "may", "might", "must",
				"starts", "started", "begins", "began", "ends", "ended", "came", "went", "happens", "happened") {
				return true
			}
		}
		n++
		if n == 5 {
			break
		}
	}
	return false
}

func practiceDependent(text string) bool {
	return subtitleOneOf(subtitleFirstWord(text), "if", "when", "although", "because", "while", "unless", "until", "before", "after", "since", "whether", "once")
}

func practiceReply(text string) bool {
	words := strings.Fields(strings.Trim(text, `"'“”‘’(),.!?`))
	if len(words) == 1 {
		return subtitleOneOf(words[0], "yes", "no", "yeah", "yep", "nope", "okay", "ok", "sure", "thanks", "hello", "hi", "bye", "goodbye", "sorry", "right", "exactly", "absolutely", "certainly", "indeed")
	}
	if len(words) == 2 {
		return strings.EqualFold(words[0], "thank") && strings.EqualFold(words[1], "you") ||
			strings.EqualFold(words[0], "of") && strings.EqualFold(words[1], "course") ||
			subtitleOneOf(words[0], "I", "you", "he", "she", "it", "we", "they") &&
				subtitleOneOf(words[1], "can", "could", "will", "would", "should", "may", "might", "must", "cannot", "can't", "won't", "wouldn't", "couldn't")
	}
	return false
}

// A period in a title, initialism or decimal is not automatically an ending.
// Ambiguous abbreviations only continue into a lowercase/numeric continuation;
// independent finite clause is handled separately by practiceTextContinues.
func practiceSentenceEnd(text, next string) bool {
	text = strings.TrimRight(strings.TrimSpace(text), `"'”’)]}`)
	if text == "" {
		return false
	}
	if strings.HasSuffix(text, "…") || strings.HasSuffix(text, "..") || strings.HasSuffix(text, "!") || strings.HasSuffix(text, "?") || strings.HasSuffix(text, "。") || strings.HasSuffix(text, "！") || strings.HasSuffix(text, "？") {
		return true
	}
	if !strings.HasSuffix(text, ".") {
		return false
	}
	last := subtitleLastWord(text)
	if subtitleOneOf(last, "Mr.", "Mrs.", "Ms.", "Dr.", "Prof.", "St.", "Sr.", "Jr.") {
		return false
	}
	abbreviation := subtitleOneOf(last, "e.g.", "i.e.", "etc.", "vs.", "approx.", "a.m.", "p.m.")
	initialism := true
	for i, r := range last {
		if i%2 == 0 && !unicode.IsUpper(r) || i%2 == 1 && r != '.' {
			initialism = false
			break
		}
	}
	if abbreviation || initialism {
		r, _ := utf8.DecodeRuneInString(strings.TrimLeft(next, `"'“‘(`))
		return next == "" || !unicode.IsLower(r) && !unicode.IsDigit(r) &&
			!(initialism && subtitleWordCount(text) <= 3)
	}
	return true
}

func practiceUnit(source []Segment, first, last int) PracticeUnit {
	unit := PracticeUnit{First: first, Last: last, Segment: source[first]}
	if last == first {
		return unit
	}
	unit.Segment = mergeSubtitleCues(source[first : last+1])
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

// ResolvePracticeSpans reconstructs frozen focus prompts after reopening. Invalid
// or nonconsecutive references are rejected together, never partially applied.
func ResolvePracticeSpans(source []Segment, spans []PracticeSpan) ([]PracticeUnit, bool) {
	if len(spans) == 0 {
		return nil, false
	}
	indices := make(map[string]int, len(source))
	for i, s := range source {
		indices[s.ID] = i
	}
	units := make([]PracticeUnit, 0, len(spans))
	previous := -1
	for _, span := range spans {
		first, ok := indices[span.StartID]
		last, endOK := indices[span.EndID]
		if !ok || !endOK || first > last || previous >= 0 && first != previous+1 {
			return nil, false
		}
		units = append(units, practiceUnit(source, first, last))
		previous = last
	}
	return units, true
}

// PracticeTailReady keeps a still-arriving ASR sentence out of newly selected
// ranges until it has an ending. The raw tail remains available for browsing.
func PracticeTailReady(unit PracticeUnit) bool {
	return practiceSentenceEnd(unit.Segment.Text, "") || practiceReply(unit.Segment.Text)
}
