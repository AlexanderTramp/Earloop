package desktop

import (
	"fmt"
	"slices"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// wordBatch is the round of word review started on a day: the words it asked,
// of which those still due are what is left of it.
type wordBatch struct {
	day int
	ids []string
}

// homeReview is what is due on a day, and what the next round of each kind asks.
type homeReview struct {
	// sentences and words are how many are due in all.
	sentences, words int
	// keys and wordIDs are what the next round asks, a batch of the due ones.
	keys    []study.ReviewKey
	wordIDs []string
	// resumeSentences and resumeWords say that a round was started today and
	// left unfinished.
	resumeSentences, resumeWords bool
	// workedSentences and workedWords say that a round was finished today.
	workedSentences, workedWords bool
}

// homeReviewOn counts what is due on day and picks the batches. The
// sentences left in a round that was started and not finished come first.
func (a *app) homeReviewOn(day int) homeReview {
	var h homeReview
	for _, card := range a.review.cards {
		if !card.Ready(day) {
			continue
		}
		if _, valid := a.reviewEpisode(card.ReviewKey); valid {
			h.sentences++
		}
	}
	h.keys = a.dailyReviewKeys(day)
	h.resumeSentences = a.reviewResuming(day)
	h.sentences = max(h.sentences, len(h.keys))
	if daily := a.review.daily; daily != nil && daily.day == day && daily.finished() {
		h.workedSentences = true
	}
	progress, _ := a.wordProgress(day)
	h.words = progress.Due
	h.wordIDs, h.resumeWords = a.wordBatchOn(day)
	h.words = max(h.words, len(h.wordIDs))
	if b := a.review.wordBatch; b != nil && b.day == day && !h.resumeWords {
		h.workedWords = true
	}
	return h
}

// wordBatchOn is the words the next round of word review asks: those left of
// the round started today, or a batch of the due ones.
func (a *app) wordBatchOn(day int) (ids []string, resuming bool) {
	if a.store == nil {
		return nil, false
	}
	if b := a.review.wordBatch; b != nil && b.day == day {
		due := map[string]bool{}
		for _, w := range a.words().Due(day) {
			due[w.ID] = true
		}
		for _, id := range b.ids {
			if due[id] {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			return ids, true
		}
	}
	_, ids = a.wordProgress(day)
	return ids, false
}

// reviewAction is the label of the button that starts a round of review:
// what it asks now, and how it goes on from a round left unfinished.
func reviewAction(unit string, batch int, due int, resuming bool) string {
	switch {
	case resuming:
		return fmt.Sprintf("继续本轮 · 剩 %d %s", batch, unit)
	case due > batch:
		return fmt.Sprintf("先复习 %d %s", batch, unit)
	}
	return fmt.Sprintf("复习 %d %s", batch, unit)
}

// reviewDueText is how many are due, as what is left once a round was done.
func reviewDueText(count int, unit string, worked bool) string {
	if worked {
		return fmt.Sprintf("还剩 %d %s到期", count, unit)
	}
	return fmt.Sprintf("%d %s到期", count, unit)
}

// reviewKnown says that the learner has something to review, or has studied:
// a learner with neither sees no review section.
func (a *app) reviewKnown(day int) bool {
	if len(a.review.cards) > 0 {
		return true
	}
	if a.store != nil {
		if p := a.words().Progress(day); p.Due+p.Waiting+p.Mastered > 0 {
			return true
		}
	}
	for _, item := range a.items {
		if studied(item) {
			return true
		}
	}
	return false
}

// homeReviewState counts what is due today. known is false for a learner with
// nothing to review and nothing studied, who sees no review at all. It also
// wakes the page at midnight, when the day's due set changes.
func (a *app) homeReviewState(c *ui.Context) (h homeReview, known bool) {
	if a.store == nil {
		return h, false
	}
	now := time.Now()
	year, month, day := now.Date()
	c.After(time.Until(time.Date(year, month, day+1, 0, 0, 0, 0, now.Location())))
	today := study.ReviewDay(now)
	if !a.reviewKnown(today) {
		return h, false
	}
	return a.homeReviewOn(today), true
}

// homeReviewCard is the review that is due today: how many sentences and
// words, and the button that starts a batch of each. It wears the hue of
// review.
func (a *app) homeReviewCard(c *ui.Context, h homeReview, stretch bool) {
	tint := roleOf(roleReview)
	card := ui.Column(c.Key("home-reviews")).FillWidth().Padding(space5).Gap(space3).Radius(radiusCard).Background(tint.wash).Border(1, withAlpha(tint.fg, .3))
	if stretch {
		card.FillHeight()
	}
	card.Children(func() {
		homeTag(c, "review-tag", "review", "今日复习", tint.fg)
		if h.sentences > 0 {
			a.homeDue(c, "sentences", reviewDueText(h.sentences, "句", h.workedSentences), tint)
		}
		if h.words > 0 {
			a.homeDue(c, "words", reviewDueText(h.words, "个生词", h.workedWords), tint)
		}
		ui.Row(c).FillWidth().Wrap().Gap(space2).Children(func() {
			if h.sentences > 0 {
				left := len(h.keys)
				label := reviewAction("句", left, h.sentences, h.resumeSentences)
				button(c, "home-review-start", label, "headphones", secondaryButton).Height(heightLarge).OnClick(func() { a.startReview(h.keys, true, false) })
			}
			if h.words > 0 {
				label := reviewAction("个生词", len(h.wordIDs), h.words, h.resumeWords)
				button(c, "home-word-review-start", label, "book", secondaryButton).Height(heightLarge).OnClick(func() { a.startWordReview(h.wordIDs) })
			}
		})
	})
}

// homeDue is one line of what is due, its number large in the hue of review.
func (a *app) homeDue(c *ui.Context, key, text string, tint tint) {
	ui.Text(c.Key("due-"+key), text).FillWidth().FontSize(fontHeading).Bold().TextColor(tint.fg).MaxLines(1)
}

// homeReviewIdle is the review when nothing is due: one quiet line that says
// so, with no card of its own.
func (a *app) homeReviewIdle(c *ui.Context, h homeReview) {
	say := "今天没有到期的复习。"
	if h.workedSentences || h.workedWords {
		say = "今天的复习已完成。"
	}
	ui.Row(c.Key("home-reviews")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icons["check"]).Size(14, 14).TextColor(good)
		ui.Text(c, "今日复习").FontSize(fontBody).Bold()
		note(c, say)
	})
}

// noteWordBatch notes the round of word review started on a day, unless
// it is the one left unfinished.
func (a *app) noteWordBatch(day int, ids []string) {
	if b := a.review.wordBatch; b != nil && b.day == day && len(ids) > 0 && !slices.ContainsFunc(ids, func(id string) bool { return !slices.Contains(b.ids, id) }) {
		return
	}
	a.review.wordBatch = &wordBatch{day: day, ids: slices.Clone(ids)}
}
