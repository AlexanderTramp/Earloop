package desktop

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// The round menu shows only the place in the round, keeps the whole status as
// its accessible name and tooltip, and lists the span of the round inside the
// episode when it opens.
func TestRoundMenuShowsOnlyThePlaceInTheRound(t *testing.T) {
	for _, size := range homeSizes {
		a, _ := roundApp(t)
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if tt.HasText("本轮练习") {
			t.Fatalf("%v: resting free practice should not show 本轮练习 in the top bar: %v", size, tt.Texts())
		}
		studyClick(t, tt, "更多")
		if err := tt.ChooseMenuItem("练 5 句"); err != nil {
			t.Fatal(err)
		}
		// The round starts playing in real time; hold it where it began.
		a.player.Pause()
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		chip, ok := tt.Find("本轮 1 / 4 句 · 全篇第 2 句")
		if !ok || !tt.HasText("本轮 1 / 4") || chip.W > 140 {
			t.Fatalf("%v: the chip is %+v: %v", size, chip, tt.Texts())
		}
		studyClick(t, tt, "本轮 1 / 4 句 · 全篇第 2 句")
		tt.Frame()
		if !tt.HasText("全篇第 2 句 · 本轮第 2–5 句") || !tt.HasText("结束本轮") {
			t.Fatalf("%v: the menu lacks the span of the round: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "round-menu", size)
	}
}

// The chip says when the learner has left the round and the menu leads back to
// it.
func TestRoundChipSaysWhenTheLearnerLeftTheRound(t *testing.T) {
	a, tt := longRoundApp(t)
	a.seek(2, false)
	a.startRound(5, false)
	a.seek(9, false)
	tt.Frame()
	if !tt.HasText("已离开本轮") {
		t.Fatalf("the chip must say the round was left: %v", tt.Texts())
	}
	studyClick(t, tt, "本轮 5 句 · 已离开本轮")
	tt.Frame()
	if !tt.HasText("回到本轮") {
		t.Fatalf("the menu must lead back: %v", tt.Texts())
	}
}

// A dictation hangs from the same distance under the controls before and after
// the answer is checked, and for a short and for a long sentence, in both
// window sizes, so that the task does not jump.
func TestDictationTaskStaysPutAcrossAnswersAndSentences(t *testing.T) {
	for _, size := range homeSizes {
		a, tt := longRoundApp(t)
		a.listening.AnswerMode = fullDictation
		a.setMode(study.Dictation)
		tt = ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		top := func() float32 {
			t.Helper()
			prompt, ok := tt.Find("听原声，写下你听到的句子。")
			if !ok {
				t.Fatalf("%v: the dictation has no instruction: %v", size, tt.Texts())
			}
			return prompt.Y
		}
		short := top()
		if short <= topBarHeight {
			t.Fatalf("%v: the dictation task sits inside the top bar: %v", size, short)
		}
		saveScreenshot(t, tt, "dictation-before", size)
		studyClick(t, tt, "第 1 个词")
		tt.Type("Sentence number")
		studyClick(t, tt, "检查答案")
		saveScreenshot(t, tt, "dictation-after", size)
		tt.Advance(time.Second)
		tt.Frame()
		got := top()
		if math.Abs(float64(got-short)) > 1 {
			t.Fatalf("%v: checking the answer moved the task from %v to %v", size, short, got)
		}
		a.setMode(study.Watch)
		a.setMode(study.Dictation)
		tt.Advance(time.Second)
		tt.Frame()

		// A long sentence starts at the same place.
		a.item().Episode.Segments[1].Text = strings.Repeat("A very long sentence keeps going and going. ", 5)
		a.invalidatePracticeUnits()
		a.seek(1, false)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if got := top(); math.Abs(float64(got-short)) > 1 {
			t.Fatalf("%v: a long sentence moved the task from %v to %v", size, short, got)
		}
		saveScreenshot(t, tt, "dictation-long", size)
	}
}

// completionTexts lists what the finished round says, for a failure message.
func completionTexts(tt *ui.Tester) string { return fmt.Sprint(tt.Texts()) }

// The completed round names its one main button for where it leads, says
// where the next round begins, keeps the second button for free practice, and
// leaves the top menu out of it.
func TestRoundCompletionNamesWhereItLeads(t *testing.T) {
	cases := []struct {
		name         string
		last         int
		pending      bool
		line, action string
		secondary    bool
	}{
		{"middle", 4, false, "下次从第 6 句开始", "接着练 5 句", true},
		{"near the end", 8, false, "下一轮是本集最后 3 句", "练完剩余 3 句", true},
		{"end", 11, false, "已到本集末尾 · 下次从第 1 句开始", "从头练 5 句", true},
		{"subtitles to come", 11, true, "后续字幕准备中", "返回播放", false},
	}
	for _, size := range homeSizes {
		for _, c := range cases {
			a, tt := longRoundApp(t)
			tt = ui.NewTester(a.view, size[0], size[1])
			a.prefs.RoundSize = 5
			a.seek(c.last-4, false)
			a.startRound(5, false)
			if r := a.item().Session.Round; r == nil || r.Size != min(5, 12-(c.last-4)) {
				t.Fatalf("%s: round %+v", c.name, r)
			}
			if c.pending {
				a.item().Episode.Pending = &study.Pending{}
			}
			a.seek(c.last, false)
			a.advanceSentence(false)
			tt.Advance(time.Second)
			tt.Frame()
			if !a.practice.RoundEnd {
				t.Fatalf("%v %s: the round did not end: %s", size, c.name, completionTexts(tt))
			}
			for _, want := range []string{"本轮完成", c.line, c.action} {
				if !tt.HasText(want) {
					t.Fatalf("%v %s: lacks %q: %s", size, c.name, want, completionTexts(tt))
				}
			}
			if tt.HasText("自由练习") != c.secondary {
				t.Fatalf("%v %s: the second button is wrong: %s", size, c.name, completionTexts(tt))
			}
			if tt.HasText("听完") {
				t.Fatalf("%v %s: skipped sentences are reported as heard: %s", size, c.name, completionTexts(tt))
			}
			chip, ok := tt.AccessByRole(ui.RoleButton, "本轮已完成")
			if !ok || !chip.Disabled {
				t.Fatalf("%v %s: the top menu must only say the round is done: %+v", size, c.name, chip)
			}
			saveScreenshot(t, tt, "round-end-"+strings.ReplaceAll(c.name, " ", "-"), size)
		}
	}
}

// The secondary button of a completed round does what it says: it goes back to
// free practice from where the next round would start, and the primary button
// starts the round it names.
func TestRoundCompletionButtonsDoWhatTheySay(t *testing.T) {
	a, tt := longRoundApp(t)
	a.prefs.RoundSize = 5
	a.startRound(5, false)
	a.seek(4, false)
	a.advanceSentence(false)
	tt.Advance(time.Second)
	tt.Frame()
	studyClick(t, tt, "自由练习")
	tt.Frame()
	if a.practice.RoundEnd || a.item().Session.Round != nil && !a.item().Session.Round.Done || a.index() != 5 {
		t.Fatalf("free practice: end %v round %+v at %d", a.practice.RoundEnd, a.item().Session.Round, a.index())
	}
}

func TestRoundCompletionCenteredVisibleAndScrollable(t *testing.T) {
	a, _ := longRoundApp(t)
	a.item().Episode.MediaPath = "demo.mp4"
	a.prefs.RoundSize = 5
	a.seek(11, false)
	a.startRound(5, false)
	a.advanceSentence(false)

	tt := ui.NewTester(a.view, 1280, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if !a.practice.RoundEnd {
		t.Fatal("expected round completion state")
	}

	title, ok := tt.Find("本轮完成")
	if !ok {
		t.Fatal("missing 本轮完成")
	}
	assertNear(t, "result centered", title.X+title.W/2, 640)
	if title.X < 0 || title.X+title.W > 1280 || title.Y < 0 || title.Y+title.H > 800 {
		t.Fatalf("本轮完成 is outside the window: %+v", title)
	}
	for _, label := range []string{"从头练 5 句", "自由练习"} {
		btn, ok := tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("missing button %q", label)
		}
		if btn.Bounds.Y+btn.Bounds.H > 800 {
			t.Fatalf("button %q clipped below window: %+v", label, btn.Bounds)
		}
	}

	// On a short window where the card overflows the workbench scroll area, scrolling must move it.
	short := ui.NewTester(a.view, 1120, 380)
	short.Advance(time.Second)
	short.Frame()
	before, ok := short.Find("本轮完成")
	if !ok {
		t.Fatal("missing 本轮完成 on short window")
	}
	short.Scroll(before.X+before.W/2, before.Y+10, 0, 200)
	short.Frame()
	after, _ := short.Find("本轮完成")
	if after.Y >= before.Y {
		t.Fatalf("round completion card did not scroll on short window: before %.1f -> after %.1f", before.Y, after.Y)
	}
}

// The result page shares the study page's header: it starts below the native
// window controls and lines its tools up with the 680-wide result card rather
// than floating a full-width bar over the window's top edge.
func TestRoundResultHeaderSharesTheStudyLayout(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a, _ := longRoundApp(t)
			a.prefs.RoundSize = 5
			a.startRound(5, false)
			a.seek(4, false)
			a.advanceSentence(false)
			tt := newTester(a, size[0], size[1])
			tt.SetTitleBar(macBar)
			settle(tt)
			if !a.practice.RoundEnd {
				t.Fatal("the round did not end")
			}
			back, ok := tt.AccessByRole(ui.RoleButton, "返回")
			if !ok {
				t.Fatal("the result header lost its back control")
			}
			if back.Bounds.Y < macBar.Bottom {
				t.Fatalf("the header starts under the window controls: %+v, title bar bottom %.0f", back.Bounds, macBar.Bottom)
			}
			subtitles, ok := tt.AccessByRole(ui.RoleButton, "查看字幕")
			if !ok {
				t.Fatal("the result header lost 查看字幕")
			}
			left := (float32(size[0]) - 680) / 2
			if back.Bounds.X < left || right(subtitles.Bounds) > left+680 {
				t.Fatalf("the header does not share the result card's column: back %+v, subtitles %+v", back.Bounds, subtitles.Bounds)
			}
			title, ok := tt.Find("本轮练习结算")
			if !ok || title.Y < macBar.Bottom {
				t.Fatalf("the title is not below the window controls: %+v", title)
			}
			saveScreenshot(t, tt, "round-result-header", size)
		})
	}
}
