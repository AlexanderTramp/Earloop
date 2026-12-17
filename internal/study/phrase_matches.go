package study

import "strings"

// SpokenMatches returns half-open word ranges in the same coordinates as
// SpokenWordIndex. Never join an expression across sentence boundaries.
func SpokenMatches(text string, spans [][]int, phrase string) [][2]int {
	parts := SpokenWordSpans(phrase)
	if len(parts) == 0 {
		return nil
	}
	var matches [][2]int
next:
	for i := 0; i+len(parts) <= len(spans); i++ {
		for j, part := range parts {
			span := spans[i+j]
			if j > 0 && strings.ContainsAny(text[spans[i+j-1][1]:span[0]], ".!?;。！？；") {
				continue next
			}
			word := strings.ReplaceAll(text[span[0]:span[1]], "’", "'")
			want := strings.ReplaceAll(phrase[part[0]:part[1]], "’", "'")
			if !strings.EqualFold(word, want) {
				continue next
			}
		}
		matches = append(matches, [2]int{i, i + len(parts)})
	}
	return matches
}
