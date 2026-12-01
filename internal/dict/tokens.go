package dict

import (
	"regexp"
	"strings"
	"unicode"
)

var wordRE = regexp.MustCompile(`[A-Za-z][A-Za-z'’-]*[A-Za-z]|[A-Za-z]`)

// Part is a stretch of a subtitle line: a word to click, or what lies
// between words.
type Part struct {
	Text string
	Word bool
	// Lemma is the headword of a word the dictionary knows; empty otherwise.
	Lemma string
	// New is set for a word above the learner's level (never a name).
	New bool
}

// Tokenize cuts a line of English into words and the text between them. A
// nil dictionary (still loading) gives words without lemma or marks.
func Tokenize(d *Dict, text string, level Level) []Part {
	var parts []Part
	last := 0
	for _, loc := range wordRE.FindAllStringIndex(text, -1) {
		start, end := loc[0], loc[1]
		if start > last {
			parts = append(parts, Part{Text: text[last:start]})
		}
		word := text[start:end]
		part := Part{Text: word, Word: true}
		if d != nil {
			if e, ok := d.Lookup(word); ok {
				part.Lemma = e.Lemma
				part.New = e.IsNew(level) && !isName(word, text[:start])
			}
		}
		parts = append(parts, part)
		last = end
	}
	if last < len(text) {
		parts = append(parts, Part{Text: text[last:]})
	}
	return parts
}

// isName guesses a proper noun: a capitalised word in the middle of a
// sentence. A capital at the start of one says nothing, so those words are
// judged like any other.
func isName(word, before string) bool {
	return unicode.IsUpper(rune(word[0])) && strings.TrimSpace(before) != "" && !endsSentence(before)
}

// endsSentence reports whether the text before a word closes a sentence.
func endsSentence(before string) bool {
	text := strings.TrimRight(before, " \t\n\"'“”‘’")
	return strings.HasSuffix(text, ".") || strings.HasSuffix(text, "?") || strings.HasSuffix(text, "!") || text == ""
}
