package desktop

import (
	"fmt"

	"earloop/internal/study"
)

// stepLog is the recent sentences of one way of practising: what the learner
// did with each. It starts again when the episode, the mode or the method
// changes, so that it only ever speaks of the way in use now.
type stepLog struct {
	key      string
	outcomes []study.Outcome
	// counted holds the sentences already told, which count once each however
	// often they are tried again.
	counted map[string]bool
}

// stepKeep is how many outcomes are kept; the longest run asked for is 5.
const stepKeep = 8

// toggleBlindReveal shows the sentence of a blind listening, or hides it
// again. Looking at it is the sign that it was not understood.
func (a *app) toggleBlindReveal() {
	a.listening.BlindReveal = !a.listening.BlindReveal
	if a.listening.BlindReveal {
		a.noteOutcome(a.segment().ID, study.Struggled)
	}
}

// stepLadder is the ways of practising in the open mode, easiest first, as
// values of the method's index, and which of them is in use. Listening
// without captions is tracked only for struggling: a sentence heard and
// passed over says nothing about whether it was understood.
func (a *app) stepLadder() (values []int, rung int, canRaise, ok bool) {
	item := a.item()
	if item == nil || !isEnglish(item.Episode) {
		return nil, 0, false, false
	}
	switch item.Session.Mode {
	case study.Dictation:
		values = []int{fillByChoice, fillByTyping, fullDictation}
		for i, v := range values {
			if v == a.listening.AnswerMode {
				return values, i, true, true
			}
		}
	case study.Watch:
		if a.blindListeningActive() {
			return []int{blindOff, blindHints, blindHidden}, a.listening.Blind, false, true
		}
	}
	return nil, 0, false, false
}

// noteOutcome tells the app how a sentence went. When the latest sentences
// say the way of practising is too hard, or too easy, it suggests another;
// it never switches by itself.
func (a *app) noteOutcome(segmentID string, outcome study.Outcome) {
	values, rung, canRaise, ok := a.stepLadder()
	if !ok || !a.prefs.StepHints {
		return
	}
	item := a.item()
	key := fmt.Sprintf("%s|%s|%d", item.Episode.ID, item.Session.Mode, values[rung])
	if a.steps.key != key {
		a.steps = stepLog{key: key}
	}
	if a.steps.counted[segmentID] {
		return
	}
	if a.steps.counted == nil {
		a.steps.counted = map[string]bool{}
	}
	a.steps.counted[segmentID] = true
	a.steps.outcomes = append(a.steps.outcomes, outcome)
	if len(a.steps.outcomes) > stepKeep {
		a.steps.outcomes = a.steps.outcomes[len(a.steps.outcomes)-stepKeep:]
	}
	advice := study.AdviseStep(a.steps.outcomes, rung, len(values), canRaise)
	if advice == study.Stay {
		return
	}
	a.steps = stepLog{key: key} // a suggestion is made once for each run
	a.suggestStep(advice, values, rung)
}

// suggestStep puts the advice to the learner.
func (a *app) suggestStep(advice study.Advice, values []int, rung int) {
	method, ok := a.practiceMethod()
	if !ok {
		return
	}
	item := a.item()
	episode := item.Episode
	switchTo := func(to int) func() {
		return func() {
			*method.selected = values[to]
			method.changed()
		}
	}
	off := func() {
		a.prefs.StepHints = false
		a.savePreferences()
	}
	current := method.options[values[rung]]
	s := suggestion{episode: episode.ID, decline: "不再提示", onDecline: off}
	switch advice {
	case study.Raise:
		next := method.options[values[rung+1]]
		s.text = fmt.Sprintf("最近 5 句都很顺利。试试把「%s」换成「%s」。", current, next)
		s.action, s.run = "换成"+next, switchTo(rung+1)
	case study.Lower:
		easier := method.options[values[rung-1]]
		s.text = fmt.Sprintf("最近 3 句都有些吃力。把「%s」换成「%s」会轻松些。", current, easier)
		s.action, s.run = "换成"+easier, switchTo(rung-1)
	case study.EpisodeTooHard:
		if v, ok := a.difficultyOf(episode); ok && v.level == study.Hard {
			return // already marked
		}
		s.text = "最近 3 句都有些吃力，这集可能偏难。要把它标成「难」吗？"
		s.action, s.run = "标成难", func() { a.setVerdict(episode, study.Hard) }
	}
	a.suggest(s)
}

// fillAccuracy is the share of the blanks of a submitted fill-in answered
// right, 0 to 100.
func fillAccuracy(text string, attempt *study.FillAttempt) int {
	blanks := study.FillBlanks(text)
	if len(blanks) == 0 {
		return 0
	}
	right := 0
	for i, blank := range blanks {
		if study.FillMatches(text[blank[0]:blank[1]], attempt.Answers[i]) {
			right++
		}
	}
	return right * 100 / len(blanks)
}
