package study

// Outcome is how one sentence of practice went for the learner.
type Outcome int

const (
	// Neutral is neither: part right, or not enough to tell.
	Neutral Outcome = iota
	// Smooth is a sentence done with no trouble.
	Smooth
	// Struggled is a sentence that was hard: mostly wrong, or the answer was
	// looked at.
	Struggled
)

// OutcomeOfAccuracy judges a sentence by its answer's accuracy, 0 to 100.
func OutcomeOfAccuracy(accuracy int) Outcome {
	switch {
	case accuracy >= 90:
		return Smooth
	case accuracy < 60:
		return Struggled
	}
	return Neutral
}

// Advice is what the recent sentences say about the way of practising.
type Advice int

const (
	// Stay means keep going as before.
	Stay Advice = iota
	// Raise means the way is too easy: a harder one is worth trying.
	Raise
	// Lower means the way is too hard: an easier one is worth trying.
	Lower
	// EpisodeTooHard means it is hard even in the easiest way, so the episode is.
	EpisodeTooHard
)

// A run of this many sentences in a row says something. Struggling is told
// sooner than ease, since being stuck costs more than being bored.
const (
	smoothRun    = 5
	struggledRun = 3
)

// AdviseStep reads the latest outcomes in one way of practising, oldest first.
// rung is the way in use among rungs ways, 0 being the easiest. A way that has
// no easier outcome to read (canRaise false) is never told to raise.
func AdviseStep(outcomes []Outcome, rung, rungs int, canRaise bool) Advice {
	switch {
	case runOf(outcomes, Struggled) >= struggledRun:
		if rung > 0 {
			return Lower
		}
		return EpisodeTooHard
	case canRaise && rung < rungs-1 && runOf(outcomes, Smooth) >= smoothRun:
		return Raise
	}
	return Stay
}

// runOf counts the outcomes of one kind at the end, in a row.
func runOf(outcomes []Outcome, kind Outcome) int {
	n := 0
	for i := len(outcomes) - 1; i >= 0 && outcomes[i] == kind; i-- {
		n++
	}
	return n
}
