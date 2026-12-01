package study

import "unicode/utf8"

// SpokenWordIndex estimates which word of a sentence is being read at pos.
// Imported subtitles carry sentence timing, not word timing, so the sentence's
// span is shared by its words in proportion to their length. It returns -1
// outside the sentence or when it has no words.
func SpokenWordIndex(text string, start, end, pos float64) int {
	if end <= start || pos < start || pos >= end {
		return -1
	}
	spans := listeningWords.FindAllStringIndex(text, -1)
	if len(spans) == 0 {
		return -1
	}
	weight := func(span []int) float64 {
		return float64(max(utf8.RuneCountInString(text[span[0]:span[1]]), 1))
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
