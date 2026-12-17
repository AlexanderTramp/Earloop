package desktop

import (
	"fmt"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// completionStat is one real count of a finished review round.
type completionStat struct {
	label string
	count int
	unit  string
}

// reviewCompletionScreen is the finished round (board 37): the segmented
// ring on the dark card shows how much of the round is done, and the task
// column holds what the round came to and what is still due, each with the
// action that continues it. The way out back to the previous page is the
// header's back button, which takes the keyboard focus.
func (a *app) reviewCompletionScreen(c *ui.Context, heading string, total int, stats []completionStat, summary, note string, moreKeys []study.ReviewKey, moreWords []string) {
	position := fmt.Sprintf("%d / %d", total, total)
	a.reviewShell(c, reviewHeaderSpec{
		heading: heading, position: position, done: total, total: total,
		backLabel: "返回原页面", autoFocusBack: true, onBack: a.closeReview,
	}, func(width, height float32) {
		reviewRingCard(c, width, height, total, total)
	}, func(width, height float32, compact bool) {
		a.reviewCompletionTask(c, stats, summary, note, moreKeys, moreWords)
	})
}

// reviewCompletionTask is the right column of a finished round.
func (a *app) reviewCompletionTask(c *ui.Context, stats []completionStat, summary, note string, moreKeys []study.ReviewKey, moreWords []string) {
	sizes := reviewSizes(c)
	ui.Scroll(c.Key("review-completion-scroll")).Grow(1).FillWidth().Children(func() {
		ui.Column(c.Key("review-completion-task")).FillWidth().Padding(space4, space2, space3, 0).Gap(space4).Children(func() {
			ui.Text(c, "本轮成绩").FontSize(sizes.title).Bold().LetterSpacing(reviewTracking(sizes.title, "本轮成绩")).SingleLine()
			reviewCompletionStats(c, sizes, stats)
			if summary != "" {
				ui.Text(c, summary).FontSize(sizes.body).LineHeight(lineHeight).TextColor(muted)
			}
			if len(moreKeys) == 0 && len(moreWords) == 0 {
				if note != "" {
					ui.Text(c, note).FontSize(sizes.body).LineHeight(lineHeight).TextColor(muted)
				}
				return
			}
			divider(c)
			ui.Text(c, "今日剩余").FontSize(fontBody).Bold()
			if note != "" {
				ui.Text(c, note).FontSize(sizes.body).LineHeight(lineHeight).TextColor(muted)
			}
			primary := true
			if len(moreKeys) > 0 {
				ui.Row(c.Key("review-remaining-sentences")).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
					icon(c, "review", 16)
					ui.Text(c, "句子").FontSize(fontBody)
					ui.Box(c).Grow(1)
					style := secondaryButton
					if primary {
						style = primaryButton
					}
					primary = false
					button(c, "review-round-more", fmt.Sprintf("接着复习 %d 句", len(moreKeys)), "play", style).Height(heightLarge).OnClick(func() {
						a.closeReview()
						a.startReview(moreKeys, true, false)
					})
				})
			}
			if len(moreWords) > 0 {
				ui.Row(c.Key("review-remaining-words")).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
					icon(c, "book", 16)
					ui.Text(c, "生词").FontSize(fontBody)
					ui.Box(c).Grow(1)
					style := secondaryButton
					if primary {
						style = primaryButton
					}
					button(c, "review-round-words", fmt.Sprintf("接着复习 %d 个生词", len(moreWords)), "play", style).Height(heightLarge).OnClick(func() {
						a.closeReview()
						a.startWordReview(moreWords)
					})
				})
			}
		})
	})
}

// reviewCompletionStats shows the round's real counts in one row: the count
// and its unit big, the meaning quiet beside it.
func reviewCompletionStats(c *ui.Context, sizes reviewType, stats []completionStat) {
	shown := stats[:0:0]
	for _, s := range stats {
		if s.count > 0 {
			shown = append(shown, s)
		}
	}
	if len(shown) == 0 {
		return
	}
	ui.Row(c.Key("review-round-stats")).FillWidth().Wrap().Gap(space5).AlignItems(ui.End).Children(func() {
		for _, s := range shown {
			ui.RichText(c,
				ui.Span{Text: fmt.Sprintf("%d %s", s.count, s.unit), Size: sizes.word * .62, Weight: 700, Color: ink},
				ui.Span{Text: " " + s.label, Size: sizes.body, Weight: 500, Color: muted},
			).SingleLine()
		}
	})
}

// reviewMoreForCompletion finds what is still due today when a round ends.
func (a *app) reviewRemainingWords() []string {
	_, words := a.wordProgress(study.ReviewDay(time.Now()))
	return words
}
