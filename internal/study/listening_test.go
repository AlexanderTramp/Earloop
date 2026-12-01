package study

import (
	"slices"
	"strings"
	"testing"
)

func TestListeningPrompts(t *testing.T) {
	if len(FillBlanks("…?!")) != 0 || len(FillBlanks("OK!")) != 1 {
		t.Fatal("punctuation-only and single-word prompts must keep their shape")
	}
	text := "we’re a bit late, and we’re a bit lost."
	blanks := FillBlanks(text)
	if len(blanks) != 2 || blanks[0][1] > blanks[1][0] {
		t.Fatalf("long prompt needs two separate blanks: %v", blanks)
	}
	for _, blank := range blanks {
		if !slices.Contains(FillChoices(text, blanks), text[blank[0]:blank[1]]) {
			t.Fatal("word bank cannot solve its own prompt")
		}
	}
	if !FillMatches("We’re", "we are") || FillMatches("late", "too late") {
		t.Fatal("fill grading must accept equivalent forms and reject extra words")
	}
	repeated := "again again"
	bank := FillChoices(repeated, [][2]int{{0, 5}, {6, 11}})
	count := 0
	for _, word := range bank {
		if word == "again" {
			count++
		}
	}
	if count != 2 {
		t.Fatal("repeated answer needs two available selections")
	}
	if hints := ListeningHints(text); !strings.Contains(hints, "____") || !strings.HasSuffix(hints, ".") || hints == text {
		t.Fatalf("blind cue must hide words and preserve punctuation: %q", hints)
	}
}
