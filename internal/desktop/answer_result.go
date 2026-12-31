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
	res := reviewResult{schedule: outcome, word: &w}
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

// vibrantResultPalette returns the high-energy semantic colors of a checked
// answer when the vibrant default Earloop theme is active.
func vibrantResultPalette(res reviewResult) (fg, soft, chipBg, border, wash, lineCol ui.Color, grad ui.LinearGradient, lip ui.Color) {
	tone, classicWash := res.toneColors()
	fg, soft, chipBg, border, wash, lineCol, lip = tone, classicWash, classicWash, withAlpha(tone, .35), classicWash, tone, withAlpha(tone, .4)
	grad = ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: tone, At: 0}, {Color: tone, At: 1}}}
	if !vibrantOn || !vibrantDefaultTheme {
		return
	}
	switch {
	case res.kind.good():
		if appDark {
			fg, soft, chipBg = ui.Hex("#6EE7B7"), withAlpha(ui.Hex("#10B981"), .18), withAlpha(ui.Hex("#10B981"), .22)
			border, wash, lineCol = withAlpha(ui.Hex("#10B981"), .36), withAlpha(ui.Hex("#10B981"), .09), ui.Hex("#34D399")
			lip = withAlpha(ui.Hex("#047857"), .70)
		} else {
			fg, soft, chipBg = ui.Hex("#047857"), ui.Hex("#ECFDF5"), ui.Hex("#D1FAE5")
			border, wash, lineCol = ui.Hex("#A7F3D0"), ui.Hex("#F3FDF9"), ui.Hex("#10B981")
			lip = vibrantMintLip
		}
		grad = ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: ui.Hex("#10B981"), At: 0}, {Color: ui.Hex("#059669"), At: 1}}}
	case res.kind == resultMissed:
		if appDark {
			fg, soft, chipBg = ui.Hex("#FDA4AF"), withAlpha(ui.Hex("#E11D48"), .18), withAlpha(ui.Hex("#E11D48"), .24)
			border, wash, lineCol = withAlpha(ui.Hex("#FB7185"), .38), withAlpha(ui.Hex("#E11D48"), .09), ui.Hex("#FB7185")
			lip = ui.Hex("#881337")
		} else {
			fg, soft, chipBg = ui.Hex("#E11D48"), ui.Hex("#FFF1F2"), ui.Hex("#FFE4E6")
			border, wash, lineCol = ui.Hex("#FECDD3"), ui.Hex("#FFF7F9"), ui.Hex("#E11D48")
			lip = ui.Hex("#9F1239")
		}
		grad = ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: ui.Hex("#FB7185"), At: 0}, {Color: ui.Hex("#E11D48"), At: 1}}}
	default:
		if appDark {
			fg, soft, chipBg = ui.Hex("#DDD6FE"), withAlpha(ui.Hex("#FFFFFF"), .10), withAlpha(ui.Hex("#FFFFFF"), .12)
			border, wash, lineCol = withAlpha(ui.Hex("#FFFFFF"), .16), withAlpha(ui.Hex("#FFFFFF"), .05), ui.Hex("#C4B5FD")
			lip = withAlpha(ui.Hex("#000000"), .35)
		} else {
			fg, soft, chipBg = vibrantSecondaryText(), vibrantLavender, vibrantLavender
			border, wash, lineCol = ui.Hex("#DDD6FE"), ui.Hex("#F8F6FF"), vibrantViolet
			lip = ui.Hex("#DDD6FE")
		}
		grad = ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: soft, At: 0}, {Color: soft, At: 1}}}
	}
	return
}

// vibrantResultSpans mirrors resultSpans timing with rounded vibrant pill
// highlights so filled blanks glow right where their slots stood.
func vibrantResultSpans(tokens []feedbackToken, elapsed time.Duration, still bool) ([]ui.Span, bool) {
	if !vibrantOn || !vibrantDefaultTheme {
		return resultSpans(tokens, elapsed, still)
	}
	count := 0
	for _, token := range tokens {
		if token.state == study.WordRecovered {
			count++
		}
	}
	okFg, okBg, okLine := ui.Hex("#047857"), ui.Hex("#D1FAE5"), ui.Hex("#10B981")
	missFg, missBg, missLine := ui.Hex("#E11D48"), ui.Hex("#FFE4E6"), ui.Hex("#E11D48")
	if appDark {
		okFg, okBg, okLine = ui.Hex("#6EE7B7"), withAlpha(ui.Hex("#10B981"), .22), ui.Hex("#34D399")
		missFg, missBg, missLine = ui.Hex("#FDA4AF"), withAlpha(ui.Hex("#E11D48"), .24), ui.Hex("#FB7185")
	}
	lit := true
	spans := make([]ui.Span, 0, len(tokens))
	for _, token := range tokens {
		span := ui.Span{Text: token.text}
		switch token.state {
		case study.WordMissed:
			span.Weight = 700
			span.Color, span.Background, span.Radius = missFg, missBg, 8
			span.PaddingX, span.PaddingY = 6, 2
			span.WavyUnderline, span.DecorationColor = true, missLine
		case study.WordRecovered:
			if still || elapsed >= litAt(token.order, count) {
				span.Weight = 700
				span.Color, span.Background, span.Radius = okFg, okBg, 8
				span.PaddingX, span.PaddingY = 6, 2
				span.Underline, span.DecorationColor = true, okLine
			} else {
				lit = false
			}
		}
		spans = append(spans, span)
	}
	return spans, lit
}

// resultView is the result of a checked answer: its badge and headline, the
// original with its words marked, what the learner wrote against it, the lines
// of what went wrong and what happens next. Compact results use a smaller
// badge. The key and first display time keep the entrance from replaying.
func resultView(c *ui.Context, key string, res reviewResult, at *time.Time, compact bool) {
	resultViewIn(c, key, res, at, compact, false)
}

// resultViewCentered draws a checked result that replaces a centered prompt
// (such as 听音选词 / 听音填空), preserving the prompt's font size, alignment
// and rounded tray container.
func resultViewCentered(c *ui.Context, key string, res reviewResult, at *time.Time, compact bool) {
	resultViewIn(c, key, res, at, compact, true)
}

func resultViewIn(c *ui.Context, key string, res reviewResult, at *time.Time, compact, centered bool) {
	// A correct single word needs no stagger. Keep the verdict at full
	// opacity from the first frame while the supporting text enters.
	if res.word != nil && res.kind.good() {
		wordSuccess(c, key, res)
		return
	}
	if at.IsZero() {
		*at = c.Now()
	}
	still := c.Preferences().ReduceMotion
	spans, lit := vibrantResultSpans(res.tokens, c.Now().Sub(*at), still)
	if !lit {
		c.After(16 * time.Millisecond)
	}
	if vibrantOn && res.word == nil {
		fg, _, chipBg, border, wash, _, grad, lip := vibrantResultPalette(res)
		headGap := float32(space3)
		if compact {
			headGap = space2 + 2
		}
		ui.Column(c.Key(key)).FillWidth().Gap(space3).AlignItems(ui.Center).Transition(practiceSwap).Children(func() {
			head := ui.Row(c.Key("result-head")).FillWidth().Gap(headGap).AlignItems(ui.Center).Justify(ui.Center)
			head.Children(func() {
				size := float32(42)
				if compact {
					size = 34
				}
				badge := ui.Box(c.Key("result-badge")).Size(size, size).Shrink(0).Radius(size / 2).Center().Transition(resultBadge)
				iconFg := onAccent
				if res.kind == resultRevealed {
					badge.Background(chipBg).Border(1, border).Shadow(0, 2, 0, 0, lip)
					iconFg = fg
				} else {
					badge.LinearGradient(grad).Shadow(0, 2, 0, 0, lip).Shadow(0, 6, 14, 0, withAlpha(border, .55))
				}
				badge.Children(func() {
					ui.Icon(c, icons[res.badgeIcon()]).Size(size/2, size/2).TextColor(iconFg)
				})
				line := ui.Text(c, res.title).FontSize(fontHeading).Bold().SingleLine().Shrink(0)
				if res.kind != resultRevealed && len(res.recovered) == 0 || res.kind.good() {
					line.TextColor(fg)
				}
				var pillText string
				if res.schedule != "" {
					pillText = res.schedule
				} else if compact && res.detail != "" {
					pillText = res.detail
				}
				if pillText != "" {
					pillBg, pillBd, pillFg := vibrantLightWell, vibrantBorder(), muted
					if appDark {
						pillBg, pillBd, pillFg = withAlpha(ui.Hex("#FFFFFF"), .08), withAlpha(ui.Hex("#FFFFFF"), .16), ui.Hex("#DDD6FE")
					}
					ui.Row(c).Padding(3, 10).Radius(999).Background(pillBg).Border(1, pillBd).Shrink(1).MinWidth(0).Children(func() {
						ui.Text(c, pillText).FontSize(fontSmall).TextColor(pillFg).MaxLines(2)
					})
				}
			})

			padY, padX := float32(14), float32(16)
			textSize := float32(fontTitle + 2)
			if centered {
				padY, padX = 14, 14
				textSize = fontTitle + 3
			}
			ui.Column(c.Key("result-tray")).FillWidth().Padding(padY, padX).Gap(space3).Radius(16).
				Background(wash).Border(1, border).AlignItems(ui.Center).Children(func() {
				if len(res.yours) > 0 {
					resultLine(c, "result-yours", "你的答案", spansOf(res.yours))
					resultLine(c, "result-original", originalLabel(res), spans)
				} else {
					ui.RichText(c.Key("result-original-text"), spans...).FillWidth().
						FontSize(textSize).LineHeight(1.7).TextAlign(ui.Center)
				}
				if len(res.rows) > 0 {
					ui.Box(c).FillWidth().Height(1).Background(withAlpha(border, .8))
					ui.Column(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
						for i, row := range res.rows {
							vibrantResultRowView(c, i, row)
						}
					})
				}
			})
			if res.detail != "" && (!compact || res.schedule != "") {
				ui.Text(c, res.detail).FontSize(fontBody).LineHeight(lineHeight).FillWidth().TextAlign(ui.Center)
			}
		})
		return
	}
	tone, wash := res.toneColors()
	ui.Column(c.Key(key)).FillWidth().Gap(space2).Transition(practiceSwap).Children(func() {
		ui.Row(c.Key("result-head")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			size := float32(44)
			if compact {
				size = 36
			}
			ui.Box(c.Key("result-badge")).Size(size, size).Shrink(0).Radius(size/2).Background(wash).Border(1, withAlpha(tone, .35)).Center().Transition(resultBadge).Children(func() {
				ui.Icon(c, icons[res.badgeIcon()]).Size(size/2, size/2).TextColor(tone)
			})
			line := ui.Text(c, res.title).FontSize(fontHeading).Bold().SingleLine().Shrink(0)
			if res.kind != resultRevealed && len(res.recovered) == 0 || res.kind.good() {
				line.TextColor(tone)
			}
			if res.schedule != "" {
				note(c, res.schedule).Grow(1)
			} else if compact && res.detail != "" {
				note(c, res.detail).Grow(1)
			}
		})
		if res.word != nil {
			wordComparison(c, res, spans)
			return
		}
		if len(res.yours) > 0 {
			resultLine(c, "result-yours", "你的答案", spansOf(res.yours))
		}
		resultLine(c, "result-original", originalLabel(res), spans)
		for i, row := range res.rows {
			resultRowView(c, i, row)
		}
		if res.detail != "" && (!compact || res.schedule != "") {
			ui.Text(c, res.detail).FontSize(fontBody).LineHeight(lineHeight).FillWidth()
		}
	})
}

func vibrantResultRowView(c *ui.Context, i int, row resultRow) {
	got := row.got
	if got == "" {
		got = "空"
	}
	okFg, okBg, okLine := ui.Hex("#047857"), ui.Hex("#D1FAE5"), ui.Hex("#10B981")
	missFg, missBg, missLine := ui.Hex("#E11D48"), ui.Hex("#FFE4E6"), ui.Hex("#E11D48")
	if !vibrantDefaultTheme {
		okFg, okBg, okLine = good, goodSoft, good
		missFg, missBg, missLine = bad, badSoft, bad
	} else if appDark {
		okFg, okBg, okLine = ui.Hex("#6EE7B7"), withAlpha(ui.Hex("#10B981"), .22), ui.Hex("#34D399")
		missFg, missBg, missLine = ui.Hex("#FDA4AF"), withAlpha(ui.Hex("#E11D48"), .24), ui.Hex("#FB7185")
	}
	ui.Row(c.Key(fmt.Sprintf("result-row-%d", i))).FillWidth().Gap(space2).Justify(ui.Center).AlignItems(ui.Center).Wrap().Children(func() {
		note(c, row.label).Bold().Shrink(0)
		ui.RichText(c,
			ui.Span{Text: "你填 ", Color: muted},
			ui.Span{Text: got, Weight: 700, Color: missFg, Background: missBg, Radius: 6, PaddingX: 5, PaddingY: 1, WavyUnderline: true, DecorationColor: missLine},
			ui.Span{Text: "  应为 ", Color: muted},
			ui.Span{Text: row.want, Weight: 700, Color: okFg, Background: okBg, Radius: 6, PaddingX: 5, PaddingY: 1, Underline: true, DecorationColor: okLine},
		).FontSize(fontBody).LineHeight(1.6)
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

// Labels share a four-character column so wrapped sentences and corrections
// begin at the same edge as the line above.
func resultLine(c *ui.Context, key, label string, spans []ui.Span) {
	ui.Row(c.Key(key)).FillWidth().Gap(space3).AlignItems(ui.Start).Children(func() {
		if label != "" {
			note(c, label).Width(4*fontSmall).Shrink(0).Margin(space1, 0, 0, 0)
		}
		ui.RichText(c.Key(key+"-text"), spans...).Grow(1).FontSize(fontTitle).Bold().LineHeight(1.6)
	})
}

// resultRowView is a blank that went wrong: where it was, what was written
// there and what it should have been.
func resultRowView(c *ui.Context, i int, row resultRow) {
	got := row.got
	if got == "" {
		got = "空"
	}
	ui.Row(c.Key(fmt.Sprintf("result-row-%d", i))).FillWidth().Gap(space3).Children(func() {
		note(c, row.label).Width(4 * fontSmall).Shrink(0)
		ui.RichText(c,
			ui.Span{Text: "你填 ", Color: muted},
			ui.Span{Text: got, Color: bad, Background: badSoft, Radius: 4, WavyUnderline: true, DecorationColor: bad},
			ui.Span{Text: "  应为 ", Color: muted},
			ui.Span{Text: row.want, Color: good, Background: goodSoft, Radius: 4, Underline: true, DecorationColor: good},
		).Grow(1).FontSize(fontBody).LineHeight(1.6)
	})
}

// newResult starts a new result on show: it has its own entrance, which plays
// once however often the page is drawn.
func (a *app) newResult() {
	a.resultSerial++
	a.resultAt = time.Time{}
}
