package desktop

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"earloop/internal/library"
	"github.com/egoist/mygo/ui"
)

func TestSidebarHeaderAndFooterStayAvailableWhileSourcesScroll(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a, _ := newProviderApp(t)
			a.page = pageLibrary
			for i := range 20 {
				feed := fmt.Sprintf("https://example.com/layout-%02d.xml", i)
				title := fmt.Sprintf("English listening %02d", i+1)
				if i < 8 {
					title = fmt.Sprintf("Up First %02d", i+1)
				}
				show := library.Show{ID: fmt.Sprintf("layout-%02d", i), FeedURL: feed, Title: title}
				items := []library.ShowItem{{GUID: "one", Title: "One", AudioURL: "https://example.com/one.mp3"}, {GUID: "two", Title: "Two", AudioURL: "https://example.com/two.mp3"}}
				if _, err := a.store.SaveShow(show, items); err != nil {
					t.Fatal(err)
				}
			}
			a.reloadShows()
			tt := newTester(a, size[0], size[1])
			// The page may offer the same action in its own body: the island's
			// actions are the ones in the band at the window's top.
			topAction := func(name string) (ui.AccessInfo, bool) {
				for _, n := range tt.AccessAll() {
					if n.Role == ui.RoleButton && n.Name == name && n.Bounds.Y+n.Bounds.H <= 82 {
						return n, true
					}
				}
				return ui.AccessInfo{}, false
			}
			add, addOK := topAction("添加素材")
			settings, settingsOK := topAction("设置")
			if !addOK || !settingsOK || add.Bounds.Y+add.Bounds.H > 82 || settings.Bounds.Y+settings.Bounds.H > 82 {
				t.Fatal("top island actions are not anchored")
			}
			if !tt.HasText("实时新闻") || !tt.HasText("其他") || !tt.HasText("20 个频道") {
				t.Fatal("source groups did not retain their categories")
			}
			if err := tt.Click("设置"); err != nil || a.page != pageSettings {
				t.Fatalf("fixed settings action failed: %v", err)
			}
			if err := tt.Click("素材与订阅"); err != nil || a.page != pageLibrary {
				t.Fatalf("library navigation failed: %v", err)
			}
			tt.Scroll(120, float32(size[1])/2, 0, 10000)
			tt.Frame()
			for _, control := range []struct {
				label string
				old   ui.Rect
			}{{"添加素材", add.Bounds}, {"设置", settings.Bounds}} {
				now, ok := topAction(control.label)
				if !ok || now.Bounds != control.old {
					t.Fatalf("scrolling sources moved %q", control.label)
				}
			}
			groups := groupByKind(a.shows)
			last := groups[len(groups)-1]
			show := a.shows[last.shows[len(last.shows)-1]]
			if err := tt.Click(subscriptionTitle(show)); err != nil || a.showID != show.ID || a.page != pageShows {
				t.Fatalf("last source is not reachable: %v", err)
			}
			sidebarLayoutScreenshot(t, tt, "sidebar-selected", size)
		})
	}
}

func sidebarLayoutScreenshot(t *testing.T, tt *ui.Tester, scene string, size [2]int) {
	t.Helper()
	dir := os.Getenv("EARLOOP_SIDEBAR_SCREENSHOT_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%dx%d.png", scene, size[0], size[1])))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, tt.Image())
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("save sidebar screenshot: %v %v", err, closeErr)
	}
}

func TestSidebarSubscriptionSources(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, _ := newProviderApp(t)
		a.page = pageLibrary
		a.shows = []library.Show{
			{ID: "bbc", Title: "BBC Learning English · 6 Minute English", FeedURL: "https://feeds.bbci.co.uk/learningenglish/english/features/6-minute-english/rss"},
			{ID: "yt", Title: "Volka English", FeedURL: "https://www.youtube.com/feeds/videos.xml?channel_id=volka"},
			{ID: "bili", Title: "VolkaEnglish", FeedURL: "https://space.bilibili.com/3546896268266167/video"},
			{ID: "series", Title: "Volka Reddit", FeedURL: "https://space.bilibili.com/3546896268266167/lists/8441739?type=season"},
			{ID: "xyz", Title: "日常英语", FeedURL: "https://www.xiaoyuzhoufm.com/podcast/abc"},
			{ID: "rss", Title: "自定义节目", FeedURL: "https://example.org/feed"},
		}
		tt := newTester(a, size[0], size[1])
		tt.Advance(time.Second)
		wantTexts(t, tt, "BBC Learning English", "6 Minute English", "YouTube", "哔哩哔哩", "小宇宙", "其他")
		rejectTexts(t, tt, "学习类", "实时新闻")
		tt.Scroll(120, float32(size[1])/2, 0, 10000)
		tt.Advance(time.Second)
		sidebarLayoutScreenshot(t, tt, "sources", size)
		wantTexts(t, tt, "Volka English", "VolkaEnglish", "Volka Reddit")
	}
}

func TestMainlandSubscriptionGroups(t *testing.T) {
	for _, size := range homeSizes {
		a, _ := newProviderApp(t)
		a.page = pageLibrary
		a.prefs.Region = regionChina
		for _, r := range a.defaultShows() {
			a.shows = append(a.shows, library.Show{ID: r.Link, FeedURL: r.Link, Title: r.Name})
		}
		tt := newTester(a, size[0], size[1])
		tt.SetTitleBar(macBar)
		settle(tt)
		wantTexts(t, tt, "实时新闻", "实时播客", "BBC Learning English", "哔哩哔哩")
		rejectTexts(t, tt, "小宇宙")
		tt.Scroll(120, float32(size[1])/2, 0, 10000)
		settle(tt)
		sidebarLayoutScreenshot(t, tt, "mainland", size)
		wantTexts(t, tt, "TED Talks Daily", "All Ears English", "Luke's English Podcast", "VolkaEnglish", "6 Minute English", "Learning English Conversations")
	}
}
