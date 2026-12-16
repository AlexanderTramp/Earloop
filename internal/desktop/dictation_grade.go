package desktop

import (
	"strings"
	"time"

	outcomepkg "earloop/internal/outcome"
	"earloop/internal/study"
)

// Dictation grading: checking a typed answer against the original sentence,
// storing the attempt and saying how it went. The study page calls
// gradeAnswer from its action row; the result is shown by answer_result.go.

// dictationPassed reports whether the graded answer got every word right.
func (a *app) dictationPassed() bool { return gradePassed(a.grade) }

// gradePassed reports whether a grade has every word right.
func gradePassed(g *study.Grade) bool {
	return g != nil && g.Passed()
}

// gradeAnswer grades the typed answer, stores the attempt and reveals the key.
func (a *app) gradeAnswer() {
	if a.grade != nil {
		// The answer is checked: a second click, or Enter, does not check it
		// again. Editing a box clears the grade.
		return
	}
	s := a.segment()
	g := study.GradeDictation(s.Text, a.answer)
	if g.Limited {
		a.reportError("单句或答案超过 512 个词，请先将长段字幕拆成句子。")
		return
	}
	if !a.saveStudyAttempt(a.currentReviewCard(), g) {
		return
	}
	independence := outcomepkg.IndependenceIndependent
	if a.revealed || a.lookedInRound(s.ID) {
		independence = outcomepkg.IndependenceAssisted
	}
	a.recordOutcomeUnit(outcomepkg.KindDictation, s.ID, independence, g.Passed())
	a.noteSentence(study.Dictation, s.ID, g.Accuracy)
	a.noteOutcome(s.ID, study.OutcomeOfAccuracy(g.Accuracy))
	if celebrated(study.Speech{Accuracy: g.Accuracy, Completeness: g.Accuracy}) {
		a.celebration = time.Now()
	}
	// Only the first answer of a sentence counts for the round, and only one
	// given without looking at the original.
	a.noteRoundAnswer(s.ID, g.Passed() && !a.revealed)
	a.gradeHelped = a.revealed || a.lookedInRound(s.ID)
	a.grade = &g
	a.revealed = true
	a.revealFeedback = true
	a.newResult()
	if g.Passed() {
		a.resultCue(soundCorrect)
	} else {
		a.resultCue(soundMissed)
	}
	a.saveDraft()
}

// gradeDiff lists what the answer missed or got wrong.
func gradeDiff(g study.Grade) string {
	parts := []string{}
	for _, w := range g.Changes {
		switch w.Kind {
		case "missing":
			parts = append(parts, "漏写："+w.Text)
		case "extra":
			parts = append(parts, "多写 / 不匹配："+w.Text)
		}
	}
	return strings.Join(parts, " · ")
}
