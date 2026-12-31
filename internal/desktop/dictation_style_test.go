package desktop

import (
	"testing"
	"time"

	"earloop/internal/study"
)

func TestDictationChoiceAndCheckShareCenteredStyle(t *testing.T) {
	a := completeSentenceApp(t)
	a.seek(3, false)
	tt := newTester(a, 1340, 900)
	chooseStudyMode(t, tt, "听写练习")
	seg := a.segment()
	blanks := study.FillBlanks(seg.Text)
	if len(blanks) != 2 {
		t.Fatalf("expected 2 blanks, got %d", len(blanks))
	}
	settle(tt)
	for range 10 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	saveScreenshot(t, tt, "dictation-choice-empty", [2]int{1340, 900})

	// Pick the first word so we can inspect the filled slot + used chip state.
	studyClick(t, tt, seg.Text[blanks[0][0]:blanks[0][1]])
	settle(tt)
	saveScreenshot(t, tt, "dictation-choice-partial", [2]int{1340, 900})

	// Measure the prompt sentence center before checking.
	promptBox, ok := tt.Find("听原声，从词库选词填空。")
	if !ok {
		t.Fatal("missing choice instruction")
	}

	// Pick the second word and submit.
	studyClick(t, tt, seg.Text[blanks[1][0]:blanks[1][1]])
	studyClick(t, tt, "检查答案")
	settle(tt)
	for range 10 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	saveScreenshot(t, tt, "dictation-choice-passed-light", [2]int{1340, 900})

	// Result headline and checked sentence stay centered in the same column as the prompt.
	titleBox, ok := tt.Find("独立答对")
	if !ok {
		t.Fatal("missing passed headline")
	}
	sentenceBox, ok := tt.Find(seg.Text)
	if !ok {
		t.Fatal("missing checked sentence")
	}
	promptCenter := promptBox.X + promptBox.W/2
	sentenceCenter := sentenceBox.X + sentenceBox.W/2
	if diff := sentenceCenter - promptCenter; diff < -6 || diff > 6 {
		t.Fatalf("checked sentence drifted off prompt center: prompt=%.1f sentence=%.1f", promptCenter, sentenceCenter)
	}
	if titleBox.X <= sentenceBox.X {
		t.Fatalf("passed headline should be centered, not jammed left: title=%+v sentence=%+v", titleBox, sentenceBox)
	}
	if titleBox.Y+titleBox.H > sentenceBox.Y {
		t.Fatalf("passed headline should sit above sentence: title=%+v sentence=%+v", titleBox, sentenceBox)
	}

	// Check dark appearance too.
	tt.SetDark(true)
	tt.Frame()
	settle(tt)
	saveScreenshot(t, tt, "dictation-choice-passed-dark", [2]int{1340, 900})
}

func TestLongWordChoiceFitsAboveActionsAtCompactSize(t *testing.T) {
	a, tt, _ := fillApp(t, [2]int{1120, 760}, "听音选词")
	a.seek(2, false)
	tt.Frame()
	settle(tt)
	seg := a.segment()
	blanks := study.FillBlanks(seg.Text)
	first, second := seg.Text[blanks[0][0]:blanks[0][1]], seg.Text[blanks[1][0]:blanks[1][1]]
	saveScreenshot(t, tt, "dictation-long-choice-compact-before", [2]int{1120, 760})

	// Pick the second word first (matches TestChooseWordBeforeAndAfterTheCheck)
	// and verify the remaining choice still stays fully visible above 检查答案.
	studyClick(t, tt, second)
	settle(tt)
	saveScreenshot(t, tt, "dictation-long-choice-compact-partial", [2]int{1120, 760})
	firstBtn, ok := tt.Find(first)
	submitBtn, subOK := tt.Find("检查答案")
	if !ok || !subOK {
		t.Fatalf("missing buttons: first=%v (%v) submit=%v (%v)", firstBtn, ok, submitBtn, subOK)
	}
	t.Logf("1120x760 long choice margin: %.1f px (first bottom=%.1f, submit top=%.1f)", submitBtn.Y-(firstBtn.Y+firstBtn.H), firstBtn.Y+firstBtn.H, submitBtn.Y)
	if firstBtn.Y+firstBtn.H > submitBtn.Y-16 {
		t.Fatalf("choice %q is too close to or below 检查答案: first=%+v submit=%+v", first, firstBtn, submitBtn)
	}
	studyClick(t, tt, first)
}
