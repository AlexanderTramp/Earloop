package progress

import (
	"testing"

	"earloop/internal/study"
)

func TestSeekingOverMediaIsNotWatching(t *testing.T) {
	r := Record{Length: 100}
	r.AddWatched(0, 10)
	r.AddWatched(50, 60)
	if got := r.WatchedFraction(); got != 0.2 {
		t.Fatalf("fraction = %v, want 0.2", got)
	}
	r.AddWatched(9, 50.02)
	if len(r.Watched) != 1 || r.WatchedFraction() != 0.6 {
		t.Fatalf("spans must merge: %+v", r.Watched)
	}
}

func TestWatchGoalToleratesTheLastSeconds(t *testing.T) {
	r := Record{Length: 100}
	r.AddWatched(0, 98.5)
	if !Reached(study.Watch, r.WatchedFraction()) {
		t.Fatal("98.5% is watched")
	}
	if Reached(study.Watch, 0.97) {
		t.Fatal("97% is not")
	}
}

func TestSentencesCountOnlyThoseOfTheTranscript(t *testing.T) {
	segments := []study.Segment{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}}
	var r Record
	for _, id := range []string{"a", "b", "gone"} {
		r.MarkSentence(study.Shadow, id)
	}
	if r.MarkSentence(study.Shadow, "a") {
		t.Fatal("a sentence is news only once")
	}
	if got := r.SentenceFraction(study.Shadow, segments); got != 0.4 || Reached(study.Shadow, got) {
		t.Fatalf("2 of 5 = %v", got)
	}
	r.MarkSentence(study.Shadow, "c")
	if got := r.SentenceFraction(study.Shadow, segments); !Reached(study.Shadow, got) {
		t.Fatalf("3 of 5 = %v must unlock", got)
	}
	if r.SentenceFraction(study.Dictation, segments) != 0 {
		t.Fatal("dictation has its own sentences")
	}
}

func TestAbilitiesUnlockInOrder(t *testing.T) {
	all := Abilities
	earned := Earned{}
	if !Unlocked(study.Watch, earned, all) || Unlocked(study.Shadow, earned, all) || Unlocked(study.Dictation, earned, all) {
		t.Fatal("only watching is open at first")
	}
	earned[study.Watch] = true
	if !Unlocked(study.Shadow, earned, all) || Unlocked(study.Dictation, earned, all) {
		t.Fatal("watching opens shadowing only")
	}
	earned[study.Shadow] = true
	if !Unlocked(study.Dictation, earned, all) || len(earned) != 2 {
		t.Fatal("shadowing opens dictation")
	}
	// Where shadowing cannot run, dictation follows watching directly.
	if !Unlocked(study.Dictation, Earned{study.Watch: true}, []study.Mode{study.Watch, study.Dictation}) {
		t.Fatal("the next offered ability is the one that follows")
	}
}

func TestRankIsWrittenLikeQQ(t *testing.T) {
	for total, want := range map[int]Rank{
		0:  {},
		3:  {Stars: 3},
		4:  {Moons: 1},
		21: {Suns: 1, Moons: 1, Stars: 1},
		63: {Suns: 3, Moons: 3, Stars: 3},
		64: {Loops: 1},
		70: {Loops: 1, Moons: 1, Stars: 2},
		-5: {},
	} {
		if got := RankOf(total); got != want {
			t.Errorf("RankOf(%d) = %+v, want %+v", total, got, want)
		}
	}
}

func TestCompletionFillsTheRingExactlyAtTheGoal(t *testing.T) {
	if Completion(study.Watch, 0.98) != 1 || Completion(study.Shadow, 0.3) != 0.5 || Completion(study.Dictation, 0.9) != 1 {
		t.Fatal("completion is relative to the goal")
	}
	for n, want := range map[int]int{1: 1, 5: 3, 8: 5, 10: 6, 20: 12} {
		if got := Needed(n); got != want {
			t.Errorf("Needed(%d) = %d, want %d", n, got, want)
		}
	}
}
