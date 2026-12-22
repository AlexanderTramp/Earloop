package desktop

import (
	"math"
	"testing"
	"time"

	"earloop/internal/library"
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

func TestHistoryDayLabelUsesLocalTodayYesterdayAndDate(t *testing.T) {
	now := time.Date(2026, 12, 18, 9, 30, 0, 0, time.Local)
	for _, c := range []struct {
		at   time.Time
		want string
	}{
		{now, "今天"},
		{now.AddDate(0, 0, -1), "昨天"},
		{time.Date(2026, 12, 15, 23, 0, 0, 0, time.Local), "12月15日"},
		{time.Date(2025, 12, 31, 23, 0, 0, 0, time.Local), "2025年12月31日"},
	} {
		if got := historyDayLabel(c.at, now); got != c.want {
			t.Fatalf("historyDayLabel(%v) = %q, want %q", c.at, got, c.want)
		}
	}
}

func TestHistoryGroupsByDayAndShowsProgress(t *testing.T) {
	a := lookupApp(t)
	if a.player != nil {
		a.player.Close()
		a.player = nil
	}
	a.current = -1
	now := time.Now()
	makeItem := func(id, title, source string, at time.Time, pos float64) library.Item {
		it := a.items[0]
		it.Episode.ID, it.Episode.Title, it.Episode.Source = id, title, source
		it.Session = study.Session{Mode: study.Watch, SegmentID: "a", Position: pos}
		it.Updated = at.Unix()
		return it
	}
	yesterday := now.AddDate(0, 0, -1)
	older := now.AddDate(0, 0, -6)
	a.items = []library.Item{
		makeItem("today", "Today talk", "播客 · London Stories", now, 1.5),
		makeItem("yesterday", "Yesterday talk", "播客 · TED", yesterday, 0),
		makeItem("older-a", "Older talk", "播客 · NPR", older, 0),
		makeItem("older-b", "Another older talk", "播客 · NPR", older, 1),
	}
	a.page = pageHistory
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		tt := newTester(a, size[0], size[1])
		settle(tt)
		saveScreenshot(t, tt, "history", size)
	}
	tt := newTester(a, 1340, 900)
	settle(tt)
	olderLabel := historyDayLabel(older, time.Now())
	for _, want := range []string{"播放记录", "今天", "昨天", olderLabel, "Today talk", "Yesterday talk", "Older talk", "Another older talk", "London Stories", "00:01 / 00:02", now.Format("15:04")} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q: %v", want, tt.Texts())
		}
	}
	today, ok := tt.Find("今天")
	if !ok {
		t.Fatal("today heading missing")
	}
	y, ok := tt.Find("昨天")
	if !ok || y.Y <= today.Y {
		t.Fatalf("yesterday heading should follow today: %+v / %+v", today, y)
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

// Playback records sit inside the media shell like the local library and the
// courses, and the background task centre is not part of them: it opens from
// the tasks entry at the top of the window.
func TestHistoryKeepsTheMediaRailAndLeavesTasksToTheTaskCentre(t *testing.T) {
	a, show, item := episodeApp(t)
	a.jobs = []*importJob{{show: show, item: item, running: true, status: "正在下载音频 3.0 / 9.0 MB", fraction: .3, known: true, cancel: func() {}}}
	a.page = pageHistory
	tt := newTester(a, 1340, 900)
	tt.SetTitleBar(macBar)
	settle(tt)
	if !tt.HasText("全部本地素材") || !tt.HasText("播放记录") {
		t.Fatalf("playback records must keep the media rail: %v", tt.Texts())
	}
	if tt.HasText("后台任务中心") {
		t.Fatalf("the task centre must not sit in playback records: %v", tt.Texts())
	}
	studyClick(t, tt, "后台任务，1 项")
	if !tt.HasText("后台任务中心") || !tt.HasText("正在下载音频 3.0 / 9.0 MB") {
		t.Fatalf("the task centre opens from its own entry: %v", tt.Texts())
	}
}
