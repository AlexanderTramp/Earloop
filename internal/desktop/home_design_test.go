package desktop

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/ui"
)

var homeSizes = [][2]int{{1340, 900}, {1120, 760}}

// hoverShows moves the pointer over a button and reports whether the text
// then appears in a tooltip.
func hoverShows(t *testing.T, tt *ui.Tester, button, text string) bool {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, button)
	if !ok {
		t.Fatalf("no button %q", button)
	}
	tt.Move(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Advance(time.Second)
	tt.Frame()
	_, shown := tt.AccessByRole(ui.RoleTooltip, text)
	return shown || tt.HasText(text)
}

// The card says the title first, then the source and the way of practising,
// then where the learner is, and has one action that does not change with the
// progress; the sentences are counted as the study page counts them.
func TestHomeCardSaysWhereTheLearnerIsOnce(t *testing.T) {
	for _, size := range homeSizes {
		a := homeActionApp(t)
		title := a.items[0].Episode.Title
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()

		// Nothing practised yet.
		if !tt.HasText("全篇第 1 / 5 句 · 00:00") || tt.HasText("继续练习") || tt.HasText("挑一份素材") {
			t.Fatalf("%v: a fresh episode: %v", size, tt.Texts())
		}
		homeAction(t, tt, "开始练习 5 句")
		titleAt, _ := tt.Find(title)
		sourceAt, _ := tt.Find("Synthetic silent audio")
		progressAt, _ := tt.Find("全篇第 1 / 5 句 · 00:00")
		button := homeAction(t, tt, "开始练习 5 句")
		if !(progressAt.Y < titleAt.Y && titleAt.Y < sourceAt.Y && sourceAt.Y < button.Bounds.Y) {
			t.Fatalf("%v: position, title, source and action must come in that order: %v %v %v %v", size, titleAt, sourceAt, progressAt, button.Bounds)
		}
		saveScreenshot(t, tt, "home-card-fresh", size)

		// Left in the middle: the source carries the way of practising.
		a.items[0].Session.SegmentID, a.items[0].Session.Position = "2", 4
		tt.Frame()
		homeAction(t, tt, "从这里练 4 句")
		if !tt.HasText("Synthetic silent audio · 带字幕听") || !tt.HasText("全篇第 2 / 5 句 · 00:04") {
			t.Fatalf("%v: a resumed episode: %v", size, tt.Texts())
		}

		// A round going on: the round and the episode are told apart, and the
		// action is the same whatever the progress.
		a.items[0].Session.Round = &study.Round{Start: "2", Size: 4}
		var width float32
		for _, at := range []string{"2", "3", "4"} {
			a.items[0].Session.SegmentID = at
			tt.Frame()
			start := homeAction(t, tt, "继续本轮")
			if width != 0 && start.Bounds.W != width {
				t.Fatalf("%v: the action changed width with the progress", size)
			}
			width = start.Bounds.W
			if tt.HasText("自由精听") {
				t.Fatalf("%v: a round going on is not left for free practice from here", size)
			}
		}
		a.items[0].Session.SegmentID, a.items[0].Session.Position = "3", 9
		tt.Frame()
		if !tt.HasText("本轮第 2 / 4 句 · 全篇第 3 句 · 00:09") {
			t.Fatalf("%v: a round going on: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "home-card-round", size)

		// The learner has left it: it is named, and free practice stays on offer.
		a.items[0].Session.Round = &study.Round{Start: "3", Size: 3}
		a.items[0].Session.SegmentID, a.items[0].Session.Position = "1", 0
		tt.Frame()
		homeAction(t, tt, "回到本轮")
		homeAction(t, tt, "自由精听")
		if !tt.HasText("已离开本轮 · 全篇第 1 句 · 00:00") {
			t.Fatalf("%v: a round left: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "home-card-away", size)
		studyClick(t, tt, "自由精听")
		if a.page != pageStudy || a.item().Session.Round == nil || a.item().Session.Round.Start != "3" || a.index() != 0 {
			t.Fatalf("%v: free practice must open the page where it was left, with the round untouched: page %d", size, a.page)
		}
	}
}

// The numbers of the card are those of whole sentences, which are fewer than
// the subtitle blocks when a sentence spans some.
func TestHomeCardCountsWholeSentencesLikeTheStudyPage(t *testing.T) {
	a := studyApp(t)
	texts := []string{"I believe that", "we should leave now.", "Second one is here.", "Then the third part of", "another sentence arrives.", "Fourth is short.", "Fifth is short.", "Sixth is short."}
	segments := make([]study.Segment, len(texts))
	for i, text := range texts {
		segments[i] = study.Segment{ID: fmt.Sprint(i + 1), Start: float64(3 * i), End: float64(3 * (i + 1)), Text: text}
	}
	item := a.item()
	item.Episode.Segments, item.Episode.TranscriptVersion = segments, "merged-v1"
	a.invalidatePracticeUnits()
	units := a.sentenceUnits()
	if len(units) >= len(segments) {
		t.Fatalf("the fixture must merge blocks: %d sentences of %d blocks", len(units), len(segments))
	}
	// The learner is on the block "another sentence arrives.", the fifth.
	third := unitIndexAt(units, 4) + 1
	item.Session.SegmentID, item.Session.Position = "5", 12
	a.startRound(5, false)
	a.page = pageHome
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	want := fmt.Sprintf("全篇第 %d 句", third)
	if !tt.HasText("本轮第 1 / ") || !strings.Contains(strings.Join(tt.Texts(), "\n"), want) {
		t.Fatalf("the card must count sentences, %q expected: %v", want, tt.Texts())
	}
	studyClick(t, tt, "继续本轮")
	tt.Frame()
	if !strings.Contains(a.roundStatus(), want) {
		t.Fatalf("the study page counts differently: %q", a.roundStatus())
	}
}

// The navigation island and the player bar float over the home page: the
// page fills the window, its content scrolls underneath both bars, and its
// end comes to rest above the player bar.
func TestHomeScrollsUnderFloatingChrome(t *testing.T) {
	a := studyApp(t)
	base := a.items[0]
	for i := 1; i < 5; i++ {
		it := base
		it.Episode.ID = fmt.Sprint("home-float-", i)
		it.Episode.Title = fmt.Sprintf("Floating poster %d", i)
		it.Session.SegmentID = it.Episode.Segments[0].ID
		it.Session.Position = 1
		it.Updated = base.Updated + int64(i)
		a.items = append(a.items, it)
	}
	a.page = pageHome
	const width, height = 1120, 560
	tt := newTester(a, width, height)
	settle(tt)
	var scroll ui.Rect
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RoleScroll && n.Bounds.H > height-2 && n.Bounds.W > 600 {
			scroll = n.Bounds
		}
	}
	if scroll.H == 0 {
		t.Fatalf("the home scroll should fill the window under the floating bars: %v", scroll)
	}
	playlist, ok := tt.AccessByRole(ui.RoleButton, "播放列表")
	if !ok {
		t.Fatal("the floating player bar is missing")
	}
	barTop := centerY(playlist.Bounds) - playerBarHeight/2
	if playlist.Bounds.Y < height-playerBarHeight-space3 {
		t.Fatalf("the player bar must sit at the window's foot: %v", playlist.Bounds)
	}
	// Scroll to the end: the last poster comes to rest above the player bar,
	// while the content above has moved under the floating navigation island.
	tt.Scroll(width/2, height/2, 0, 2000)
	settle(tt)
	last, ok := tt.Find("Floating poster 1")
	if !ok || bottom(last) > barTop-space4+1 {
		t.Fatalf("the last poster must end above the player bar: %v, bar %.0f", last, barTop)
	}
	hero, ok := tt.Find("Floating poster 4")
	if ok && hero.Y > 90 {
		t.Fatalf("the scrolled content should pass under the navigation island: %v", hero)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "首页"); !ok {
		t.Fatal("the navigation island must stay over the scrolled page")
	}
}

// dueCards puts n sentences of the open episode into review, due today.
func dueCards(t *testing.T, a *app, n int) []study.ReviewKey {
	t.Helper()
	ep := a.item().Episode
	today := study.ReviewDay(time.Now())
	var cards []study.SentenceReview
	var keys []study.ReviewKey
	for i := 0; i < n; i++ {
		seg := ep.Segments[i]
		key := study.ReviewKey{EpisodeID: ep.ID, Version: ep.TranscriptVersion, SegmentID: seg.ID}
		cards = append(cards, study.SentenceReview{ReviewKey: key, Prompt: reviewPromptSnapshot(seg), Status: study.ReviewPending, Due: today - 1, Activity: int64(100 - i)})
		keys = append(keys, key)
	}
	if !a.saveReviews(cards, nil) {
		t.Fatal(a.err)
	}
	return keys
}

// Today's review says how many are due and how many the next round asks;
// leaving a round half way and finishing one are told from each other, and so
// is a day with nothing due from a day that was worked through.
func TestHomeReviewSeparatesWhatIsDueFromTheBatch(t *testing.T) {
	for _, size := range homeSizes {
		a, _ := longRoundApp(t)
		keys := dueCards(t, a, 8)
		a.page = pageHome
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		for _, text := range []string{"今日复习", "8 句到期", "先复习 5 句"} {
			if !tt.HasText(text) {
				t.Fatalf("%v: lacks %q: %v", size, text, tt.Texts())
			}
		}
		saveScreenshot(t, tt, "home-review-due", size)

		studyClick(t, tt, "先复习 5 句")
		daily := a.review.daily
		if daily == nil || len(daily.keys) != 5 {
			t.Fatalf("%v: the batch holds %v", size, daily)
		}
		// Two of the five heard, and the review left.
		for _, key := range keys[:2] {
			card, _ := a.reviewCard(key)
			card.Seen = study.ReviewDay(time.Now())
			a.saveReviews([]study.SentenceReview{card}, nil)
		}
		daily.index = 2
		a.closeReview()
		a.page = pageHome
		tt.Frame()
		if !tt.HasText("6 句到期") || !tt.HasText("继续本轮 · 剩 3 句") {
			t.Fatalf("%v: a round left half way: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "home-review-resume", size)

		// The five are done: three are left of the eight.
		for _, key := range keys[:5] {
			card, _ := a.reviewCard(key)
			card.Seen = study.ReviewDay(time.Now())
			a.saveReviews([]study.SentenceReview{card}, nil)
		}
		daily.index = len(daily.keys)
		tt.Frame()
		if !tt.HasText("还剩 3 句到期") || !tt.HasText("复习 3 句") || tt.HasText("先复习") {
			t.Fatalf("%v: after a batch: %v", size, tt.Texts())
		}

		// All done.
		for _, key := range keys[5:] {
			card, _ := a.reviewCard(key)
			card.Seen = study.ReviewDay(time.Now())
			a.saveReviews([]study.SentenceReview{card}, nil)
		}
		tt.Frame()
		if !tt.HasText("今天的复习已完成。") || tt.HasText("今天没有到期的复习。") {
			t.Fatalf("%v: a day worked through: %v", size, tt.Texts())
		}
	}
}

func TestHomeReviewRowsPairEachCountWithItsAction(t *testing.T) {
	for _, size := range homeSizes {
		a := studyApp(t)
		dueCards(t, a, 1)
		a.page = pageHome
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.SetTitleBar(macBar)
		settle(tt)
		checkRow := func(count, action string) {
			t.Helper()
			label, ok := tt.Find(count)
			b := homeAction(t, tt, action).Bounds
			if !ok || label.Y < b.Y-1 || bottom(label) > bottom(b)+1 ||
				label.X < b.X-1 || label.X+label.W > b.X+b.W+1 || bottom(b) > float32(size[1]) {
				t.Fatalf("%v: %q and %q must share one review row: %v %v", size, count, action, label, b)
			}
		}
		checkRow("1 句到期", "复习 1 句")
		saveScreenshot(t, tt, "home-review-note", size)

		a.words().Save(wordbook.Word{ID: "short", Word: "short", Meaning: "短的", Sentence: "One short passage."}, time.Now().AddDate(0, 0, -3))
		a.saveWords()
		settle(tt)
		checkRow("1 句到期", "复习 1 句")
		checkRow("1 个生词到期", "复习 1 个生词")
		saveScreenshot(t, tt, "home-review-note-both", size)
		for range len(tt.AccessAll()) {
			if tt.Focused("复习 1 句") {
				break
			}
			tt.Key(0, ui.KeyTab)
		}
		if !tt.Focused("复习 1 句") {
			t.Fatalf("%v: sentence review is unreachable by Tab", size)
		}
		tt.Key(0, ui.KeyTab)
		if !tt.Focused("复习 1 个生词") {
			t.Fatalf("%v: word review must follow sentence review", size)
		}
		tt.Key(0, ui.KeyEnter)
		if a.review.words == nil || a.review.words.id() != "short" {
			t.Fatalf("%v: Enter did not open the word review", size)
		}
	}
}

func TestHomeReviewTellsNothingDueFromWorkDone(t *testing.T) {
	a := homeActionApp(t)
	a.page = pageHome
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	// An episode was practised, and nothing was ever put into review.
	a.items[0].Session.Opened = true
	tt.Frame()
	if !tt.HasText("今日复习") || !tt.HasText("今天没有到期的复习。") || tt.HasText("今天的复习已完成。") {
		t.Fatalf("nothing is due: %v", tt.Texts())
	}
}

// Words are asked like sentences: the number due, the batch, what is left of
// a round left half way and of the day.
func TestHomeReviewCountsWordsLikeSentences(t *testing.T) {
	for _, size := range homeSizes {
		a := studyApp(t)
		now := time.Now()
		for i := 0; i < 12; i++ {
			id := fmt.Sprintf("word%02d", i)
			a.words().Save(wordbook.Word{ID: id, Word: id, Meaning: "n. 词", Sentence: "We can practise one short passage."}, now.AddDate(0, 0, -3))
		}
		a.saveWords()
		a.page = pageHome
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		for _, text := range []string{"12 个生词到期", "先复习 10 个生词"} {
			if !tt.HasText(text) {
				t.Fatalf("%v: lacks %q: %v", size, text, tt.Texts())
			}
		}
		studyClick(t, tt, "先复习 10 个生词")
		r := a.review.words
		if r == nil || len(r.ids) != 10 {
			t.Fatalf("%v: the batch holds %v", size, r)
		}
		for i := 0; i < 4; i++ {
			a.finishWordAnswer(r, true)
			r.advance()
		}
		a.closeReview()
		a.page = pageHome
		tt.Frame()
		if !tt.HasText("8 个生词到期") || !tt.HasText("继续本轮 · 剩 6 个生词") {
			t.Fatalf("%v: a round left half way: %v", size, tt.Texts())
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, "继续本轮 · 剩 6 个生词"); !ok {
			t.Fatalf("access: page %d review open %v texts %v", a.page, a.review.open, tt.Texts())
		}
		studyClick(t, tt, "继续本轮 · 剩 6 个生词")
		r = a.review.words
		if r == nil || len(r.ids) != 6 {
			t.Fatalf("%v: the rest holds %v", size, r)
		}
		for !r.finished() {
			a.finishWordAnswer(r, true)
			r.advance()
		}
		a.closeReview()
		a.page = pageHome
		tt.Frame()
		if !tt.HasText("还剩 2 个生词到期") || !tt.HasText("复习 2 个生词") {
			t.Fatalf("%v: after the batch: %v", size, tt.Texts())
		}
	}
}

// A learner with nothing sees no review section.
func TestHomeHidesTheReviewOfAnEmptyLibrary(t *testing.T) {
	a := homeActionApp(t)
	a.items, a.closed = nil, true
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if tt.HasText("今日复习") || tt.HasText("今天没有到期的复习。") {
		t.Fatalf("an empty library has nothing to review: %v", tt.Texts())
	}
}

func recentFixture(t *testing.T, a *app, n int) {
	t.Helper()
	main := a.items[0]
	main.Session.Opened = true
	a.items[0] = main
	for i := 1; i <= n; i++ {
		other := main
		other.Episode.ID = fmt.Sprintf("other-%d", i)
		other.Episode.Title = fmt.Sprintf("Another practised episode number %d", i)
		other.Updated = main.Updated - int64(i)
		other.Session.Opened = true
		a.items = append(a.items, other)
		saveHomeItem(t, a, other)
	}
}

// Recent learning shows up to five other practised episodes in one poster row.
func TestHomeRecentRowsStayCompactInsideTheWindow(t *testing.T) {
	for _, size := range homeSizes {
		a := homeActionApp(t)
		recentFixture(t, a, 6)
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		ys := map[int]int{}
		var right float32
		for i := 1; i <= 5; i++ {
			card, ok := tt.AccessByRole(ui.RoleButton, fmt.Sprintf("打开 Another practised episode number %d", i))
			if !ok {
				t.Fatalf("%v: recent row %d is missing", size, i)
			}
			if card.Bounds.H < 208 || bottom(card.Bounds) > float32(size[1])-playerBarHeight {
				t.Fatalf("%v: poster clipped above mini player: %v", size, card.Bounds)
			}
			ys[int(card.Bounds.Y)]++
			right = max(right, card.Bounds.X+card.Bounds.W)
		}
		if len(ys) != 1 {
			t.Fatalf("%v: the five recent rows must be in one poster row: %v", size, ys)
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, "打开 Another practised episode number 6"); ok {
			t.Fatalf("%v: the recent list must stop at five", size)
		}
		if right > float32(size[0]) {
			t.Fatalf("%v: the recent rows run out of the window: %v", size, right)
		}
		if !tt.HasText("查看全部素材库") || !tt.HasText("最近学习") {
			t.Fatalf("%v: the poster heading and library link are missing: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "home-recent", size)
	}
}

// Only episodes the learner practised are listed, and a long title is shown
// whole on hover.
func TestHomeRecentListsOnlyEpisodesThatWerePractised(t *testing.T) {
	a := homeActionApp(t)
	recentFixture(t, a, 2)
	a.items[2].Session.Opened = false
	a.items[2].Session.SegmentID, a.items[2].Session.Position = "1", 0
	a.items[2].Episode.Title = "A downloaded episode that was never opened for practice at all"
	a.items[1].Episode.Title = "A practised episode with a title long enough that it cannot fit on the two lines of a narrow card"
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "打开 "+a.items[2].Episode.Title); ok {
		t.Fatal("an episode that was only downloaded is not a recent one")
	}
	if !hoverShows(t, tt, "打开 "+a.items[1].Episode.Title, a.items[1].Episode.Title) {
		t.Fatal("a long title must be shown whole on hover")
	}
}

// startedOnPage notes the sessions of an old library, which carried no mark
// of having been opened.
func TestStudiedRecognisesSessionsWithoutTheMark(t *testing.T) {
	seg := []study.Segment{{ID: "1", Start: 0, End: 2}, {ID: "2", Start: 2, End: 4}}
	item := library.Item{Episode: study.Episode{Segments: seg}, Session: study.Session{SegmentID: "1"}}
	if studied(item) {
		t.Fatal("an episode that was only imported is not studied")
	}
	for name, change := range map[string]func(*study.Session){
		"opened":  func(s *study.Session) { s.Opened = true },
		"moved":   func(s *study.Session) { s.SegmentID = "2" },
		"played":  func(s *study.Session) { s.Position = 1.5 },
		"drafted": func(s *study.Session) { s.Drafts = map[string]string{"1": "x"} },
		"round":   func(s *study.Session) { s.Rounds = 1 },
	} {
		other := item
		other.Session = study.Session{SegmentID: "1"}
		change(&other.Session)
		if !studied(other) {
			t.Fatalf("%s: the episode was studied", name)
		}
	}
}

// The first lesson shows the real lesson with its source and cover, is
// downloaded in place with progress, can be retried after a failure and can
// be cancelled.
func TestFirstLessonCardShowsTheLessonAndItsDownload(t *testing.T) {
	for _, size := range homeSizes {
		a := homeActionApp(t)
		a.items, a.closed = nil, true
		show, lesson := firstLessonListing()
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		for _, text := range []string{lesson.Title, show.Title + " · " + lesson.Description, "先练前 5 句", "下载并练习", "选择其他素材"} {
			if !tt.HasText(text) {
				t.Fatalf("%v: lacks %q: %v", size, text, tt.Texts())
			}
		}
		if tt.HasText("约") || tt.HasText("分钟") || tt.HasText("今日复习") || tt.HasText("开始第一次英语练习") {
			t.Fatalf("%v: a claim without a ground or an empty section: %v", size, tt.Texts())
		}
		if _, ok := tt.Find("课程封面"); !ok {
			t.Fatalf("%v: the lesson has no cover", size)
		}
		saveScreenshot(t, tt, "lesson-idle", size)

		studyClick(t, tt, "下载并练习")
		job := a.firstLessonJob()
		if job == nil {
			t.Fatalf("%v: no download was queued", size)
		}
		job.running, job.status, job.fraction = true, "正在下载音频 40%", .4
		tt.Frame()
		for _, text := range []string{lesson.Title, "正在下载音频 40%", "取消准备"} {
			if !tt.HasText(text) {
				t.Fatalf("%v: while downloading it lacks %q: %v", size, text, tt.Texts())
			}
		}
		if tt.HasText("下载并练习") || tt.HasText("素材准备中") {
			t.Fatalf("%v: the card must stay in place while downloading: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "lesson-downloading", size)

		// A failure offers a retry.
		a.finishJob(job, outcome{}, errors.New("网络中断"))
		tt.Frame()
		for _, text := range []string{lesson.Title, "下载失败，请检查网络后重试。", "重试"} {
			if !tt.HasText(text) {
				t.Fatalf("%v: after a failure it lacks %q: %v", size, text, tt.Texts())
			}
		}
		saveScreenshot(t, tt, "lesson-failed", size)
		studyClick(t, tt, "重试")
		if a.firstLessonJob() == nil || a.firstLessonFailed {
			t.Fatalf("%v: the retry did not start a download", size)
		}

		// Cancelling goes back to the first state.
		tt.Frame()
		studyClick(t, tt, "取消准备")
		tt.Frame()
		if a.firstLessonJob() != nil || a.firstLesson != "" || !tt.HasText("下载并练习") || tt.HasText("重试") {
			t.Fatalf("%v: cancelling must go back to the start: %v", size, tt.Texts())
		}
	}
}

// A lesson that is in the library but was never practised starts a round of
// the lesson's five sentences, whatever size the learner chose.
func TestUnpractisedFirstLessonStartsFiveSentences(t *testing.T) {
	a := homeActionApp(t)
	_, lesson := firstLessonListing()
	a.imported = map[string]library.RecentItem{a.items[0].Episode.ID: {ShowID: "nce", Item: library.ShowItem{GUID: lesson.GUID}}}
	a.prefs.RoundSize = 10
	a.items[0].Session.Opened = false
	if got := a.homeRoundSize(a.items[0]); got != firstLessonSize {
		t.Fatalf("the lesson asks %d sentences", got)
	}
	a.items[0].Session.Opened = true
	if got := a.homeRoundSize(a.items[0]); got != 10 {
		t.Fatalf("a practised lesson follows the learner's size, got %d", got)
	}
}
