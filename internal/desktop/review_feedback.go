package desktop

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"earloop/internal/study"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/ui"
)

// resultKind is what a checked sentence of the review came to.
type resultKind int

const (
	// resultMastered is a sentence written right on its own, which graduates.
	resultMastered resultKind = iota
	// resultPassed is a sentence written right that is not counted: a free
	// retry, a hard sentence practised with help, or one heard again.
	resultPassed
	// resultMissed is an answer with words missed or written wrong.
	resultMissed
	// resultRevealed is a sentence whose original was opened instead of an
	// answer.
	resultRevealed
)

// reviewResult is what the review says after a sentence is checked: how it
// went, which words of the sentence to mark, and what happens to it next.
type reviewResult struct {
	kind resultKind
	// title is the headline, detail the one short line under the sentence,
	// and schedule what the review does with the sentence, empty when the
	// headline already says it.
	title, detail, schedule string
	// tokens are the sentence as written, split into runs to colour.
	tokens []feedbackToken
	// recovered are the words missed last time and right now, in the
	// sentence's own spelling.
	recovered []string
	// yours is what the learner wrote, with the words the sentence does not
	// have marked; shown against the original when the answer was missed.
	yours []feedbackToken
	// rows compare missed blanks. A word review keeps its reading and example together.
	rows []resultRow
	word *wordbook.Word
}

// feedbackToken is a run of the original sentence with how its words went.
// Space between words is a token of its own, so the sentence keeps its case,
// punctuation and line breaks.
type feedbackToken struct {
	text  string
	state study.WordState
	// order is the place of a recovered token among the recovered ones, which
	// are lit one after another.
	order int
}

// tone is the colour the kind of result speaks in: good for right, bad for a
// miss, none for a sentence merely looked at.
func (k resultKind) good() bool { return k == resultMastered || k == resultPassed }

// reviewResultOf describes the answer just checked in round r for card, which
// is the card as it was saved.
func reviewResultOf(r *reviewRound, card study.SentenceReview) reviewResult {
	res := reviewResult{}
	switch {
	case r.grade == nil:
		res.kind = resultRevealed
	case r.grade.Passed() && r.independent && card.Status == study.ReviewDone:
		res.kind = resultMastered
	case r.grade.Passed():
		res.kind = resultPassed
	default:
		res.kind = resultMissed
	}
	var states []study.WordState
	if r.grade != nil {
		states = study.WordStates(*r.grade, r.before)
	}
	res.tokens = feedbackTokens(card.Prompt.Text, states)
	var missed []string
	for _, token := range res.tokens {
		switch token.state {
		case study.WordRecovered:
			res.recovered = append(res.recovered, bareWord(token.text))
		case study.WordMissed:
			missed = append(missed, bareWord(token.text))
		}
	}
	var extra []string
	if r.grade != nil {
		extra = study.ExtraWords(*r.grade)
	}
	switch res.kind {
	case resultMastered:
		res.title = "本句已掌握"
		res.detail = "独立写对，一个词不差"
		if len(res.recovered) > 0 {
			res.detail = "上次漏写的 " + wordList(res.recovered) + "，这次都写对了"
		}
	case resultPassed:
		res.title = "写对了"
		res.detail = "重练答对了"
		if len(res.recovered) > 0 {
			res.detail = "上次漏写的 " + wordList(res.recovered) + "，这次写对了"
		}
		res.schedule = reviewOutcome(r, card)
	case resultMissed:
		res.title = "还没写对"
		var parts []string
		if len(res.recovered) > 0 {
			res.title = "有进步"
			parts = append(parts, "上次漏写的 "+wordList(res.recovered)+"，这次写对了")
		}
		if len(missed) > 0 {
			parts = append(parts, "漏写 "+wordList(missed))
		}
		if len(extra) > 0 {
			parts = append(parts, "多写 "+wordList(extra))
		}
		res.detail = strings.Join(parts, "；")
		res.schedule = reviewOutcome(r, card)
		res.yours = answerTokens(r.answer, *r.grade)
	default:
		res.title = "已查看原句"
		res.schedule = reviewOutcome(r, card)
	}
	return res
}

// feedbackTokens splits the sentence into runs: each word, as a run of
// non-space text with its punctuation, and the space between them. states
// holds the state of the sentence's words as the grade counts them (a run may
// hold several, as "that's" is two, or none, as a dash). When the states do
// not fit the sentence the runs are all plain.
func feedbackTokens(text string, states []study.WordState) []feedbackToken {
	var tokens []feedbackToken
	var run strings.Builder
	space := false
	flush := func() {
		if run.Len() > 0 {
			tokens = append(tokens, feedbackToken{text: run.String()})
			run.Reset()
		}
	}
	for _, r := range text {
		if unicode.IsSpace(r) != space {
			flush()
			space = !space
		}
		run.WriteRune(r)
	}
	flush()
	count := 0
	for _, token := range tokens {
		if !unicode.IsSpace([]rune(token.text)[0]) {
			count += len(study.Words(token.text))
		}
	}
	if count != len(states) {
		return tokens
	}
	next, order := 0, 0
	for i, token := range tokens {
		if unicode.IsSpace([]rune(token.text)[0]) {
			continue
		}
		n := len(study.Words(token.text))
		state := study.WordRight
		for _, s := range states[next : next+n] {
			if s == study.WordMissed {
				state = study.WordMissed
			} else if s == study.WordRecovered && state != study.WordMissed {
				state = study.WordRecovered
			}
		}
		next += n
		tokens[i].state = state
		if state == study.WordRecovered {
			tokens[i].order = order
			order++
		}
	}
	return tokens
}

// bareWord is a run of the sentence without the punctuation around it.
func bareWord(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

// resultWordsShown is how many words a line of feedback names.
const resultWordsShown = 3

// wordList names words for a line of feedback: one, two joined by 和, three
// in a list, and more counted after the first three.
func wordList(words []string) string {
	switch n := len(words); {
	case n == 1:
		return words[0]
	case n == 2:
		return words[0] + " 和 " + words[1]
	case n <= resultWordsShown:
		return strings.Join(words[:n-1], "、") + " 和 " + words[n-1]
	}
	return fmt.Sprintf("%s 等 %d 个词", strings.Join(words[:resultWordsShown], "、"), len(words))
}

// Timing of the feedback of a checked sentence, in one place: the whole of it
// is over in about half a second, and the controls work from the first frame.
const (
	// resultLitDelay is when the first recovered word is lit, and resultLitSpan
	// the time all of them share, so that any number light up in time.
	resultLitDelay = 140 * time.Millisecond
	resultLitSpan  = 300 * time.Millisecond
	resultLitStep  = 90 * time.Millisecond
)

// resultBadge pops in with a little spring.
var resultBadge = ui.ElementTransition{
	Duration: 280 * time.Millisecond,
	Enter:    &ui.Motion{Scale: .6, Opacity: 0},
}

// litAt is when the recovered word number order (of count) is lit, counted
// from the moment the result is shown.
func litAt(order, count int) time.Duration {
	step := resultLitStep
	if count > 1 {
		step = min(step, resultLitSpan/time.Duration(count-1))
	}
	return resultLitDelay + time.Duration(order)*step
}

// resultSpans are the spans of the sentence at elapsed time since it was
// shown. A recovered word is lit once its time has come, or at once when the
// learner wants less motion; a missed word is marked from the start.
func resultSpans(tokens []feedbackToken, elapsed time.Duration, still bool) (spans []ui.Span, lit bool) {
	count := 0
	for _, token := range tokens {
		if token.state == study.WordRecovered {
			count++
		}
	}
	lit = true
	for _, token := range tokens {
		span := ui.Span{Text: token.text}
		switch token.state {
		case study.WordMissed:
			span.Color, span.Background, span.Radius = bad, badSoft, 4
			span.WavyUnderline, span.DecorationColor = true, bad
		case study.WordRecovered:
			if still || elapsed >= litAt(token.order, count) {
				span.Color, span.Background, span.Radius = good, goodSoft, 4
				span.Underline, span.DecorationColor = true, good
			} else {
				lit = false
			}
		}
		spans = append(spans, span)
	}
	return spans, lit
}

// toneColors are the colour and the wash of a result's badge.
func (res reviewResult) toneColors() (ink, wash ui.Color) {
	switch {
	case res.kind.good():
		return good, goodSoft
	case res.kind == resultMissed:
		return bad, badSoft
	}
	return muted, well
}

// badgeIcon is the glyph of the badge: a tick for right, a cross for a miss,
// an eye for a sentence only looked at.
func (res reviewResult) badgeIcon() string {
	switch {
	case res.kind.good():
		return "check"
	case res.kind == resultMissed:
		return "close"
	}
	return "eye"
}

// reviewResultView is the sentence just checked: a badge, the headline, the
// original with its words marked, one short line and what happens next. It
// is keyed by the result, so every new result plays its own entrance once.
func (a *app) reviewResultView(c *ui.Context, r *reviewRound, card study.SentenceReview) {
	res := reviewResultOf(r, card)
	if r.resultAt.IsZero() {
		r.resultAt = c.Now()
	}
	still := c.Preferences().ReduceMotion
	spans, lit := resultSpans(res.tokens, c.Now().Sub(r.resultAt), still)
	if !lit {
		c.After(16 * time.Millisecond)
	}
	sizes := reviewSizes(c)
	tone, wash := res.toneColors()
	ui.Column(c.Key(fmt.Sprintf("review-result-%d", r.serial))).FillWidth().Gap(space3).Transition(practiceSwap).Children(func() {
		ui.Row(c.Key("result-head")).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Box(c.Key("result-badge")).Size(40, 40).Shrink(0).Radius(20).Background(wash).Border(1, withAlpha(tone, .35)).Center().Transition(resultBadge).Children(func() {
				ui.Icon(c, icons[res.badgeIcon()]).Size(20, 20).TextColor(tone)
			})
			line := ui.Text(c, res.title).FontSize(sizes.title).Bold().SingleLine().Shrink(0)
			if res.kind != resultRevealed && len(res.recovered) == 0 || res.kind.good() {
				line.TextColor(tone)
			}
			if res.schedule != "" {
				note(c, res.schedule).Grow(1)
			}
		})
		if len(res.yours) > 0 {
			resultLine(c, "result-yours", "你的答案", spansOf(res.yours))
			ui.Row(c.Key("result-original")).FillWidth().Gap(space3).AlignItems(ui.Start).Children(func() {
				note(c, originalLabel(res)).Width(4*fontSmall).Shrink(0).Margin(space1, 0, 0, 0)
				ui.RichText(c.Key("result-original-text"), spans...).Grow(1).FontSize(sizes.example).Bold().LineHeight(reviewDisplayLineHeight).LetterSpacing(reviewTracking(sizes.example, card.Prompt.Text))
			})
		} else {
			ui.RichText(c.Key("result-sentence"), spans...).FillWidth().FontSize(sizes.example).Bold().LineHeight(reviewDisplayLineHeight).LetterSpacing(reviewTracking(sizes.example, card.Prompt.Text))
		}
		if translation := a.reviewTranslation(card); translation != "" {
			ui.Text(c, translation).FillWidth().FontSize(sizes.body).LineHeight(lineHeight).TextColor(muted)
		}
		if res.detail != "" && (res.word == nil || res.schedule != "") {
			ui.Row(c.Key("result-detail")).FillWidth().Gap(space2).AlignItems(ui.Start).Children(func() {
				if res.kind.good() {
					icon(c, "check", 15)
				} else if res.kind == resultMissed {
					icon(c, "close", 15)
				}
				text := ui.Text(c, res.detail).FontSize(sizes.body).LineHeight(lineHeight)
				if res.kind.good() {
					text.TextColor(good)
				}
			})
		}
	})
}
