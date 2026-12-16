package study

import (
	"strings"
	"testing"
)

// timedWords spreads the words of text over [start, end) evenly.
func timedWords(text string, start, end float64) []TimedWord {
	fields := strings.Fields(text)
	step := (end - start) / float64(len(fields))
	words := make([]TimedWord, len(fields))
	for i, f := range fields {
		words[i] = TimedWord{Text: f, Start: start + float64(i)*step, End: start + float64(i+1)*step - 0.02}
	}
	return words
}

func TestResegmentMergesBlocksCutMidSentence(t *testing.T) {
	source := []Segment{
		{ID: "a", Start: 0, End: 1.5, Text: "I went to the", Translation: "我去了"},
		{ID: "b", Start: 1.5, End: 3, Text: "store yesterday and bought milk."},
		{ID: "c", Start: 3.2, End: 4, Text: "It was cold."},
	}
	heard := append(timedWords("I went to the store yesterday and bought milk.", 0, 3), timedWords("It was cold.", 3.2, 4)...)
	got, mapping, err := ResegmentByWords(source, heard)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Text != "I went to the store yesterday and bought milk." || got[0].ID != "a" || got[0].Start != 0 || got[0].End != 3 {
		t.Fatalf("merge: %+v", got)
	}
	if got[1].ID != "c" || mapping["b"] != "a" || mapping["c"] != "c" {
		t.Fatalf("identity: %+v %v", got, mapping)
	}
}

func TestResegmentSplitsOneBlockHoldingTwoSentences(t *testing.T) {
	source := []Segment{
		{ID: "a", Start: 0, End: 4, Text: "We arrived late. The show had started.", Translation: "x"},
		{ID: "b", Start: 4, End: 5, Text: "Nobody noticed."},
	}
	heard := append(timedWords("We arrived late.", 0, 1.6), timedWords("The show had started.", 2.4, 4)...)
	heard = append(heard, timedWords("Nobody noticed.", 4, 5)...)
	got, mapping, err := ResegmentByWords(source, heard)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Text != "We arrived late." || got[1].Text != "The show had started." {
		t.Fatalf("split: %+v", got)
	}
	if got[0].ID != "a" || got[1].ID != "a-w1" || got[2].ID != "b" || got[0].Translation != "" {
		t.Fatalf("identity: %+v", got)
	}
	if got[0].End > got[1].Start || got[1].End > got[2].Start || got[1].Start < 2.3 || got[1].Start > 2.5 {
		t.Fatalf("times follow the spoken words: %+v", got)
	}
	if mapping["a"] != "a" {
		t.Fatalf("mapping: %v", mapping)
	}
}

func TestResegmentBreaksOnPauseWithoutPunctuation(t *testing.T) {
	source := []Segment{
		{ID: "a", Start: 0, End: 2, Text: "so here we are"},
		{ID: "b", Start: 4, End: 6, Text: "that is all"},
	}
	heard := append(timedWords("so here we are", 0, 2), timedWords("that is all", 4, 6)...)
	got, _, err := ResegmentByWords(source, heard)
	if err != nil || len(got) != 2 {
		t.Fatalf("a long pause ends a sentence: %+v %v", got, err)
	}
}

func TestResegmentUsesHeardPunctuationAndSkipsAbbreviations(t *testing.T) {
	source := []Segment{{ID: "a", Start: 0, End: 6, Text: "Dr. Smith agreed we left early"}}
	heard := timedWords("Dr. Smith agreed. We left early.", 0, 6)
	got, _, err := ResegmentByWords(source, heard)
	if err != nil || len(got) != 2 || got[0].Text != "Dr. Smith agreed" || got[1].Text != "we left early" {
		t.Fatalf("heard punctuation splits, an abbreviation does not: %+v %v", got, err)
	}
}

func TestResegmentBoundsLongSentenceAtLongestPause(t *testing.T) {
	var words []string
	for i := range 50 {
		words = append(words, "w"+string(rune('a'+i%26)))
	}
	text := strings.Join(words, " ")
	source := []Segment{{ID: "a", Start: 0, End: 50, Text: text}}
	heard := timedWords(text, 0, 50)
	heard[29].End -= 0.6
	for i := 30; i < len(heard); i++ {
		heard[i].Start += 0.6
		heard[i].End += 0.6
	}
	got, _, err := ResegmentByWords(source, heard)
	if err != nil || len(got) != 2 || len(strings.Fields(got[0].Text)) != 30 {
		t.Fatalf("long sentence is cut at its longest pause: %d %v", len(got), err)
	}
}

func TestResegmentRejectsSpeechThatDoesNotMatch(t *testing.T) {
	source := []Segment{{ID: "a", Start: 0, End: 2, Text: "completely different words here"}}
	if _, _, err := ResegmentByWords(source, timedWords("nothing alike at all", 0, 2)); err != ErrWordAlignment {
		t.Fatalf("err = %v", err)
	}
}

func TestResegmentInterpolatesUnheardWords(t *testing.T) {
	source := []Segment{{ID: "a", Start: 0, End: 4, Text: "I have ten apples. They are red."}}
	heard := timedWords("I have apples. They are red.", 0, 4)
	got, _, err := ResegmentByWords(source, heard)
	if err != nil || len(got) != 2 || got[0].Text != "I have ten apples." || got[0].End > got[1].Start {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestSentencesFromWordsCutsAtPunctuationAndPauses(t *testing.T) {
	heard := append(timedWords("We need to finish this sentence.", 0, 3), timedWords("Another one here", 3.2, 4.5)...)
	heard = append(heard, timedWords("after a long pause", 6, 8)...)
	got, _, held := SentencesFromWords(heard, true)
	if held || len(got) != 3 || got[0].Text != "We need to finish this sentence." || got[1].Text != "Another one here" || got[2].Text != "after a long pause" {
		t.Fatalf("%+v held=%v", got, held)
	}
}

func TestSentencesFromWordsHoldsBackAnUnfinishedTail(t *testing.T) {
	heard := append(timedWords("It was late.", 0, 1), timedWords("Then we heard", 1.2, 2)...)
	got, restart, held := SentencesFromWords(heard, false)
	if !held || len(got) != 1 || got[0].Text != "It was late." || restart != 1.2 {
		t.Fatalf("%+v restart=%v held=%v", got, restart, held)
	}
	if got, _, held = SentencesFromWords(heard, true); held || len(got) != 2 {
		t.Fatalf("a final piece keeps its tail: %+v", got)
	}
	if got, _, held = SentencesFromWords(timedWords("no end in sight", 0, 2), false); held || len(got) != 1 {
		t.Fatalf("a lone unfinished sentence is kept, or recognition would not advance: %+v", got)
	}
	if got, _, _ := SentencesFromWords(nil, true); got != nil {
		t.Fatalf("%+v", got)
	}
}

func TestSentencesFromWordsJoinsChineseWithoutSpaces(t *testing.T) {
	words := []TimedWord{
		{Text: "你好", Start: 0, End: .5},
		{Text: "，", Start: .5, End: .6},
		{Text: "世界", Start: .6, End: 1},
		{Text: "。", Start: 1, End: 1.1},
	}
	got, _, _ := SentencesFromWords(words, true)
	if len(got) != 1 || got[0].Text != "你好，世界。" {
		t.Fatalf("Chinese words were not joined without spaces: %+v", got)
	}
}
