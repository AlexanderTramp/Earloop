package study

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Shared sentence-boundary primitives used by subtitle grouping, derived
// practice units, and word-level resegmentation so all three paths read from
// one source of truth.
const (
	// Default cue-based unit bounds (GroupSubtitles, GroupSentences, PracticeUnits).
	defaultMaxUnitWords    = 40
	defaultMaxUnitSeconds  = 12.0
	defaultMaxSentenceCues = 12

	// Default word-based unit bounds (ResegmentByWords, SentencesFromWords).
	defaultMaxWordSentenceWords = 36
	defaultMinWordPartWords     = 6

	// Default silence thresholds in seconds.
	defaultTightGapSeconds    = 0.45
	defaultSentenceGapSeconds = 1.0
)

var (
	// sentenceTitles are period-ending titles that never close a sentence.
	sentenceTitles = []string{"Mr.", "Mrs.", "Ms.", "Dr.", "Prof.", "St.", "Sr.", "Jr."}

	// sentenceAbbreviations are non-title abbreviations ending in a period.
	sentenceAbbreviations = []string{"e.g.", "i.e.", "etc.", "vs.", "approx.", "a.m.", "p.m."}

	// sentenceClauseLinkers open a clause tied to the one before a comma.
	sentenceClauseLinkers = []string{"and", "but", "so", "or", "yet", "because", "which", "who", "whose", "where", "while", "although", "though", "then"}
)

type sentenceEndOptions struct {
	// ellipsisEnds treats trailing "..." or "…" as a sentence terminator.
	ellipsisEnds bool
	// next is the text of the following unit, used to disambiguate
	// abbreviations and initialisms when available. Empty means unknown.
	next string
}

// isSentenceEnd reports whether text ends a sentence under opts. It keeps
// titles, common abbreviations, initialisms, and single-letter initials from
// prematurely closing a sentence.
func isSentenceEnd(text string, opts sentenceEndOptions) bool {
	trimmed := strings.TrimRight(strings.TrimSpace(text), `"'”’)]}`)
	if trimmed == "" {
		return false
	}
	if strings.HasSuffix(trimmed, "..") || strings.HasSuffix(trimmed, "…") {
		return opts.ellipsisEnds
	}
	last, _ := utf8.DecodeLastRuneInString(trimmed)
	switch last {
	case '?', '!', '？', '！':
		return true
	case '.', '。':
	default:
		return false
	}
	lastWord := subtitleLastWord(trimmed)
	if subtitleOneOf(lastWord, sentenceTitles...) {
		return false
	}
	// A single capital with a period is an initial, as in "J. K. Rowling".
	if utf8.RuneCountInString(lastWord) == 2 && unicode.IsUpper([]rune(lastWord)[0]) {
		return false
	}
	abbreviation := subtitleOneOf(lastWord, sentenceAbbreviations...)
	initialism := isInitialism(lastWord)
	if !abbreviation && !initialism {
		return true
	}
	if opts.next == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(strings.TrimLeft(opts.next, `"'“‘(`))
	return !unicode.IsLower(r) && !unicode.IsDigit(r) &&
		!(initialism && subtitleWordCount(trimmed) <= 3)
}

func isInitialism(word string) bool {
	if len(word) < 2 {
		return false
	}
	for i, r := range word {
		if i%2 == 0 && !unicode.IsUpper(r) || i%2 == 1 && r != '.' {
			return false
		}
	}
	return true
}

// isWordSentenceEnd is isSentenceEnd for a single word token (where trailing
// punctuation is checked and no next-cue text is available).
func isWordSentenceEnd(word string) bool {
	trimmed := strings.TrimRight(word, `"'”’)]}`)
	if trimmed == "" {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(trimmed)
	switch last {
	case '?', '!', '？', '！':
		return true
	case '.', '。':
	default:
		return false
	}
	if strings.HasSuffix(trimmed, "..") || strings.HasSuffix(trimmed, "…") {
		return false
	}
	if subtitleOneOf(trimmed, sentenceTitles...) || subtitleOneOf(trimmed, sentenceAbbreviations...) {
		return false
	}
	if isInitialism(trimmed) {
		return false
	}
	// A single capital with a period is an initial, as in "J. K. Rowling".
	if utf8.RuneCountInString(trimmed) == 2 && unicode.IsUpper([]rune(trimmed)[0]) {
		return false
	}
	return true
}

// hasFiniteClause reports whether text opens with an overt finite predicate.
// When allowNounSubject is true, it also recognises a short determiner/noun
// subject followed by a finite verb without intervening pronouns or relatives.
func hasFiniteClause(text string, allowNounSubject bool) bool {
	if hasPronounFiniteClause(text) {
		return true
	}
	if !allowNounSubject {
		return false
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

// hasPronounFiniteClause recognises a pronoun plus an overt finite predicate,
// evidence of an independent clause rather than an infinitive or prepositional
// complement. Object pronouns ("to you yesterday") still return false.
func hasPronounFiniteClause(text string) bool {
	first := true
	for word := range strings.FieldsSeq(text) {
		word = strings.Trim(word, `"'“”‘’(),.!?;:`)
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

func isDependentOpener(text string) bool {
	return subtitleOneOf(subtitleFirstWord(text), "if", "when", "although", "because", "while", "unless", "until", "before", "after", "since", "whether", "once")
}

func isShortReply(text string) bool {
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

// HasReliablePunctuation reports whether segments look like a carefully
// punctuated English transcript (sentence-final marks distributed naturally
// across clauses), so sentence-based grouping can be chosen from the text
// itself rather than hard-coding a source domain.
func HasReliablePunctuation(segments []Segment) bool {
	var cues, words, endings, continuations int
	for _, seg := range segments {
		text := strings.TrimSpace(seg.Text)
		if text == "" {
			continue
		}
		if !subtitleLatin(text) {
			return false
		}
		cues++
		words += subtitleWordCount(text)
		switch {
		case isSentenceEnd(text, sentenceEndOptions{ellipsisEnds: false}):
			endings++
		case strings.HasSuffix(text, ","):
			continuations++
		}
	}
	if cues < 4 || words < 20 || endings < 2 {
		return false
	}
	// Require enough sentence endings relative to both cue count and word count,
	// so unpunctuated auto-captions with one or two stray marks stay conservative.
	if endings*6 < cues && endings*35 < words {
		return false
	}
	return continuations > 0 || endings*4 >= cues
}
