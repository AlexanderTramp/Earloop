package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"earloop/internal/study"
)

func rangeApp(t *testing.T) *app {
	t.Helper()
	a := newImportTestApp(t, podcastServer(t))
	media := filepath.Join(t.TempDir(), "talk.wav")
	if err := os.WriteFile(media, testWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	var segments []study.Segment
	for i, id := range []string{"a", "b", "c", "d"} {
		segments = append(segments, study.Segment{ID: id, Start: float64(i), End: float64(i) + 1, Text: "Line " + id + "."})
	}
	if err := a.store.SaveEpisode(study.Episode{ID: "talk", Title: "A talk", MediaPath: media, TranscriptVersion: "v", Segments: segments}); err != nil {
		t.Fatal(err)
	}
	var err error
	if a.items, err = a.store.List(); err != nil {
		t.Fatal(err)
	}
	a.selectEpisode(0)
	a.page = pageStudy
	return a
}

func TestPickingTwoSentencesLoopsThemAndTheButtonCancels(t *testing.T) {
	a := rangeApp(t)
	tt := newTester(a, 1340, 900)
	if tt.HasText("AB 循环") {
		t.Fatal("inactive AB 循环 should live in the 更多 menu, not crowd the resting control bar")
	}
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("AB 循环 · A"); err != nil {
		t.Fatal(err)
	}
	if !a.picking() || !tt.HasText("请点击下方的句子，选择开始和结束") || !tt.HasText("× 选起点 A") {
		t.Fatalf("picking the start: state %d, texts %q", a.rng.state, tt.Texts())
	}
	// Clicking a sentence while picking chooses it instead of playing it.
	if err := tt.Click("定位句子 d"); err != nil {
		t.Fatal(err)
	}
	if a.rng.state != rangeEnd || !tt.HasText("× 选终点 B") {
		t.Fatalf("picking the end: state %d", a.rng.state)
	}
	if err := tt.Click("定位句子 b"); err != nil {
		t.Fatal(err)
	}
	// The ends may be picked in either order.
	if a.rng.state != rangeOn || a.rng.start != 1 || a.rng.end != 3 || !tt.HasText("× 00:01–00:04") {
		t.Fatalf("range = %+v, texts %q", a.rng, tt.Texts())
	}
	if a.picking() || tt.HasText("请点击下方的句子，选择开始和结束") {
		t.Fatal("the hint stays after the range is chosen")
	}
	if !tt.HasText("AB 段") {
		t.Fatal("the chosen range must mark its sentences in the list")
	}
	saveScreenshot(t, tt, "range-selected", [2]int{1340, 900})
	if a.segment().ID != "b" {
		t.Fatalf("playback starts at the range start, not %q", a.segment().ID)
	}
	if err := tt.Click("× 00:01–00:04"); err != nil || a.rng.state != rangeOff {
		t.Fatalf("cancel: %v, state %d", err, a.rng.state)
	}
	if tt.HasText("AB 段") {
		t.Fatal("the range mark stays after the range is cancelled")
	}
}

func TestPlayingPastTheRangeEndGoesBackToItsStart(t *testing.T) {
	a := rangeApp(t)
	a.beginRange()
	a.pickSentence(1)
	a.pickSentence(2)
	if a.wrapRange(2.5) {
		t.Fatal("wrapped inside the range")
	}
	if !a.wrapRange(3.0) || a.segment().ID != "b" {
		t.Fatalf("not back at the start: %q", a.segment().ID)
	}
	// The single-sentence loop and the practice modes have their own stops.
	a.item().Session.Loop = true
	if a.wrapRange(3.5) {
		t.Fatal("the range loop ran with the sentence loop on")
	}
	a.item().Session.Loop = false
	a.item().Session.Mode = study.Shadow
	if a.wrapRange(3.5) {
		t.Fatal("the range loop ran in a practice mode")
	}
}

func TestTurningOnTheSentenceLoopEndsTheRange(t *testing.T) {
	a := rangeApp(t)
	a.beginRange()
	a.pickSentence(0)
	a.pickSentence(2)
	tt := newTester(a, 1340, 900)
	if err := tt.Click("单句循环"); err != nil {
		t.Fatal(err)
	}
	if a.rng.state != rangeOff || !a.item().Session.Loop {
		t.Fatalf("state %d, loop %v", a.rng.state, a.item().Session.Loop)
	}
	a.beginRange()
	if a.item().Session.Loop {
		t.Fatal("starting a range leaves the sentence loop on")
	}
}

func TestOpeningAnotherEpisodeForgetsTheRange(t *testing.T) {
	a := rangeApp(t)
	a.beginRange()
	a.pickSentence(0)
	a.selectEpisode(0)
	if a.rng.state != rangeOff {
		t.Fatalf("state %d", a.rng.state)
	}
}
