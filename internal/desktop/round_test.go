package desktop

import (
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func roundApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := studyApp(t)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	return a, tt
}

// A round is started from the page bar, says where the learner is in it and in
// the episode, ends at its last sentence with what it came to, and is counted
// apart from the whole episode.
func TestRoundRunsToItsEndAndOffersAnother(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, _ := roundApp(t)
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if tt.HasText("本轮 ") || tt.HasText("本轮练习") {
			t.Fatal("a free practice shows no round in the top bar")
		}
		studyClick(t, tt, "更多")
		if err := tt.ChooseMenuItem("练 5 句"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		// Five sentences, started on the second: the round holds four.
		if !tt.HasText("本轮 1 / 4 句 · 全篇第 2 句") {
			t.Fatalf("%v: the round does not say where it stands", size)
		}
		if !a.player.Playing() {
			t.Fatalf("%v: a round starts playing", size)
		}
		// The player runs in real time; hold it so that a slow frame cannot
		// carry the round past the sentence the test looks at.
		a.player.Pause()
		saveScreenshot(t, tt, "round-status", size)
		for _, want := range []string{"本轮 2 / 4 句 · 全篇第 3 句", "本轮 3 / 4 句 · 全篇第 4 句", "本轮 4 / 4 句 · 全篇第 5 句"} {
			studyClick(t, tt, "下一句")
			a.player.Pause()
			tt.Frame()
			if !tt.HasText(want) {
				t.Fatalf("%v: want %q", size, want)
			}
		}
		studyClick(t, tt, "下一句")
		tt.Advance(time.Second)
		tt.Frame()
		// The sentences were skipped, not heard: the round says so.
		for _, want := range []string{"本轮完成", "已到本轮最后一句", "从头练 5 句", "自由练习"} {
			if !tt.HasText(want) {
				t.Fatalf("%v: the end of the round lacks %q", size, want)
			}
		}
		session := a.item().Session
		if session.Rounds != 1 || session.Finishes != 1 || session.Round == nil || !session.Round.Done {
			t.Fatalf("%v: counted %+v", size, session)
		}
		if a.player.Playing() {
			t.Fatalf("%v: the round must stop at its end", size)
		}
		saveScreenshot(t, tt, "round-end", size)

		// Another round after the last sentence begins at the top.
		studyClick(t, tt, "从头练 5 句")
		a.player.Pause()
		tt.Advance(time.Second)
		tt.Frame()
		if !tt.HasText("本轮 1 / 5 句 · 全篇第 1 句") || a.practice.RoundEnd {
			t.Fatalf("%v: the next round did not begin at the first sentence", size)
		}
	}
}

// The learner can stop a round and practise freely again.
func TestRoundCanBeEndedFromTheMenuAndFromItsEnd(t *testing.T) {
	a, tt := roundApp(t)
	a.startRound(5, false)
	tt.Frame()
	studyClick(t, tt, "本轮 1 / 4 句 · 全篇第 2 句")
	if err := tt.ChooseMenuItem("结束本轮"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.item().Session.Round != nil || tt.HasText("本轮 ") {
		t.Fatal("ending the round must go back to free practice")
	}
	a.startRound(5, false)
	a.completeRound()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	studyClick(t, tt, "自由练习")
	tt.Frame()
	if r := a.item().Session.Round; r == nil || !r.Done || a.practice.RoundEnd || tt.HasText("本轮完成") {
		t.Fatal("stopping after a round must go back to free practice and keep the finished round on record")
	}
	if a.item().Session.Rounds != 1 {
		t.Fatalf("the finished round stays counted: %d", a.item().Session.Rounds)
	}
}

// The dictation of a round counts the sentences written right at the first try
// without the original, and the ones that went into review.
func TestRoundSummaryCountsIndependentAnswersAndReviews(t *testing.T) {
	a, tt := roundApp(t)
	a.setMode(study.Dictation)
	a.startRound(5, false)
	tt.Frame()

	a.answer = a.segment().Text
	a.gradeAnswer()
	if r := a.item().Session.Round; !r.Independent[a.segment().ID] {
		t.Fatal("a right answer given without looking is independent")
	}
	a.advanceSentence(false)

	// The next one is looked at first, and then written right: not independent.
	a.revealStudyAnswer()
	a.answer = a.segment().Text
	a.gradeAnswer()
	if r := a.item().Session.Round; r.Independent[a.segment().ID] || !r.Assisted[a.segment().ID] {
		t.Fatal("an answer after looking at the original is not independent")
	}
	a.advanceSentence(false)

	// A wrong answer is put into review on its own.
	a.answer = "nothing like it"
	a.gradeAnswer()
	r := a.item().Session.Round
	if r.Independent[a.segment().ID] || !r.Added[a.segment().ID] {
		t.Fatalf("a wrong answer goes into review: %+v", r)
	}
	if got := r.Summary(); got.Independent != 1 || got.Answered != 3 || got.Added != 1 {
		t.Fatalf("summary %+v", got)
	}
	if got := r.Summary().Text(r.Size); got != "1 句独立写对，1 句已加入复习" {
		t.Fatalf("summary text %q", got)
	}

	// Taking the sentence out of review takes it out of the count.
	card := a.currentReviewCard()
	card.Status = study.ReviewRemoved
	a.saveReviews([]study.SentenceReview{card}, nil)
	if r.Added[a.segment().ID] {
		t.Fatal("a sentence taken out of review no longer counts")
	}
}

// A round keeps its place when the page is left and the episode opened again,
// and playing through the last sentence of a round in the watching mode ends it.
func TestRoundIsSavedAndEndsWhenWatchingPlaysThrough(t *testing.T) {
	a, tt := roundApp(t)
	a.startRound(5, false)
	if err := a.save(); err != nil {
		t.Fatal(err)
	}
	items, err := a.store.List()
	if err != nil {
		t.Fatal(err)
	}
	if r := items[0].Session.Round; r == nil || r.Start != "2" || r.Size != 4 {
		t.Fatalf("the round was not saved: %+v", items[0].Session.Round)
	}
	a.leaveStudy()
	a.showStudy()
	tt.Frame()
	if !tt.HasText("本轮 1 / 4 句 · 全篇第 2 句") {
		t.Fatal("the round must still be there on return")
	}

	a.stopRoundPlayback(26.9, false)
	if a.practice.RoundEnd {
		t.Fatal("a round does not end before its last sentence has played")
	}
	a.stopRoundPlayback(27, false)
	if !a.practice.RoundEnd || a.item().Session.Rounds != 1 {
		t.Fatalf("playing through the last sentence must end the round: %+v", a.item().Session)
	}
}
