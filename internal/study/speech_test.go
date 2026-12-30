package study

import "testing"

func heardWords(texts ...string) []TimedWord {
	var out []TimedWord
	for i, t := range texts {
		out = append(out, TimedWord{Text: t, Start: float64(i) * .4, End: float64(i)*.4 + .35})
	}
	return out
}

func states(marks []WordMark) string {
	var s string
	for _, m := range marks {
		s += string(m.State[0])
	}
	return s
}

func TestSpeechMarksEachWordOfTheSentence(t *testing.T) {
	sp := GradeSpeech("Today, I go to the library.", heardWords("I", "went", "to", "the", "library"), 0)
	// Today is missing, go was replaced by went, the rest is right.
	if got := states(sp.Marks); got != "mcwccc" {
		t.Fatalf("marks = %s, %+v", got, sp.Marks)
	}
	if sp.Marks[0].Text != "Today," || sp.Marks[5].Text != "library." {
		t.Fatalf("words must keep their punctuation: %+v", sp.Marks)
	}
	if sp.Completeness != 83 || sp.Clear() != 4 || len(sp.Extra) != 0 {
		t.Fatalf("completeness %d, clear %d, extra %v", sp.Completeness, sp.Clear(), sp.Extra)
	}
}

func TestSpeechCountsExtraWordsAndContractions(t *testing.T) {
	sp := GradeSpeech("I can't go.", heardWords("I", "can't", "really", "go"), 0)
	if got := states(sp.Marks); got != "ccc" {
		t.Fatalf("a contraction said right is right: %s", got)
	}
	if len(sp.Extra) != 1 || sp.Extra[0] != "really" || sp.Accuracy >= 100 || sp.Completeness != 100 {
		t.Fatalf("%+v", sp)
	}
	sp = GradeSpeech("I can't go.", heardWords("I", "can", "go"), 0)
	if states(sp.Marks) != "cwc" {
		t.Fatalf("half a contraction is wrong: %s", states(sp.Marks))
	}
}

func TestSpeechOfNothingScoresZero(t *testing.T) {
	sp := GradeSpeech("Hello there.", nil, 2)
	if sp.Accuracy != 0 || sp.Completeness != 0 || sp.Fluency != 0 || states(sp.Marks) != "mm" {
		t.Fatalf("%+v", sp)
	}
}

func TestFluencyFollowsPaceAndPauses(t *testing.T) {
	// Four words in 1.55 s against an original that took 1.6 s: the same pace.
	if f := GradeSpeech("a b c d", heardWords("a", "b", "c", "d"), 1.6).Fluency; f < 95 {
		t.Fatalf("same pace = %d", f)
	}
	// Twice as slow without hesitations should still be moderate, not zero.
	slow := []TimedWord{{"a", 0, .5}, {"b", .7, 1.2}, {"c", 1.4, 1.9}, {"d", 2.1, 2.6}}
	if f := GradeSpeech("a b c d", slow, 1.3).Fluency; f < 50 || f > 75 {
		t.Fatalf("twice as slow = %d, want 50..75", f)
	}
	// A mid-clause long pause costs fluency and is recorded in Timing.Pauses.
	paused := []TimedWord{{"a", 0, .3}, {"b", .4, .7}, {"c", 2.0, 2.3}, {"d", 2.4, 2.7}}
	sp := GradeSpeech("a b c d", paused, 2.7)
	if sp.Fluency < 75 || sp.Fluency > 95 {
		t.Fatalf("one pause = %d", sp.Fluency)
	}
	if len(sp.Timing.Pauses) != 1 || sp.Timing.Pauses[0].AfterWord != "b" || sp.Timing.Pauses[0].Before != "c" {
		t.Fatalf("pauses = %+v", sp.Timing.Pauses)
	}
	// A brief breath pause after a comma is not penalized.
	breath := []TimedWord{{"Well,", 0, .4}, {"experts", 1.3, 1.7}, {"know", 1.8, 2.1}, {"now.", 2.2, 2.6}}
	breathSp := GradeSpeech("Well, experts know now.", breath, 2.6)
	if len(breathSp.Timing.Pauses) != 0 || breathSp.Fluency < 95 {
		t.Fatalf("comma breath should not be penalized: fluency=%d pauses=%+v", breathSp.Fluency, breathSp.Timing.Pauses)
	}
	// Leading/trailing silence folded into first/last word should not tank fluency.
	padded := []TimedWord{{"a", 0, 2.5}, {"b", 2.6, 2.9}, {"c", 3.0, 3.3}, {"d", 3.4, 6.0}}
	paddedSp := GradeSpeech("a b c d", padded, 2.4)
	if paddedSp.Fluency < 85 {
		t.Fatalf("padded silence tanked fluency: %d (timing %+v)", paddedSp.Fluency, paddedSp.Timing)
	}
}
