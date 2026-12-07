package worksheet

import "strings"

// Progress is what has been done in a Sheet. Each map is keyed by the index
// of the question, so a Progress belongs to the Sheet it was made for.
type Progress struct {
	// Seen are the terms whose meaning has been shown.
	Seen map[int]bool `json:"seen,omitempty"`
	// Quiz is the option picked for each question.
	Quiz map[int]int `json:"quiz,omitempty"`
	// Match is the reply picked for each question.
	Match map[int]int `json:"match,omitempty"`
	// Gaps is the word handed in for each gap.
	Gaps map[int]string `json:"gaps,omitempty"`
	// Say is what was answered to each spoken-practice question, typed or
	// spoken; Feedback is the model's assessment of it, as it was stored.
	Say      map[int]string `json:"say,omitempty"`
	Feedback map[int]string `json:"feedback,omitempty"`
}

// See marks the meaning of a term as shown.
func (p *Progress) See(term int) {
	if p.Seen == nil {
		p.Seen = map[int]bool{}
	}
	p.Seen[term] = true
}

// PickQuiz answers a question of the quiz. An answer is final, so that the
// score says what was known; Reset starts again.
func (p *Progress) PickQuiz(question, option int) {
	if _, done := p.Quiz[question]; done {
		return
	}
	if p.Quiz == nil {
		p.Quiz = map[int]int{}
	}
	p.Quiz[question] = option
}

// PickReply answers a question of the matching task; it can be changed.
func (p *Progress) PickReply(question, reply int) {
	if p.Match == nil {
		p.Match = map[int]int{}
	}
	p.Match[question] = reply
}

// HandIn answers a gap with the typed word; it can be changed.
func (p *Progress) HandIn(gap int, typed string) {
	if p.Gaps == nil {
		p.Gaps = map[int]string{}
	}
	p.Gaps[gap] = typed
}

// Answer sets the reply to a spoken-practice question. A reply that changed
// no longer has the assessment of the one before it.
func (p *Progress) Answer(question int, text string) {
	if p.Say[question] == text {
		return
	}
	if strings.TrimSpace(text) == "" {
		delete(p.Say, question)
	} else {
		if p.Say == nil {
			p.Say = map[int]string{}
		}
		p.Say[question] = text
	}
	delete(p.Feedback, question)
}

// Assess keeps the model's assessment of the reply to a question.
func (p *Progress) Assess(question int, feedback string) {
	if p.Feedback == nil {
		p.Feedback = map[int]string{}
	}
	p.Feedback[question] = feedback
}

// Reset forgets everything that was done.
func (p *Progress) Reset() { *p = Progress{} }

// Total is how many things there are to do in the sheet: a term to read, a
// question to answer, a gap to fill, a reply to give.
func (s *Sheet) Total() int {
	n := len(s.Terms) + len(s.Quiz) + len(s.Gaps)
	if s.Match != nil {
		n += len(s.Match.Questions)
	}
	if s.Speak != nil {
		n += len(s.Speak.Questions)
	}
	return n
}

// Done is how many of them have been done.
func (s *Sheet) Done(p Progress) int {
	n := 0
	for i := range s.Terms {
		if p.Seen[i] {
			n++
		}
	}
	for i := range s.Quiz {
		if _, ok := p.Quiz[i]; ok {
			n++
		}
	}
	if s.Match != nil {
		for i := range s.Match.Questions {
			if _, ok := p.Match[i]; ok {
				n++
			}
		}
	}
	for i := range s.Gaps {
		if _, ok := p.Gaps[i]; ok {
			n++
		}
	}
	if s.Speak != nil {
		for i := range s.Speak.Questions {
			if strings.TrimSpace(p.Say[i]) != "" {
				n++
			}
		}
	}
	return n
}

// Right is how many of the questions answered so far were answered right.
func (s *Sheet) Right(p Progress) int {
	n := 0
	for i, q := range s.Quiz {
		if pick, ok := p.Quiz[i]; ok && pick == q.Answer {
			n++
		}
	}
	if s.Match != nil {
		for i, want := range s.Match.Answers {
			if pick, ok := p.Match[i]; ok && pick == want {
				n++
			}
		}
	}
	for i, g := range s.Gaps {
		if typed, ok := p.Gaps[i]; ok && g.Accepts(typed) {
			n++
		}
	}
	return n
}
