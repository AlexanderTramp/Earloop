package desktop

import (
	"fmt"
	"strings"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func (a *app) homeReviews(c *ui.Context) {
	if a.store == nil {
		return
	}
	now := time.Now()
	year, month, day := now.Date()
	c.After(time.Until(time.Date(year, month, day+1, 0, 0, 0, 0, now.Location())))
	keys := a.dailyReviewKeys(study.ReviewDay(now))
	if len(keys) > 0 {
		label := fmt.Sprintf("今日复习 · %d 句", len(keys))
		if a.review.daily != nil && a.review.daily.day == study.ReviewDay(now) && !a.review.daily.finished() {
			label = fmt.Sprintf("继续复习 · %d 句", len(keys))
		}
		button(c, "home-review-start", label, "headphones", secondaryButton).Height(heightLarge).OnClick(func() { a.startReview(keys, true, false) })
	}
}

func (a *app) studyReviewAction(c *ui.Context) {
	if a.store == nil || a.item() == nil || a.segment().ID == "" {
		return
	}
	card := a.currentReviewCard()
	if card.Prompt.End <= card.Prompt.Start {
		return
	}
	if card.Status == study.ReviewPending || card.Status == study.ReviewHard {
		msg := "已加入复习"
		if card.Status == study.ReviewHard {
			msg = "已放入难句"
		} else if card.Due == study.ReviewDay(time.Now())+1 {
			msg = "已加入复习 · 明天再听"
		}
		button(c, "study-review-remove", "移出复习", "", secondaryButton).Height(heightLarge).Padding(0, space2).FontSize(fontTitle).Tooltip(msg).OnClick(func() {
			card.Status = study.ReviewRemoved
			a.saveReviews([]study.SentenceReview{card}, nil)
		})
	} else {
		button(c, "study-review-add", "加入复习", "", secondaryButton).Height(heightLarge).Padding(0, space2).FontSize(fontTitle).OnClick(func() {
			card.Manual, card.HardRetest, card.StuckDays = true, false, 0
			card.Schedule(time.Now())
			a.saveReviews([]study.SentenceReview{card}, nil)
		})
	}
}

// reviewPage is a round heard from the focus page, which has no sidebar: the
// round takes the page's place under its header band, as in every other page.
func (a *app) reviewPage(c *ui.Context) {
	headerTopBand(c, space4)
	dragBand(c, "review-band", topBarHeight)
	a.reviewPanel(c)
}

// reviewPanel is a round of review shown in the page itself, the way the
// grammar page shows one analysis: a centred card with its way back, the kind
// of round and how far it is, so no page of its own opens.
func (a *app) reviewPanel(c *ui.Context) {
	r := a.review.round
	if p := r.audio.player; p != nil && p.Video() != nil {
		coveredVideo(c.Key("review-hidden-video"), p.Video(), "复习原声载入")
	}
	ui.Scroll(c.Key("review-scroll")).Grow(1).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			ui.Column(c).Width(grammarDetailWidth).Padding(space1, 0, space5, 0).Children(func() {
				panel(c.Key("review-card")).FillWidth().Gap(space4).Children(func() {
					ui.Row(c.Key("review-header")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
						iconAction(c, "review-leave", "返回", "back").OnClick(a.closeReview)
						ui.Text(c, reviewHeading(r)).FontSize(fontTitle).Bold()
						ui.Box(c).Grow(1)
						if !r.finished() {
							timecode(c, fmt.Sprintf("第 %d / %d 句", r.index+1, len(r.keys)))
						}
					})
					if !r.finished() {
						ui.Box(c.Key("review-progress")).FillWidth().Height(3).Shrink(0).Radius(2).Clip().Children(func() {
							ui.Progress(c, float64(r.index)/float64(max(len(r.keys), 1))).FillWidth().Height(3).Label("本轮进度")
						})
					}
					a.reviewRoundView(c, r)
				})
			})
		})
	})
}

// reviewHeading names the kind of round in the page header.
func reviewHeading(r *reviewRound) string {
	switch {
	case r.coaching:
		return "难句练习"
	case r.daily:
		return "今日复习"
	}
	return "错句重练"
}

func (a *app) reviewList(c *ui.Context) {
	day := study.ReviewDay(time.Now())
	var cards []study.SentenceReview
	for _, card := range a.review.cards {
		if card.Status != study.ReviewDone && card.Status != study.ReviewRemoved {
			if i, _ := a.reviewEpisode(card.ReviewKey); i >= 0 {
				cards = append(cards, card)
			}
		}
	}
	due := a.dailyReviewKeys(day)
	ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(space1).Children(func() {
			ui.Text(c, "复习清单").FontSize(fontHeading).Bold()
			caption(c, fmt.Sprintf("共 %d 句 · 今天要听 %d 句", len(cards), len(due)))
		})
		button(c, "review-import", "从过去的听写找错句", "", secondaryButton).Height(heightLarge).OnClick(a.importReviewMistakes)
		if len(due) > 0 {
			button(c, "review-list-start", fmt.Sprintf("开始今日复习 · %d 句", len(due)), "headphones", primaryButton).Height(heightLarge).OnClick(func() { a.startReview(due, true, false) })
		}
	})
	if len(cards) == 0 {
		note(c, "还没有待复习的句子。练习中出现的错句会收录到这里。")
		return
	}
	cols := a.cardColumns(c, reviewCardMinWidth, 3)
	rows := cardRows(len(cards), cols)
	a.review.list.Key = func(i int) any { return cards[rows[i][0]].ReviewKey }
	staggeredList(c, "review-list", &a.review.list, len(rows), 0, func(i int, entry listEntry) {
		first := cards[rows[i][0]]
		cardGrid(c, "review-cards-"+reviewCardID(first), cols).Children(func() {
			for column, card := range cards[rows[i][0]:rows[i][1]] {
				el := entry.apply(listCard(c, "review-card-"+reviewCardID(card)), i, column, cols)
				a.reviewListRow(c, el, card, day)
			}
		})
	}).Grow(1).FillWidth()
}

// reviewCardMinWidth keeps a sentence and where it comes from readable on a
// card: narrower windows get fewer columns.
const reviewCardMinWidth float32 = 420

// reviewCardID names a card by the sentence it holds.
func reviewCardID(card study.SentenceReview) string {
	return card.EpisodeID + "/" + card.Version + "/" + card.SegmentID
}

// reviewListRow is one sentence to review: the sentence itself, where it comes
// from and when it is due, with the ways to act on it in one row.
func (a *app) reviewListRow(c *ui.Context, el ui.Element, card study.SentenceReview, day int) {
	i, valid := a.reviewEpisode(card.ReviewKey)
	status := "待复习"
	switch {
	case !valid:
		status = "原句已变更"
	case card.Status == study.ReviewHard:
		status = "难句"
	case card.Archived(day):
		status = "以前的错句"
	case card.Ready(day):
		status = "今日到期"
	case card.Due == day+1:
		status = "明天复测"
	}
	ep := a.items[i].Episode
	el.Gap(space3).Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			a.thumb(c, a.episodeThumb(ep), "headphones", libraryThumbWidth, libraryThumbHeight)
			ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
				ui.Text(c, card.Prompt.Text).FontSize(fontTitle).Bold().FillWidth().MaxLines(2)
				caption(c, fmt.Sprintf("%s · %s · %s", status, ep.Title, clock(card.Prompt.Start))).SingleLine()
			})
		})
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Wrap().Children(func() {
			key := []study.ReviewKey{card.ReviewKey}
			if valid && card.Status == study.ReviewHard {
				button(c, "review-list-coach", "练这句难句", "", primaryButton).Height(heightLarge).OnClick(func() { a.startReview(key, false, true) })
			} else if valid {
				button(c, "review-list-rehear", "重听原句", "play", secondaryButton).Height(heightLarge).OnClick(func() { a.startReview(key, false, false) })
			}
			if valid && card.Archived(day) {
				button(c, "review-list-restore", "重新加入", "", secondaryButton).Height(heightLarge).OnClick(func() {
					card.Manual = true
					card.Schedule(time.Now())
					a.saveReviews([]study.SentenceReview{card}, nil)
				})
			}
			button(c, "review-list-remove", "移出复习", "", secondaryButton).Height(heightLarge).OnClick(func() {
				card.Status = study.ReviewRemoved
				a.saveReviews([]study.SentenceReview{card}, nil)
			})
		})
	})
}

func (a *app) reviewRoundView(c *ui.Context, r *reviewRound) {
	if r.finished() {
		ui.Text(c, "本轮已结束").FontSize(fontHeading).Bold()
		button(c, "review-round-done", "返回原页面", "", primaryButton).OnClick(a.closeReview)
		return
	}
	card, found := a.reviewCard(r.key())
	i, valid := a.reviewEpisode(r.key())
	if !valid || !found || card.Status == study.ReviewRemoved || r.audio.err != "" {
		msg := r.audio.err
		if msg == "" {
			msg = "这句已从当前复习中移出。"
		}
		note(c, msg)
		if i >= 0 && r.audio.err != "" {
			button(c, "review-source", "返回素材", "", secondaryButton).OnClick(func() {
				a.closeReview()
				if a.practiceActive() {
					a.exitFocus()
				}
				a.continueStudying(i)
			})
		}
		button(c, "review-skip-unavailable", "跳过", "", secondaryButton).OnClick(a.nextReview)
		return
	}
	ui.Column(c.Key(r.key())).FillWidth().Gap(space4).Children(func() {
		a.reviewQuestion(c, r, card)
	})
}

func (a *app) reviewQuestion(c *ui.Context, r *reviewRound, card study.SentenceReview) {
	showPrompt := r.revealed || r.coaching && !r.hidePrompt
	ready := r.audio.player != nil && r.audio.player.Ready()
	if !ready {
		caption(c, "正在准备原声…")
	}
	if showPrompt {
		if r.grade != nil {
			if recovered := recoveredReviewText(r.before, r.grade); recovered != "" {
				note(c, recovered)
			}
			if diff := gradeDiff(*r.grade); diff != "" {
				note(c, "这次的差异 · "+diff)
			} else if r.independent {
				note(c, "这次独立听写通过。")
			} else {
				note(c, "这次重练答对了。")
			}
		} else if r.coaching && card.Baseline != nil {
			note(c, gradeDiff(*card.Baseline))
		}
		ui.Text(c, card.Prompt.Text).FontSize(fontTitle).Bold().FillWidth()
	} else {
		ui.TextAreaBase(c.Key("review-answer"), &r.answer).FillWidth().MinHeight(100).MaxLength(2000).AutoFocus().
			Label("复习听写答案").Placeholder("写下听到的英文…").FontSize(fontTitle).LineHeight(lineHeight).
			Padding(space3).Background(canvas).Border(1, line).Radius(radiusControl)
	}
	// Every button of the task is in this one row: listening on the left, what
	// to do with the sentence on the right.
	ui.Row(c.Key("review-actions")).FillWidth().Gap(space2).AlignItems(ui.Center).Wrap().Children(func() {
		button(c, "review-listen", "播放原句", "play", secondaryButton).Height(heightLarge).Disabled(!ready).OnClick(func() {
			r.audio.play(card.Prompt.Start, card.Prompt.End, 1)
		})
		if showPrompt {
			button(c, "review-context", "听前后文", "", secondaryButton).Height(heightLarge).Disabled(!ready).OnClick(func() {
				r.audio.play(max(0, card.Prompt.Start-4), card.Prompt.End+4, 1)
			})
			if r.coaching {
				button(c, "review-slow", "慢速听原句", "", secondaryButton).Height(heightLarge).Disabled(!ready).OnClick(func() {
					r.audio.play(card.Prompt.Start, card.Prompt.End, 0.8)
				})
			}
		}
		button(c, "review-pause", "暂停", "", secondaryButton).Height(heightLarge).Disabled(!ready || !r.audio.player.Playing()).OnClick(r.audio.pause)
		ui.Box(c).Grow(1)
		switch {
		case !showPrompt:
			button(c, "review-submit", "检查答案", "check", primaryButton).Height(heightLarge).Disabled(!ready || strings.TrimSpace(r.answer) == "").OnClick(func() { a.finishReviewAnswer(card, false) })
			button(c, "review-reveal", "查看原句", "", secondaryButton).Height(heightLarge).OnClick(func() { a.finishReviewAnswer(card, true) })
			button(c, "review-skip", "跳过", "", secondaryButton).Height(heightLarge).OnClick(a.nextReview)
		case r.coaching:
			button(c, "review-coach-hide", "关字幕再听写", "", primaryButton).Height(heightLarge).OnClick(func() {
				r.audio.pause()
				r.hidePrompt, r.assisted, r.revealed, r.grade, r.answer = true, true, false, nil, ""
			})
			button(c, "review-coach-reschedule", "明天再测一次", "", secondaryButton).Height(heightLarge).OnClick(func() {
				card.HardRetest = true
				card.Schedule(time.Now())
				if a.saveReviews([]study.SentenceReview{card}, nil) {
					a.notice = "已安排明天复测。"
					a.nextReview()
				}
			})
			a.reviewFollowUp(c, card)
		case card.Status == study.ReviewHard:
			button(c, "review-coach-open", "练刚才没听清的地方", "", primaryButton).Height(heightLarge).OnClick(func() { r.coaching = true })
			a.reviewFollowUp(c, card)
		default:
			a.reviewFollowUp(c, card)
		}
	})
}

// reviewFollowUp are the buttons that leave a revealed sentence: on to the
// next one, or out of the review.
func (a *app) reviewFollowUp(c *ui.Context, card study.SentenceReview) {
	label := "继续"
	if card.Status == study.ReviewHard {
		label = "稍后再练"
	}
	button(c, "review-next", label, "next", secondaryButton).Height(heightLarge).OnClick(a.nextReview)
	button(c, "review-remove", "移出复习", "", secondaryButton).Height(heightLarge).OnClick(func() {
		card.Status = study.ReviewRemoved
		if a.saveReviews([]study.SentenceReview{card}, nil) {
			a.nextReview()
		}
	})
}
