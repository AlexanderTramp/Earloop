package study

import (
	"regexp"
	"slices"
	"strings"
)

var listeningWords = regexp.MustCompile(`[\p{L}\p{N}][\p{L}\p{M}\p{N}]*(?:['’\-][\p{L}\p{M}\p{N}]+)*`)

// FillAttempt stores the latest fill-in attempt separately from full dictation.
// Prompt ties the answers to the exact source text used to select the blanks.
type FillAttempt struct {
	Prompt    string    `json:"prompt"`
	Answers   [2]string `json:"answers"`
	Submitted bool      `json:"submitted,omitempty"`
}

// FillBlanks returns byte ranges in the original prompt, keeping punctuation
// and case available for display. Longer sentences get two spaced-out blanks.
func FillBlanks(text string) [][2]int {
	words := listeningWords.FindAllStringIndex(text, -1)
	if len(words) == 0 {
		return nil
	}
	var candidates [][2]int
	for _, word := range words {
		if len(text[word[0]:word[1]]) >= 4 {
			candidates = append(candidates, [2]int{word[0], word[1]})
		}
	}
	if len(candidates) == 0 {
		word := words[len(words)/2]
		return [][2]int{{word[0], word[1]}}
	}
	if len(words) < 8 || len(candidates) < 2 {
		return candidates[len(candidates)/2 : len(candidates)/2+1]
	}
	first := len(candidates) / 3
	last := max(first+1, len(candidates)-1-first)
	return [][2]int{candidates[first], candidates[last]}
}

func FillMatches(expected, answer string) bool {
	return slices.Equal(words(expected), words(answer))
}

// FillChoices keeps every answer occurrence and adds a few distinct alternatives.
func FillChoices(text string, blanks [][2]int) []string {
	choices := make([]string, 0, len(blanks)+3)
	for _, blank := range blanks {
		choices = append(choices, text[blank[0]:blank[1]])
	}
	add := func(word string) {
		for _, choice := range choices {
			if FillMatches(choice, word) {
				return
			}
		}
		choices = append(choices, word)
	}
	for _, span := range listeningWords.FindAllStringIndex(text, -1) {
		if len(choices) >= len(blanks)+3 {
			break
		}
		if span[1]-span[0] >= 3 {
			add(text[span[0]:span[1]])
		}
	}
	for _, word := range []string{"then", "before", "there", "again", "still"} {
		if len(choices) >= len(blanks)+3 {
			break
		}
		add(word)
	}
	return choices
}

// ListeningHints shows only a few words spread through the source sentence.
func ListeningHints(text string) string {
	words := listeningWords.FindAllStringIndex(text, -1)
	var hints strings.Builder
	end := 0
	for i, word := range words {
		hints.WriteString(text[end:word[0]])
		if len(words) >= 4 && i%max(4, (len(words)+2)/3) == 0 {
			hints.WriteString(text[word[0]:word[1]])
		} else {
			hints.WriteString("____")
		}
		end = word[1]
	}
	hints.WriteString(text[end:])
	return hints.String()
}
