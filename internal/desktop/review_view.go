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
		button(c, "study-review-remove", "移出复习", "", secondaryButton).Height(heightLarge).Padding(0, space2).FontSize(fontBody).Tooltip(msg).OnClick(func() {
			card.Status = study.ReviewRemoved
			a.saveReviews([]study.SentenceReview{card}, nil)
		})
	} else {
		button(c, "study-review-add", "加入复习", "add-circle", secondaryButton).Height(heightLarge).Padding(0, space2).FontSize(fontBody).OnClick(func() {
			card.Manual, card.HardRetest, card.StuckDays = true, false, 0
			card.Schedule(time.Now())
			a.saveReviews([]study.SentenceReview{card}, nil)
		})
	}
}

// reviewPanel is a round of review shown in the page itself: the dark media
// card beside the task column, with the round's progress and the way back in
// the head. A finished round becomes its result and the way on.
func (a *app) reviewPanel(c *ui.Context) {
	if w := a.review.words; w != nil {
		a.wordPanel(c, w)
		return
	}
	r := a.review.round
	if r == nil {
		return
	}
	if r.finished() {
		if r.celebrate && r.celebrateAt.IsZero() {
			r.celebrateAt = c.Now()
		}
		stats := []completionStat{
			{"独立写对", r.outcome.mastered, "句"},
			{"纠正漏词", r.outcome.corrected, "个"},
		}
		more := a.moreDueKeys(r)
		note := ""
		if len(more) > 0 {
			note = fmt.Sprintf("今天还有 %d 句到期。", a.dueSentences(r))
		}
		a.reviewCompletionScreen(c, reviewHeading(r), len(r.keys), stats, reviewRoundSummary(r), note, more, a.reviewRemainingWords())
		return
	}
	card, found := a.reviewCard(r.key())
	i, valid := a.reviewEpisode(r.key())
	done := r.index
	if r.answered {
		done++
	}
	position := fmt.Sprintf("第 %d / %d 句", r.index+1, len(r.keys))
	a.reviewShell(c, reviewHeaderSpec{
		heading: reviewHeading(r), position: position, done: done, total: len(r.keys),
		backLabel: "返回", onBack: a.closeReview,
	}, func(width, height float32) {
		a.reviewSentenceMedia(c, r, card, found, i, valid, width, height)
	}, func(width, height float32, compact bool) {
		a.reviewRoundTask(c, r, card, found, i, valid, compact)
	})
}

// reviewSentenceMedia builds the dark media card of a sentence round: the
// episode's cover or live video, the real source and time range, the title,
// and the playback controls that drive the round's real audio.
func (a *app) reviewSentenceMedia(c *ui.Context, r *reviewRound, card study.SentenceReview, found bool, i int, valid bool, width, height float32) {
	showPrompt := r.revealed || r.coaching && !r.hidePrompt
	ready := r.audio.player != nil && r.audio.player.Ready()
	playing := ready && r.audio.player.Playing()
	var video *ui.VideoPlayer
	if r.audio.player != nil {
		video = r.audio.player.Video()
	}
	usable := found && valid && card.Status != study.ReviewRemoved
	var ep *study.Episode
	if usable && i >= 0 && i < len(a.items) {
		ep = &a.items[i].Episode
	}
	spec := reviewMediaSpec{width: width, height: height, icon: "headphones", ep: ep, video: video}
	if usable && ep != nil {
		spec.source = reviewSource(*ep)
		spec.title = ep.Title
		if card.Prompt.End > card.Prompt.Start {
			spec.span = clock(card.Prompt.Start) + " – " + clock(card.Prompt.End)
		}
		if !showPrompt && reviewAnswerLeaks(ep.Title, card.Prompt.Text) {
			// The title would give the sentence away: show the safe source
			// name and a neutral cover instead.
			spec.title, spec.source, spec.hidePicture = spec.source, "", true
			if reviewAnswerLeaks(spec.title, card.Prompt.Text) {
				spec.title = "复习原声"
			}
		}
	}
	if ep == nil && video != nil {
		spec.hidePicture = true
	}
	if usable {
		spec.controls = func() {
			if vibrantOn {
				label, glyph := "播放原句", "play"
				click := func() { r.audio.play(card.Prompt.Start, card.Prompt.End, 1) }
				if playing {
					label, glyph = "暂停", "pause"
					click = r.audio.pause
				}
				reviewMediaButton(c, "review-listen", label, glyph, !ready, click)
				if showPrompt {
					reviewMediaButton(c, "review-context", "听前后文", "", !ready, func() {
						r.audio.play(max(0, card.Prompt.Start-4), card.Prompt.End+4, 1)
					})
					if r.coaching {
						reviewMediaButton(c, "review-slow", "慢速听原句", "", !ready, func() {
							r.audio.play(card.Prompt.Start, card.Prompt.End, 0.8)
						})
					}
				}
				return
			}
			reviewMediaButton(c, "review-listen", "播放原句", "play", !ready, func() {
				r.audio.play(card.Prompt.Start, card.Prompt.End, 1)
			})
			if showPrompt {
				reviewMediaButton(c, "review-context", "听前后文", "", !ready, func() {
					r.audio.play(max(0, card.Prompt.Start-4), card.Prompt.End+4, 1)
				})
				if r.coaching {
					reviewMediaButton(c, "review-slow", "慢速听原句", "", !ready, func() {
						r.audio.play(card.Prompt.Start, card.Prompt.End, 0.8)
					})
				}
			}
			reviewMediaIconButton(c, "review-pause", "暂停", "pause", !ready || !playing, r.audio.pause)
		}
	}
	a.reviewMediaCard(c, spec)
}

// reviewRoundTask is the right column of an open sentence round.
func (a *app) reviewRoundTask(c *ui.Context, r *reviewRound, card study.SentenceReview, found bool, i int, valid bool, compact bool) {
	sizes := reviewSizes(c)
	removed := found && card.Status == study.ReviewRemoved
	if !found || !valid || removed || r.audio.err != "" {
		msg := r.audio.err
		if msg == "" {
			msg = "这句已从当前复习中移出。"
		}
		reviewTaskBody(c, "review-task-scroll-unavailable", func() {
			ui.Text(c, msg).FontSize(sizes.body).LineHeight(lineHeight).TextColor(muted)
		})
		reviewActions(c, func() {
			if i >= 0 && r.audio.err != "" {
				button(c, "review-source", "返回素材", "", secondaryButton).OnClick(func() {
					a.closeReview()
					a.continueStudying(i)
				})
			}
			button(c, "review-skip-unavailable", "跳过", "", secondaryButton).OnClick(a.nextReview)
		})
		return
	}
	ready := r.audio.player != nil && r.audio.player.Ready()
	showPrompt := r.revealed || r.coaching && !r.hidePrompt
	showResult := r.revealed && !(r.coaching && !r.hidePrompt)
	scrollKey := fmt.Sprintf("review-task-scroll-%d-%t", r.index, r.revealed)
	reviewTaskBody(c, scrollKey, func() {
		if !showPrompt {
			ui.Text(c, "听写原句").FontSize(fontDisplay).Bold()
			ui.Text(c, reviewInstruction(r)).FillWidth().FontSize(fontTitle).TextColor(muted)
			if card.StuckDays > 0 {
				caption(c, fmt.Sprintf("已有 %d 个复习日没写对", card.StuckDays))
			}
			a.reviewWaveform(c, r, a.items[i].Episode, card)
		}
		if !ready && !showResult {
			caption(c, "正在准备原声…").FillWidth()
		}
		switch {
		case showResult:
			a.reviewResultView(c, r, card)
		case showPrompt:
			if text := coachingNote(card); text != "" {
				ui.Row(c.Key("review-coaching-note")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
					icon(c, "history", 15)
					ui.Text(c, text).FontSize(sizes.body).LineHeight(lineHeight).TextColor(muted)
				})
			}
			ui.RichText(c, reviewPromptSpans(card)...).FillWidth().FontSize(sizes.example).Bold().LineHeight(reviewDisplayLineHeight).LetterSpacing(reviewTracking(sizes.example, card.Prompt.Text))
			if translation := a.reviewTranslation(card); translation != "" {
				ui.Text(c, translation).FillWidth().FontSize(sizes.body).LineHeight(lineHeight).TextColor(muted)
			}
		default:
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
	})
	reviewActions(c, func() {
		switch {
		case !showPrompt:
			button(c, "review-submit", "检查答案", "check", primaryButton).Height(heightLarge).Disabled(!ready || strings.TrimSpace(r.answer) == "").OnClick(func() {
				a.finishReviewAnswer(card, false)
			})
			button(c, "review-reveal", "查看原句", "eye", secondaryButton).Height(heightLarge).OnClick(func() {
				a.finishReviewAnswer(card, true)
			})
			button(c, "review-skip", "跳过", "", secondaryButton).Height(heightLarge).OnClick(a.nextReview)
		case r.coaching:
			button(c, "review-coach-hide", "关字幕再听写", "captions", primaryButton).Height(heightLarge).OnClick(func() {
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

// reviewPromptSpans marks the words missed last time in the hard sentence's
// prompt, with the same wavy bad mark a missed answer uses.
func reviewPromptSpans(card study.SentenceReview) []ui.Span {
	if card.Baseline == nil {
		return []ui.Span{{Text: card.Prompt.Text}}
	}
	tokens := feedbackTokens(card.Prompt.Text, study.WordStates(*card.Baseline, nil))
	spans, _ := resultSpans(tokens, time.Hour, true)
	return spans
}

// reviewAnswerLeaks reports that a title or source would give the sentence
// away: it holds the sentence, or shares two or more of its significant
// words.
func reviewAnswerLeaks(label, answer string) bool {
	label, answer = strings.ToLower(strings.TrimSpace(label)), strings.ToLower(strings.TrimSpace(answer))
	if label == "" || answer == "" {
		return false
	}
	if strings.Contains(answer, label) && len([]rune(label)) >= 4 {
		return true
	}
	seen := map[string]bool{}
	shared := 0
	for _, w := range strings.Fields(label) {
		seen[w] = true
	}
	for _, w := range strings.Fields(answer) {
		w = bareWord(w)
		if len([]rune(w)) < 4 || seen[w] || reviewStopWord(w) {
			continue
		}
		// Count only once per word.
		seen[w] = true
		if strings.Contains(label, w) {
			shared++
		}
	}
	return shared >= 2
}

func reviewStopWord(w string) bool {
	switch w {
	case "this", "that", "these", "those", "with", "from", "have", "will", "your", "they", "them", "then", "than", "there", "their", "what", "when", "where", "which", "while", "about", "after", "before", "into", "over", "under", "some", "more", "very", "just", "also", "here":
		return true
	}
	return false
}

// reviewWordLeaks reports that a title would give a word's answer away.
func reviewWordLeaks(label, word string) bool {
	label, word = strings.ToLower(label), strings.ToLower(strings.TrimSpace(word))
	if label == "" || word == "" {
		return false
	}
	for _, field := range strings.FieldsFunc(label, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '\'')
	}) {
		if field == word {
			return true
		}
	}
	return false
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

// reviewRoundSummary tells what a finished round led to.
func reviewRoundSummary(r *reviewRound) string {
	t := r.outcome
	var parts []string
	if t.retest > 0 {
		parts = append(parts, fmt.Sprintf("%d 句明天再测", t.retest))
	}
	if t.hard > 0 {
		parts = append(parts, fmt.Sprintf("%d 句转入难句", t.hard))
	}
	if len(parts) > 0 {
		return strings.Join(parts, "，") + "。"
	}
	if !r.daily || r.coaching || t.mastered == 0 && t.corrected == 0 {
		return "这一轮没有计入复习进度。"
	}
	return ""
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
		return "听原声，写下你听到的句子。"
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
	var missing []string
	for _, change := range card.Baseline.Changes {
		if change.Kind == "missing" {
			missing = append(missing, change.Text)
		}
	}
	if len(missing) > 0 {
		return "上次漏写了 " + strings.Join(missing, "、")
	}
	if diff := gradeDiff(*card.Baseline); diff != "" {
		return "上次 · " + diff
	}
	return ""
}

// The original title is shown only by the media card, which can hide it
// when it would reveal the answer. The task shows the position in the clip.
func (a *app) reviewWaveform(c *ui.Context, r *reviewRound, ep study.Episode, card study.SentenceReview) {
	d := card.Prompt.End - card.Prompt.Start
	if d <= 0 {
		return
	}
	peaks := a.mediaPeaks(ep, card.Prompt.Start, d, 128)
	elapsed := 0.0
	if p := r.audio.player; p != nil && p.Ready() {
		elapsed = max(0, min(d, p.Position().Seconds()-card.Prompt.Start))
	}
	detailWaveform(c, "review-clip", float32(elapsed/d), false, peaks).FillWidth().Height(64).Margin(space3, 0, 0, 0)
	ui.Row(c).FillWidth().Margin(0, 0, space4, 0).Children(func() {
		caption(c, clock(elapsed))
		ui.Box(c).Grow(1)
		caption(c, clock(d))
	})
}

// reviewTyped follows a change of box i of the answer, as in the dictation.
func (a *app) reviewTyped(r *reviewRound, i int) {
	answer, sound, space := r.slots.edit(i)
	if sound {
		a.typingClick(space)
	}
	r.answer = answer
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
	label := a.reviewNextLabel(r)
	glyph := "next"
	if r.index >= len(r.keys)-1 {
		glyph = "check"
	}
	button(c, fmt.Sprintf("review-next-%d", r.serial), label, glyph, primaryButton).Height(heightLarge).AutoFocus().OnClick(a.nextReview)
	if card.Status != study.ReviewDone {
		button(c, "review-remove", "移出复习", "", secondaryButton).Height(heightLarge).OnClick(func() {
			card.Status = study.ReviewRemoved
			if a.saveReviews([]study.SentenceReview{card}, nil) {
				a.nextReview()
			}
		})
	}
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
