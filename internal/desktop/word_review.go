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
	ids       []string
	index     int
	answer    string
	slots     dictationSlots // the boxes of the answer, as in the dictation
	revealed  bool
	correct   bool
	gaveUp    bool      // the learner chose 不记得, or left the answer empty
	serial    int       // names the result on show, so each plays its entrance once
	resultAt  time.Time // when the result on show was first drawn
	right     int
	forgotten int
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
}

// wordCloze is the sentence the word came from with the word left out, so the
// sentence still says what to write. A sentence that does not hold the word
// is shown whole.
func wordCloze(w wordbook.Word) string {
	forms := []string{w.Word, w.ID}
	for _, form := range forms {
		if form == "" {
			continue
		}
		re, err := regexp.Compile(`(?i)\b` + regexp.QuoteMeta(form) + `\b`)
		if err == nil && re.MatchString(w.Sentence) {
			return re.ReplaceAllString(w.Sentence, "＿＿＿＿")
		}
	}
	return w.Sentence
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
	book.Answer(w.ID, time.Now(), correct)
	a.saveWords()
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
	r.advance()
}

// wordRoundSummary tells what a finished round led to.
func wordRoundSummary(r *wordRound) string {
	switch {
	case r.right > 0 && r.forgotten > 0:
		return fmt.Sprintf("%d 个写对了，%d 个明天再问。", r.right, r.forgotten)
	case r.right > 0:
		return fmt.Sprintf("%d 个都写对了，间隔会越来越长。", r.right)
	case r.forgotten > 0:
		return fmt.Sprintf("%d 个明天再问。", r.forgotten)
	}
	return "这一轮没有记录答案。"
}

func (a *app) wordRoundView(c *ui.Context, r *wordRound) {
	day := study.ReviewDay(time.Now())
	if r.finished() {
		ui.Text(c, "本轮已结束").FontSize(fontHeading).Bold()
		note(c, wordRoundSummary(r)).FontSize(fontTitle)
		button(c, "review-round-done", "返回原页面", "", primaryButton).OnClick(a.closeReview)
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
		}
		if meaning := wordMeaning(w); meaning != "" {
			ui.Text(c, meaning).FillWidth().FontSize(fontHeading).Bold().TextAlign(ui.Center)
		}
		if r.revealed {
			a.wordAnswerView(c, r, w, day)
		} else {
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
		}
		a.wordRoundActions(c, r, w)
	})
}

// wordAnswerView is a word after its answer: how it went, the word with its
// reading, what was written against it, the sentence it came from in full and
// what the answer did to the word's schedule.
func (a *app) wordAnswerView(c *ui.Context, r *wordRound, w wordbook.Word, day int) {
	res := wordResultOf(w, r.answer, r.correct, r.gaveUp, wordOutcome(w, r.correct, day))
	res.reading = w.IPA
	resultView(c, fmt.Sprintf("word-result-%s-%d", w.ID, r.serial), res, &r.resultAt, true)
}

// wordRoundActions is the one row of a word's task: hearing it on the left,
// what to do with it on the right.
func (a *app) wordRoundActions(c *ui.Context, r *wordRound, w wordbook.Word) {
	ui.Row(c.Key("word-review-actions")).FillWidth().Gap(space2).AlignItems(ui.Center).Wrap().Children(func() {
		if a.canSpeak() {
			label := "听单词"
			if a.playingWordAudio(w.ID, false) {
				label = "停止"
			}
			button(c, "word-review-listen", label, "play", secondaryButton).Height(heightLarge).OnClick(func() { a.speakWordOver(w.ID, w.ID) })
		}
		if r.revealed && w.Sentence != "" {
			if index := a.itemIndex(w.EpisodeID); index >= 0 || a.canSpeak() {
				label := "听例句"
				if a.playingWordAudio(w.ID, true) {
					label = "停止"
				}
				button(c, "word-review-sentence", label, "play", secondaryButton).Height(heightLarge).OnClick(func() { a.playSavedSentenceOver(w, index) })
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
