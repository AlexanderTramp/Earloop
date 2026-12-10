package desktop

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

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
		button(c, "study-review-remove", "移出复习", "", groupedButton).Height(heightLarge).Padding(0, space2).FontSize(fontBody).Tooltip(msg).OnClick(func() {
			card.Status = study.ReviewRemoved
			a.saveReviews([]study.SentenceReview{card}, nil)
		})
	} else {
		button(c, "study-review-add", "加入复习", "add-circle", groupedButton).Height(heightLarge).Padding(0, space2).FontSize(fontBody).OnClick(func() {
			card.Manual, card.HardRetest, card.StuckDays = true, false, 0
			card.Schedule(time.Now())
			a.saveReviews([]study.SentenceReview{card}, nil)
		})
	}
}

// reviewPanel is a round of review shown in the page itself, the way the
// grammar page shows one analysis: a centred card with its way back, the kind
// of round and how far it is, so no page of its own opens.
func (a *app) reviewPanel(c *ui.Context) {
	if w := a.review.words; w != nil {
		a.reviewFrame(c, "生词复习", w.position(), w.progress(), func() { a.wordRoundView(c, w) })
		return
	}
	r := a.review.round
	if p := r.audio.player; p != nil && p.Video() != nil {
		coveredVideo(c.Key("review-hidden-video"), p.Video(), "复习原声载入")
	}
	position, progress := "", 0.0
	if !r.finished() {
		// A sentence counts as soon as its answer is saved, so the last one
		// fills the bar on its result, and the next adds nothing twice.
		done := r.index
		if r.answered {
			done++
		}
		position, progress = fmt.Sprintf("第 %d / %d 句", r.index+1, len(r.keys)), float64(done)/float64(max(len(r.keys), 1))
	}
	a.reviewFrame(c, reviewHeading(r), position, progress, func() { a.reviewRoundView(c, r) })
}

// reviewFrame is the card every round is shown in: its way back, the kind of
// round, how far it is (nothing once finished, when position is empty) and
// the body.
func (a *app) reviewFrame(c *ui.Context, heading, position string, progress float64, body func()) {
	ui.Scroll(c.Key("review-scroll")).Grow(1).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			ui.Column(c).Width(grammarDetailWidth).Padding(space1, 0, space5, 0).Children(func() {
				panel(c.Key("review-card")).FillWidth().Gap(space4).Children(func() {
					ui.Row(c.Key("review-header")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
						iconAction(c, "review-leave", "返回", "back").OnClick(a.closeReview)
						ui.Text(c, heading).FontSize(fontTitle).Bold()
						ui.Box(c).Grow(1)
						if position != "" {
							timecode(c, position)
						}
					})
					if position != "" {
						ui.Box(c.Key("review-progress")).FillWidth().Height(3).Shrink(0).Radius(2).Clip().Children(func() {
							ui.Progress(c, progress).FillWidth().Height(3).Label("本轮进度")
						})
					}
					body()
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

func (a *app) reviewRoundView(c *ui.Context, r *reviewRound) {
	if r.finished() {
		if r.celebrate && r.celebrateAt.IsZero() {
			r.celebrateAt = c.Now()
		}
		ui.Text(c, "本轮已结束").FontSize(fontHeading).Bold()
		note(c, reviewRoundSummary(r)).FontSize(fontTitle)
		reviewRoundStats(c, r)
		more := a.moreDueKeys(r)
		if len(more) > 0 {
			note(c, fmt.Sprintf("今天还有 %d 句到期。", a.dueSentences(r))).FontSize(fontBody)
		}
		_, words := a.wordProgress(study.ReviewDay(time.Now()))
		primary := func(on bool) buttonStyle {
			if on {
				return primaryButton
			}
			return secondaryButton
		}
		ui.Row(c.Key("review-round-actions")).Gap(space2).Wrap().Children(func() {
			if len(more) > 0 {
				button(c, "review-round-more", fmt.Sprintf("接着复习 %d 句", len(more)), "", primaryButton).OnClick(func() {
					a.closeReview()
					a.startReview(more, true, false)
				})
			}
			if len(words) > 0 {
				button(c, "review-round-words", fmt.Sprintf("接着复习 %d 个生词", len(words)), "", primary(len(more) == 0)).OnClick(func() {
					a.closeReview()
					a.startWordReview(words)
				})
			}
			button(c, "review-round-done", "返回原页面", "", primary(len(more) == 0 && len(words) == 0)).OnClick(a.closeReview)
		})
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

// reviewRoundStats shows what a round put right as numbers: the sentences
// written right on their own and the words missed last time that were
// written right. A round that put nothing right shows none.
func reviewRoundStats(c *ui.Context, r *reviewRound) {
	type stat struct {
		key, label string
		count      int
	}
	stats := []stat{{"mastered", "句独立写对", r.outcome.mastered}, {"corrected", "个词纠正", r.outcome.corrected}}
	if r.outcome.mastered == 0 && r.outcome.corrected == 0 {
		return
	}
	ui.Row(c.Key("review-round-stats")).Gap(space3).Children(func() {
		for _, s := range stats {
			if s.count == 0 {
				continue
			}
			ui.Row(c.Key("review-stat-"+s.key)).Gap(space2).AlignItems(ui.Center).Padding(space2, space3).Border(1, line).Radius(radiusControl).Children(func() {
				ui.Text(c, fmt.Sprint(s.count)).FontSize(fontHeading).Bold().TextColor(good)
				ui.Text(c, s.label).FontSize(fontBody)
			})
		}
	})
}

// reviewRoundSummary tells what a finished round led to.
func reviewRoundSummary(r *reviewRound) string {
	t := r.outcome
	var parts []string
	if t.mastered > 0 {
		parts = append(parts, fmt.Sprintf("%d 句独立写对，已掌握", t.mastered))
	}
	if t.retest > 0 {
		parts = append(parts, fmt.Sprintf("%d 句明天再测", t.retest))
	}
	if t.hard > 0 {
		parts = append(parts, fmt.Sprintf("%d 句转入难句", t.hard))
	}
	if t.corrected > 0 {
		parts = append(parts, fmt.Sprintf("纠正了 %d 个上次漏写的词", t.corrected))
	}
	if len(parts) == 0 {
		return "这一轮没有计入复习进度。"
	}
	summary := strings.Join(parts, "，") + "。"
	if t.hard > 0 {
		summary += "难句可以在复习清单里随时练。"
	}
	return summary
}

// reviewInstruction says what to do with the sentence now, so a round never
// starts from a bare text box. A revealed sentence needs none: its outcome
// says what happens next.
func reviewInstruction(r *reviewRound) string {
	switch {
	case r.coaching && !r.hidePrompt:
		return "带着字幕多听几遍，可以听前后文或放慢速度；听懂了再关字幕写一遍。"
	case r.revealed:
		return ""
	case r.coaching:
		return "字幕已关，凭耳朵写下这句。"
	case r.daily:
		return "听原声，写下听到的英文。独立写对，这句就毕业；没写对，明天再测一次。"
	}
	return "听原声，写下听到的英文。这是自由重练，不影响复习安排。"
}

// reviewOutcome tells what this answer did to the sentence's schedule, so the
// learner knows whether it comes back.
func reviewOutcome(r *reviewRound, card study.SentenceReview) string {
	switch {
	case r.coaching:
		return "难句练习不计入进度，可安排明天复测"
	case !r.independent:
		return "自由重练，不计入复习进度"
	case card.Status == study.ReviewDone:
		return "已掌握，不再出现在复习里"
	case card.Status == study.ReviewHard:
		return "多次没独立写对，已转入难句"
	}
	return "还没独立写对，明天再测一次"
}

// coachingNote is the line under a hard sentence shown for practice: what
// went wrong last time.
func coachingNote(card study.SentenceReview) string {
	if card.Baseline == nil {
		return ""
	}
	if diff := gradeDiff(*card.Baseline); diff != "" {
		return "上次 · " + diff
	}
	return ""
}

// reviewOrigin names where the sentence comes from and how it has gone.
func reviewOrigin(title string, card study.SentenceReview) string {
	origin := title + " · " + clock(card.Prompt.Start)
	if card.StuckDays > 0 {
		origin += fmt.Sprintf(" · 已有 %d 个复习日没写对", card.StuckDays)
	}
	return origin
}

// reviewTyped follows a change of box i of the answer, as in the dictation.
func (a *app) reviewTyped(r *reviewRound, i int) {
	answer, sound, space := r.slots.edit(i)
	if sound {
		a.typingClick(space)
	}
	r.answer = answer
}

func (a *app) reviewQuestion(c *ui.Context, r *reviewRound, card study.SentenceReview) {
	showPrompt := r.revealed || r.coaching && !r.hidePrompt
	ready := r.audio.player != nil && r.audio.player.Ready()
	if i, _ := a.reviewEpisode(r.key()); i >= 0 && !showPrompt {
		caption(c, reviewOrigin(a.items[i].Episode.Title, card)).MaxLines(2).FillWidth().TextAlign(ui.Center)
	}
	if instruction := reviewInstruction(r); instruction != "" {
		note(c, instruction).FontSize(fontTitle).FillWidth().TextAlign(ui.Center)
	}
	if !ready {
		caption(c, "正在准备原声…").FillWidth().TextAlign(ui.Center)
	}
	showResult := r.revealed && !(r.coaching && !r.hidePrompt)
	if showResult {
		a.reviewResultView(c, r, card)
	} else if showPrompt {
		ui.Text(c, card.Prompt.Text).FontSize(fontTitle).Bold().FillWidth().TextAlign(ui.Center)
		if text := coachingNote(card); text != "" {
			note(c, text).FillWidth().TextAlign(ui.Center)
		}
	} else {
		slotBoxes{
			key: reviewCardID(card), text: card.Prompt.Text, answer: r.answer, state: &r.slots, autoFocus: true,
			change: func(i int) { a.reviewTyped(r, i) },
			submit: func() {
				if ready && strings.TrimSpace(r.answer) != "" {
					a.finishReviewAnswer(card, false)
				}
			},
		}.draw(c)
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
			a.reviewResultActions(c, r, card)
		}
	})
}

// reviewNextLabel names the button that leaves a checked sentence: the next
// sentence, or the end of the round, which is also the end of the review
// when nothing else is due today.
func (a *app) reviewNextLabel(r *reviewRound) string {
	if r.index < len(r.keys)-1 {
		return "下一句"
	}
	if r.daily && !r.coaching && a.dueSentences(r) == 0 {
		if _, words := a.wordProgress(study.ReviewDay(time.Now())); len(words) == 0 {
			return "完成复习"
		}
	}
	return "完成本轮"
}

// dueSentences counts the sentences due today that are not in round r.
func (a *app) dueSentences(r *reviewRound) int {
	day, n := study.ReviewDay(time.Now()), 0
	for _, card := range a.review.cards {
		if !card.Ready(day) || slices.Contains(r.keys, card.ReviewKey) {
			continue
		}
		if _, valid := a.reviewEpisode(card.ReviewKey); valid {
			n++
		}
	}
	return n
}

// moreDueKeys is the next batch of today's review once round r is over: none
// for a round that is not the daily review.
func (a *app) moreDueKeys(r *reviewRound) []study.ReviewKey {
	if !r.daily || r.coaching {
		return nil
	}
	return a.dailyReviewKeys(study.ReviewDay(time.Now()))
}

// reviewResultActions are the buttons of a checked sentence: the one filled
// button goes on, and a sentence that has not graduated can still be taken
// out of the review. The filled button takes the focus, so Enter goes on.
func (a *app) reviewResultActions(c *ui.Context, r *reviewRound, card study.SentenceReview) {
	if card.Status != study.ReviewDone {
		button(c, "review-remove", "移出复习", "", secondaryButton).Height(heightLarge).OnClick(func() {
			card.Status = study.ReviewRemoved
			if a.saveReviews([]study.SentenceReview{card}, nil) {
				a.nextReview()
			}
		})
	}
	button(c, fmt.Sprintf("review-next-%d", r.serial), a.reviewNextLabel(r), "", primaryButton).Height(heightLarge).AutoFocus().OnClick(a.nextReview)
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
