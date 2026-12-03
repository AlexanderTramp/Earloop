package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"earloop/internal/study"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/ui"
)

func TestReviewTaskTextSaysWhatTodayHolds(t *testing.T) {
	day := 100
	next := study.ReviewSummary{Waiting: 2, NextDay: day + 3, NextCount: 2}
	tests := []struct {
		name          string
		summary       study.ReviewSummary
		due, finished bool
		heading       string
		detail        string
	}{
		{"due", study.ReviewSummary{Due: 7}, true, false, "今天有 7 句要复习", ""},
		{"finished", next, false, true, "今天的复习完成了", "下一批：3 天后 2 句。"},
		{"waiting", study.ReviewSummary{Waiting: 1, NextDay: day + 1, NextCount: 1}, false, false, "今天没有要复习的内容", "下一批：明天 1 句。想先练，可以提前听几句。"},
		{"hard only", study.ReviewSummary{Hard: 1}, false, false, "今天没有要复习的内容", "下面的难句可以随时练。"},
	}
	for _, test := range tests {
		heading, detail := reviewTaskText(test.summary, wordbook.Progress{}, test.due, test.finished, day)
		if heading != test.heading || test.detail != "" && detail != test.detail || detail == "" {
			t.Errorf("%s: %q / %q", test.name, heading, detail)
		}
	}
}

func TestReviewListExplainsTodayFiltersAndShowsEmptyState(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := focusTransportApp(t)
			a.exitFocus()
			a.page = pageHome
			tt := ui.NewTester(a.view, size[0], size[1])
			focusTransportClick(t, tt, "复习清单")
			reviewText(t, tt, "还没有待复习的句子", true)
			reviewText(t, tt, "去已下载选一集听写", true)
			reviewScreenshot(t, tt, fmt.Sprintf("hub-empty-%dx%d", size[0], size[1]))

			card := a.currentReviewCard()
			bad := study.GradeDictation(card.Prompt.Text, "wrong words")
			card.Baseline = &bad
			card.Schedule(time.Now())
			if !a.saveReviews([]study.SentenceReview{card}, nil) {
				t.Fatal(a.err)
			}
			tt.Frame()
			reviewText(t, tt, "今天没有要复习的内容", true)
			reviewText(t, tt, "下一批：明天 1 句。想先练，可以提前听几句。", true)
			reviewText(t, tt, "提前听 1 句", true)
			reviewText(t, tt, "等待复测 1", true)
			reviewScreenshot(t, tt, fmt.Sprintf("hub-waiting-%dx%d", size[0], size[1]))

			focusTransportClick(t, tt, "复习怎么安排")
			reviewText(t, tt, reviewRules, true)
			reviewScreenshot(t, tt, fmt.Sprintf("hub-rules-%dx%d", size[0], size[1]))
			focusTransportClick(t, tt, "复习怎么安排")

			focusTransportClick(t, tt, "难句 0")
			reviewText(t, tt, "这个分类下没有句子。", true)
			focusTransportClick(t, tt, "等待复测 1")
			reviewText(t, tt, "重听原句", true)

			card.Schedule(time.Now().AddDate(0, 0, -1))
			if !a.saveReviews([]study.SentenceReview{card}, nil) {
				t.Fatal(a.err)
			}
			tt.Frame()
			reviewText(t, tt, "今天有 1 句要复习", true)
			reviewText(t, tt, "开始今日复习 · 1 句", true)
			reviewText(t, tt, "提前听 1 句", false)
			reviewScreenshot(t, tt, fmt.Sprintf("hub-due-%dx%d", size[0], size[1]))
		})
	}
}

func TestReviewRoundInstructsAndReportsOutcome(t *testing.T) {
	a := focusTransportApp(t)
	card := a.currentReviewCard()
	bad := study.GradeDictation(card.Prompt.Text, "wrong words")
	card.Baseline = &bad
	card.Schedule(time.Now().AddDate(0, 0, -1))
	if !a.saveReviews([]study.SentenceReview{card}, nil) {
		t.Fatal(a.err)
	}
	a.exitFocus()
	a.page = pageHome
	tt := ui.NewTester(a.view, 1120, 760)
	focusTransportClick(t, tt, "今日复习 · 1 句")
	reviewText(t, tt, "听原声，写下听到的英文。独立写对，这句就毕业；没写对，明天再测一次。", true)
	reviewText(t, tt, a.item().Episode.Title+" · "+clock(card.Prompt.Start), true)
	focusTransportClick(t, tt, "查看原句")
	reviewText(t, tt, "还没独立写对，明天再测一次", true)
	focusTransportClick(t, tt, "继续")
	reviewText(t, tt, "本轮已结束", true)
	reviewText(t, tt, "1 句明天再测。", true)
	reviewScreenshot(t, tt, "round-done-1120x760")
}

func TestReviewRoundSummaryAndOutcomeWording(t *testing.T) {
	round := &reviewRound{}
	if got := reviewRoundSummary(round); got != "这一轮没有计入复习进度。" {
		t.Fatal(got)
	}
	for _, status := range []study.ReviewStatus{study.ReviewDone, study.ReviewDone, study.ReviewPending, study.ReviewHard} {
		round.outcome.add(status)
	}
	want := "2 句独立写对，已掌握，1 句明天再测，1 句转入难句。难句可以在复习清单里随时练。"
	if got := reviewRoundSummary(round); got != want {
		t.Fatalf("summary = %q", got)
	}
	practice := &reviewRound{}
	if got := reviewOutcome(practice, study.SentenceReview{}); got != "自由重练，不计入复习进度" {
		t.Fatal(got)
	}
	if got := reviewInstruction(practice); got != "听原声，写下听到的英文。这是自由重练，不影响复习安排。" {
		t.Fatal(got)
	}
}

func TestMissedWordsListsOnlyOmissionsAndCapsThem(t *testing.T) {
	if missedWords(nil) != "" {
		t.Fatal("no attempt, no words")
	}
	grade := study.GradeDictation("we can practise one short passage today", "we can")
	if got := missedWords(&grade); got != "practise、one、short、passage、today" {
		t.Fatalf("missed = %q", got)
	}
	long := study.GradeDictation("a b c d e f g h", "")
	if got := missedWords(&long); got == "" || len([]rune(got)) > 20 {
		t.Fatalf("long list = %q", got)
	}
}

func TestReviewAnswerIsOneBoxPerWordLikeTheDictation(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := focusTransportApp(t)
			card := a.currentReviewCard()
			bad := study.GradeDictation(card.Prompt.Text, "wrong words")
			card.Baseline = &bad
			card.Schedule(time.Now().AddDate(0, 0, -1))
			if !a.saveReviews([]study.SentenceReview{card}, nil) {
				t.Fatal(a.err)
			}
			a.exitFocus()
			a.page = pageHome
			words := len(fieldsOf(card.Prompt.Text))
			tt := ui.NewTester(a.view, size[0], size[1])
			focusTransportClick(t, tt, "今日复习 · 1 句")
			reviewText(t, tt, fmt.Sprintf("第 %d 个词", words), true)
			reviewText(t, tt, fmt.Sprintf("第 %d 个词", words+1), false)
			reviewScreenshot(t, tt, fmt.Sprintf("round-boxes-%dx%d", size[0], size[1]))

			// Space moves on to the next box, so a whole sentence can be typed
			// in one go; Enter checks it.
			focusTransportClick(t, tt, "第 1 个词")
			tt.Type(card.Prompt.Text)
			if a.review.round.answer != card.Prompt.Text {
				t.Fatalf("answer = %q, want %q", a.review.round.answer, card.Prompt.Text)
			}
			tt.Key(0, ui.KeyEnter)
			if !tt.HasText("独立听写通过 · 上次漏写的 6 个词这次写出来了 · 已掌握，不再出现在复习里") {
				t.Fatalf("feedback is not one line: %q", tt.Texts())
			}
			focusTransportClick(t, tt, "继续")
			reviewText(t, tt, "本轮已结束", true)
		})
	}
}

func fieldsOf(s string) []string { return strings.Fields(s) }
