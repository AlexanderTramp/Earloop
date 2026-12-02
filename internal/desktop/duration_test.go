package desktop

import (
	"strings"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
)

func TestEpisodeSecondsFollowsWhatIsKnown(t *testing.T) {
	segments := []study.Segment{{ID: "a", End: 4}, {ID: "b", End: 757}}
	if got := episodeSeconds(study.Episode{Segments: segments}); got != 757 {
		t.Fatalf("complete transcript: %v", got)
	}
	if got := episodeSeconds(study.Episode{Segments: segments, Pending: &study.Pending{Total: 900}}); got != 900 {
		t.Fatalf("still recognising: %v", got)
	}
	if got := episodeSeconds(study.Episode{Segments: segments, Pending: &study.Pending{}}); got != 0 {
		t.Fatalf("length unknown while recognising: %v", got)
	}
	if durationText(0) != "" || durationText(757) != "12:37" {
		t.Fatal("a length is written as the player writes it, and nothing when unknown")
	}
}

// A listing's own length goes on the line of its episode, ahead of the age, and
// an episode without one takes it from the library.
func TestEpisodeLineStartsWithTheLength(t *testing.T) {
	a, _ := newProviderApp(t)
	now := time.Now()
	item := library.ShowItem{GUID: "g", Duration: 751, Published: now.Add(-48 * time.Hour).Unix()}
	if line := a.episodeLine(item, now, true); !strings.HasPrefix(line, "12:31 · ") {
		t.Fatalf("line = %q", line)
	}
	if line := a.episodeLine(library.ShowItem{GUID: "h"}, now, true); line != "" {
		t.Fatalf("an unknown length adds nothing: %q", line)
	}
	if meta := a.itemMeta(item); !strings.HasPrefix(meta, "12:31 / ") {
		t.Fatalf("meta = %q", meta)
	}
}

// The library card shows the length on its picture, and the history row beside
// the position, neither on a line of its own.
func TestLibraryAndHistoryShowTheLength(t *testing.T) {
	a := docsApp(t)
	a.page = pageLibrary
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if !tt.HasText("00:27") {
		t.Fatalf("the library card has no length: %v", tt.Texts())
	}
	a.page = pageHistory
	tt = newTester(a, 1340, 900)
	tt.Frame()
	found := false
	for _, text := range tt.Texts() {
		if strings.HasSuffix(text, " / 00:27") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the history row has no length: %v", tt.Texts())
	}
}

// Subscriptions listed before lengths were kept are refreshed once to read
// them in, and not again.
func TestDurationRepairRunsOnce(t *testing.T) {
	a, _ := newProviderApp(t)
	if a.needsDurationRepair() {
		t.Fatal("nothing is subscribed, nothing to read")
	}
	a.shows = []library.Show{{ID: "s", Title: "S", FeedURL: "https://e/feed"}}
	if !a.needsDurationRepair() || a.needsDurationRepair() {
		t.Fatal("the first check asks for a refresh and the second does not")
	}
}
