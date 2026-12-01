package desktop

import (
	"math"
	"testing"
	"time"

	"earloop/internal/study"
)

func TestHistoryListsPlayedEpisodesAndResumes(t *testing.T) {
	a := lookupApp(t)
	other := a.items[0]
	other.Episode.ID = "other"
	other.Episode.Title = "Other talk"
	other.Session = study.Session{Mode: study.Watch}
	other.Updated = time.Now().Add(-time.Hour).Unix()
	a.items = append(a.items, other)
	a.items[0].Session.SegmentID = "a"
	a.items[0].Session.Position = .5
	a.items[0].Updated = time.Now().Unix()
	if a.player != nil {
		a.player.Close()
		a.player = nil
	}
	a.current = -1
	a.page = pageHistory
	tt := newTester(a, 1340, 900)
	if !tt.HasText("A talk") || tt.HasText("Other talk") {
		t.Fatalf("history should list only the played episode: %q", tt.Texts())
	}
	if err := tt.Click("继续播放 A talk"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageStudy || a.current != 0 {
		t.Fatalf("opening a record: page %v, current %d", a.page, a.current)
	}
	if a.items[0].Session.SegmentID != "a" || math.Abs(a.items[0].Session.Position-.5) > 0.01 {
		t.Fatalf("record changed: %+v", a.items[0].Session)
	}
}

func TestEpisodeResumesAtTheSavedPosition(t *testing.T) {
	a := lookupApp(t)
	a.items[0].Session.SegmentID = "a"
	a.items[0].Session.Position = .5
	if a.player != nil {
		a.player.Close()
		a.player = nil
	}
	a.current = -1
	a.page = pageStudy
	a.selectEpisode(0)
	tt := newTester(a, 1340, 900)
	for range 3 {
		tt.Frame()
	}
	if a.player == nil || !a.player.Ready() {
		t.Fatal("the player did not open")
	}
	if pos := a.player.Position().Seconds(); math.Abs(pos-.5) > 0.05 {
		t.Fatalf("resumed at %.3f, want .5", pos)
	}
}
