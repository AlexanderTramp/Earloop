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
			add, addOK := tt.AccessByRole(ui.RoleButton, "添加素材")
			fold, foldOK := tt.AccessByRole(ui.RoleButton, "收起侧边栏")
			settings, settingsOK := tt.AccessByRole(ui.RoleButton, "设置")
			if !addOK || !foldOK || !settingsOK || add.Bounds.Y+add.Bounds.H > 160 || fold.Bounds.Y+fold.Bounds.H > 80 || settings.Bounds.Y < float32(size[1])/2 {
				t.Fatal("sidebar header/footer actions are not anchored")
			}
			if !tt.HasText("实时新闻  8") || !tt.HasText("其他  12") {
				t.Fatal("source groups did not retain their category counts")
			}
			libraryNav, libraryOK := tt.AccessByRole(ui.RoleButton, "素材库")
			subscriptions, subscriptionsOK := tt.AccessByRole(ui.RoleDisclosure, "订阅  20")
			overview, overviewOK := tt.AccessByRole(ui.RoleButton, "订阅总览")
			if !libraryOK || !subscriptionsOK || !overviewOK ||
				libraryNav.Bounds.X != subscriptions.Bounds.X || libraryNav.Bounds.H != subscriptions.Bounds.H ||
				subscriptions.Bounds.Y != overview.Bounds.Y {
				t.Fatal("the subscriptions heading must share the navigation rhythm")
			}
			assertNear(t, "subscriptions overview edge", overview.Bounds.X+overview.Bounds.W, libraryNav.Bounds.X+libraryNav.Bounds.W)
			collection, _ := tt.AccessByRole(ui.RoleButton, "收藏")
			reviews, _ := tt.AccessByRole(ui.RoleButton, "复习清单")
			assertNear(t, "navigation row gap", libraryNav.Bounds.H, collection.Bounds.H)
			if reviews.Bounds.Y >= collection.Bounds.Y || libraryNav.Bounds.Y <= collection.Bounds.Y || subscriptions.Bounds.Y <= libraryNav.Bounds.Y {
				t.Fatal("sections must run learning, material, discovery, then subscriptions")
			}
			if err := tt.Click("订阅  20"); err != nil || a.page != pageLibrary {
				t.Fatalf("collapsing subscriptions must not navigate: %v", err)
			}
			tt.Advance(time.Second)
			tt.Frame()
			if tt.HasText("实时新闻  8") || tt.HasText("Up First 01") {
				t.Fatal("collapsed subscriptions remain visible")
			}
			sidebarLayoutScreenshot(t, tt, "sidebar-collapsed", size)
			if err := tt.Click("订阅  20"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			tt.Frame()
			if !tt.HasText("实时新闻  8") {
				t.Fatal("reopening subscriptions lost the source groups")
			}
			if err := tt.Click("订阅总览"); err != nil || a.page != pageShows || a.showID != "" {
				t.Fatalf("subscriptions overview navigation failed: %v", err)
			}
			sidebarLayoutScreenshot(t, tt, "sidebar-subscriptions", size)
			if err := tt.Click("素材库"); err != nil || a.page != pageLibrary {
				t.Fatalf("resource navigation failed: %v", err)
			}
			sidebarLayoutScreenshot(t, tt, "sidebar-grouped", size)
			tt.Scroll(sidebarWidth/2, float32(size[1])/2, 0, 10000)
			tt.Frame()
			for _, control := range []struct {
				label string
				old   ui.Rect
			}{{"添加素材", add.Bounds}, {"收起侧边栏", fold.Bounds}, {"设置", settings.Bounds}} {
				now, ok := tt.AccessByRole(ui.RoleButton, control.label)
				if !ok || now.Bounds != control.old {
					t.Fatalf("scrolling sources moved %q", control.label)
				}
			}
			groups := groupByKind(a.shows)
			last := groups[len(groups)-1]
			show := a.shows[last.shows[len(last.shows)-1]]
			if err := tt.Click("打开订阅 " + show.Title); err != nil || a.showID != show.ID || a.page != pageShows {
				t.Fatalf("last source is not reachable: %v", err)
			}
			selected, ok := tt.AccessByRole(ui.RoleButton, "打开订阅 "+show.Title)
			if !ok || selected.Current != ui.CurrentPage {
				t.Fatal("chosen source did not report the current page")
			}
			sidebarLayoutScreenshot(t, tt, "sidebar-selected", size)
			if err := tt.Click("设置"); err != nil || a.page != pageSettings {
				t.Fatalf("fixed settings action failed: %v", err)
			}
			if err := tt.Click("收起侧边栏"); err != nil || !a.prefs.CompactSidebar {
				t.Fatalf("header fold failed: %v", err)
			}
			sidebarLayoutScreenshot(t, tt, "sidebar-rail", size)
			if err := tt.Click("展开侧边栏"); err != nil || a.prefs.CompactSidebar {
				t.Fatalf("header unfold failed: %v", err)
			}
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
		wantTexts(t, tt, "BBC Learning English  1", "6 Minute English", "YouTube  1", "哔哩哔哩  2", "小宇宙  1", "其他  1")
		rejectTexts(t, tt, "学习类", "实时新闻  0")
		tt.Scroll(sidebarWidth/2, float32(size[1])/2, 0, 10000)
		tt.Advance(time.Second)
		sidebarLayoutScreenshot(t, tt, "sources", size)
		studyClick(t, tt, "哔哩哔哩  2")
		tt.Advance(time.Second)
		rejectTexts(t, tt, "VolkaEnglish", "Volka Reddit")
		wantTexts(t, tt, "Volka English")
		a.prefs = defaultPreferences
		a.loadPreferences()
		tt = newTester(a, size[0], size[1])
		tt.Advance(time.Second)
		rejectTexts(t, tt, "VolkaEnglish")
		tt.Scroll(sidebarWidth/2, float32(size[1])/2, 0, 10000)
		tt.Advance(time.Second)
		studyClick(t, tt, "哔哩哔哩  2")
		tt.Advance(time.Second)
		wantTexts(t, tt, "VolkaEnglish", "Volka Reddit")
		if a.page != pageLibrary {
			t.Fatal("group toggle navigated")
		}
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
		wantTexts(t, tt, "实时新闻  2", "实时播客  3", "BBC Learning English  2", "哔哩哔哩  3")
		rejectTexts(t, tt, "小宇宙  5")
		tt.Scroll(sidebarWidth/2, float32(size[1])/2, 0, 10000)
		settle(tt)
		sidebarLayoutScreenshot(t, tt, "mainland", size)
		studyClick(t, tt, "BBC Learning English  2")
		settle(tt)
		rejectTexts(t, tt, "6 Minute English", "Learning English Conversations")
		wantTexts(t, tt, "TED Talks Daily", "All Ears English", "Luke's English Podcast", "VolkaEnglish")
		studyClick(t, tt, "BBC Learning English  2")
		settle(tt)
		wantTexts(t, tt, "6 Minute English", "Learning English Conversations")
	}
}
