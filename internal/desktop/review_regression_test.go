package desktop

import (
	"testing"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// The review page has no sidebar, so its back button must clear the window
// controls.
func TestReviewPageBackButtonClearsTheWindowControls(t *testing.T) {
	a := studyApp(t)
	a.listening.AnswerMode = fullDictation
	a.setMode(study.Dictation)
	a.answer = "We can practise short passage."
	tt := ui.NewTester(a.view, 1340, 900)
	tt.SetTitleBar(macBar)
	studyClick(t, tt, "检查答案")
	a.finishPractice()
	tt.Frame()
	studyClick(t, tt, "重听错句（1）")
	if !a.review.open {
		t.Fatal("the review page did not open")
	}
	tt.Frame()
	for _, node := range tt.AccessAll() {
		b := node.Bounds
		if node.Role == ui.RoleButton && b.W > 0 && b.X < macBar.Left && b.Y < macBar.Bottom && b.X+b.W > 0 && b.Y+b.H > 0 {
			t.Fatalf("review page: %q sits under the window controls: %+v", node.Name, b)
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "返回"); !ok {
		t.Fatal("the review page lost its back button")
	}
}

// Icon buttons read the colour tokens of the skin in use, not the ones the
// program started with.
func TestIconToneFollowsTheSkin(t *testing.T) {
	a := studyApp(t)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.SetDark(true)
	tt.Frame()
	tone := onCanvas()
	if tone.rest != muted || tone.hover != ink || tone.hoverFill != well || tone.hover == classicSkin.ink {
		t.Fatalf("icon tone is stale: %+v", tone)
	}
	a.prefs.ColorTheme = "nord"
	tt.Frame()
	if onCanvas().hover != themeSkin("nord", true).ink {
		t.Fatal("icon tone ignores the chosen palette")
	}
}

// A round opens in the page, under the sidebar, like one analysis of the 语法
// page; going to another page ends it.
func TestReviewRoundOpensInThePageAndEndsWhenLeaving(t *testing.T) {
	a := studyApp(t)
	a.listening.AnswerMode = fullDictation
	a.setMode(study.Dictation)
	a.answer = "We can practise short passage."
	tt := ui.NewTester(a.view, 1340, 900)
	studyClick(t, tt, "检查答案")
	a.finishPractice()
	tt.Frame()
	studyClick(t, tt, "重听错句（1）")
	a.closeReview()
	a.page = pageReviews
	tt.Frame()
	if err := tt.Click("重听原句"); err != nil || !a.review.open {
		t.Fatalf("the round did not open: %v", err)
	}
	tt.Frame()
	if !vibrantOn {
		if _, ok := tt.AccessByRole(ui.RoleButton, "首页"); !ok {
			t.Fatal("the sidebar must stay while a round is open")
		}
		if err := tt.Click("首页"); err != nil || a.review.open {
			t.Fatalf("leaving the page must end the round: %v, open=%v", err, a.review.open)
		}
		return
	}
	// Vibrant review round uses a focused full-canvas layout with a dedicated 返回 button.
	if err := tt.Click("返回"); err != nil || a.review.open {
		t.Fatalf("returning from the review round must close it: %v, open=%v", err, a.review.open)
	}
}
