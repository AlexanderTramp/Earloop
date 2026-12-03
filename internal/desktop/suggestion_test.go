package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"earloop/internal/dict"
	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// moreEpisodes adds n copies of the fixture episode under new IDs, all of
// them imported from the one subscription "Slow News", and returns their IDs.
func moreEpisodes(t *testing.T, a *app, n int) []string {
	t.Helper()
	if _, err := a.store.SaveShow(library.Show{ID: "show1", Title: "Slow News", FeedURL: "https://example.com/feed"}, nil); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for i := range n {
		ep := a.items[0].Episode
		ep.ID = fmt.Sprintf("copy-%d", i)
		a.items = append(a.items, library.Item{Episode: ep, Session: a.items[0].Session})
		guid := fmt.Sprintf("g%d", i)
		if _, err := a.store.SaveShow(library.Show{ID: "show1", Title: "Slow News", FeedURL: "https://example.com/feed"}, []library.ShowItem{{GUID: guid, Title: ep.ID}}); err != nil {
			t.Fatal(err)
		}
		if err := a.store.MarkImported("show1", guid, ep.ID); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, ep.ID)
	}
	return ids
}

func TestTwoHardEpisodesOfAShowSuggestTheWholeShow(t *testing.T) {
	a := difficultyApp(t)
	ids := moreEpisodes(t, a, 3)
	ep := func(i int) study.Episode { return a.items[1+i].Episode }

	a.setVerdict(ep(0), study.Hard)
	if a.suggestion != nil {
		t.Fatalf("one episode is not enough: %q", a.suggestion.text)
	}
	a.setVerdict(ep(1), study.Hard)
	if a.suggestion == nil || !strings.Contains(a.suggestion.text, "《Slow News》") || !strings.Contains(a.suggestion.text, "「难」") {
		t.Fatalf("two hard episodes of one show must suggest the show: %+v", a.suggestion)
	}
	if v, _ := a.difficultyOf(ep(2)); v.source != fromEstimate {
		t.Fatal("nothing changes before the learner agrees")
	}
	a.suggestion.run()
	if v, _ := a.difficultyOf(ep(2)); v.source != fromShow || v.level != study.Hard || v.text() != "难度：难（按节目）" {
		t.Fatalf("the show's verdict must hold for the third episode %s: %+v", ids[2], v)
	}
	// An episode's own word still beats the show's.
	a.setVerdict(ep(2), study.Fitting)
	if v, _ := a.difficultyOf(ep(2)); v.source != fromEpisode || v.level != study.Fitting {
		t.Fatalf("own verdict must win: %+v", v)
	}
	// And the show's verdict can be taken back from an episode that follows it.
	a.setVerdict(ep(2), "")
	a.suggestion = nil
	a.items[0].Episode = ep(2)
	a.setMode(study.Watch)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if err := tt.Click("难度：难（按节目）"); err != nil {
		t.Fatal(err)
	}
	if menu := strings.Join(tt.Menu(), "|"); menu != "难|合适|简单|-|按估计显示|取消整个节目的判断" {
		t.Fatalf("menu = %q", menu)
	}
	if err := tt.ChooseMenuItem("取消整个节目的判断"); err != nil {
		t.Fatal(err)
	}
	if v, _ := a.difficultyOf(ep(2)); v.source != fromEstimate {
		t.Fatalf("the estimate must be back: %+v", v)
	}
}

func TestAShowIsAskedAboutOnce(t *testing.T) {
	a := difficultyApp(t)
	moreEpisodes(t, a, 3)
	a.setVerdict(a.items[1].Episode, study.Easy)
	a.setVerdict(a.items[2].Episode, study.Easy)
	if a.suggestion == nil {
		t.Fatal("no suggestion")
	}
	a.suggestion = nil // left unanswered
	a.setVerdict(a.items[3].Episode, study.Easy)
	if a.suggestion != nil && strings.Contains(a.suggestion.text, "节目") {
		t.Fatalf("a show that was asked about must not be asked again: %q", a.suggestion.text)
	}
}

func TestEpisodesFromAFileHaveNoShowSuggestion(t *testing.T) {
	a := difficultyApp(t)
	for i := range 3 {
		ep := a.items[0].Episode
		ep.ID = fmt.Sprintf("file-%d", i)
		a.setVerdict(ep, study.Hard)
	}
	if a.suggestion != nil && strings.Contains(a.suggestion.text, "节目") {
		t.Fatalf("episodes of no show cannot suggest one: %q", a.suggestion.text)
	}
}

func TestThreeHarderVerdictsSuggestALowerVocabularyLevel(t *testing.T) {
	a := difficultyApp(t)
	a.prefs.Level = string(dict.CET6)
	moreEpisodes(t, a, 3)
	if v, _ := a.difficultyOf(a.items[0].Episode); v.level != study.Fitting {
		t.Fatalf("the fixture is expected to be estimated fitting, got %q", v.level)
	}
	// Different shows' worth of verdicts: use the library fixtures one by one.
	a.setVerdict(a.items[1].Episode, study.Hard)
	a.setVerdict(a.items[2].Episode, study.Hard) // asks about the show first
	a.suggestion = nil
	a.setVerdict(a.items[3].Episode, study.Hard)
	if a.suggestion == nil || !strings.Contains(a.suggestion.text, "更难") || !strings.Contains(a.suggestion.text, "「四级」") {
		t.Fatalf("three harder verdicts at 六级 must suggest 四级: %+v", a.suggestion)
	}
	a.suggestion.run()
	if a.prefs.Level != string(dict.CET4) {
		t.Fatalf("level = %q", a.prefs.Level)
	}
	if len(a.difficulty.trail) != 0 {
		t.Fatalf("the trail must start again: %+v", a.difficulty.trail)
	}
}

func TestNoLowerLevelToSuggestAtTheLowest(t *testing.T) {
	a := difficultyApp(t)
	a.prefs.Level = string(dict.CET4)
	for i := range 3 {
		ep := a.items[0].Episode
		ep.ID = fmt.Sprintf("file-%d", i)
		a.setVerdict(ep, study.Hard)
	}
	if a.suggestion != nil {
		t.Fatalf("there is no level below 四级: %q", a.suggestion.text)
	}
}

func TestAgreeingVerdictBreaksTheTrail(t *testing.T) {
	a := difficultyApp(t)
	a.prefs.Level = string(dict.CET6)
	for i, level := range []study.Difficulty{study.Hard, study.Hard, study.Fitting, study.Hard} {
		ep := a.items[0].Episode
		ep.ID = fmt.Sprintf("file-%d", i)
		a.setVerdict(ep, level)
	}
	if a.suggestion != nil {
		t.Fatalf("a verdict that agrees breaks the run: %q", a.suggestion.text)
	}
}

// dictationApp is the fixture in dictation mode.
func dictationApp(t *testing.T) *app {
	t.Helper()
	a := difficultyApp(t)
	a.prefs.StepHints = true
	a.setMode(study.Dictation)
	return a
}

func finish(a *app, n int, outcome study.Outcome) {
	for range n {
		a.noteOutcome(fmt.Sprint(a.steps.counted != nil, len(a.steps.counted)), outcome) // a fresh sentence each time
	}
}

func TestFiveSmoothDictationsSuggestAHarderWay(t *testing.T) {
	a := dictationApp(t)
	a.listening.AnswerMode = fillByChoice
	finish(a, 4, study.Smooth)
	if a.suggestion != nil {
		t.Fatal("four are not enough")
	}
	finish(a, 1, study.Smooth)
	if a.suggestion == nil || !strings.Contains(a.suggestion.text, "「听音选词」换成「听音填空」") {
		t.Fatalf("suggestion = %+v", a.suggestion)
	}
	a.suggestion.run()
	if a.listening.AnswerMode != fillByTyping {
		t.Fatalf("method = %d, want 听音填空", a.listening.AnswerMode)
	}
	if a.suggestion != nil && a.steps.key == "" {
		t.Fatal("the log must follow the new method")
	}
}

func TestThreeStruggledDictationsSuggestAnEasierWay(t *testing.T) {
	a := dictationApp(t)
	a.listening.AnswerMode = fullDictation
	finish(a, 3, study.Struggled)
	if a.suggestion == nil || !strings.Contains(a.suggestion.text, "「整句听写」换成「听音填空」") {
		t.Fatalf("suggestion = %+v", a.suggestion)
	}
	a.suggestion.run()
	if a.listening.AnswerMode != fillByTyping {
		t.Fatalf("method = %d", a.listening.AnswerMode)
	}
}

func TestStrugglingInTheEasiestWayMarksTheEpisodeHard(t *testing.T) {
	a := dictationApp(t)
	a.listening.AnswerMode = fillByChoice
	finish(a, 3, study.Struggled)
	if a.suggestion == nil || !strings.Contains(a.suggestion.text, "可能偏难") {
		t.Fatalf("suggestion = %+v", a.suggestion)
	}
	ep := a.items[0].Episode
	a.suggestion.run()
	if v, _ := a.difficultyOf(ep); v.level != study.Hard || v.source != fromEpisode {
		t.Fatalf("the episode must be marked hard: %+v", v)
	}
}

func TestEachSentenceCountsOnce(t *testing.T) {
	a := dictationApp(t)
	a.listening.AnswerMode = fullDictation
	for range 5 {
		a.noteOutcome("same", study.Struggled)
	}
	if a.suggestion != nil || len(a.steps.outcomes) != 1 {
		t.Fatalf("one sentence tried five times is one outcome: %+v", a.steps.outcomes)
	}
}

func TestStepHintsCanBeTurnedOffAndNeedEnglishDictationOrBlindListening(t *testing.T) {
	a := dictationApp(t)
	a.prefs.StepHints = false
	finish(a, 3, study.Struggled)
	if a.suggestion != nil {
		t.Fatal("turned off, there must be no suggestion")
	}
	a.prefs.StepHints = true
	a.setMode(study.Watch)
	a.listening.Blind = blindOff
	finish(a, 3, study.Struggled)
	if a.suggestion != nil {
		t.Fatal("listening with captions has nothing to suggest")
	}
}

func TestRevealingBlindSentencesSuggestsCaptions(t *testing.T) {
	a := dictationApp(t)
	a.setMode(study.Watch)
	a.listening.Blind = blindHints
	for i := range 3 {
		a.seek(i, false)
		a.listening.BlindReveal = false
		a.toggleBlindReveal()
	}
	if a.suggestion == nil || !strings.Contains(a.suggestion.text, "「关键词盲听」换成「带字幕听」") {
		t.Fatalf("suggestion = %+v", a.suggestion)
	}
	a.suggestion.run()
	if a.listening.Blind != blindOff {
		t.Fatalf("blind = %d", a.listening.Blind)
	}
}

func TestFillAccuracy(t *testing.T) {
	text := "We often talk about the weather with our friends."
	blanks := study.FillBlanks(text)
	right := &study.FillAttempt{}
	for i, b := range blanks {
		right.Answers[i] = text[b[0]:b[1]]
	}
	if got := fillAccuracy(text, right); got != 100 {
		t.Fatalf("all right = %d", got)
	}
	if got := fillAccuracy(text, &study.FillAttempt{}); got != 0 {
		t.Fatalf("all wrong = %d", got)
	}
}

func TestSuggestionCardIsShownAnsweredAndLeftBehind(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := dictationApp(t)
		a.listening.AnswerMode = fullDictation
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		finish(a, 3, study.Struggled)
		tt.Frame()
		if !tt.HasText("最近 3 句都有些吃力") {
			t.Fatalf("%v: the suggestion is not on the page", size)
		}
		focusVideoScreenshot(t, tt, "suggestion-card", size)
		if err := tt.Click("换成听音填空"); err != nil {
			t.Fatalf("%v: %v", size, err)
		}
		tt.Frame()
		if a.suggestion != nil || a.listening.AnswerMode != fillByTyping || tt.HasText("最近 3 句都有些吃力") {
			t.Fatalf("%v: the answered suggestion must go, method %d", size, a.listening.AnswerMode)
		}
		// Declining for good turns the hints off.
		a.listening.AnswerMode = fullDictation
		finish(a, 3, study.Struggled)
		tt.Frame()
		if err := tt.Click("不再提示"); err != nil {
			t.Fatalf("%v: %v", size, err)
		}
		if a.prefs.StepHints {
			t.Fatalf("%v: 不再提示 must turn the hints off", size)
		}
		// A suggestion about an episode goes when the learner leaves it.
		a.prefs.StepHints = true
		a.steps = stepLog{}
		finish(a, 3, study.Struggled)
		a.page, a.current = pageLibrary, -1
		tt.Frame()
		if a.suggestion != nil {
			t.Fatalf("%v: a suggestion about an episode must not outlive it", size)
		}
	}
}

// On the focus page the card floats clear of the control row.
func TestSuggestionCardClearsTheFocusToolbar(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := dictationApp(t)
		a.listening.AnswerMode = fullDictation
		a.enterFocus()
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		finish(a, 3, study.Struggled)
		tt.Advance(time.Second)
		tt.Frame()
		card, ok := tt.AccessByRole(ui.RoleButton, "换成听音填空")
		check, checkOK := tt.AccessByRole(ui.RoleButton, "检查答案")
		if !ok || !checkOK {
			t.Fatalf("%v: missing the suggestion or the check button", size)
		}
		if card.Bounds.Y < check.Bounds.Y+check.Bounds.H && card.Bounds.Y+card.Bounds.H > check.Bounds.Y &&
			card.Bounds.X < check.Bounds.X+check.Bounds.W && card.Bounds.X+card.Bounds.W > check.Bounds.X {
			t.Fatalf("%v: the suggestion %+v covers the check button %+v", size, card.Bounds, check.Bounds)
		}
		focusVideoScreenshot(t, tt, "suggestion-focus", size)
	}
}
