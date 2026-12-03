package desktop

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"earloop/internal/study"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/ui"
)

// reviewFilter is one choice of the list's filter: every sentence, or those
// in the given buckets.
type reviewFilter struct {
	label   string
	buckets []study.ReviewBucket
}

var reviewFilters = []reviewFilter{
	{label: "全部"},
	{label: "今日到期", buckets: []study.ReviewBucket{study.BucketDue}},
	{label: "等待复测", buckets: []study.ReviewBucket{study.BucketWaiting}},
	{label: "难句", buckets: []study.ReviewBucket{study.BucketHard}},
	{label: "以前的错句", buckets: []study.ReviewBucket{study.BucketArchived}},
}

func (f reviewFilter) matches(card study.SentenceReview, day int) bool {
	return f.buckets == nil || slices.Contains(f.buckets, card.Bucket(day))
}

// reviewFilterWidth fits five labels with their counts in one line.
const reviewFilterWidth float32 = 560

// reviewCardMinWidth keeps a sentence and where it comes from readable on a
// card: narrower windows get fewer columns.
const reviewCardMinWidth float32 = 420

// reviewRules is the schedule in one paragraph, in the order a sentence meets
// it: collected, reviewed, mastered or made hard, archived.
const reviewRules = "听写没写对的句子会自动收录，也可以点「加入复习」。收录后每天复习，每轮最多 5 句：独立写对就毕业，没写对明天再测。多次没写对转入「难句」，可带字幕、听前后文、放慢再练；自动收录的句子超过 14 天没复习，移到「以前的错句」。"

// reviewDeck splits the stored sentences into those the list shows and the
// summary of those that can be reviewed.
func (a *app) reviewDeck(day int) (cards []study.SentenceReview, summary study.ReviewSummary) {
	for _, card := range a.review.cards {
		i, valid := a.reviewEpisode(card.ReviewKey)
		if i < 0 {
			continue
		}
		switch card.Bucket(day) {
		case study.BucketGone:
			continue
		case study.BucketMastered:
			summary.Add(card, day)
			continue
		}
		cards = append(cards, card)
		if valid {
			summary.Add(card, day)
		}
	}
	return cards, summary
}

// earlyReviewKeys lists the waiting sentences closest to their day, for the
// learner who wants to practise before they are due.
func (a *app) earlyReviewKeys(day int) []study.ReviewKey {
	var waiting []study.SentenceReview
	for _, card := range a.review.cards {
		if _, valid := a.reviewEpisode(card.ReviewKey); valid && card.Bucket(day) == study.BucketWaiting {
			waiting = append(waiting, card)
		}
	}
	slices.SortStableFunc(waiting, func(left, right study.SentenceReview) int {
		return cmp.Compare(left.NextDay(day), right.NextDay(day))
	})
	var keys []study.ReviewKey
	for _, card := range waiting[:min(len(waiting), reviewBatchSize)] {
		keys = append(keys, card.ReviewKey)
	}
	return keys
}

// reviewResuming reports whether today's round was started and not finished.
func (a *app) reviewResuming(day int) bool {
	daily := a.review.daily
	return daily != nil && daily.day == day && !daily.finished()
}

func (a *app) reviewList(c *ui.Context) {
	day := study.ReviewDay(time.Now())
	cards, summary := a.reviewDeck(day)
	due := a.dailyReviewKeys(day)
	words, dueWords := a.wordProgress(day)
	ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
			ui.Text(c, "复习清单").FontSize(fontHeading).Bold()
			caption(c, "听写写错的句子，隔天再听一次；独立写对，就算掌握。").MaxLines(2)
		})
		button(c, "review-import", "从过去的听写找错句", "", secondaryButton).Height(heightLarge).
			Tooltip("把以前听写出错、还没进复习的句子加进来").OnClick(a.importReviewMistakes)
	})
	if len(cards) == 0 && summary.Mastered == 0 && words.Due+words.Waiting+words.Mastered == 0 {
		a.reviewEmpty(c)
		return
	}
	a.reviewTask(c, summary, due, words, dueWords, day)
	reviewStats(c, summary)
	ui.Collapsible(c.Key("review-rules"), "复习怎么安排", &a.review.rulesOpen, func() {
		note(c, reviewRules).FillWidth().Margin(space1, 0, 0, 0)
	})
	if len(cards) == 0 {
		note(c, "清单里暂时没有句子。练习中出现的错句会收录到这里。")
		return
	}
	shown := a.reviewFilterBar(c, cards, day)
	if len(shown) == 0 {
		note(c, "这个分类下没有句子。")
		return
	}
	cols := a.cardColumns(c, reviewCardMinWidth, 3)
	rows := cardRows(len(shown), cols)
	a.review.list.Key = func(i int) any { return shown[rows[i][0]].ReviewKey }
	staggeredList(c, "review-list", &a.review.list, len(rows), 0, func(i int, entry listEntry) {
		first := shown[rows[i][0]]
		cardGrid(c, "review-cards-"+reviewCardID(first), cols).Children(func() {
			for column, card := range shown[rows[i][0]:rows[i][1]] {
				el := entry.apply(listCard(c, "review-card-"+reviewCardID(card)), i, column, cols)
				a.reviewListRow(c, el, card, day)
			}
		})
	}).Grow(1).FillWidth()
}

// reviewEmpty is the list before any sentence is collected: where sentences
// come from, the rules, and the way to get the first one.
func (a *app) reviewEmpty(c *ui.Context) {
	ui.Column(c.Key("review-empty")).FillWidth().Gap(space3).AlignItems(ui.Center).Padding(space5, 0).Children(func() {
		ui.Icon(c, icons["headphones"]).Size(28, 28).TextColor(muted)
		ui.Text(c, "还没有待复习的句子").FontSize(fontHeading).Bold()
		note(c, reviewRules).MaxWidth(grammarDetailWidth).TextAlign(ui.Center)
		ui.Row(c).Gap(space2).Children(func() {
			button(c, "review-empty-practice", "去已下载选一集听写", "library", primaryButton).OnClick(func() { a.page = pageLibrary })
			button(c, "review-empty-import", "从过去的听写找错句", "", secondaryButton).Height(heightLarge).OnClick(a.importReviewMistakes)
		})
	})
}

// reviewTask is the card on top of the list: what today asks of the learner
// and the buttons that do it, sentences and saved words each in a round.
func (a *app) reviewTask(c *ui.Context, summary study.ReviewSummary, due []study.ReviewKey, words wordbook.Progress, dueWords []string, day int) {
	finished := a.review.daily != nil && a.review.daily.day == day && a.review.daily.finished()
	heading, detail := reviewTaskText(summary, words, len(due) > 0, finished, day)
	panel(c.Key("review-task")).FillWidth().Gap(space3).Children(func() {
		ui.Text(c, heading).FontSize(fontTitle).Bold()
		note(c, detail).FillWidth()
		if saved := words.Due + words.Waiting + words.Mastered; saved > 0 {
			caption(c, fmt.Sprintf("生词本 · 今日到期 %d · 等待 %d · 已掌握 %d", words.Due, words.Waiting, words.Mastered))
		}
		ui.Row(c.Key("review-task-actions")).FillWidth().Gap(space2).AlignItems(ui.Center).Wrap().Children(func() {
			if len(due) > 0 {
				label := fmt.Sprintf("开始今日复习 · %d 句", len(due))
				if a.reviewResuming(day) {
					label = fmt.Sprintf("继续今日复习 · %d 句", len(due))
				}
				button(c, "review-list-start", label, "headphones", primaryButton).Height(heightLarge).OnClick(func() { a.startReview(due, true, false) })
			}
			if len(dueWords) > 0 {
				style := primaryButton
				if len(due) > 0 {
					style = secondaryButton
				}
				button(c, "review-word-start", fmt.Sprintf("复习生词 · %d 个", len(dueWords)), "book", style).Height(heightLarge).OnClick(func() { a.startWordReview(dueWords) })
			}
			if len(due) == 0 && len(dueWords) == 0 {
				if early := a.earlyReviewKeys(day); len(early) > 0 {
					button(c, "review-early", fmt.Sprintf("提前听 %d 句", len(early)), "headphones", secondaryButton).Height(heightLarge).
						Tooltip("提前练习还没到期的句子，不计入复习进度").OnClick(func() { a.startReview(early, false, false) })
				}
			}
		})
	})
}

// reviewTaskText names what today holds: a heading and one sentence of detail.
func reviewTaskText(summary study.ReviewSummary, words wordbook.Progress, due, finishedToday bool, day int) (heading, detail string) {
	sentences := fmt.Sprintf("每轮最多 %d 句：先听原声，凭耳朵写下来，交卷后对照上次漏写的词。独立写对的句子就毕业了。", reviewBatchSize)
	spelling := "生词看释义和例句写单词，写对就隔更久再问，连续写对 5 次算掌握。"
	next := cmp.Or(reviewNextText(summary, day), wordNextText(words, day))
	switch {
	case due && words.Due > 0:
		return fmt.Sprintf("今天有 %d 句、%d 个生词要复习", summary.Due, words.Due), sentences + spelling
	case due:
		return fmt.Sprintf("今天有 %d 句要复习", summary.Due), sentences
	case words.Due > 0:
		return fmt.Sprintf("今天有 %d 个生词要复习", words.Due), spelling
	case finishedToday:
		return "今天的复习完成了", cmp.Or(next, "明天有新的错句时会再提醒你。")
	case next != "":
		return "今天没有要复习的内容", next + "想先练，可以提前听几句。"
	case summary.Hard > 0:
		return "今天没有要复习的内容", "下面的难句可以随时练。"
	}
	return "今天没有要复习的内容", "清单里的内容都已处理，新的错句和生词会自动收录。"
}

// reviewNextText says when the next waiting sentences come back.
func reviewNextText(summary study.ReviewSummary, day int) string {
	return nextBatchText(summary.NextDay, summary.NextCount, "句", day)
}

// wordNextText says when the next waiting words are asked.
func wordNextText(words wordbook.Progress, day int) string {
	return nextBatchText(words.NextDay, words.NextCount, "个生词", day)
}

func nextBatchText(nextDay, count int, unit string, day int) string {
	if nextDay == 0 {
		return ""
	}
	when := "明天"
	if days := nextDay - day; days > 1 {
		when = fmt.Sprintf("%d 天后", days)
	}
	return fmt.Sprintf("下一批：%s %d %s。", when, count, unit)
}

// reviewStats is the count of sentences in each state that matters, side by
// side, so the learner sees where they stand.
func reviewStats(c *ui.Context, summary study.ReviewSummary) {
	ui.Grid(c.Key("review-stats")).Columns(4).Gap(space3).FillWidth().Children(func() {
		reviewStat(c, "review-stat-due", summary.Due, "今日到期")
		reviewStat(c, "review-stat-waiting", summary.Waiting, "等待复测")
		reviewStat(c, "review-stat-hard", summary.Hard, "难句")
		reviewStat(c, "review-stat-mastered", summary.Mastered, "已掌握")
	})
}

func reviewStat(c *ui.Context, key string, count int, label string) {
	ui.Column(c.Key(key)).Padding(space3, space4).Gap(space1).Background(surface).Border(1, line).Radius(radiusCard).Label(fmt.Sprintf("%s %d 句", label, count)).Children(func() {
		ui.Text(c, strconv.Itoa(count)).FontSize(fontHeading).Bold().SingleLine()
		caption(c, label).SingleLine()
	})
}

// reviewFilterBar is the segmented filter of the list, each choice with its
// count. It returns the sentences of the chosen one.
func (a *app) reviewFilterBar(c *ui.Context, cards []study.SentenceReview, day int) []study.SentenceReview {
	labels := make([]string, len(reviewFilters))
	for i, filter := range reviewFilters {
		n := 0
		for _, card := range cards {
			if filter.matches(card, day) {
				n++
			}
		}
		labels[i] = fmt.Sprintf("%s %d", filter.label, n)
	}
	segmentedChoice(c.Key("review-filter"), "按状态筛选", &a.review.filter, labels, reviewFilterWidth, fontSmall)
	var shown []study.SentenceReview
	for _, card := range cards {
		if reviewFilters[a.review.filter].matches(card, day) {
			shown = append(shown, card)
		}
	}
	return shown
}

// reviewCardID names a card by the sentence it holds.
func reviewCardID(card study.SentenceReview) string {
	return card.EpisodeID + "/" + card.Version + "/" + card.SegmentID
}

// reviewStatusText says where a sentence stands in one phrase.
func reviewStatusText(card study.SentenceReview, valid bool, day int) string {
	if !valid {
		return "原句已变更"
	}
	switch card.Bucket(day) {
	case study.BucketHard:
		return "难句"
	case study.BucketArchived:
		return "以前的错句"
	case study.BucketDue:
		return "今日到期"
	}
	if days := card.NextDay(day) - day; days > 1 {
		return fmt.Sprintf("%d 天后复测", days)
	}
	return "明天复测"
}

// missedWordsShown caps the words a card lists from the last attempt.
const missedWordsShown = 6

// missedWords lists the words the last attempt left out, so a card says why
// the sentence is in the list.
func missedWords(grade *study.Grade) string {
	if grade == nil {
		return ""
	}
	var words []string
	for _, change := range grade.Changes {
		if change.Kind == "missing" {
			words = append(words, change.Text)
		}
	}
	if len(words) > missedWordsShown {
		return strings.Join(words[:missedWordsShown], "、") + "…"
	}
	return strings.Join(words, "、")
}

// reviewListRow is one sentence to review: the sentence itself, what went
// wrong last time, where it comes from and when it is due, with the ways to
// act on it in one row.
func (a *app) reviewListRow(c *ui.Context, el ui.Element, card study.SentenceReview, day int) {
	i, valid := a.reviewEpisode(card.ReviewKey)
	ep := a.items[i].Episode
	el.Gap(space3).Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			a.thumb(c, a.episodeThumb(ep), "headphones", libraryThumbWidth, libraryThumbHeight)
			ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
				ui.Text(c, card.Prompt.Text).FontSize(fontTitle).Bold().FillWidth().MaxLines(2)
				caption(c, fmt.Sprintf("%s · %s · %s", reviewStatusText(card, valid, day), ep.Title, clock(card.Prompt.Start))).SingleLine()
				if missed := missedWords(card.Baseline); missed != "" {
					caption(c, "上次漏写 · "+missed).SingleLine()
				}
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
