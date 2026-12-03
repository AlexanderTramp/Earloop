package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"earloop/internal/dict"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// difficultyApp is the practice fixture with a transcript long enough to be
// estimated: 16 plain sentences, read at a steady pace.
func difficultyApp(t *testing.T) *app {
	t.Helper()
	if _, err := dict.Load(); err != nil {
		t.Fatal(err)
	}
	a := focusTransportApp(t)
	a.exitFocus()
	ep := &a.items[0].Episode
	ep.Segments = nil
	for i := range 16 {
		ep.Segments = append(ep.Segments, study.Segment{
			ID: fmt.Sprint(i + 1), Start: float64(i) * 1.6, End: float64(i+1) * 1.6,
			Text: "We often talk about the weather with our friends.",
		})
	}
	a.items[0].Session.SegmentID = "2"
	return a
}

func TestLibraryCardShowsTheEstimate(t *testing.T) {
	a := difficultyApp(t)
	ep := a.items[0].Episode
	v, ok := a.difficultyOf(ep)
	if !ok || v.source != fromEstimate || v.reason == "" {
		t.Fatalf("a long enough English transcript has an estimate: %+v, %v", v, ok)
	}
	a.page = pageLibrary
	a.current = -1
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if !tt.HasText("难度：" + v.level.Label() + "（估计）") {
		t.Fatalf("the library card lacks the estimate %q", v.level.Label())
	}
}

func TestNoEstimateForAShortTranscript(t *testing.T) {
	a := difficultyApp(t)
	a.items[0].Episode.Segments = a.items[0].Episode.Segments[:5]
	if _, ok := a.difficultyOf(a.items[0].Episode); ok {
		t.Fatal("5 sentences must not be given a difficulty")
	}
}

func TestEstimateIsRedoneWhenSentencesAreAdded(t *testing.T) {
	a := difficultyApp(t)
	ep := a.items[0].Episode
	short := ep
	short.Segments = ep.Segments[:5]
	if _, ok := a.difficultyOf(short); ok {
		t.Fatal("too short at first")
	}
	if _, ok := a.difficultyOf(ep); !ok {
		t.Fatal("the estimate must come once recognition has added the sentences")
	}
}

func TestLearnerVerdictReplacesTheEstimateAndCanBeTakenBack(t *testing.T) {
	a := difficultyApp(t)
	ep := a.items[0].Episode
	estimate, _ := a.difficultyOf(ep)
	verdict := study.Hard
	if estimate.level == study.Hard {
		verdict = study.Easy
	}
	a.setMode(study.Watch)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if err := tt.Click(estimate.text()); err != nil {
		t.Fatalf("the playback page has no difficulty button: %v", err)
	}
	if menu := strings.Join(tt.Menu(), "|"); menu != "难|合适|简单|-|按估计显示" {
		t.Fatalf("menu = %q", menu)
	}
	if err := tt.ChooseMenuItem("按估计显示"); err == nil {
		t.Fatal("taking back a verdict that was never given must be disabled")
	}
	if err := tt.ChooseMenuItem(verdict.Label()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	own := "难度：" + verdict.Label() + "（你的判断）"
	if !tt.HasText("难度：" + verdict.Label()) {
		t.Fatalf("the page does not show the verdict %q", verdict.Label())
	}
	if saved, _ := a.store.Difficulty(ep.ID); saved != verdict {
		t.Fatalf("saved verdict = %q", saved)
	}
	if v, _ := a.difficultyOf(ep); v.source != fromEpisode || v.level != verdict || v.reason == "" {
		t.Fatalf("the verdict must replace the level and keep the estimate's reason: %+v", v)
	}

	// The verdict is on the library card too, and survives a restart.
	a.page = pageLibrary
	a.current = -1
	tt.Frame()
	if !tt.HasText(own) {
		t.Fatalf("the library card lacks %q", own)
	}
	a.difficulty = difficultyBook{}
	if v, _ := a.difficultyOf(ep); v.source != fromEpisode || v.level != verdict {
		t.Fatalf("the verdict was not read back from the store: %+v", v)
	}

	// Taking it back returns the estimate.
	a.selectEpisode(0)
	a.showStudy()
	tt.Frame()
	if err := tt.Click(own); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("按估计显示"); err != nil {
		t.Fatal(err)
	}
	if v, _ := a.difficultyOf(ep); v.source != fromEstimate || v.level != estimate.level {
		t.Fatalf("the estimate must be back: %+v", v)
	}
	if saved, _ := a.store.Difficulty(ep.ID); saved != "" {
		t.Fatalf("the verdict stays saved: %q", saved)
	}
}

// The difficulty button joins the playback options without crowding them out
// at the smallest window, and the library card keeps its picture and title.
func TestDifficultyFitsAtBothWindowSizes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := difficultyApp(t)
		ep := a.items[0].Episode
		v, _ := a.difficultyOf(ep)
		a.setMode(study.Watch)
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		button, ok := tt.AccessByRole(ui.RoleMenuButton, v.text())
		speed, speedOK := tt.AccessByRole(ui.RoleMenuButton, "1×")
		if !ok || !speedOK {
			t.Fatalf("%v: missing the difficulty or speed button", size)
		}
		right := button.Bounds.X + button.Bounds.W
		if button.Bounds.X < speed.Bounds.X+speed.Bounds.W || right > float32(size[0]) {
			t.Fatalf("%v: the difficulty button %+v is out of the options row (speed %+v)", size, button.Bounds, speed.Bounds)
		}
		focusVideoScreenshot(t, tt, "difficulty-playback", size)

		a.page = pageLibrary
		a.current = -1
		tt.Advance(time.Second)
		tt.Frame()
		focusVideoScreenshot(t, tt, "difficulty-library", size)
	}
}

func TestStartHintShowsOnlyBeforeTheLearnerHasBegun(t *testing.T) {
	a := difficultyApp(t)
	a.items[0].Session.SegmentID, a.items[0].Session.Position = "1", 0
	a.page, a.current = pageLibrary, -1
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if !tt.HasText(startHint) {
		t.Fatal("a learner who has not begun is told where to start")
	}
	a.setVerdict(a.items[0].Episode, study.Hard)
	tt.Advance(time.Second)
	tt.Frame()
	if tt.HasText(startHint) {
		t.Fatal("a learner who has judged an episode no longer needs the hint")
	}
	a.setVerdict(a.items[0].Episode, "")
	a.items[0].Session.Position = 9 // listened on
	tt.Frame()
	if tt.HasText(startHint) {
		t.Fatal("a learner who has begun no longer needs the hint")
	}
}
