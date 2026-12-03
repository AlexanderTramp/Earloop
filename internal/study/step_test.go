package study

import "testing"

func TestOutcomeOfAccuracy(t *testing.T) {
	for accuracy, want := range map[int]Outcome{100: Smooth, 90: Smooth, 89: Neutral, 60: Neutral, 59: Struggled, 0: Struggled} {
		if got := OutcomeOfAccuracy(accuracy); got != want {
			t.Errorf("accuracy %d = %v, want %v", accuracy, got, want)
		}
	}
}

func TestAdviseStepReadsTheRunAtTheEnd(t *testing.T) {
	S, G, N := Smooth, Struggled, Neutral
	for _, tc := range []struct {
		name     string
		outcomes []Outcome
		rung     int
		canRaise bool
		want     Advice
	}{
		{"nothing yet", nil, 1, true, Stay},
		{"five smooth", []Outcome{S, S, S, S, S}, 1, true, Raise},
		{"four smooth", []Outcome{S, S, S, S}, 1, true, Stay},
		{"a neutral breaks the run", []Outcome{S, S, N, S, S, S, S}, 1, true, Stay},
		{"long run still counts", []Outcome{G, S, S, S, S, S, S}, 1, true, Raise},
		{"already the hardest way", []Outcome{S, S, S, S, S}, 2, true, Stay},
		{"this way cannot tell ease", []Outcome{S, S, S, S, S}, 0, false, Stay},
		{"three struggled", []Outcome{G, G, G}, 1, true, Lower},
		{"two struggled", []Outcome{S, G, G}, 1, true, Stay},
		{"struggling in the easiest way", []Outcome{N, G, G, G}, 0, true, EpisodeTooHard},
		{"recovered", []Outcome{G, G, G, S}, 1, true, Stay},
	} {
		if got := AdviseStep(tc.outcomes, tc.rung, 3, tc.canRaise); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}
