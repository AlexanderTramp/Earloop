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

// homeReviewCard groups each review count with its batch action on one note.
func (a *app) homeReviewCard(c *ui.Context, h homeReview, stretch bool) {
	paper := mix(surface, accentSoft, .8)
	card := ui.Column(c.Key("home-reviews")).FillWidth().Padding(space5).Gap(space5).
		Justify(ui.Center).Radius(space2, space2, 0, space2).Background(paper)
	if stretch {
		// Leave room for the tape at the top of the scroll view.
		card.Grow(1).Margin(space3, 0, 0, 0)
	}
	card.Children(func() {
		reviewNoteHeader(c, paper)
		size := fontHeading
		if stretch && (h.sentences == 0 || h.words == 0) {
			size = fontDisplay
		}
		// Keep a count and its action together if the two batches wrap.
		item := func(key, count, label, glyph string, start func()) {
			ui.Column(c.Key(key)).Center().Gap(space4).Children(func() {
				ui.Text(c, count).FontSize(size).Bold().TextColor(ink).SingleLine()
				button(c, "start", label, glyph, secondaryButton).Height(heightLarge).
					BorderColor(withAlpha(accent, .38)).OnClick(start)
			})
		}
		ui.Row(c).FillWidth().Wrap().Center().Gap(space5).Children(func() {
			if h.sentences > 0 {
				item("sentences", reviewDueText(h.sentences, "句", h.workedSentences),
					reviewAction("句", len(h.keys), h.sentences, h.resumeSentences),
					"headphones", func() { a.startReview(h.keys, true, false) })
			}
			if h.words > 0 {
				item("words", reviewDueText(h.words, "个生词", h.workedWords),
					reviewAction("个生词", len(h.wordIDs), h.words, h.resumeWords),
					"book", func() { a.startWordReview(h.wordIDs) })
			}
		})
	})
}

// reviewNoteHeader heads the review note: its tape, turned corner and title
// wear the accent, the one colour the note needs, on its rose-washed paper.
func reviewNoteHeader(c *ui.Context, paper ui.Color) {
	// The tape and turned corner are part of the paper, outside the tab order.
	ui.Box(c).Attach(ui.AnchorTop, ui.AnchorCenter).Size(4*space5, space4+2).Rotate(-3).
		Background(withAlpha(accent, .23)).IgnoreInput(true).AccessHidden(true)
	ui.Box(c).Absolute().Bottom(0).Right(0).Size(space5, space5).Radius(space1, 0, 0, 0).
		LinearGradient(ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{
			{Color: mix(paper, accent, .17), At: 0},
			{Color: mix(paper, accent, .4), At: .49},
			{Color: canvas, At: .51},
		}}).
		IgnoreInput(true).AccessHidden(true)
	ui.Row(c).FillWidth().Center().Gap(space3).Children(func() {
		rule := func() { ui.Box(c).Grow(1).Height(1).Background(withAlpha(accent, .20)) }
		rule()
		ui.Row(c).AlignItems(ui.Center).Gap(space2).Children(func() {
			ui.Icon(c, icons["review"]).Size(space4, space4).TextColor(accentText())
			ui.Text(c, "今日复习").FontSize(fontTitle).Bold().TextColor(accentText())
		})
		rule()
	})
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
