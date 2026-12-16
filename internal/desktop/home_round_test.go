package desktop

import (
	"strings"
	"testing"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// startLabel is the label of the home card's main action.
func startLabel(a *app) string { return a.homeCardOf(a.suggestedPractice()).action }

// The home card continues with a round: it names where the learner left off,
// starts a round of the size last chosen, and goes on with one that is under
// way instead of beginning another.
func TestHomeCardContinuesWithARound(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := homeActionApp(t)
		a.items[0].Session.SegmentID = "2"
		a.items[0].Session.Position = 4
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		if !tt.HasText("全篇第 2 / 5 句 · 00:04") || !tt.HasText("Synthetic silent audio · 带字幕听") {
			t.Fatalf("%v: the card must say where and how the learner left off", size)
		}
		saveScreenshot(t, tt, "home-round", size)
		homeAction(t, tt, "从这里练 4 句")
		if err := tt.Click("从这里练 4 句"); err != nil || a.page != pageStudy {
			t.Fatalf("%v: continue: %v, page %d", size, err, a.page)
		}
		tt.Frame()
		if !tt.HasText("本轮 1 / 4 句 · 全篇第 2 句") || !tt.HasText("本轮 1 / 4") {
			t.Fatalf("%v: the home action must start a round: %v", size, tt.Texts())
		}

		// Back at home, the same action continues that round.
		a.practice = practiceState{}
		a.advanceSentence(false)
		a.leaveStudy()
		a.page = pageHome
		tt.Frame()
		homeAction(t, tt, "继续本轮")
		start := a.item().Session.Round.Start
		if err := tt.Click("继续本轮"); err != nil || a.item().Session.Round.Start != start {
			t.Fatalf("%v: continuing must keep the round: %v", size, err)
		}
	}
}

// A finished round gives way to the offer of another of the size last chosen.
func TestHomeCardOffersAnotherRoundAfterOneIsDone(t *testing.T) {
	a := homeActionApp(t)
	a.items[0].Session.SegmentID = "5"
	a.items[0].Session.Round = &study.Round{Start: "2", Size: 4, Done: true}
	a.prefs.RoundSize = 5
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	// The episode is practised to its end: the next round begins at the top.
	homeAction(t, tt, "从头练 5 句")
	if _, ok := tt.AccessByRole(ui.RoleButton, "继续本轮 · 第 1 / 4 句"); ok {
		t.Fatal("a finished round is not continued")
	}
}

// The reviews due today have their own section with a way into each kind, and
// the episodes studied lately sit under it.
func TestHomeShowsDueReviewsAndRecentEpisodes(t *testing.T) {
	a := homeActionApp(t)
	other := a.items[0]
	other.Episode.ID, other.Episode.Title = "other", "Another episode"
	other.Updated = a.items[0].Updated - 10
	other.Session.Opened = true
	a.items[0].Session.Opened = true
	a.items = append(a.items, other)
	saveHomeItem(t, a, other)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	for _, text := range []string{"今日复习", "今天没有到期的复习。", "最近学习"} {
		if !tt.HasText(text) {
			t.Fatalf("the home page lacks %q", text)
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "打开 Another episode"); !ok {
		t.Fatal("a recent episode must open from the list")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "打开 "+a.items[0].Episode.Title); ok {
		t.Fatal("the episode of the main card is not listed again")
	}
	saveScreenshot(t, tt, "home-recent", [2]int{1340, 900})
	if err := tt.Click("打开 Another episode"); err != nil || a.page != pageStudy || a.item().Episode.ID != "other" {
		t.Fatalf("opening a recent episode: %v", err)
	}
	if a.item().Session.Round != nil {
		t.Fatal("switching episodes must not start a round")
	}
}

// A learner with nothing is offered the first lesson of the course, which is
// imported and opened with a round of five sentences.
func TestFirstLessonIsOfferedToNewLearnersAndOpensWithARound(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := homeActionApp(t)
		a.items = nil
		a.closed = true // queue the import without starting it
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		_, lesson := firstLessonListing()
		for _, text := range []string{lesson.Title, "下载并练习", "先练前 5 句"} {
			if !tt.HasText(text) {
				t.Fatalf("%v: the first lesson card lacks %q", size, text)
			}
		}
		saveScreenshot(t, tt, "home-first-lesson", size)
		if err := tt.Click("下载并练习"); err != nil {
			t.Fatal(err)
		}
		if len(a.jobs) != 1 || !strings.HasPrefix(a.jobs[0].item.GUID, "nce:NCE1:") || a.firstLesson != a.jobs[0].item.GUID {
			t.Fatalf("%v: the first lesson was not queued: %+v", size, a.jobs)
		}
		guid := a.firstLesson
		tt.Frame()
		if !tt.HasText(lesson.Title) || !tt.HasText("排队中") || tt.HasText("下载并练习") {
			t.Fatalf("%v: while it is being prepared the card stays and shows the progress: %v", size, tt.Texts())
		}

		// Once it is imported and open, it starts a round of five.
		b := studyApp(t)
		b.firstLesson = guid
		b.beginFirstLesson("nce:other", b.item().Episode.ID)
		if b.item().Session.Round != nil {
			t.Fatal("another lesson must not start the first lesson's round")
		}
		b.beginFirstLesson(guid, b.item().Episode.ID)
		if r := b.item().Session.Round; r == nil || r.Size != 4 || b.firstLesson != "" {
			t.Fatalf("%v: the round did not start: %+v", size, b.item().Session.Round)
		}
	}
}

// A learner who has something never sees the first lesson card.
func TestFirstLessonIsNotOfferedWithAnEpisode(t *testing.T) {
	a := homeActionApp(t)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if tt.HasText("下载并练习") {
		t.Fatal("an existing library does not get the first lesson")
	}
}
