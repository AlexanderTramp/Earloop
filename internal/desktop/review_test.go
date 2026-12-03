package desktop

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestReviewFromFocusToIndependentRetest(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := focusTransportApp(t)
			a.setMode(study.Dictation)
			prompt := a.segment()
			a.answer = "We can practise short passage."
			tt := ui.NewTester(a.view, size[0], size[1])
			focusTransportClick(t, tt, "检查答案")
			card := a.currentReviewCard()
			if card.Baseline == nil || card.Baseline.Passed() || card.Due != study.ReviewDay(time.Now())+1 {
				t.Fatalf("automatic collection = %+v", card)
			}
			a.finishPractice()
			tt.Frame()
			originalPlayer, originalPosition := a.player, a.item().Session.Position
			focusTransportClick(t, tt, "重听错句（1）")
			reviewText(t, tt, "错句重练", true)
			focusTransportClick(t, tt, "返回")
			reviewText(t, tt, "整集已听完", true)
			if a.player != originalPlayer || a.item().Session.Position != originalPosition || a.item().Session.Drafts[prompt.ID] != "We can practise short passage." {
				t.Fatal("return from review disturbed the original player, position or draft")
			}

			a.exitFocus()
			a.page = pageHome
			card.Schedule(time.Now().AddDate(0, 0, -1))
			card.Seen = card.Due - 1
			if !a.saveReviews([]study.SentenceReview{card}, nil) {
				t.Fatal(a.err)
			}
			a.loadReviews()
			tt.Frame()
			focusTransportClick(t, tt, "今日复习 · 1 句")
			reviewText(t, tt, prompt.Text, false)
			if answer, ok := tt.Find("第 1 个词"); !ok || answer.Y+answer.H >= float32(size[1]) {
				t.Fatalf("answer box = %v, present = %v", answer, ok)
			}
			reviewScreenshot(t, tt, fmt.Sprintf("question-%dx%d", size[0], size[1]))
			focusTransportClick(t, tt, "第 1 个词")
			tt.Type(prompt.Text)
			focusTransportClick(t, tt, "返回")
			focusTransportClick(t, tt, "继续复习 · 1 句")
			reviewText(t, tt, "独立听写通过", false)
			focusTransportClick(t, tt, "检查答案")
			reviewText(t, tt, "独立听写通过 · 上次漏写的 one 这次写出来了 · 已掌握，不再出现在复习里", true)
			reviewScreenshot(t, tt, fmt.Sprintf("feedback-%dx%d", size[0], size[1]))
			focusTransportClick(t, tt, "继续")
			focusTransportClick(t, tt, "返回原页面")
			reviewText(t, tt, "今日复习 · 1 句", false)
			a.loadReviews()
			if got, _ := a.reviewCard(card.ReviewKey); got.Status != study.ReviewDone {
				t.Fatalf("reopened card = %+v", got)
			}
		})
	}
}

func TestReviewHardSentenceAndArchiveRoutes(t *testing.T) {
	a := focusTransportApp(t)
	card := a.currentReviewCard()
	now := time.Now()
	bad := study.GradeDictation(card.Prompt.Text, "wrong words")
	card.Baseline, card.StuckDays = &bad, 2
	card.Schedule(now.AddDate(0, 0, -1))
	if !a.saveReviews([]study.SentenceReview{card}, nil) {
		t.Fatal(a.err)
	}
	a.exitFocus()
	a.page = pageHome
	tt := ui.NewTester(a.view, 1120, 760)
	focusTransportClick(t, tt, "今日复习 · 1 句")
	focusTransportClick(t, tt, "查看原句")
	focusTransportClick(t, tt, "练刚才没听清的地方")
	reviewText(t, tt, "难句练习", true)
	reviewText(t, tt, card.Prompt.Text, true)
	reviewScreenshot(t, tt, "hard-1120x760")
	focusTransportClick(t, tt, "关字幕再听写")
	reviewText(t, tt, card.Prompt.Text, false)
	focusTransportClick(t, tt, "第 1 个词")
	tt.Type(card.Prompt.Text)
	focusTransportClick(t, tt, "检查答案")
	if !tt.HasText("重练答对了 · 上次漏写的 6 个词这次写出来了 · 难句练习不计入进度，可安排明天复测") {
		t.Fatalf("feedback = %q", tt.Texts())
	}
	focusTransportClick(t, tt, "明天再测一次")
	focusTransportClick(t, tt, "返回原页面")
	got, _ := a.reviewCard(card.ReviewKey)
	if !got.HardRetest || got.StuckDays != 3 || got.Due != study.ReviewDay(now)+1 {
		t.Fatalf("rescheduled hard card = %+v", got)
	}

	got.HardRetest = false
	got.Schedule(now.AddDate(0, 0, -15))
	if !a.saveReviews([]study.SentenceReview{got}, nil) {
		t.Fatal(a.err)
	}
	tt.Frame()
	reviewText(t, tt, "今日复习 · 1 句", false)
	if entry, ok := tt.Find("复习清单"); !ok || entry.X+entry.W > sidebarWidth {
		t.Fatalf("review list must be in the sidebar: %+v", entry)
	}
	focusTransportClick(t, tt, "复习清单")
	reviewText(t, tt, "以前的错句 · "+a.item().Episode.Title+" · "+clock(card.Prompt.Start), true)
	heading, _ := tt.Find("复习清单")
	importButton, _ := tt.Find("从过去的听写找错句")
	if importButton.X < heading.X+heading.W || importButton.Y >= heading.Y+heading.H {
		t.Fatalf("import action does not share the title bar: %+v / %+v", heading, importButton)
	}
	reviewScreenshot(t, tt, "review-list-1120x760")
	focusTransportClick(t, tt, "重新加入")
	got, _ = a.reviewCard(card.ReviewKey)
	if got.Archived(study.ReviewDay(now)) || got.Due != study.ReviewDay(now)+1 {
		t.Fatalf("restored card = %+v", got)
	}
}

func TestReviewImportsOnlyUsableStoredAttempts(t *testing.T) {
	a := focusTransportApp(t)
	card := a.currentReviewCard()
	attempt := reviewAttempt(card, "a wrong answer", study.GradeDictation(card.Prompt.Text, "a wrong answer"), "")
	if err := a.store.SaveReviews(nil, &attempt); err != nil {
		t.Fatal(err)
	}
	attempt.Version += "-retired"
	if err := a.store.SaveReviews(nil, &attempt); err != nil {
		t.Fatal(err)
	}
	a.exitFocus()
	a.page = pageHome
	a.prefs.CompactSidebar = true
	tt := ui.NewTester(a.view, 1120, 760)
	focusTransportClick(t, tt, "复习清单")
	if a.page != pageReviews || a.review.open {
		t.Fatal("review list should use the normal sidebar route")
	}
	focusTransportClick(t, tt, "播放记录")
	if a.page != pageHistory {
		t.Fatal("sidebar navigation should stay available from the review list")
	}
	focusTransportClick(t, tt, "复习清单")
	focusTransportClick(t, tt, "从过去的听写找错句")
	focusTransportClick(t, tt, "从过去的听写找错句")
	stored, err := a.store.SentenceReviews()
	if err != nil || len(stored) != 1 || stored[0].ReviewKey != card.ReviewKey {
		t.Fatalf("imported cards = %+v, %v", stored, err)
	}
	focusTransportClick(t, tt, "移出复习")
	focusTransportClick(t, tt, "从过去的听写找错句")
	stored, err = a.store.SentenceReviews()
	if err != nil || len(stored) != 1 || stored[0].Status != study.ReviewRemoved {
		t.Fatalf("removed card was reimported: %+v, %v", stored, err)
	}
}

func reviewText(t *testing.T, tt *ui.Tester, text string, visible bool) {
	t.Helper()
	if _, found := tt.Find(text); found != visible {
		var names []string
		for _, node := range tt.AccessAll() {
			names = append(names, node.Name)
		}
		t.Fatalf("text %q visible = %v, want %v, access = %s", text, found, visible, strings.Join(names, " | "))
	}
}

func reviewScreenshot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("EARLOOP_REVIEW_SCREENSHOTS"); dir != "" {
		tt.Advance(time.Second) // let the page and list entry transitions settle
		tt.Frame()
		file, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if err := png.Encode(file, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}
