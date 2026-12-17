package desktop

import (
	"testing"

	"earloop/internal/library"

	"github.com/egoist/mygo/ui"
)

func TestLatestEpisodeDoesNotFallBackToOlderDownloads(t *testing.T) {
	for _, url := range []string{"https://example.org/feed", "https://www.youtube.com/feeds/videos.xml?channel_id=UCXtj403nEjWU073xESSMi9w", "https://space.bilibili.com/123/video", "https://space.bilibili.com/123/lists/7?type=season"} {
		t.Run(url, func(t *testing.T) {
			a := studyApp(t)
			show := library.Show{ID: "show", Title: "Daily English", FeedURL: url}
			id := a.item().Episode.ID
			older := library.ShowItem{GUID: "old", Title: "Past", EpisodeID: id, Published: 100, Views: 500}
			latest := library.ShowItem{GUID: "new", Title: "Current", Published: 200}
			a.showFilter = showFilter{biliOrder: 1, query: "Past"}
			tt := ui.NewTester(func(c *ui.Context) { ui.Row(c).Children(func() { a.showActions(c, show) }) }, 900, 100)
			check := func(disabled bool) {
				t.Helper()
				tt.Frame()
				b, ok := tt.AccessByRole(ui.RoleButton, "学习最新一集")
				if !ok || b.Disabled != disabled {
					t.Fatalf("disabled want %t, got %+v", disabled, b)
				}
			}
			a.showItems = nil
			check(true)
			a.showItems = []library.ShowItem{latest, older}
			i := 0
			if url == "https://space.bilibili.com/123/lists/7?type=season" {
				a.showItems = []library.ShowItem{older, latest}
				i = 1
			}
			if url == "https://space.bilibili.com/123/video" {
				a.showItems[i].Published = 0
				a.showItems[i].Position = 1
			}
			check(true)
			a.showItems[i].EpisodeID = "missing"
			check(true)
			a.showItems[i].EpisodeID = id
			check(false)
			a.showItems[i].EpisodeID = ""
			check(true)
		})
	}
}

// Check real feed rows and the action together. Sorting by views must not
// change the subscription's newest episode or the three-column video grid.
func TestLatestEpisodeVideoChannelLayout(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, _ := newProviderApp(t)
		a.thumbs.fetch = func(url string) ([]byte, error) { return solidPNG(t, 60), nil }
		items := []library.ShowItem{}
		for i, title := range []string{"A Walk in the City", "At the Bakery", "A Day at School", "After Work", "Daily English", "Breakfast"} {
			items = append(items, library.ShowItem{Title: title, GUID: title, AudioURL: "https://example.org/video", Position: i + 1, Published: int64(1700000000 - i*86400), Views: int64(100 + i), Duration: 321})
		}
		list := library.BiliList{Title: "Everyday English", URL: "https://space.bilibili.com/123/lists/7?type=season", Total: len(items), Items: items}
		for _, show := range []library.Show{
			{ID: "yt", Title: "English with Evie", Handle: "@englishwithevie", Stats: "128 videos", Banner: "https://example.org/banner.png", FeedURL: "https://www.youtube.com/feeds/videos.xml?channel_id=UCXtj403nEjWU073xESSMi9w", Complete: true},
			{ID: "bili", Title: "VolkaEnglish", FeedURL: "https://space.bilibili.com/123/video", BiliOrdered: true, BiliDirReady: true, BiliFilled: true, BiliLists: []library.BiliList{list}, Complete: true},
		} {
			if _, err := a.store.SaveShow(show, items); err != nil {
				t.Fatal(err)
			}
			a.reloadShows()
			a.openShow(show.ID)
			tt := newTester(a, size[0], size[1])
			settle(tt)
			assertDisabled := func() {
				t.Helper()
				b, ok := tt.AccessByRole(ui.RoleButton, "学习最新一集")
				if !ok || !b.Disabled || right(b.Bounds) > float32(size[0]) {
					t.Fatalf("%v %s latest action: %+v", size, show.ID, b)
				}
			}
			assertDisabled()
			var prev ui.Rect
			for i, item := range items[:3] {
				b, ok := tt.AccessByRole(ui.RoleButton, item.Title)
				if !ok || (i > 0 && (b.Bounds.Y != prev.Y || b.Bounds.X <= right(prev))) || right(b.Bounds) > float32(size[0]) {
					t.Fatalf("%s %v card %d: %v after %v", show.ID, size, i, b.Bounds, prev)
				}
				prev = b.Bounds
			}
			saveScreenshot(t, tt, "channel-"+show.ID, size)
			if show.ID == "bili" {
				studyClick(t, tt, "最多播放")
				settle(tt)
				assertDisabled()
				studyClick(t, tt, "合集和系列")
				settle(tt)
				if !tt.HasText("播放全部") || !tt.HasText("查看更多") {
					t.Fatalf("collection actions: %v", tt.Texts())
				}
				saveScreenshot(t, tt, "channel-lists", size)
			}
		}
	}
}
