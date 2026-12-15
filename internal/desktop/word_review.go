package desktop

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"earloop/internal/dict"
	"earloop/internal/study"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/ui"
)

// wordBatchSize is how many words a round of word review asks: a word takes
// seconds, so a round holds more of them than of sentences.
const wordBatchSize = 10

// wordRound is a round of word review: each saved word that is due is shown
// as its meaning and the sentence it came from with the word left out, and
// the learner writes the word.
type wordRound struct {
	pronunciation *wordPronunciation
	ids           []string
	index         int
	answer        string
	slots         dictationSlots // the boxes of the answer, as in the dictation
	revealed      bool
	correct       bool
	gaveUp        bool      // the learner chose 不记得, or left the answer empty
	serial        int       // names the result on show, so each plays its entrance once
	resultAt      time.Time // when the result on show was first drawn
	right         int
	forgotten     int
}

func (r *wordRound) finished() bool { return r.index >= len(r.ids) }

func (r *wordRound) id() string { return r.ids[r.index] }

func (r *wordRound) position() string {
	if r.finished() {
		return ""
	}
	return fmt.Sprintf("第 %d / %d 个", r.index+1, len(r.ids))
}

func (r *wordRound) progress() float64 { return float64(r.index) / float64(max(len(r.ids), 1)) }

func (r *wordRound) advance() {
	r.index++
	r.answer, r.revealed, r.correct, r.gaveUp = "", false, false, false
}

// wordProgress counts the saved words on day and lists the ids a round asks.
func (a *app) wordProgress(day int) (progress wordbook.Progress, due []string) {
	if a.store == nil {
		return progress, nil
	}
	book := a.words()
	for _, w := range book.Due(day) {
		if len(due) == wordBatchSize {
			break
		}
		due = append(due, w.ID)
	}
	return book.Progress(day), due
}

func (a *app) startWordReview(ids []string) {
	if len(ids) == 0 {
		return
	}
	a.noteWordBatch(study.ReviewDay(time.Now()), ids)
	a.showReview()
	a.review.round = nil
	a.review.words = &wordRound{ids: ids}
	a.preparePronunciation(a.review.words)
}

// wordCloze is the sentence the word came from with the word left out, so the
// sentence still says what to write. A sentence that does not hold the word
// is shown whole.
func wordCloze(w wordbook.Word) string {
	if re := wordInSentence(w); re != nil {
		return re.ReplaceAllString(w.Sentence, "＿＿＿＿")
	}
	return w.Sentence
}

// The answer marks exactly the occurrences hidden in the question. Prefer
// the spelling from the source over the dictionary headword.
func wordInSentence(w wordbook.Word) *regexp.Regexp {
	for _, form := range []string{w.Word, w.ID} {
		if form == "" {
			continue
		}
		re, err := regexp.Compile(`(?i)\b` + regexp.QuoteMeta(form) + `\b`)
		if err == nil && re.MatchString(w.Sentence) {
			return re
		}
	}
	return nil
}

func wordExampleSpans(w wordbook.Word, correct bool) []ui.Span {
	tone, wash := accentText(), accentSoft
	if correct {
		tone, wash = good, goodSoft
	}
	re := wordInSentence(w)
	if re == nil {
		return []ui.Span{{Text: w.Sentence}}
	}
	var spans []ui.Span
	end := 0
	for _, match := range re.FindAllStringIndex(w.Sentence, -1) {
		if match[0] > end {
			spans = append(spans, ui.Span{Text: w.Sentence[end:match[0]]})
		}
		spans = append(spans, ui.Span{Text: w.Sentence[match[0]:match[1]], Weight: 600, Color: tone, Background: wash, Radius: 4, Underline: true, DecorationColor: tone})
		end = match[1]
	}
	if end < len(w.Sentence) {
		spans = append(spans, ui.Span{Text: w.Sentence[end:]})
	}
	return spans
}

// wordMeaning is the hint a word is asked by: what it means in its sentence
// when that is known, otherwise the meanings of the dictionary, on one line.
func wordMeaning(w wordbook.Word) string {
	if w.Context != "" {
		return w.Context
	}
	var senses []string
	for _, s := range dict.Senses(w.Meaning) {
		senses = append(senses, s.String())
	}
	return strings.Join(senses, "；")
}

// wordAnswerRight reports whether the answer spells the word, as saved or as
// it appeared in the sentence.
func wordAnswerRight(w wordbook.Word, answer string) bool {
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer != "" && (answer == strings.ToLower(w.ID) || answer == strings.ToLower(w.Word))
}

// wordOutcome tells what the answer did to the word's schedule.
func wordOutcome(w wordbook.Word, correct bool, day int) string {
	switch {
	case !correct:
		return "明天再问一次"
	case w.Mastered:
		return "已掌握，不再复习"
	}
	return fmt.Sprintf("%d 天后再问", w.Due-day)
}

func (a *app) finishWordAnswer(r *wordRound, reveal bool) {
	if r.revealed {
		// The answer is checked: a second click, or Enter, does not check it
		// again or sound again.
		return
	}
	book := a.words()
	w, ok := book.Words[r.id()]
	if !ok {
		return
	}
	correct := !reveal && wordAnswerRight(w, r.answer)
	wasMastered := w.Mastered
	book.Answer(w.ID, time.Now(), correct)
	a.saveWords()
	if !reveal && strings.TrimSpace(r.answer) != "" {
		a.recordOutcomeWordReview(w, correct)
	}
	if !wasMastered {
		if after, ok := book.Words[w.ID]; ok && after.Mastered {
			a.recordOutcomeWord(after)
		}
	}
	a.stopWordAudio()
	r.revealed, r.correct = true, correct
	r.gaveUp = reveal || strings.TrimSpace(r.answer) == ""
	r.serial++
	r.resultAt = time.Time{}
	if correct {
		r.right++
		a.resultCue(soundCorrect)
	} else {
		r.forgotten++
		a.resultCue(soundMissed)
	}
}

func (a *app) nextWord(r *wordRound) {
	a.stopWordAudio()
	r.releasePronunciation()
	r.advance()
	a.preparePronunciation(r)
}

func (a *app) wordRoundView(c *ui.Context, r *wordRound) {
	day := study.ReviewDay(time.Now())
	if r.finished() {
		completionStats(c, completionStat{"写对", r.right, "个"}, completionStat{"明天再问", r.forgotten, "个"})
		if r.right+r.forgotten == 0 {
			note(c, "这一轮没有记录答案。").FillWidth().TextAlign(ui.Center)
		}
		a.reviewCompletionActions(c, nil)
		return
	}
	w, ok := a.words().Words[r.id()]
	if !ok {
		note(c, "这个词已从生词本移除。")
		button(c, "word-review-skip-missing", "跳过", "", secondaryButton).OnClick(func() { a.nextWord(r) })
		return
	}
	ui.Column(c.Key("word-review-" + w.ID)).FillWidth().Gap(space4).Children(func() {
		if !r.revealed {
			note(c, "看释义和例句，写出缺的单词。").FontSize(fontTitle).FillWidth().TextAlign(ui.Center)
			if meaning := wordMeaning(w); meaning != "" {
				ui.Text(c, meaning).FillWidth().FontSize(fontHeading).Bold().TextAlign(ui.Center)
			}
			if w.Sentence != "" {
				ui.Text(c, wordCloze(w)).FillWidth().FontSize(fontTitle).LineHeight(lineHeight).TextAlign(ui.Center)
			}
			slotBoxes{
				key: "word-" + w.ID, text: w.ID, answer: r.answer, state: &r.slots, autoFocus: true,
				change: func(i int) {
					answer, sound, space := r.slots.edit(i)
					if sound {
						a.typingClick(space)
					}
					r.answer = answer
				},
				submit: func() {
					if strings.TrimSpace(r.answer) != "" {
						a.finishWordAnswer(r, false)
					}
				},
			}.draw(c)
		} else {
			a.wordAnswerView(c, r, w, day)
		}
		a.wordRoundActions(c, r, w)
	})
}

// wordAnswerView is a word after its answer: how it went, the word with its
// reading, what was written against it, the sentence it came from in full and
// what the answer did to the word's schedule.
func (a *app) wordAnswerView(c *ui.Context, r *wordRound, w wordbook.Word, day int) {
	res := wordResultOf(w, r.answer, r.correct, r.gaveUp, wordOutcome(w, r.correct, day))
	resultView(c, fmt.Sprintf("word-result-%s-%d", w.ID, r.serial), res, &r.resultAt, true)
}

func (a *app) wordReviewAudioButton(c *ui.Context, key, label, id string, sentence bool, play func()) {
	loading, playing := a.wordAudioState(id, sentence)
	icon := "play"
	if playing {
		label, icon = "停止", "stop"
	}
	a.answerButton(c, key, label, icon, secondaryButton, "准备中", loading).
		Size(96, heightLarge).Center().OnClick(play)
}

// wordRoundActions is the one row of a word's task: hearing it on the left,
// what to do with it on the right.
func (a *app) wordRoundActions(c *ui.Context, r *wordRound, w wordbook.Word) {
	ui.Row(c.Key("word-review-actions")).FillWidth().Gap(space2).AlignItems(ui.Center).Wrap().Children(func() {
		if a.canSpeak() {
			a.wordReviewAudioButton(c, "word-review-listen", "听单词", w.ID, false, func() { a.playReviewWord(r) })
		}
		if r.revealed && w.Sentence != "" {
			if index := a.itemIndex(w.EpisodeID); index >= 0 || a.canSpeak() {
				a.wordReviewAudioButton(c, "word-review-sentence", "听例句", w.ID, true, func() { a.playSavedSentenceOver(w, index) })
			}
		}
		ui.Box(c).Grow(1)
		if r.revealed {
			button(c, "word-review-next", "继续", "next", primaryButton).Height(heightLarge).AutoFocus().OnClick(func() { a.nextWord(r) })
			return
		}
		button(c, "word-review-submit", "检查答案", "check", primaryButton).Height(heightLarge).Disabled(strings.TrimSpace(r.answer) == "").OnClick(func() { a.finishWordAnswer(r, false) })
		button(c, "word-review-reveal", "不记得", "", secondaryButton).Height(heightLarge).OnClick(func() { a.finishWordAnswer(r, true) })
		button(c, "word-review-skip", "跳过", "", secondaryButton).Height(heightLarge).OnClick(func() { a.nextWord(r) })
	})
}

// Keep the two spellings on one line when they fit. Long answers wrap
// within their own group, leaving the example its full reading width.
func wordComparison(c *ui.Context, res reviewResult, spans []ui.Span) {
	w := res.word
	ui.Row(c.Key("word-comparison")).FillWidth().Wrap().Gap(space5).AlignItems(ui.Center).Children(func() {
		if len(res.yours) > 0 {
			ui.Row(c.Key("result-yours")).MaxWidthPercent(100).Gap(space2).AlignItems(ui.Center).Children(func() {
				note(c, "你的答案").Shrink(0)
				ui.RichText(c, spansOf(res.yours)...).FontSize(fontHeading).Bold().LineHeight(lineHeight)
			})
		}
		ui.Row(c.Key("result-original")).MaxWidthPercent(100).Gap(space2).AlignItems(ui.Center).Children(func() {
			if len(res.yours) > 0 {
				note(c, "正确答案").Shrink(0)
			}
			ui.RichText(c, spans...).FontSize(fontHeading).Bold().LineHeight(lineHeight)
			if w.IPA != "" {
				note(c, "/"+w.IPA+"/")
			}
		})
	})
	wordContext(c, *w, false)
}

func wordSuccess(c *ui.Context, key string, res reviewResult) {
	w := res.word
	ui.Column(c.Key(key)).FillWidth().Gap(space3).Children(func() {
		ui.Row(c.Key("result-head")).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Row(c.Key("result-badge")).Shrink(0).AlignItems(ui.Center).Gap(space1).Padding(space2, space3).Radius(radiusControl).Background(goodSoft).Children(func() {
				ui.Icon(c, icons[res.badgeIcon()]).Size(24, 24).TextColor(good)
				ui.Text(c, res.title).Bold().FontSize(fontHeading).TextColor(good)
			})
			ui.Text(c, w.ID).FontSize(fontDisplay).Bold().TextColor(good)
			if w.IPA != "" {
				note(c, "/"+w.IPA+"/").FontSize(fontBody)
			}
			ui.Box(c).Grow(1)
			if res.schedule != "" {
				note(c, res.schedule).Shrink(0)
			}
		})
		ui.Column(c.Key("word-context")).FillWidth().Gap(space2).Transition(practiceSwap).Children(func() {
			wordContext(c, *w, true)
		})
	})
}

func wordContext(c *ui.Context, w wordbook.Word, correct bool) {
	if meaning := wordMeaning(w); meaning != "" {
		ui.Text(c, meaning).FillWidth().FontSize(fontBody).LineHeight(lineHeight)
	}
	if w.Sentence != "" {
		ui.RichText(c, wordExampleSpans(w, correct)...).FillWidth().FontSize(fontTitle).LineHeight(lineHeight)
	}
}
