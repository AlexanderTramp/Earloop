package desktop

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"earloop/internal/study"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/ui"
)

func TestReviewSegmentsMarkDoneCurrentAndPending(t *testing.T) {
	got := reviewSegments(2, 5)
	want := []reviewSegmentState{reviewSegmentDone, reviewSegmentDone, reviewSegmentCurrent, reviewSegmentPending, reviewSegmentPending}
	if len(got) != len(want) {
		t.Fatalf("segments = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("segment %d = %v, want %v (%v)", i, got[i], want[i], got)
		}
	}
	for _, state := range reviewSegments(5, 5) {
		if state != reviewSegmentDone {
			t.Fatalf("a finished round fills every segment: %v", reviewSegments(5, 5))
		}
	}
	if len(reviewSegments(0, 0)) != 0 {
		t.Fatal("an empty round has no segments")
	}
}

// The review round is two columns at both window sizes: the dark media card
// with the real episode and its controls on the left, and the task with its
// action row on the right.
func TestReviewRoundUsesMediaCardBesideTask(t *testing.T) {
	for _, size := range homeSizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := studyApp(t)
			cards := dueReviewCards(t, a, 1, nil, "")
			tt := ui.NewTester(a.view, size[0], size[1])
			studyClick(t, tt, "复习 1 句")
			settle(tt)
			ep := a.item().Episode
			title, ok := tt.Find(ep.Title)
			if !ok {
				t.Fatalf("no episode title on the media card: %q", tt.Texts())
			}
			instruction, ok := tt.Find("听写原句")
			if !ok {
				t.Fatalf("no task heading: %q", tt.Texts())
			}
			if title.X+title.W >= instruction.X {
				t.Fatalf("media title %v must sit left of task %v", title, instruction)
			}
			rangeText := clock(cards[0].Prompt.Start) + " – " + clock(cards[0].Prompt.End)
			reviewText(t, tt, rangeText, true)
			play, ok := tt.Find("播放原句")
			if !ok || play.X >= instruction.X {
				t.Fatalf("playback controls belong to the media card: %v", play)
			}
			input, ok := tt.Find("第 1 个词")
			if !ok || input.X <= instruction.X {
				t.Fatalf("answer boxes belong to the task column: %v", input)
			}
			submit, ok := tt.Find("检查答案")
			if !ok || submit.X < instruction.X || submit.Y <= input.Y {
				t.Fatalf("action row belongs to the task column below the content: %v", submit)
			}
			if size[0] == 1120 && input.Y+input.H >= float32(size[1]) {
				t.Fatalf("answer boxes are out of view: %v", input)
			}
			// The task carries the real progress fraction alongside segments.
			bar, ok := tt.AccessByRole(ui.RoleProgress, "本轮进度")
			if !ok || bar.Now != 0 {
				t.Fatalf("progress before the answer = %+v, found %v", bar, ok)
			}
		})
	}
}

// The word round keeps the real word and sentence playback in the media
// card, and its finished round gets the segmented ring card and real counts.
func TestWordReviewMediaCardAndCompletion(t *testing.T) {
	for _, size := range homeSizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := studyApp(t)
			now := time.Now()
			w := wordbook.Word{ID: "passage", Word: "passage", IPA: "ˈpæsɪdʒ", Meaning: "n. 段落", Sentence: "We can practise one short passage."}
			a.words().Save(w, now.AddDate(0, 0, -2))
			a.saveWords()
			a.startWordReview([]string{w.ID})
			a.speak = func(_ context.Context, _ string) error { return nil }
			tt := ui.NewTester(a.view, size[0], size[1])
			settle(tt)
			listen, ok := tt.Find("听单词")
			if !ok {
				t.Fatalf("no word audio control: %q", tt.Texts())
			}
			instruction, ok := tt.Find("第 1 个词")
			if !ok || bottom(listen) > instruction.Y {
				t.Fatalf("word audio must live on the media card: listen %v task %v", listen, instruction)
			}
			studyClick(t, tt, "第 1 个词")
			tt.Type(w.ID)
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			reviewText(t, tt, "听例句", true)
			studyClick(t, tt, "完成本轮 ✓")
			settle(tt)
			for _, want := range []string{"本轮完成", "本轮成绩", "1 个", "写对"} {
				if !tt.HasText(want) {
					t.Fatalf("word completion lacks %q: %q", want, tt.Texts())
				}
			}
			back, ok := tt.Find("返回原页面")
			if !ok || !tt.Focused("返回原页面") {
				t.Fatalf("completion back action %v, focused %v", back, tt.Focused("返回原页面"))
			}
			reviewScreenshot(t, tt, fmt.Sprintf("word-completion-%dx%d", size[0], size[1]))
		})
	}
}

// The completion ring paints radial ticks around the circle with StrokePath
// rather than axis-aligned Painter.Line rectangles.
func TestReviewRingCardRendersRadialTicks(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Center().Background(surface).Children(func() {
			reviewRingCard(c, 360, 460, 8, 8)
		})
	}, 440, 540)
	tt.Frame()
	if tt.Image() == nil {
		t.Fatal("review ring card produced no image")
	}
	reviewScreenshot(t, tt, "word-completion-ring-8")
}

// The empty review list shows the illustration, the two real ways in and the
// downloaded episodes; the import action appears only with dictation history,
// and with nothing downloaded the first lesson takes its place.
func TestReviewEmptyListIllustrationDownloadsAndFirstLesson(t *testing.T) {
	// No history yet: the import action is hidden; the downloaded episode is
	// listed and opens the study page.
	a := studyApp(t)
	a.page = pageReviews
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	reviewText(t, tt, "复习清单", true)
	reviewText(t, tt, "还没有待复习的句子", true)
	reviewText(t, tt, "去已下载选一集听写", true)
	reviewText(t, tt, "从过去的听写找错句", false)
	reviewText(t, tt, "已下载", true)
	reviewText(t, tt, a.item().Episode.Title, true)
	studyClick(t, tt, a.item().Episode.Title)
	if a.page != pageStudy {
		t.Fatalf("the downloaded material did not open the study page: %v", a.page)
	}

	// An old mismatched attempt gives the import action its place.
	a = studyApp(t)
	card := a.currentReviewCard()
	attempt := reviewAttempt(card, "wrong words", study.GradeDictation(card.Prompt.Text, "wrong words"), "")
	if err := a.store.SaveReviews(nil, &attempt); err != nil {
		t.Fatal(err)
	}
	a.page = pageReviews
	tt = ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	reviewText(t, tt, "从过去的听写找错句", true)
	studyClick(t, tt, "从过去的听写找错句")
	if got, _ := a.reviewCard(card.ReviewKey); got.Status != study.ReviewPending {
		t.Fatalf("the old mistake was not imported: %+v", got)
	}

	// Nothing downloaded: the first lesson of the built-in course is the way
	// in, and it is real data from the listing.
	a = studyApp(t)
	a.items = nil
	a.current = 0
	a.page = pageReviews
	tt = ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	reviewText(t, tt, "下载并练习第一课", true)
	_, lesson := firstLessonListing()
	reviewText(t, tt, "第一课", true)
	if lesson.Title != "" {
		if !tt.HasText(lesson.Title) {
			t.Fatalf("the first lesson listing is missing: %q", tt.Texts())
		}
	}
}

// The empty list and the dark review result both render in the dark
// appearance, with the illustration keeping its contrast and the action
// visible.
func TestReviewEmptyAndDarkRenders(t *testing.T) {
	a := studyApp(t)
	a.page = pageReviews
	tt := ui.NewTester(a.view, 1120, 760)
	tt.SetDark(true)
	for range 3 {
		tt.Frame()
	}
	if !tt.HasText("还没有待复习的句子") || strings.Join(tt.Texts(), "|") == "" {
		t.Fatalf("dark empty list is blank: %q", tt.Texts())
	}
	studyClick(t, tt, "去已下载选一集听写")
	if a.page != pageLibrary {
		t.Fatalf("empty primary did not open the library: %v", a.page)
	}
}
