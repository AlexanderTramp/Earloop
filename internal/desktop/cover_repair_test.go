package desktop

import (
	"testing"

	"earloop/internal/library"
)

func TestStaleVideoCoversTriggerOneRefresh(t *testing.T) {
	a := &app{shows: []library.Show{{ID: "a", Cover: "https://example.com/a.jpg"}}}
	if a.needsCoverRepair() {
		t.Fatal("a show with its own picture needs no repair")
	}
	a.shows = append(a.shows, library.Show{ID: "b", Cover: "https://i.ytimg.com/vi/abc/hqdefault.jpg"})
	if !a.needsCoverRepair() {
		t.Fatal("a video thumbnail standing in for a channel picture must be repaired")
	}
	if a.needsCoverRepair() {
		t.Fatal("the repair is tried once per run")
	}
}
