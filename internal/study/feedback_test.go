package study

import (
	"slices"
	"testing"
)

const feedbackSentence = "Ooh OK! Was this something that you bought online?"

func TestWordStatesTellRecoveredWordsByPosition(t *testing.T) {
	before := GradeDictation(feedbackSentence, "OK was something that you bought online")
	after := GradeDictation(feedbackSentence, feedbackSentence)
	got := WordStates(after, &before)
	want := []WordState{WordRecovered, WordRight, WordRight, WordRecovered, WordRight, WordRight, WordRight, WordRight, WordRight}
	if !slices.Equal(got, want) {
		t.Fatalf("states = %v, want %v", got, want)
	}
	if got := WordStates(after, nil); slices.Contains(got, WordRecovered) {
		t.Fatalf("no earlier answer, nothing recovered: %v", got)
	}
}

func TestWordStatesMatchRepeatedWordsByPosition(t *testing.T) {
	sentence := "the cat saw the dog"
	before := GradeDictation(sentence, "cat saw the dog") // the first "the" missed
	after := GradeDictation(sentence, "the cat saw dog")  // the second "the" missed now
	got := WordStates(after, &before)
	want := []WordState{WordRecovered, WordRight, WordRight, WordMissed, WordRight}
	if !slices.Equal(got, want) {
		t.Fatalf("states = %v, want %v", got, want)
	}
}

func TestWordStatesIgnoreAnEarlierAnswerToAnotherSentence(t *testing.T) {
	before := GradeDictation("one two three", "one two")
	after := GradeDictation("one two four", "one two four")
	if got := WordStates(after, &before); slices.Contains(got, WordRecovered) {
		t.Fatalf("a grade of another sentence recovered words: %v", got)
	}
	if got := WordStates(Grade{Limited: true}, &before); got != nil {
		t.Fatalf("limited grade = %v", got)
	}
}

func TestExtraWordsListsWhatWasTypedInExcess(t *testing.T) {
	g := GradeDictation("one two", "one big two")
	if got := ExtraWords(g); !slices.Equal(got, []string{"big"}) {
		t.Fatalf("extra = %v", got)
	}
}
