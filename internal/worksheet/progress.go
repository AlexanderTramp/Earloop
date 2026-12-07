package worksheet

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

// Reset forgets everything that was done.
func (p *Progress) Reset() { *p = Progress{} }

// Total is how many things there are to do in the sheet: a term to read, a
// question to answer, a gap to fill.
func (s *Sheet) Total() int {
	n := len(s.Terms) + len(s.Quiz) + len(s.Gaps)
	if s.Match != nil {
		n += len(s.Match.Questions)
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
