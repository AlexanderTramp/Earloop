package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestPlayerBarLayoutAtBothSizes(t *testing.T) {
	for _, size := range homeSizes {
		a := docsApp(t)
		a.player = nil // Exercise the saved time before the media is opened.
		a.page = pageLibrary
		show, lesson := firstLessonListing()
		a.thumbs.fetch = nil
		a.shows = []library.Show{show}
		a.imported = map[string]library.RecentItem{"example": {ShowID: show.ID, Item: lesson}}
		item := a.item()
		item.Episode.Title = lesson.Title
		item.Episode.Source = show.Title
		item.Session.Position = 4
		tt := newTester(a, size[0], size[1])
		settle(tt)
		saveScreenshot(t, tt, "player-bar", size)
		for _, long := range []bool{false, true} {
			if long {
				item.Episode.Title = strings.Repeat("Long episode title ", 15)
				a.shows[0].Title = strings.Repeat("Long source ", 15)
				tt.Frame()
			}
			for label, offset := range map[string]float32{"上一句": 4, "播放这一集": 49, "下一句": 94} {
				b, ok := tt.AccessByRole(ui.RoleButton, label)
				if !ok {
					t.Fatalf("missing %s", label)
				}
				assertNear(t, label, b.Bounds.X+b.Bounds.W/2, float32(size[0])/2+offset)
				assertNear(t, label, centerY(b.Bounds), float32(size[1])-space3-playerBarHeight/2)
			}
			menu, ok := tt.AccessByRole(ui.RoleButton, "播放列表")
			if !ok || !tt.HasText("00:04 / 00:27") {
				t.Fatal("missing playlist or playback time")
			}
			assertNear(t, "playlist right", right(menu.Bounds), float32(size[0])-2*space5)
			if long {
				saveScreenshot(t, tt, "player-bar-long", size)
			}
		}
	}
}

func TestPlayerBarStepsInPlace(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	path := filepath.Join(t.TempDir(), "two.wav")
	if err := os.WriteFile(path, testWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	ep := study.Episode{ID: "two", Title: "Two lines", MediaPath: path, TranscriptVersion: "v", Segments: []study.Segment{
		{ID: "a", Text: "First.", Start: 0, End: .5}, {ID: "b", Text: "Second.", Start: .5, End: 1},
	}}
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	items, err := a.store.List()
	if err != nil {
		t.Fatal(err)
	}
	a.items, a.page = items, pageLibrary
	tt := newTester(a, 1120, 760)
	settle(tt)
	studyClick(t, tt, "下一句")
	p := a.player
	if p == nil || a.index() != 1 || a.page != pageLibrary || (!p.Playing() && !a.playWhenReady) {
		t.Fatal("next should open the second sentence and play in place")
	}
	studyClick(t, tt, "上一句")
	if a.player != p || a.index() != 0 || a.page != pageLibrary {
		t.Fatal("previous should preserve the player and page")
	}
}
