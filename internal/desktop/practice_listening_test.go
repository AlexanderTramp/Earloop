package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestPracticeListeningModes(t *testing.T) {
	for _, size := range [][2]int{{1120, 760}, {1340, 900}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := completeSentenceApp(t)
			a.seek(3, false)
			seg := a.segment()
			tt := ui.NewTester(a.view, size[0], size[1])
			chooseMethod(t, a, tt, "关键词盲听")
			seg = a.segment()
			if !tt.HasText(study.ListeningHints(seg.Text)) {
				t.Fatal("blind listening must show only sparse cues")
			}
			chooseMethod(t, a, tt, "完全盲听")
			if !tt.HasText("字幕已隐藏") || tt.HasText(study.ListeningHints(seg.Text)) {
				t.Fatal("complete blind listening exposed text")
			}
			tt.Advance(200 * time.Millisecond)
			saveScreenshot(t, tt, "blind-listening", size)
			studyClick(t, tt, "查看原句")
			if !tt.HasText("重新隐藏原句") {
				t.Fatal("blind reveal did not expose a hide action")
			}
			studyClick(t, tt, "下一句")
			if !tt.HasText("字幕已隐藏") {
				t.Fatal("blind reveal carried over to the next sentence")
			}
			studyClick(t, tt, "上一句")
			if !a.player.Playing() {
				t.Fatal("the previous sentence must start playing")
			}
			studyClick(t, tt, "循环本句")
			a.player.Seek(seconds(seg.End))
			a.seekSettles = time.Time{}
			tt.Frame()
			if !a.player.Playing() || a.segment().ID != seg.ID || a.player.Position() >= seconds(seg.End) {
				t.Fatal("blind repeat did not wrap at the current sentence boundary")
			}
			studyClick(t, tt, "循环本句")
			a.player.Seek(seconds(seg.End))
			a.seekSettles = time.Time{}
			tt.Frame()
			if a.player.Playing() || a.segment().ID != seg.ID {
				t.Fatal("blind listening did not stop on the current sentence")
			}

			chooseStudyMode(t, tt, "听写练习")
			studyClick(t, tt, "第 1 个词")
			tt.Type("my draft")
			if _, ok := tt.AccessByRole(ui.RoleMenuButton, "听写方式：整句听写"); !ok {
				t.Fatal("the dictation methods are one menu button")
			}
			if _, ok := tt.AccessByRole(ui.RoleRadio, "听音选词"); ok {
				t.Fatal("the methods are listed in a menu, not as segments")
			}
			chooseMethod(t, a, tt, "听音填空")
			seg = a.segment()
			blanks := study.FillBlanks(seg.Text)
			if len(blanks) != 2 {
				t.Fatal("expected two blanks")
			}
			tt.Advance(200 * time.Millisecond)
			saveScreenshot(t, tt, "fill-listening", size)
			studyClick(t, tt, "填写第 1 空")
			tt.Type("wrong")
			tt.Key(0, ui.KeyTab)
			tt.Type(seg.Text[blanks[1][0]:blanks[1][1]])
			tt.Key(0, ui.KeyEnter)
			if !tt.HasText("答对 1 / 2 空") || !tt.HasText("第 1 空") || !tt.HasText("wrong") || !tt.HasText(seg.Text[blanks[0][0]:blanks[0][1]]) {
				t.Fatalf("keyboard fill did not report both outcomes: %q", tt.Texts())
			}
			tt.Advance(200 * time.Millisecond)
			saveScreenshot(t, tt, "fill-listening-feedback", size)
			chooseMethod(t, a, tt, "听音选词")
			tt.Advance(200 * time.Millisecond)
			saveScreenshot(t, tt, "word-choice", size)
			first := seg.Text[blanks[0][0]:blanks[0][1]]
			studyClick(t, tt, first)
			if !tt.HasText("已填 1 / 2 空") {
				t.Fatalf("a chosen word did not fill the first blank: %q", tt.Texts())
			}
			studyClick(t, tt, "撤销")
			if !tt.HasText("已填 0 / 2 空") {
				t.Fatal("undo did not take the word back")
			}
			for _, blank := range blanks {
				studyClick(t, tt, seg.Text[blank[0]:blank[1]])
			}
			studyClick(t, tt, "检查答案")
			if !tt.HasText("独立答对") {
				t.Fatalf("word bank did not grade selected words: %q", tt.Texts())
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
			if !tt.HasText("wrong") || !tt.HasText("答对 1 / 2 空") {
				t.Fatal("switching modes lost the typed attempt")
			}
			studyClick(t, tt, "重做本句")
			if tt.HasText("wrong") || strings.TrimSpace(a.item().Session.FillAttempts[seg.ID].Answers[0]) != "" {
				t.Fatal("retry did not clear prior answers")
			}
		})
	}
}

func TestStudyListeningPractice(t *testing.T) {
	for _, size := range [][2]int{{1120, 760}, {1340, 900}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := studyApp(t)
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
			saveScreenshot(t, tt, "study-blind-shared", size)
			studyClick(t, tt, "听本句")
			a.player.Seek(seconds(seg.End))
			a.seekSettles = time.Time{}
			tt.Frame()
			if a.player.Playing() || a.segment().ID != seg.ID {
				t.Fatal("whole-episode blind listening must stop at the current sentence")
			}
			studyClick(t, tt, "查看原句")
			studyClick(t, tt, "重新隐藏原句")
			chooseStudyMode(t, tt, "听写练习")
			tt.Advance(200 * time.Millisecond)
			studyReview, studyReviewOK := tt.Find("加入复习")
			studyCheck, studyCheckOK := tt.Find("检查答案")
			if !studyReviewOK || !studyCheckOK {
				t.Fatal("missing dictation controls")
			}
			if vibrantOn && a.workbenchPracticeActive() {
				if studyReview.Y < bottom(studyCheck) || studyCheck.W <= studyReview.W || bottom(studyReview) > float32(size[1]) {
					t.Fatalf("review must stay visible below the primary action: %v / %v", studyReview, studyCheck)
				}
			} else if studyReview.H != studyCheck.H {
				t.Fatal("inline actions should match heights")
			}
			chooseMethod(t, a, tt, "听音选词")
			for _, blank := range study.FillBlanks(seg.Text) {
				studyClick(t, tt, seg.Text[blank[0]:blank[1]])
			}
			studyClick(t, tt, "检查答案")
			tt.Advance(200 * time.Millisecond)
			saveScreenshot(t, tt, "study-fill-shared", size)
		})
	}
}

// The single-sentence loop is one control shared by 带字幕听, 关键词盲听 and
// 完全盲听: switching the listening method keeps the same on style, the reveal
// stays in the quick row, and inside blind listening the loop repeats the
// hidden sentence until it is turned off.
func TestListeningLoopIsSharedAcrossMethods(t *testing.T) {
	for _, size := range [][2]int{{1120, 760}, {1340, 900}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := studyApp(t)
			tt := newTester(a, size[0], size[1])
			settle(tt)
			studyClick(t, tt, "循环本句")
			tt.Frame()
			if !a.item().Session.Loop || !tt.HasText("单句循环开") {
				t.Fatalf("the loop did not turn on in 带字幕听: %v", tt.Texts())
			}
			var loop ui.AccessInfo
			for _, name := range []string{"关键词盲听", "完全盲听"} {
				chooseMethod(t, a, tt, name)
				settle(tt)
				var loopOK, revealOK, methodOK bool
				var reveal, method ui.AccessInfo
				loop, loopOK = tt.AccessByRole(ui.RoleButton, "循环本句")
				reveal, revealOK = tt.AccessByRole(ui.RoleButton, "查看原句")
				method, methodOK = tt.AccessByRole(ui.RoleMenuButton, "聆听方式："+name)
				if !loopOK || !revealOK || !methodOK {
					t.Fatalf("%s: missing quick row controls: loop=%v reveal=%v method=%v", name, loopOK, revealOK, methodOK)
				}
				if d := centreY(loop.Bounds) - centreY(reveal.Bounds); d < -1 || d > 1 {
					t.Fatalf("%s: the reveal must stay in the quick row: loop=%v reveal=%v", name, loop.Bounds, reveal.Bounds)
				}
				if d := centreY(loop.Bounds) - centreY(method.Bounds); d < -1 || d > 1 {
					t.Fatalf("%s: the method menu must share the quick row: loop=%v method=%v", name, loop.Bounds, method.Bounds)
				}
				if !a.item().Session.Loop || !tt.HasText("单句循环开") {
					t.Fatalf("%s: the loop turned on in 带字幕听 did not stay on: %v", name, tt.Texts())
				}
				if got := tt.Image().At(int(loop.Bounds.X+loop.Bounds.W/2), int(loop.Bounds.Y+4)); near(got, ui.Hex("#F5F1FF"), 12) {
					t.Fatalf("%s: the on loop pill still looks off: %v", name, got)
				}
			}
			saveScreenshot(t, tt, "blind-loop-on", size)
			studyClick(t, tt, "听本句")
			seg := a.segment()
			a.player.Seek(seconds(seg.End))
			a.seekSettles = time.Time{}
			tt.Frame()
			if !a.player.Playing() || a.segment().ID != seg.ID || a.player.Position() >= seconds(seg.End) {
				t.Fatal("the shared loop did not wrap at the hidden sentence boundary")
			}
			studyClick(t, tt, "循环本句")
			tt.Frame()
			if a.item().Session.Loop || tt.HasText("单句循环开") {
				t.Fatal("the loop did not turn off in blind listening")
			}
			a.player.Seek(seconds(seg.End))
			a.seekSettles = time.Time{}
			tt.Frame()
			if a.player.Playing() || a.segment().ID != seg.ID {
				t.Fatal("blind listening did not stop on the hidden sentence with the loop off")
			}
			chooseMethod(t, a, tt, "带字幕听")
			settle(tt)
			if a.item().Session.Loop || tt.HasText("单句循环开") {
				t.Fatal("the loop turned off in blind listening still showed on in 带字幕听")
			}
		})
	}
}

// Folded Watch keeps the same quick row with the reveal in it, and the blind
// caption still fits inside the window.
func TestBlindFoldedWatchQuickRowHoldsReveal(t *testing.T) {
	for _, size := range [][2]int{{1120, 760}, {1340, 900}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := designApp(t, study.Watch)
			a.prefs.Workbench = workbenchFolded
			a.hideSidebar = true
			tt := newTester(a, size[0], size[1])
			tt.SetTitleBar(macBar)
			settle(tt)
			chooseMethod(t, a, tt, "关键词盲听")
			settle(tt)
			loop, loopOK := tt.AccessByRole(ui.RoleButton, "循环本句")
			reveal, revealOK := tt.AccessByRole(ui.RoleButton, "查看原句")
			method, methodOK := tt.AccessByRole(ui.RoleMenuButton, "聆听方式：关键词盲听")
			if !loopOK || !revealOK || !methodOK {
				t.Fatalf("missing quick row controls: loop=%v reveal=%v method=%v", loopOK, revealOK, methodOK)
			}
			if d := centreY(loop.Bounds) - centreY(reveal.Bounds); d < -1 || d > 1 {
				t.Fatalf("the reveal must stay in the quick row: loop=%v reveal=%v", loop.Bounds, reveal.Bounds)
			}
			if d := centreY(loop.Bounds) - centreY(method.Bounds); d < -1 || d > 1 {
				t.Fatalf("the method menu must share the quick row: loop=%v method=%v", loop.Bounds, method.Bounds)
			}
			hint, ok := tt.Find(study.ListeningHints(a.segment().Text))
			if !ok || bottom(hint) > float32(size[1]) {
				t.Fatalf("the blind caption is not visible: %v", hint)
			}
			saveScreenshot(t, tt, "blind-folded-quick-row", size)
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
	studyClick(t, tt, method.name+"："+method.options[*method.selected])
	tt.Frame()
	studyClick(t, tt, option)
	tt.Frame()
}
