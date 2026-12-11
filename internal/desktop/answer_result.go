package desktop

import (
	"fmt"
	"strings"
	"time"

	"earloop/internal/study"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/ui"
)

// The result of a checked answer, for every place that checks one: the whole
// sentence of the dictation, the blanks of the listening practice, the
// sentence and the word of the review. They all say it the way the review
// does (review_feedback.go): a badge, a short headline, the original with its
// words marked in place, what the learner wrote against it, and what happens
// next. This file builds the result of each kind of answer and draws it.

// resultRow is one line of the comparison of an answer with the original: a
// blank (or a word) that went wrong, what was written and what it should be.
type resultRow struct {
	label     string
	got, want string
}

// answerTokens splits what the learner wrote into runs, like feedbackTokens
// does for the original: a word the answer has that the sentence does not is
// marked. When the grade does not fit the answer the runs are all plain.
func answerTokens(answer string, g study.Grade) []feedbackToken {
	words := strings.Fields(answer)
	states := wordsStates(words, g)
	tokens := make([]feedbackToken, 0, 2*len(words))
	for i, word := range words {
		if i > 0 {
			tokens = append(tokens, feedbackToken{text: " "})
		}
		token := feedbackToken{text: word}
		if states != nil {
			token.state = states[i]
		}
		tokens = append(tokens, token)
	}
	return tokens
}

// wordsStates tells for each of the written words whether the grade counts it
// right or wrong (a word the sentence does not have there), or nil when the
// written words do not fit the grade. A written word that stands for several
// graded words (a contraction) is wrong if any of them is.
func wordsStates(words []string, g study.Grade) []study.WordState {
	if g.Limited {
		return nil
	}
	var written []study.WordState
	for _, change := range g.Changes {
		switch change.Kind {
		case "correct":
			written = append(written, study.WordRight)
		case "extra":
			written = append(written, study.WordMissed)
		}
	}
	states := make([]study.WordState, len(words))
	next := 0
	for i, word := range words {
		n := len(study.Words(word))
		if next+n > len(written) {
			return nil
		}
		for _, s := range written[next : next+n] {
			if s == study.WordMissed {
				states[i] = study.WordMissed
			}
		}
		next += n
	}
	if next != len(written) {
		return nil
	}
	return states
}

// dictationResultOf describes the answer just checked in the dictation of a
// sentence. helped says that the original was shown before the answer was
// checked, so that a right answer is not one written on its own. A nil grade
// is a sentence only looked at.
func dictationResultOf(text string, g *study.Grade, helped bool) reviewResult {
	res := reviewResult{}
	var states []study.WordState
	if g != nil {
		states = study.WordStates(*g, nil)
	}
	res.tokens = feedbackTokens(text, states)
	switch {
	case g == nil:
		res.kind = resultRevealed
		res.title = "已查看原句"
		res.schedule = "不算独立写对"
	case g.Passed():
		res.kind = resultPassed
		res.title = "独立写对"
		if helped {
			res.title, res.detail = "写对了", "看过原句，不算独立写对"
		}
	default:
		res.kind = resultMissed
		res.title = "还没写对"
		if g.Correct > 0 && g.Expected > 0 {
			res.title = fmt.Sprintf("答对 %d / %d 词", g.Correct, g.Expected)
		}
		var missed []string
		for _, token := range res.tokens {
			if token.state == study.WordMissed {
				missed = append(missed, bareWord(token.text))
			}
		}
		parts := []string{fmt.Sprintf("文本匹配率 %d%%", g.Accuracy)}
		if len(missed) > 0 {
			parts = append(parts, "漏写 "+wordList(missed))
		}
		if extra := study.ExtraWords(*g); len(extra) > 0 {
			parts = append(parts, "多写 "+wordList(extra))
		}
		res.detail = strings.Join(parts, "；")
	}
	return res
}

// fillResultOf describes the blanks of a listening practice after they were
// checked: the sentence with each blank marked where it stands, and for each
// one that went wrong what was filled in against what it should be. helped is
// as in dictationResultOf.
func fillResultOf(text string, blanks [][2]int, answers [2]string, helped bool) reviewResult {
	res := reviewResult{}
	right, order, end := 0, 0, 0
	plain := func(s string) {
		if s != "" {
			res.tokens = append(res.tokens, feedbackToken{text: s})
		}
	}
	for i, blank := range blanks {
		plain(text[end:blank[0]])
		want := text[blank[0]:blank[1]]
		token := feedbackToken{text: want}
		if study.FillMatches(want, answers[i]) {
			right++
			token.state, token.order = study.WordRecovered, order
			order++
		} else {
			token.state = study.WordMissed
			res.rows = append(res.rows, resultRow{label: fmt.Sprintf("第 %d 空", i+1), got: answers[i], want: want})
		}
		res.tokens = append(res.tokens, token)
		end = blank[1]
	}
	plain(text[end:])
	switch {
	case right == len(blanks):
		res.kind = resultPassed
		res.title = "独立答对"
		if helped {
			res.title, res.detail = "答对了", "看过原句，不算独立答对"
		}
	case len(blanks) == 1:
		res.kind, res.title = resultMissed, "没答对"
	default:
		res.kind, res.title = resultMissed, fmt.Sprintf("答对 %d / %d 空", right, len(blanks))
	}
	return res
}

// wordResultOf describes the answer to a word of the word review. forgot says
// that the learner gave up on the word or left it empty. outcome is what the
// answer did to the word's schedule.
func wordResultOf(w wordbook.Word, answer string, correct, forgot bool, outcome string) reviewResult {
	res := reviewResult{schedule: outcome, context: w.Sentence}
	word := feedbackToken{text: w.ID}
	switch {
	case correct && w.Mastered:
		res.kind, res.title = resultMastered, "已掌握"
		word.state = study.WordRecovered
	case correct:
		res.kind, res.title = resultPassed, "写对了"
		word.state = study.WordRecovered
	case forgot:
		res.kind, res.title = resultRevealed, "没记起来"
	default:
		res.kind, res.title = resultMissed, "没写对"
		res.yours = []feedbackToken{{text: strings.TrimSpace(answer), state: study.WordMissed}}
		word.state = study.WordRight
	}
	res.tokens = []feedbackToken{word}
	return res
}

// slotStates is how each box of a checked dictation went, in the order of the
// boxes: an empty box has no mark, and a box whose words the grade counts wrong
// is marked as missed. It is nil when the boxes do not fit the grade.
func slotStates(boxes []string, g study.Grade) []study.WordState {
	var filled []string
	var at []int
	for i, box := range boxes {
		if strings.TrimSpace(box) != "" {
			filled = append(filled, box)
			at = append(at, i)
		}
	}
	states := wordsStates(filled, g)
	if states == nil && len(filled) > 0 {
		return nil
	}
	out := make([]study.WordState, len(boxes))
	for k, i := range at {
		out[i] = states[k]
	}
	return out
}

// spansOf draws the learner's own words of an answer: those the original does
// not have are marked as missed.
func spansOf(tokens []feedbackToken) []ui.Span {
	spans := make([]ui.Span, 0, len(tokens))
	for _, token := range tokens {
		span := ui.Span{Text: token.text}
		if token.state == study.WordMissed {
			span.Color, span.Background, span.Radius = bad, badSoft, 4
			span.WavyUnderline, span.DecorationColor = true, bad
		}
		spans = append(spans, span)
	}
	return spans
}

// resultView is the result of a checked answer: its badge and headline, the
// original with its words marked, what the learner wrote against it, the lines
// of what went wrong and what happens next. compact lays the badge beside the
// headline, for a task area that is short. at is when the result was first
// shown, kept by the caller so that the entrance plays once; key names the
// result, so a new one plays it again.
func resultView(c *ui.Context, key string, res reviewResult, at *time.Time, compact bool) {
	if at.IsZero() {
		*at = c.Now()
	}
	still := c.Preferences().ReduceMotion
	spans, lit := resultSpans(res.tokens, c.Now().Sub(*at), still)
	if !lit {
		c.After(16 * time.Millisecond)
	}
	tone, wash := res.toneColors()
	badge := func() {
		size := float32(44)
		if compact {
			size = 36
		}
		ui.Box(c.Key("result-badge")).Size(size, size).Shrink(0).Radius(size/2).Background(wash).Border(1, withAlpha(tone, .35)).Center().Transition(resultBadge).Children(func() {
			ui.Icon(c, icons[res.badgeIcon()]).Size(size/2, size/2).TextColor(tone)
		})
	}
	headline := func() ui.Element {
		line := ui.Text(c, res.title).FontSize(fontHeading).Bold().SingleLine()
		if res.kind != resultRevealed && len(res.recovered) == 0 || res.kind.good() {
			line.TextColor(tone)
		}
		return line
	}
	ui.Column(c.Key(key)).FillWidth().Gap(space2).AlignItems(ui.Center).Transition(practiceSwap).Children(func() {
		if compact {
			ui.Row(c.Key("result-head")).FillWidth().Wrap().Justify(ui.Center).Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Row(c.Key("result-status")).Gap(space2).AlignItems(ui.Center).Children(func() {
					badge()
					headline()
				})
				if res.detail != "" {
					note(c, res.detail).MaxWidthPercent(100).TextAlign(ui.Center)
				}
			})
		} else {
			badge()
			headline().FillWidth().TextAlign(ui.Center)
		}
		if !compact && res.detail != "" {
			ui.Text(c, res.detail).FontSize(fontBody).LineHeight(lineHeight).FillWidth().TextAlign(ui.Center)
		}
		if len(res.yours) > 0 {
			resultLine(c, "result-yours", "你的答案", spansOf(res.yours))
		}
		resultLine(c, "result-original", originalLabel(res), spans)
		if res.reading != "" {
			caption(c, "/"+res.reading+"/").FillWidth().TextAlign(ui.Center)
		}
		for i, row := range res.rows {
			resultRowView(c, i, row)
		}
		if res.context != "" {
			ui.Text(c, res.context).FontSize(fontBody).LineHeight(lineHeight).FillWidth().TextAlign(ui.Center)
		}
		if res.schedule != "" {
			note(c, res.schedule).FillWidth().TextAlign(ui.Center)
		}
	})
}

// originalLabel names the original line of a result, when something else is
// shown against it.
func originalLabel(res reviewResult) string {
	if len(res.yours) > 0 || len(res.rows) > 0 {
		return "原文"
	}
	return ""
}

// resultLine is a line of a result: a small label and the words, the label
// left out when it is empty.
func resultLine(c *ui.Context, key, label string, spans []ui.Span) {
	ui.Column(c.Key(key)).FillWidth().Gap(2).AlignItems(ui.Center).Children(func() {
		if label != "" {
			caption(c, label)
		}
		ui.RichText(c.Key(key+"-text"), spans...).FillWidth().FontSize(fontTitle).Bold().LineHeight(1.6).TextAlign(ui.Center)
	})
}

// resultRowView is a blank that went wrong: where it was, what was written
// there and what it should have been.
func resultRowView(c *ui.Context, i int, row resultRow) {
	got := row.got
	if got == "" {
		got = "空"
	}
	ui.RichText(c.Key(fmt.Sprintf("result-row-%d", i)),
		ui.Span{Text: row.label + "  ", Color: muted},
		ui.Span{Text: "你填 ", Color: muted},
		ui.Span{Text: got, Color: bad, Background: badSoft, Radius: 4, WavyUnderline: true, DecorationColor: bad},
		ui.Span{Text: "  应为 ", Color: muted},
		ui.Span{Text: row.want, Color: good, Background: goodSoft, Radius: 4, Underline: true, DecorationColor: good},
	).FillWidth().FontSize(fontBody).LineHeight(1.6).TextAlign(ui.Center)
}

// newResult starts a new result on show: it has its own entrance, which plays
// once however often the page is drawn.
func (a *app) newResult() {
	a.resultSerial++
	a.resultAt = time.Time{}
}
