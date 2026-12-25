package desktop

import (
	"testing"
	"time"

	"earloop/internal/source"
	"github.com/egoist/mygo/ui"
)

// Exercise the standalone sidebar retained for the unlocked rainbow theme.
func sidebarTester(a *app, w, h int) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) { ui.Row(c).Fill().Children(func() { a.sidebar(c) }) }, w, h)
}

func TestSidebarFoldsIntoARailAndBack(t *testing.T) {
	a, _ := newProviderApp(t)
	a.page = pageLibrary
	tt := sidebarTester(a, 1280, 800)
	tt.Frame()
	if !tt.HasText("添加素材") || !tt.HasText("订阅  0") {
		t.Fatal("the sidebar starts unfolded")
	}
	if err := tt.Click("收起侧边栏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.prefs.CompactSidebar || tt.HasText("订阅  0") {
		t.Fatal("folding must leave the icons only")
	}
	// The rail keeps every entry reachable.
	if err := tt.Click("收藏"); err != nil || a.page != pageCollection {
		t.Fatalf("words: %v, page %d", err, a.page)
	}
	if err := tt.Click("设置"); err != nil || a.page != pageSettings {
		t.Fatalf("settings: %v, page %d", err, a.page)
	}
	if saved, _ := a.store.Get(preferencesKey); saved == "" || !containsAny(saved, `"compactSidebar":true`) {
		t.Fatalf("the choice must persist: %s", saved)
	}
	if err := tt.Click("展开侧边栏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.prefs.CompactSidebar || !tt.HasText("订阅  0") {
		t.Fatal("unfolding must bring the sidebar back")
	}
}

// TestSidebarShowsTheWholeTitleOfASubscriptionOnHover: a long title is cut to
// the width of the sidebar, so resting the pointer on it names the show in full.
func TestSidebarShowsTheWholeTitleOfASubscriptionOnHover(t *testing.T) {
	a, _ := newProviderApp(t)
	title := "BBC Learning English - Feature: Learning English from the News"
	show, items := newShow("https://example.com/feed.rss", source.Feed{Title: title})
	if _, err := a.store.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	a.page = pageLibrary
	tt := sidebarTester(a, 1280, 800)
	tt.Frame()
	count := func() int {
		n := 0
		for _, text := range tt.Texts() {
			if text == title {
				n++
			}
		}
		return n
	}
	before := count()
	rect, ok := tt.Find(title)
	if !ok {
		t.Fatal("the subscription is listed")
	}
	tt.Move(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Advance(2 * time.Second)
	tt.Frame()
	if count() <= before {
		t.Fatalf("hovering must show the full title in a tip (%d before, %d after)", before, count())
	}
}

func TestSidebarExpandingBottomSubscriptionGroupScrollsIntoView(t *testing.T) {
	a, _ := newProviderApp(t)
	feeds := []struct {
		url, title string
	}{
		{"https://feeds.bbci.co.uk/learningenglish/english/features/6-minute-english/rss", "BBC 6 Minute English"},
		{"https://www.youtube.com/feeds/videos.xml?channel_id=UC1234567890", "YouTube Channel"},
		{"https://space.bilibili.com/70432276", "Bilibili Creator"},
		{"https://www.douyin.com/user/MS4wLjABAAAA_sidebar_test", "Ben叔学习笔记"},
	}
	for _, f := range feeds {
		show, items := newShow(f.url, source.Feed{Title: f.title})
		if _, err := a.store.SaveShow(show, items); err != nil {
			t.Fatal(err)
		}
	}
	a.reloadShows()
	// Start with all subscription groups collapsed, matching a tight window
	// where the last group sits right above 设置.
	a.prefs.CollapsedSubscriptions = ^uint16(0)
	a.page = pageHome
	tt := sidebarTester(a, 1280, 720)
	tt.Frame()

	settingsEl, ok := tt.AccessByRole(ui.RoleButton, "设置")
	if !ok {
		t.Fatal("missing 设置 button")
	}

	if err := tt.Click("抖音  1"); err != nil {
		t.Fatalf("click Douyin group: %v", err)
	}
	for range 20 {
		tt.Advance(30 * time.Millisecond)
		tt.Frame()
	}

	if a.revealSubGroup != 0 {
		t.Fatalf("expected revealSubGroup to clear after animation settles, got %d", a.revealSubGroup)
	}
	showEl, ok := tt.AccessByRole(ui.RoleButton, "打开订阅 Ben叔学习笔记")
	if !ok {
		t.Fatal("expanded Douyin show must be present")
	}
	if showEl.Bounds.Y+showEl.Bounds.H > settingsEl.Bounds.Y {
		t.Fatalf("expanded show bottom %.1f must be scrolled above 设置 top %.1f", showEl.Bounds.Y+showEl.Bounds.H, settingsEl.Bounds.Y)
	}
}
