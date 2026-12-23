package desktop

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestLongTranscriptTrackSearchAndNavigation(t *testing.T) {
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ep := study.Episode{ID: "long", Title: "Long transcript", TranscriptVersion: "one"}
	for i := range 80 {
		ep.Segments = append(ep.Segments, study.Segment{ID: fmt.Sprintf("s%d", i), Start: float64(i * 3), End: float64(i*3 + 2), Text: fmt.Sprintf("Sentence %d.", i)})
	}
	ep.Segments[79].Text = "The unique final phrase."
	if err = s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a := &app{store: s, current: 0, items: []library.Item{{Episode: ep, Session: study.Session{Mode: study.Watch, Rate: 1, SegmentID: "s0"}}}, bookmarks: map[string]bool{}}
	a.prefs.Workbench = workbenchOpen
	tt := ui.NewTester(a.view, 1120, 760)
	if err = tt.Click("字幕搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("unique final")
	if err = tt.Click("定位句子 s79"); err != nil {
		t.Fatal(err)
	}
	if a.segment().ID != "s79" {
		t.Fatal("search did not locate the end of the transcript")
	}
	// Clearing the search shows the whole list again, scrolled to the
	// sentence that is playing.
	a.query = ""
	tt.Frame()
	if err = tt.Click("定位句子 s79"); err != nil {
		t.Fatalf("list did not follow the current sentence: %v", err)
	}
	choosePanelView(t, tt, "标记的句子  0")
	if a.sidebarTab != tabBookmarks || tt.HasText("Sentence 3.") {
		t.Fatal("bookmark tab must list only bookmarked sentences")
	}
}

func TestBookmarkFromSentenceList(t *testing.T) {
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ep := study.Episode{ID: "mark", Title: "Mark", TranscriptVersion: "one", Segments: []study.Segment{
		{ID: "a", Text: "First line.", Start: 0, End: 3}, {ID: "b", Text: "Second line.", Start: 3, End: 6}}}
	if err = s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a := &app{store: s, current: 0, items: []library.Item{{Episode: ep, Session: study.Session{Mode: study.Watch, Rate: 1, SegmentID: "a"}}}, bookmarks: map[string]bool{}}
	tt := ui.NewTester(a.view, 1340, 900)

	// A bookmark on another row saves that sentence and leaves playback where it was.
	tt.Frame()
	hoverSentence(t, tt, "b")
	if err = tt.Click("标记句子 b"); err != nil {
		t.Fatal(err)
	}
	if !a.bookmarks["b"] || a.segment().ID != "a" || !strings.Contains(a.notice, "已标记") || !strings.Contains(a.notice, "Second line.") {
		t.Fatalf("saved=%v, playing %s, notice %q", a.bookmarks, a.segment().ID, a.notice)
	}
	tt.Frame()
	if err = tt.Click("取消标记句子 b"); err != nil {
		t.Fatal(err)
	}
	if a.bookmarks["b"] || !strings.Contains(a.notice, "已取消标记") {
		t.Fatal("second click must take the bookmark back and say so")
	}
}
