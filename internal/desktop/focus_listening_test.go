package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestFocusListeningModes(t *testing.T) {
	for _, size := range [][2]int{{1120, 760}, {1340, 900}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := completeSentenceApp(t)
			a.enterFocus()
			a.seek(3, false)
			seg := a.segment()
			a.focus.Translation = true
			tt := ui.NewTester(a.view, size[0], size[1])
			chooseMethod(t, a, tt, "关键词盲听")
			if !tt.HasText(study.ListeningHints(seg.Text)) || tt.HasText("本句暂无译文") {
				t.Fatal("blind listening must show only sparse cues")
			}
			chooseMethod(t, a, tt, "完全盲听")
			if !tt.HasText("字幕已隐藏") || tt.HasText(study.ListeningHints(seg.Text)) {
				t.Fatal("complete blind listening exposed text")
			}
			tt.Advance(200 * time.Millisecond)
			focusVideoScreenshot(t, tt, "blind-listening", size)
			focusTransportClick(t, tt, "查看原句")
			if !tt.HasText("重新隐藏原句") {
				t.Fatal("blind reveal did not expose a hide action")
			}
			focusTransportClick(t, tt, "下一句")
			if !tt.HasText("字幕已隐藏") {
				t.Fatal("blind reveal carried over to the next sentence")
			}
			focusTransportClick(t, tt, "上一句")
			focusTransportClick(t, tt, "循环本句")
			focusTransportClick(t, tt, "听本句")
			a.player.Seek(seconds(seg.End))
			a.seekSettles = time.Time{}
			tt.Frame()
			if !a.player.Playing() || a.segment().ID != seg.ID || a.player.Position() >= seconds(seg.End) {
				t.Fatal("blind repeat did not wrap at the current sentence boundary")
			}
			focusTransportClick(t, tt, "循环本句")
			a.player.Seek(seconds(seg.End))
			a.seekSettles = time.Time{}
			tt.Frame()
			if a.player.Playing() || a.segment().ID != seg.ID {
				t.Fatal("blind listening did not stop on the current sentence")
			}

			focusTransportClick(t, tt, "听写练习")
			focusTransportClick(t, tt, "第 1 个词")
			tt.Type("my draft")
			method, ok := tt.AccessByRole(ui.RoleMenuButton, "听写方式：整句听写")
			rate, rateOK := tt.AccessByRole(ui.RoleMenuButton, "播放速度 1×")
			if !ok || !rateOK || method.Bounds.H != rate.Bounds.H || method.Bounds.Y != rate.Bounds.Y {
				t.Fatalf("the method choice must be one button, as tall as the speed button and in its row: %+v %+v", method.Bounds, rate.Bounds)
			}
			if _, ok := tt.AccessByRole(ui.RoleRadio, "听音选词"); ok {
				t.Fatal("the methods are listed in a menu, not as segments")
			}
			chooseMethod(t, a, tt, "听音填空")
			if _, ok := tt.AccessByRole(ui.RoleButton, "重听本句"); ok {
				t.Fatal("fill-in displays a second sentence playback control")
			}
			center := float32(size[0]) / 2
			transport := focusPageControlRow(t, tt, center, space2, "播放原句", "检查答案")
			focusTransportClick(t, tt, "播放原句")
			playing := focusPageControlRow(t, tt, center, space2, "暂停", "检查答案")
			focusPageNear(t, "transport width while playing", playing.W, transport.W)
			focusTransportClick(t, tt, "暂停")
			blanks := study.FillBlanks(seg.Text)
			if len(blanks) != 2 || tt.HasText("本句暂无译文") {
				t.Fatal("expected two blanks and a concealed translation")
			}
			tt.Advance(200 * time.Millisecond)
			focusVideoScreenshot(t, tt, "fill-listening", size)
			focusTransportClick(t, tt, "第 1 空")
			tt.Type("wrong")
			tt.Key(0, ui.KeyTab)
			tt.Type(seg.Text[blanks[1][0]:blanks[1][1]])
			tt.Key(0, ui.KeyEnter)
			if !tt.HasText(fmt.Sprintf("✕ %s（你填了 wrong）", seg.Text[blanks[0][0]:blanks[0][1]])) || !tt.HasText("✓ "+seg.Text[blanks[1][0]:blanks[1][1]]) {
				t.Fatal("keyboard fill did not report both outcomes")
			}
			if _, ok := tt.AccessByRole(ui.RoleButton, "下一句"); ok {
				t.Fatal("next arrow duplicates the submitted fill-in action")
			}
			var buttons []ui.Rect
			for _, label := range []string{"上一句", "播放原句", "听下一句", "查看原句", "重做本句", "加入复习", "播放速度 1×"} {
				if r, ok := tt.Find(label); ok {
					buttons = append(buttons, r)
				}
			}
			for i := range buttons {
				for j := i + 1; j < len(buttons); j++ {
					a, b := buttons[i], buttons[j]
					if a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H {
						t.Fatalf("actions overlap: %+v and %+v", a, b)
					}
				}
			}
			focusPageControlRow(t, tt, center, space2, "播放原句", "听下一句")
			tt.Advance(200 * time.Millisecond)
			focusVideoScreenshot(t, tt, "fill-listening-feedback", size)
			chooseMethod(t, a, tt, "听音选词")
			tt.Advance(200 * time.Millisecond)
			focusVideoScreenshot(t, tt, "word-choice", size)
			first := seg.Text[blanks[0][0]:blanks[0][1]]
			focusTransportClick(t, tt, first)
			focusTransportClick(t, tt, "第 1 空")
			for _, blank := range blanks {
				focusTransportClick(t, tt, seg.Text[blank[0]:blank[1]])
			}
			focusTransportClick(t, tt, "检查答案")
			if !tt.HasText("✓ " + first) {
				t.Fatal("word bank did not grade selected words")
			}
			saved := persistedPracticeSession(t, a)
			if saved.FillAttempts[seg.ID] == nil || saved.WordAttempts[seg.ID] == nil || !saved.WordAttempts[seg.ID].Submitted {
				t.Fatal("assisted attempts were not saved separately")
			}
			chooseMethod(t, a, tt, "整句听写")
			if a.answer != "my draft" || a.grade != nil || !tt.HasText("听原声，写下你听到的句子。") {
				t.Fatal("assisted practice altered the full dictation draft or grade")
			}
			chooseMethod(t, a, tt, "听音填空")
			if !tt.HasText(fmt.Sprintf("✕ %s（你填了 wrong）", first)) {
				t.Fatal("switching modes lost the typed attempt")
			}
			focusTransportClick(t, tt, "重做本句")
			if tt.HasText(fmt.Sprintf("✕ %s（你填了 wrong）", first)) || strings.TrimSpace(a.item().Session.FillAttempts[seg.ID].Answers[0]) != "" {
				t.Fatal("retry did not clear prior answers")
			}
		})
	}
}

func TestStudyAndFocusShareListeningPractice(t *testing.T) {
	for _, size := range [][2]int{{1120, 760}, {1340, 900}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := focusTransportApp(t)
			a.exitFocus()
			seg := a.segment()
			a.item().Episode.Segments[a.index()].Translation = "当前原句的译文"
			a.query = seg.Text
			tt := ui.NewTester(a.view, size[0], size[1])
			chooseMethod(t, a, tt, "关键词盲听")
			if !tt.HasText(study.ListeningHints(seg.Text)) {
				t.Fatal("missing blind listening hint")
			}
			chooseMethod(t, a, tt, "完全盲听")
			if !tt.HasText("字幕已隐藏") || tt.HasText(seg.Text) || tt.HasText("当前原句的译文") || tt.HasText("字幕搜索") {
				t.Fatal("whole-episode sidebar or caption exposed the answer")
			}
			tt.Advance(200 * time.Millisecond)
			focusVideoScreenshot(t, tt, "study-blind-shared", size)
			focusTransportClick(t, tt, "听本句")
			a.player.Seek(seconds(seg.End))
			a.seekSettles = time.Time{}
			tt.Frame()
			if a.player.Playing() || a.segment().ID != seg.ID {
				t.Fatal("whole-episode blind listening must stop at the current sentence")
			}
			focusTransportClick(t, tt, "查看原句")
			focusTransportClick(t, tt, "重新隐藏原句")
			focusTransportClick(t, tt, "听写练习")
			tt.Advance(200 * time.Millisecond)
			studyReview, studyReviewOK := tt.Find("加入复习")
			studyCheck, studyCheckOK := tt.Find("检查答案")
			if !studyReviewOK || !studyCheckOK || studyReview.H != studyCheck.H {
				t.Fatalf("review button must match the action row height: %+v / %+v", studyReview, studyCheck)
			}
			chooseMethod(t, a, tt, "听音选词")
			for _, blank := range study.FillBlanks(seg.Text) {
				focusTransportClick(t, tt, seg.Text[blank[0]:blank[1]])
			}
			focusTransportClick(t, tt, "检查答案")
			a.enterFocus()
			tt.Frame()
			if !tt.HasText("听下一句") || !tt.HasText("重做本句") {
				t.Fatal("submitted word bank attempt was lost when entering focus")
			}
			chooseMethod(t, a, tt, "听音填空")
			focusTransportClick(t, tt, "第 1 空")
			tt.Type("draft")
			focusTransportClick(t, tt, "普通")
			if got := a.item().Session.FillAttempts[seg.ID].Answers[0]; got != "draft" || !tt.HasText("听原声，填入缺少的词。") {
				t.Fatalf("fill mode or draft was lost on return: %q", got)
			}
			tt.Advance(200 * time.Millisecond)
			focusVideoScreenshot(t, tt, "study-fill-shared", size)
			focusTransportClick(t, tt, "专注")
			chooseMethod(t, a, tt, "整句听写")
			tt.Advance(200 * time.Millisecond)
			answer, answerOK := tt.Find("第 1 个词")
			review, reviewOK := tt.Find("加入复习")
			play, playOK := tt.Find("播放原句")
			if !answerOK || !reviewOK || !playOK || !studyReviewOK || review.W >= 2*answer.W {
				t.Fatalf("review button should stay compact: %+v / %+v", review, answer)
			}
			focusPageNear(t, "review width across pages", review.W, studyReview.W)
			focusPageNear(t, "review height across pages", review.H, studyReview.H)
			focusPageNear(t, "review toolbar alignment", review.Y+review.H/2, play.Y+play.H/2)
			tt.Advance(200 * time.Millisecond)
			focusVideoScreenshot(t, tt, "focus-review-compact", size)
		})
	}
}

// chooseMethod picks a practice method from the menu of the method button.
func chooseMethod(t *testing.T, a *app, tt *ui.Tester, option string) {
	t.Helper()
	method, ok := a.practiceMethod()
	if !ok {
		t.Fatalf("the open mode offers no method to choose %q from", option)
	}
	focusPageClick(t, tt, method.name+"："+method.options[*method.selected])
	tt.Frame()
	focusPageClick(t, tt, option)
	tt.Frame()
}
