package study

import (
	"unicode"
	"unicode/utf8"
)

// SpokenWordSpans gives the byte ranges shared by the playback clock and
// both subtitle views, including numbers that have no dictionary entry.
func SpokenWordSpans(text string) [][]int {
	return listeningWords.FindAllStringIndex(text, -1)
}

// SpokenWordIndex estimates which word of a sentence is being read at pos.
// Imported subtitles carry sentence timing, not word timing, so the sentence's
// span is shared by its words in proportion to their length. It returns -1
// outside the sentence or when it has no words.
func SpokenWordIndex(text string, start, end, pos float64) int {
	if end <= start || pos < start || pos >= end {
		return -1
	}
	spans := SpokenWordSpans(text)
	if len(spans) == 0 {
		return -1
	}
	weight := func(span []int) float64 {
		word := text[span[0]:span[1]]
		n := utf8.RuneCountInString(word)
		// A digit sounds like a whole word. Give it time to be seen.
		if first, _ := utf8.DecodeRuneInString(word); unicode.IsDigit(first) {
			n = max(n, 4)
		}
		return float64(n)
	}
	var total float64
	for _, span := range spans {
		total += weight(span)
	}
	at := pos - start
	elapsed := 0.0
	for i, span := range spans {
		elapsed += weight(span)
		if at < elapsed/total*(end-start) {
			return i
		}
	}
	return len(spans) - 1
}
