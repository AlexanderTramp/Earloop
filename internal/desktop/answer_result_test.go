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

// Two sentences with two blanks each.
const (
	textTwo   = "Although the team had been working on the new design for nearly six months, we still needed another week to finish."
	textThree = "Because the weather turned unexpectedly stormy yesterday afternoon, everybody postponed the outdoor celebration indefinitely."
)

// resultApp is the fixture's dictation of its second sentence, with the cues
// on and recorded, in a window of the given size.
func resultApp(t *testing.T, size [2]int) (*app, *ui.Tester, *[]resultSound) {
	t.Helper()
	played := cuePlayed(t)
	a := studyApp(t)
	a.prefs.ReviewSounds = true
	segments := a.item().Episode.Segments
	segments[1].Text, segments[2].Text = textTwo, textThree
	a.invalidatePracticeUnits()
	a.listening.AnswerMode = fullDictation
	a.setMode(study.Dictation)
	a.seek(1, false)
	tt := ui.NewTester(a.view, size[0], size[1])
	tt.Frame()
	return a, tt, played
}

// typeAnswer writes an answer into the boxes of the dictation.
func writeAnswer(t *testing.T, tt *ui.Tester, answer string) {
	t.Helper()
	studyClick(t, tt, "第 1 个词")
	tt.Type(answer)
}

func wantTexts(t *testing.T, tt *ui.Tester, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !tt.HasText(text) {
			t.Fatalf("lacks %q: %q", text, tt.Texts())
		}
	}
}

func rejectTexts(t *testing.T, tt *ui.Tester, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if tt.HasText(text) {
			t.Fatalf("still shows %q: %q", text, tt.Texts())
		}
	}
}

// A checked dictation says how it went on the first screen: the headline, the
// original marked in place, the one primary next step. A right answer goes
// on, a missed one is written again, and the sentence looked at is not a right
// answer. The cue sounds once per check.
func TestDictationResultCases(t *testing.T) {
	const text = textTwo
	cases := []struct {
		name, answer string
		headline     []string
		primary      string
		sound        resultSound
	}{
		{"all right", text, []string{"独立写对"}, "通过了，听下一句", soundCorrect},
		{"partial", "Although the team had been working", []string{"答对 6 / 21 词", "漏写"}, "重新听写", soundMissed},
		{"all wrong", "Nothing here matches", []string{"还没写对", "文本匹配率 0%"}, "重新听写", soundMissed},
	}
	for _, size := range homeSizes {
		for _, c := range cases {
			t.Run(fmt.Sprintf("%s %dx%d", c.name, size[0], size[1]), func(t *testing.T) {
				a, tt, played := resultApp(t, size)
				writeAnswer(t, tt, c.answer)
				rejectTexts(t, tt, c.headline[0])
				studyClick(t, tt, "检查答案")
				tt.Advance(time.Second)
				wantTexts(t, tt, c.headline...)
				wantTexts(t, tt, c.primary)
				rejectTexts(t, tt, "检查答案")
				if _, ok := tt.AccessByRole(ui.RoleButton, c.primary); !ok {
					t.Fatalf("the primary %q is not a button", c.primary)
				}
				if len(*played) != 1 || (*played)[0] != c.sound {
					t.Fatalf("cues = %v, want one %v", *played, c.sound)
				}
				// A second check, by any path, changes and sounds nothing.
				a.gradeAnswer()
				tt.Frame()
				if len(*played) != 1 {
					t.Fatalf("a repeated check sounded again: %v", *played)
				}
				saveScreenshot(t, tt, "result-dictation-"+strings.ReplaceAll(c.name, " ", "-"), size)
			})
		}
	}
}

// Enter after the result does what the primary button does, and a new letter
// takes the result away.
func TestDictationResultEnterAndEditing(t *testing.T) {
	a, tt, played := resultApp(t, [2]int{1340, 900})
	writeAnswer(t, tt, textTwo)
	tt.Key(0, ui.KeyEnter)
	wantTexts(t, tt, "独立写对", "通过了，听下一句")
	if len(*played) != 1 {
		t.Fatalf("cues = %v", *played)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.segment().ID != "3" || a.grade != nil {
		t.Fatalf("Enter on a right result must go on: sentence %s, grade %v", a.segment().ID, a.grade)
	}
	rejectTexts(t, tt, "独立写对")

	writeAnswer(t, tt, "Because")
	studyClick(t, tt, "检查答案")
	wantTexts(t, tt, "答对 1 / ", "重新听写")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.grade != nil || a.answer != "" {
		t.Fatal("Enter on a missed result must write it again")
	}
	rejectTexts(t, tt, "答对 1 / ")

	writeAnswer(t, tt, "Because the weather")
	studyClick(t, tt, "检查答案")
	studyClick(t, tt, "第 1 个词")
	tt.Type("x")
	tt.Frame()
	if a.grade != nil {
		t.Fatal("editing a box must take the stale result away")
	}
	rejectTexts(t, tt, "答对 ", "文本匹配率")
}

// A sentence looked at is not a right answer, before or after the check, and
// the result is lost by leaving the sentence.
func TestDictationResultLookedAtAndReturn(t *testing.T) {
	for _, size := range homeSizes {
		a, tt, played := resultApp(t, size)
		a.startRound(5, false)
		studyClick(t, tt, "查看原句")
		tt.Advance(time.Second)
		wantTexts(t, tt, "已查看原句", "不算独立写对", textTwo)
		if len(*played) != 0 {
			t.Fatalf("looking at the original sounded: %v", *played)
		}
		saveScreenshot(t, tt, "result-dictation-looked", size)
		// Revealing the original scrolls the feedback into view. With taller
		// fallback fonts the first word can be above the visible workbench.
		feedback, ok := tt.Find("已查看原句")
		if !ok || feedback.H <= 0 {
			t.Fatalf("%v: revealed feedback is outside the workbench: %v", size, feedback)
		}
		tt.Scroll(feedback.X+feedback.W/2, centreY(feedback), 0, -1000)
		settle(tt)
		writeAnswer(t, tt, textTwo)
		studyClick(t, tt, "检查答案")
		wantTexts(t, tt, "写对了", "看过原句，不算独立写对")
		rejectTexts(t, tt, "独立写对  ")
		if r := a.item().Session.Round; r != nil && r.Independent[a.segment().ID] {
			t.Fatal("a looked-at sentence counted as independent")
		}

		a.seek(2, false)
		a.seek(1, false)
		tt.Frame()
		if a.grade != nil {
			t.Fatal("returning to a sentence kept the old grade")
		}
		rejectTexts(t, tt, "写对了", "已查看原句")
	}
}

// The dictation boxes mark each word in place once checked, in a colour and
// with the wording of the result above.
func TestDictationBoxesAreMarkedInPlace(t *testing.T) {
	a, tt, _ := resultApp(t, [2]int{1340, 900})
	writeAnswer(t, tt, strings.Replace(textTwo, "been", "wrong", 1))
	studyClick(t, tt, "检查答案")
	if a.grade == nil || a.grade.Passed() {
		t.Fatal("the fixture answer must be missed")
	}
	states := slotStates(strings.Fields(a.answer), *a.grade)
	if len(states) != 21 || states[4] != study.WordMissed || states[0] == study.WordMissed {
		t.Fatalf("slot states = %v", states)
	}
	wantTexts(t, tt, "答对 20 / 21 词", "漏写 been")
	if !strings.Contains(strings.Join(tt.Texts(), "|"), "你的答案") {
		// The compact result names the written words only for a missed
		// whole-sentence answer; the boxes carry them in place.
		t.Log("the boxes carry the written words")
	}
}

// fillApp is the fixture's second sentence as the fill-in listening practice.
func fillApp(t *testing.T, size [2]int, method string) (*app, *ui.Tester, *[]resultSound) {
	t.Helper()
	a, tt, played := resultApp(t, size)
	chooseMethod(t, a, tt, method)
	tt.Advance(200 * time.Millisecond)
	return a, tt, played
}

// The fill-in result shows which blank is wrong, what was written and what it
// should be; Enter checks, a second check changes nothing, and the primary
// button goes on with a clear name.
func TestFillInResultCases(t *testing.T) {
	for _, size := range homeSizes {
		a, tt, played := fillApp(t, size, "听音填空")
		seg := a.segment()
		blanks := study.FillBlanks(seg.Text)
		word := func(i int) string { return seg.Text[blanks[i][0]:blanks[i][1]] }
		wantTexts(t, tt, "第 1 空", "第 2 空")
		rejectTexts(t, tt, "答对", "独立答对")
		if _, ok := tt.AccessByRole(ui.RoleButton, "检查答案"); !ok {
			t.Fatal("the check button is missing")
		}
		studyClick(t, tt, "填写第 1 空")
		tt.Type("wrong")
		tt.Key(0, ui.KeyTab)
		tt.Type(word(1))
		tt.Key(0, ui.KeyEnter)
		tt.Advance(time.Second)
		wantTexts(t, tt, "答对 1 / 2 空", "你填 ", "wrong", word(0))
		wantTexts(t, tt, "听下一句")
		if len(*played) != 1 || (*played)[0] != soundMissed {
			t.Fatalf("cues = %v", *played)
		}
		if vibrantOn {
			sentence, ok := tt.Find(seg.Text)
			blank, found := tt.Find("第 1 空")
			if !ok || !found || sentence.Y+sentence.H >= blank.Y {
				t.Fatalf("fill result layout: sentence=%v (%v) blank=%v (%v)", sentence, ok, blank, found)
			}
		} else {
			original, ok := tt.Find("原文")
			blank, found := tt.Find("第 1 空")
			if !ok || !found || original.X != blank.X || original.Y >= blank.Y {
				t.Fatalf("fill result labels: %v %v", original, blank)
			}
		}
		saveScreenshot(t, tt, "result-fill-partial", size)
		a.submitFill(a.fillAttempt(seg), 2)
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if a.segment().ID != "3" {
			t.Fatalf("Enter on the result must go on, sentence %s", a.segment().ID)
		}
		if len(*played) != 1 {
			t.Fatalf("a repeated check sounded: %v", *played)
		}

		// All right, all wrong and a retry, on the third sentence.
		seg = a.segment()
		blanks = study.FillBlanks(seg.Text)
		studyClick(t, tt, "填写第 1 空")
		tt.Type("no")
		tt.Key(0, ui.KeyTab)
		tt.Type("no")
		studyClick(t, tt, "检查答案")
		wantTexts(t, tt, "答对 0 / 2 空")
		studyClick(t, tt, "重做本句")
		rejectTexts(t, tt, "答对 0 / 2 空")
		studyClick(t, tt, "填写第 1 空")
		tt.Type(seg.Text[blanks[0][0]:blanks[0][1]])
		tt.Key(0, ui.KeyTab)
		tt.Type(seg.Text[blanks[1][0]:blanks[1][1]])
		studyClick(t, tt, "检查答案")
		tt.Advance(time.Second)
		wantTexts(t, tt, "独立答对")
		if last := (*played)[len(*played)-1]; last != soundCorrect {
			t.Fatalf("cues = %v", *played)
		}
	}
}

// The choice of words shows where the next word goes, what has been used and
// how to take one back, says nothing about right or wrong before the check,
// and only then enables the check.
func TestChooseWordBeforeAndAfterTheCheck(t *testing.T) {
	for _, size := range homeSizes {
		a, tt, played := fillApp(t, size, "听音选词")
		seg := a.segment()
		blanks := study.FillBlanks(seg.Text)
		first, second := seg.Text[blanks[0][0]:blanks[0][1]], seg.Text[blanks[1][0]:blanks[1][1]]
		wantTexts(t, tt, "第 1 空", "第 2 空", "已填 0 / 2 空")
		submit, ok := tt.AccessByRole(ui.RoleButton, "检查答案")
		if !ok || !submit.Disabled {
			t.Fatal("the check must be off while a blank is empty")
		}
		studyClick(t, tt, second)
		wantTexts(t, tt, "已填 1 / 2 空")
		if slot, ok := tt.AccessByRole(ui.RoleButton, "第 1 空："+second); !ok || slot.Disabled {
			t.Fatalf("the word did not land in the first blank, which can be clicked to take it back: %v", ok)
		}
		if used, ok := tt.AccessByRole(ui.RoleButton, second); !ok || !used.Disabled {
			t.Fatal("a used word must be dimmed")
		}
		saveScreenshot(t, tt, "choose-word-before-1", size)
		studyClick(t, tt, "撤销")
		wantTexts(t, tt, "已填 0 / 2 空")
		studyClick(t, tt, first)
		studyClick(t, tt, second)
		wantTexts(t, tt, "已填 2 / 2 空")
		rejectTexts(t, tt, "答对", "独立答对", "没答对")
		if len(*played) != 0 {
			t.Fatalf("a cue sounded before the check: %v", *played)
		}
		if submit, ok = tt.AccessByRole(ui.RoleButton, "检查答案"); !ok || submit.Disabled {
			t.Fatal("the check must be on when every blank is filled")
		}
		saveScreenshot(t, tt, "choose-word-before-2", size)
		tt.Key(0, ui.KeyEnter)
		tt.Advance(time.Second)
		wantTexts(t, tt, "独立答对", "听下一句")
		if len(*played) != 1 || (*played)[0] != soundCorrect {
			t.Fatalf("cues = %v", *played)
		}
		saveScreenshot(t, tt, "choose-word-after-right", size)

		// A wrong choice names the blank, what was chosen and the answer.
		a.seek(2, false)
		tt.Frame()
		seg = a.segment()
		blanks = study.FillBlanks(seg.Text)
		first, second = seg.Text[blanks[0][0]:blanks[0][1]], seg.Text[blanks[1][0]:blanks[1][1]]
		studyClick(t, tt, second)
		studyClick(t, tt, first)
		studyClick(t, tt, "检查答案")
		tt.Advance(time.Second)
		wantTexts(t, tt, "答对 0 / 2 空", "第 1 空", "第 2 空")
		if (*played)[len(*played)-1] != soundMissed {
			t.Fatalf("cues = %v", *played)
		}
		saveScreenshot(t, tt, "choose-word-after-wrong", size)
	}
}

// The sounds follow the one switch, and a result seen again after a redraw
// does not sound.
func TestResultSoundsFollowTheSwitchAndNeverRepeatOnRedraw(t *testing.T) {
	a, tt, played := resultApp(t, [2]int{1340, 900})
	a.prefs.ReviewSounds = false
	writeAnswer(t, tt, textTwo)
	studyClick(t, tt, "检查答案")
	if len(*played) != 0 {
		t.Fatalf("the switch is off: %v", *played)
	}
	a.prefs.ReviewSounds = true
	for range 5 {
		tt.Advance(time.Second)
	}
	if len(*played) != 0 {
		t.Fatalf("a redraw sounded: %v", *played)
	}
}

// Reduced motion shows the marked words at once, with no wait.
func TestResultShowsAtOnceWithReducedMotion(t *testing.T) {
	a, tt, _ := resultApp(t, [2]int{1340, 900})
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	writeAnswer(t, tt, textTwo)
	studyClick(t, tt, "检查答案")
	tt.Frame()
	wantTexts(t, tt, "独立写对")
	_ = a
}

// An answered word of the word review is one result with the same hierarchy:
// the headline, the word with its reading, what was written and the
// sentence, and Enter goes on from the result.
func TestWordReviewResultHierarchy(t *testing.T) {
	// The review of words is covered by word_review_test.go: this checks
	// the pieces the result is built from.
	res := wordResultOf(wordForTest("tide", "The tide came in."), "tid", false, false, "明天再问一次")
	if res.kind != resultMissed || res.title != "没写对" || len(res.yours) != 1 || res.yours[0].text != "tid" || res.word == nil || res.word.Sentence != "The tide came in." {
		t.Fatalf("result = %+v", res)
	}
	if res = wordResultOf(wordForTest("tide", ""), "", false, true, ""); res.kind != resultRevealed || res.title != "没记起来" {
		t.Fatalf("result = %+v", res)
	}
	if res = wordResultOf(wordForTest("tide", ""), "tide", true, false, ""); res.kind != resultPassed || res.title != "写对了" {
		t.Fatalf("result = %+v", res)
	}
}

func wordForTest(id, sentence string) wordbook.Word {
	return wordbook.Word{ID: id, Word: id, Sentence: sentence}
}

// The results read in the dark appearance, with the workbench dragged wide,
// and with a long sentence; the screens are kept for the eye.
func TestResultScreensInDarkAndWide(t *testing.T) {
	for _, size := range homeSizes {
		for _, scene := range []string{"dark", "wide", "long"} {
			a, tt, _ := resultApp(t, size)
			switch scene {
			case "dark":
				tt.SetDark(true)
			case "wide":
				a.prefs.SidePanelWidth = sidePanelMaxWidth
			case "long":
				a.item().Episode.Segments[1].Text = strings.Repeat(textTwo+" ", 3)
				a.invalidatePracticeUnits()
				a.seek(1, false)
			}
			tt.Advance(time.Second)
			writeAnswer(t, tt, "Although the team")
			studyClick(t, tt, "检查答案")
			tt.Advance(time.Second)
			wantTexts(t, tt, "重新听写")
			saveScreenshot(t, tt, "result-scene-"+scene, size)
		}
	}
}

// Replaying or looping the current sentence after checking an answer or
// revealing the original must keep the checked result in place; only moving
// to another sentence or explicitly retrying clears it.
func TestDictationResultSurvivesSameSentenceReplay(t *testing.T) {
	a, tt, _ := resultApp(t, [2]int{1340, 900})
	a.item().Session.Loop = true
	writeAnswer(t, tt, textTwo)
	studyClick(t, tt, "检查答案")
	tt.Advance(time.Second)
	wantTexts(t, tt, "独立写对", "通过了，听下一句")
	rejectTexts(t, tt, "检查答案")

	// Looping back to the start of the same sentence keeps the checked result.
	a.seek(a.index(), true)
	tt.Frame()
	if a.grade == nil || !a.revealed {
		t.Fatalf("same-sentence seek cleared result: grade=%v revealed=%v", a.grade, a.revealed)
	}
	wantTexts(t, tt, "独立写对", "通过了，听下一句")
	rejectTexts(t, tt, "检查答案")

	// Seeking to a position within the same sentence also keeps the result.
	seg := a.segment()
	a.seekToPosition((seg.Start + seg.End) / 2)
	tt.Frame()
	if a.grade == nil || !a.revealed {
		t.Fatalf("same-sentence seekToPosition cleared result: grade=%v revealed=%v", a.grade, a.revealed)
	}
	wantTexts(t, tt, "独立写对", "通过了，听下一句")

	// Explicitly retrying still clears the result.
	a.retryDictation()
	tt.Frame()
	if a.grade != nil || a.revealed || a.answer != "" {
		t.Fatalf("retryDictation must clear state: grade=%v revealed=%v answer=%q", a.grade, a.revealed, a.answer)
	}

	// Revealing the original also survives a same-sentence replay.
	a.revealStudyAnswer()
	tt.Frame()
	a.seek(a.index(), true)
	tt.Frame()
	if !a.revealed {
		t.Fatal("same-sentence seek cleared revealed original")
	}

	// Moving to a different sentence clears the revealed state.
	a.seek(a.index()+1, false)
	tt.Frame()
	if a.grade != nil || a.revealed {
		t.Fatalf("moving to another sentence must clear state: grade=%v revealed=%v", a.grade, a.revealed)
	}
}
