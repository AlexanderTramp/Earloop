package study

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"html"
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var subtitleVoiceTag = regexp.MustCompile(`<v(?:\.[^ >]+)*[ \t]+([^>]+)>`)
var subtitleDialogue = regexp.MustCompile(`(^|\s)[-–—][ \t]+`)
var subtitleLeadingDash = regexp.MustCompile(`^[-–—][ \t]+`)
var subtitleLabel = regexp.MustCompile(`^([A-Z][A-Za-z]{1,24}(?: [A-Z][a-z]{1,24})?):[ \t]+([A-Z])`)

// subtitleVoice runs before markup is stripped. A newline separates multiple
// distinct voices, so an ambiguous multi-speaker cue remains a hard boundary
// even when its Segment is persisted as JSON.
func subtitleVoice(lines []string) string {
	var speaker string
	for _, line := range lines {
		for _, match := range subtitleVoiceTag.FindAllStringSubmatch(line, -1) {
			name := strings.TrimSpace(html.UnescapeString(match[1]))
			if name == "" {
				continue
			}
			if speaker == "" {
				speaker = name
			} else if speaker != name {
				return speaker + "\n" + name
			}
		}
	}
	return speaker
}

// GroupSubtitles joins only short, adjacent English cues with positive evidence
// of a grammatical continuation. Ambiguity keeps the original boundary. It
// neither edits its input nor deduplicates rolling captions; a no-merge result
// shares the input slice. Only merged segments carry lossless source cues.
func GroupSubtitles(segments []Segment) []Segment {
	var grouped []Segment
	var previousEnd float64
	for i := 0; i < len(segments); {
		end := i + 1
		words := subtitleWordCount(segments[i].Text)
		for end < len(segments) && end-i < 4 && segments[i].Start >= previousEnd {
			nextWords := subtitleWordCount(segments[end].Text)
			if words+nextWords > 40 || segments[end].End-segments[i].Start > 12 ||
				(end+1 < len(segments) && segments[end+1].Start < segments[end].End) ||
				!subtitleContinuation(segments[end-1], segments[end]) {
				break
			}
			words += nextWords
			end++
		}
		if end > i+1 {
			if grouped == nil {
				grouped = make([]Segment, 0, len(segments))
				grouped = append(grouped, segments[:i]...)
			}
			grouped = append(grouped, mergeSubtitleCues(segments[i:end]))
		} else if grouped != nil {
			grouped = append(grouped, segments[i])
		}
		for _, segment := range segments[i:end] {
			previousEnd = max(previousEnd, segment.End)
		}
		i = end
	}
	if grouped == nil {
		return segments
	}
	return grouped
}

const (
	// maxUnitWords and maxUnitSeconds bound one merged unit; maxSentenceCues
	// bounds how many cues are examined as one sentence.
	maxUnitWords    = 40
	maxUnitSeconds  = 12
	maxSentenceCues = 12
)

// GroupSentences joins the cues of a carefully punctuated caption file, such
// as the BBC's, back into sentences: a cue that stops short of sentence-final
// punctuation belongs with the next one. A sentence too long for one unit is
// cut at the cue boundary that balances its parts, preferably after a comma.
// Where punctuation is missing and the next cue starts a capitalised clause,
// the original boundary stays. Like GroupSubtitles it never edits its input,
// and a no-merge result shares the input slice.
func GroupSentences(segments []Segment) []Segment {
	grouped := make([]Segment, 0, len(segments))
	var previousEnd float64
	merged := false
	for i := 0; i < len(segments); {
		end := i + 1
		for end < len(segments) && end-i < maxSentenceCues && segments[i].Start >= previousEnd &&
			!(end+1 < len(segments) && segments[end+1].Start < segments[end].End) &&
			sentenceContinuation(segments[end-1], segments[end]) {
			end++
		}
		for _, part := range splitSentence(segments[i:end]) {
			if len(part) == 1 {
				grouped = append(grouped, part[0])
				continue
			}
			grouped = append(grouped, mergeSubtitleCues(part))
			merged = true
		}
		for _, segment := range segments[i:end] {
			previousEnd = max(previousEnd, segment.End)
		}
		i = end
	}
	if !merged {
		return segments
	}
	return grouped
}

// splitSentence divides the cues of one sentence into runs that each fit a
// unit. It cuts where the two sides hold about the same number of words, with
// a preference for a cut right after a comma.
func splitSentence(cues []Segment) [][]Segment {
	words := 0
	for _, cue := range cues {
		words += subtitleWordCount(cue.Text)
	}
	if len(cues) < 2 || words <= maxUnitWords && cues[len(cues)-1].End-cues[0].Start <= maxUnitSeconds {
		return [][]Segment{cues}
	}
	best, bestCost, left := 1, 2.0, 0
	for cut := 1; cut < len(cues); cut++ {
		left += subtitleWordCount(cues[cut-1].Text)
		cost := math.Abs(float64(2*left-words)) / float64(words)
		if strings.HasSuffix(strings.TrimSpace(cues[cut-1].Text), ",") {
			cost -= 0.25
		}
		if cost < bestCost {
			best, bestCost = cut, cost
		}
	}
	return append(splitSentence(cues[:best]), splitSentence(cues[best:])...)
}

// sentenceGapSeconds is the longest silence inside a sentence that captions
// are allowed to cut across.
const sentenceGapSeconds = 1.0

func sentenceContinuation(left, right Segment) bool {
	if len(left.SourceCues) != 0 || len(right.SourceCues) != 0 ||
		right.Start < left.End || right.Start-left.End > sentenceGapSeconds ||
		left.Speaker != right.Speaker || strings.ContainsAny(left.Speaker, "\r\n") ||
		(left.Translation == "") != (right.Translation == "") {
		return false
	}
	a, b := strings.TrimSpace(left.Text), strings.TrimSpace(right.Text)
	// A dash inside a cue is an aside, which captions of prose use freely; only
	// one that opens a cue, or a speaker label, marks a change of voice.
	if a == "" || b == "" || subtitleLeadingDash.MatchString(a) || subtitleLeadingDash.MatchString(b) ||
		subtitleLabel.MatchString(a) || subtitleLabel.MatchString(b) ||
		!subtitleEnglish(a) || !subtitleLatin(b) || subtitleRolling(a, b) {
		return false
	}
	r, _ := utf8.DecodeRuneInString(b)
	switch {
	case strings.HasSuffix(a, "...") || strings.HasSuffix(a, "…"):
		// A trailing-off cue goes on only when the next one clearly does.
		return unicode.IsLower(r)
	case subtitleOneOf(subtitleLastWord(a), "Mr.", "Mrs.", "Ms.", "Dr.", "Prof.", "St."):
		return true
	case strings.ContainsAny(a[len(a)-1:], ".!?;:。！？"):
		return false
	case strings.HasSuffix(a, ","):
		return true
	}
	// Without any closing mark, a capitalised word may open a new speaker's
	// turn.
	return !unicode.IsUpper(r) || subtitleFirstWord(b) == "I" || strings.HasPrefix(b, "I'")
}

func subtitleContinuation(left, right Segment) bool {
	if len(left.SourceCues) != 0 || len(right.SourceCues) != 0 ||
		right.Start < left.End || right.Start-left.End > 0.45 ||
		left.Speaker != right.Speaker || strings.ContainsAny(left.Speaker, "\r\n") ||
		(left.Translation == "") != (right.Translation == "") {
		return false
	}
	a, b := strings.TrimSpace(left.Text), strings.TrimSpace(right.Text)
	if a == "" || b == "" || subtitleHasDialogue(a) || subtitleHasDialogue(b) ||
		strings.Contains(a, "…") || strings.Contains(b, "…") ||
		strings.Contains(a, "..") || strings.Contains(b, "..") ||
		!subtitleEnglish(a) || !subtitleLatin(b) || subtitleRolling(a, b) {
		return false
	}
	last := subtitleLastWord(a)
	first := subtitleFirstWord(b)
	// Titles are the only period-ending forms we join: an acronym, an
	// abbreviation such as "etc.", or a decimal is not a sentence decision.
	if subtitleOneOf(last, "Mr.", "Mrs.", "Ms.", "Dr.", "Prof.", "St.") {
		r, _ := utf8.DecodeRuneInString(first)
		return unicode.IsUpper(r)
	}
	if strings.ContainsAny(a[len(a)-1:], ".!?;:。！？") {
		return false
	}
	r, _ := utf8.DecodeRuneInString(first)
	if !unicode.IsLower(r) && first != "I" && !unicode.IsDigit(r) {
		return false
	}
	if subtitleOneOf(last, "a", "an", "the", "to", "of", "for", "with", "from", "into", "onto", "about", "and", "or", "but", "than", "whose") {
		if subtitleFiniteClause(b) {
			return false
		}
		// Relative and interrogative constructions can strand a preposition:
		// its presence at the end is then not evidence of a missing complement.
		if subtitleOneOf(last, "to", "of", "for", "with", "from", "into", "onto", "about") {
			for word := range strings.FieldsSeq(a) {
				if subtitleOneOf(strings.Trim(word, `"‘’“”'(),`), "what", "who", "whom", "which", "whose", "where") {
					return false
				}
			}
		}
		return true
	}
	// A copular continuation after this narrow cleft construction is much
	// stronger evidence than missing punctuation or a lower-case next cue.
	if strings.HasPrefix(a, "What ") && subtitleWordCount(a) >= 4 &&
		subtitleOneOf(first, "is", "was", "were") {
		return true
	}
	// A comma only helps when it closes an explicitly dependent clause.
	if strings.HasSuffix(a, ",") && subtitleWordCount(a) >= 3 &&
		subtitleOneOf(subtitleFirstWord(a), "If", "When", "Although", "Because", "While", "Unless") {
		return true
	}
	// Broadcasters cut one sentence into several cues at its commas. A comma
	// followed by a word that links clauses ("but", "so", "which") shows the
	// sentence goes on; a comma followed by a bare new clause does not.
	if strings.HasSuffix(a, ",") && subtitleOneOf(first, subtitleClauseLinkers...) {
		return true
	}
	return false
}

// subtitleClauseLinkers are the lower-case words that open a clause tied to
// the one before the comma.
var subtitleClauseLinkers = []string{"and", "but", "so", "or", "yet", "because", "which", "who", "whose", "where", "while", "although", "though", "then"}

// A pronoun plus an overt finite predicate is evidence of an independent
// clause, not an infinitive or prepositional complement. This intentionally
// recognizes only clear cases; object pronouns ("to you yesterday") still fit.
func subtitleFiniteClause(text string) bool {
	first := true
	for word := range strings.FieldsSeq(text) {
		word = strings.Trim(word, `"‘’“”'(),.!?;:`)
		if first {
			first = false
			if apostrophe := strings.IndexAny(word, "'’"); apostrophe >= 0 {
				_, size := utf8.DecodeRuneInString(word[apostrophe:])
				if subtitleOneOf(word[:apostrophe], "I", "you", "he", "she", "it", "we", "they", "this", "that") &&
					subtitleOneOf(word[apostrophe+size:], "m", "re", "s", "ve", "ll", "d") {
					return true
				}
			}
			if !subtitleOneOf(word, "I", "you", "he", "she", "it", "we", "they", "this", "that", "someone", "everyone", "nobody") {
				return false
			}
			continue
		}
		if subtitleOneOf(word, "already", "never", "always", "often", "really", "just", "also", "still", "probably", "certainly", "actually", "not", "now", "then") {
			continue
		}
		return subtitleOneOf(word, "am", "is", "are", "was", "were", "have", "has", "had", "do", "does", "did", "can", "could", "will", "would", "shall", "should", "may", "might", "must",
			"cannot", "can't", "won't", "don't", "doesn't", "didn't", "isn't", "aren't", "wasn't", "weren't", "haven't", "hasn't", "hadn't", "wouldn't", "couldn't", "shouldn't", "mustn't",
			"know", "knew", "agree", "understand", "understood", "think", "thought", "want", "need", "mean", "meant", "see", "saw", "say", "says", "said", "tell", "told", "go", "goes", "went", "come", "comes", "came", "leave", "leaves", "left", "start", "starts", "begin", "begins", "began", "work", "works", "happen", "happens") ||
			(len(word) > 4 && strings.HasSuffix(word, "ed"))
	}
	return false
}

func subtitleHasDialogue(text string) bool {
	if subtitleDialogue.MatchString(text) {
		return true
	}
	if !subtitleLabel.MatchString(text) {
		return false
	}
	label, _, _ := strings.Cut(text, ":")
	// These are prose headings, not reliable speaker attribution. Ordinary
	// sentence colons and numeric times do not match the label shape at all.
	return !subtitleOneOf(label, "Note", "Warning", "Remember", "Example", "Answer", "Question", "Time", "Result", "Tip")
}

func subtitleLatin(text string) bool {
	for _, r := range text {
		if unicode.IsLetter(r) && (r < 'A' || r > 'z' || r > 'Z' && r < 'a') {
			return false
		}
	}
	return true
}

func subtitleEnglish(text string) bool {
	if !subtitleLatin(text) {
		return false
	}
	for word := range strings.FieldsSeq(text) {
		if subtitleOneOf(strings.Trim(word, `"'“”‘’(),`), "I", "you", "he", "she", "we", "they", "it", "the", "this", "that", "what", "when", "because", "although", "unless", "and", "but", "so", "to", "of", "is", "was") {
			return true
		}
	}
	return false
}

func subtitleOneOf(word string, choices ...string) bool {
	for _, choice := range choices {
		if strings.EqualFold(word, choice) {
			return true
		}
	}
	return false
}

func subtitleFirstWord(text string) string {
	for word := range strings.FieldsSeq(text) {
		return word
	}
	return ""
}

func subtitleLastWord(text string) string {
	if i := strings.LastIndexFunc(text, unicode.IsSpace); i >= 0 {
		return text[i+1:]
	}
	return text
}

func subtitleWordCount(text string) int {
	n := 0
	for range strings.FieldsSeq(text) {
		n++
	}
	return n
}

func subtitleRolling(left, right string) bool {
	if strings.HasPrefix(right, left) || strings.HasPrefix(left, right) {
		return true
	}
	// Repeated multiword suffixes are typical rolling-caption windows, not
	// evidence that adjacent cues should be deduplicated or joined.
	for i := strings.IndexByte(left, ' '); i >= 0; {
		suffix := left[i+1:]
		if strings.Contains(suffix, " ") && strings.HasPrefix(right, suffix) {
			return true
		}
		next := strings.IndexByte(suffix, ' ')
		if next < 0 {
			break
		}
		i += next + 1
	}
	return false
}

func mergeSubtitleCues(segments []Segment) Segment {
	cueCount := 0
	for _, segment := range segments {
		cueCount += max(1, len(segment.SourceCues))
	}
	merged := Segment{Start: segments[0].Start, End: segments[len(segments)-1].End, Speaker: segments[0].Speaker, SourceCues: make([]SubtitleCue, 0, cueCount)}
	var text, translation strings.Builder
	hash := sha256.New()
	hash.Write([]byte("earloop:subtitle-group:v1\x00"))
	for i, segment := range segments {
		if i > 0 {
			text.WriteByte(' ')
		}
		if segment.Translation != "" && translation.Len() > 0 {
			translation.WriteByte(' ')
		}
		text.WriteString(segment.Text)
		translation.WriteString(segment.Translation)
		// Imported groups can themselves become part of a derived practice unit.
		// Flatten references only; their prompt text/times remain untouched.
		if len(segment.SourceCues) != 0 {
			merged.SourceCues = append(merged.SourceCues, segment.SourceCues...)
		} else {
			merged.SourceCues = append(merged.SourceCues, SubtitleCue{ID: segment.ID, Start: segment.Start, End: segment.End, Text: segment.Text, Translation: segment.Translation, Speaker: segment.Speaker})
		}
		var size [8]byte
		binary.LittleEndian.PutUint64(size[:], uint64(len(segment.ID)))
		hash.Write(size[:])
		hash.Write([]byte(segment.ID))
	}
	merged.ID = hex.EncodeToString(hash.Sum(nil))[:24]
	merged.Text, merged.Translation = text.String(), translation.String()
	return merged
}
