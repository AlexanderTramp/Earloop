package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
	"github.com/egoist/mygo/ui"
)

// The embedded list is valid: every entry has a link, a known region and group.
func TestEmbeddedRecommendationsAreValid(t *testing.T) {
	if _, err := parseRecommendations(recommendJSON); err != nil {
		t.Fatal(err)
	}
	if len(recommendations) == 0 {
		t.Fatal("the list is empty")
	}
}

// Every recommendation already knows its picture, so its card shows one without
// waiting for the show's feed to be read, and a subscribed show keeps it.
func TestEveryRecommendationCarriesItsOwnCover(t *testing.T) {
	for _, r := range recommendations {
		if !strings.HasPrefix(r.Cover, "https://") {
			t.Fatalf("%s has no https cover: %q", r.Name, r.Cover)
		}
	}
}

func TestParseRecommendationsRefusesBadEntries(t *testing.T) {
	for name, data := range map[string]string{
		"invalid CEFR": `[{"name":"A","link":"https://a","group":"news","cefr":"B3","listeningTip":"听新闻"}]`,
		"missing tip":  `[{"name":"A","link":"https://a","group":"news","cefr":"B1","listeningTip":"  "}]`,
		"no link":      `[{"name":"A","link":"","group":"news"}]`,
		"duplicate":    `[{"name":"A","link":"https://a","group":"news","cefr":"B1","listeningTip":"听新闻"},{"name":"B","link":"https://a","group":"news"}]`,
		"region":       `[{"name":"A","link":"https://a","region":"mars","group":"news"}]`,
		"group":        `[{"name":"A","link":"https://a","group":"odd"}]`,
	} {
		if _, err := parseRecommendations([]byte(data)); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
}

// A recommended show a learner already follows is not offered again, and the
// list follows their region.
func TestOfferedRecommendationsFollowRegionAndSubscriptions(t *testing.T) {
	a, _ := newProviderApp(t)
	a.prefs.Region = regionChina
	for _, r := range a.offeredRecommendations() {
		if r.Region == regionGlobal {
			t.Fatalf("%s is for the global region", r.Name)
		}
	}
	a.prefs.Region = regionGlobal
	before := len(a.offeredRecommendations())
	show, items := newShow("https://feeds.npr.org/510318/podcast.xml", source.Feed{Title: "Up First from NPR"})
	if _, err := a.store.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	if got := len(a.offeredRecommendations()); got != before-1 {
		t.Fatalf("offered %d, want %d after subscribing", got, before-1)
	}
}

func TestFreshnessSaysHowRecentTheNewestEpisodeIs(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) int64 { return now.Add(-d).Unix() }
	for _, c := range []struct {
		l    latestEpisode
		want string
	}{
		{latestEpisode{published: ago(2 * time.Hour)}, "今天有新的一集"},
		{latestEpisode{published: ago(30 * time.Hour)}, "昨天更新"},
		{latestEpisode{published: ago(72 * time.Hour)}, "3 天前更新"},
		{latestEpisode{published: ago(30 * 24 * time.Hour)}, "最近没有更新"},
		{latestEpisode{err: "timeout"}, "暂时读不到"},
		{latestEpisode{title: "An undated episode"}, "发布时间未知"},
	} {
		if got := freshness(c.l, now); !strings.Contains(got, c.want) {
			t.Fatalf("%+v: %q, want %q", c.l, got, c.want)
		}
	}
}

// The sidebar opens the page, each show shows how fresh it is, a show that
// cannot be read says so, and the page returns to the same state after leaving.
func TestDiscoverPageListsShowsWithTheirNewestEpisode(t *testing.T) {
	a, _ := newProviderApp(t)
	a.prefs.Region = regionGlobal
	a.page = pageLibrary
	now := time.Now()
	a.thumbs.fetch = func(string) ([]byte, error) { return solidPNG(t, 120), nil }
	a.fetchLatest = func(_ context.Context, link string) (latestEpisode, error) {
		switch link {
		case "https://podcasts.files.bbci.co.uk/p02nq0gn.rss":
			return latestEpisode{title: "Hourly update", published: now.Add(-time.Hour).Unix(), cover: "https://example.com/news-now.png"}, nil
		case "https://feeds.npr.org/510318/podcast.xml":
			return latestEpisode{}, errors.New("offline")
		}
		return latestEpisode{title: "Older", published: now.Add(-40 * 24 * time.Hour).Unix(), cover: "https://example.com/" + link + ".png"}, nil
	}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		a.page = pageLibrary
		if err := tt.Click("发现"); err != nil || a.page != pageDiscover {
			t.Fatalf("open: %v, page %d", err, a.page)
		}
		tt.Advance(400 * time.Millisecond)
		saveScreenshot(t, tt, "discover", size)
	}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	a.page = pageLibrary
	if err := tt.Click("发现"); err != nil || a.page != pageDiscover {
		t.Fatalf("open: %v, page %d", err, a.page)
	}
	tt.Advance(400 * time.Millisecond)
	for _, want := range []string{"发现广场", "实时新闻", "实时播客", "BBC Global News Podcast", "BBC Learning English", "NPR"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("最新一集：Hourly update") || tt.HasText("今天有新的一集") {
		t.Fatalf("latest episode details should stay on demand: %v", tt.Texts())
	}
	for _, c := range []struct {
		show string
		want []string
	}{
		{"BBC Global News Podcast", []string{"最新一集：Hourly update", "今天有新的一集", "CEFR 听力参考 B2", "听多条国际报道，辨认事件发生地"}},
		{"Up First", []string{"暂时读不到最新一集"}},
		{"FT News Briefing", []string{"最新一集：Older", "最近没有更新"}},
	} {
		if err := tt.Click("节目详情 " + c.show); err != nil {
			t.Fatalf("open details of %s: %v", c.show, err)
		}
		for _, want := range c.want {
			if !tt.HasText(want) {
				t.Fatalf("%s details missing %q: %v", c.show, want, tt.Texts())
			}
		}
		if err := tt.Click("节目详情 " + c.show); err != nil {
			t.Fatalf("close details of %s: %v", c.show, err)
		}
	}
	if tt.HasText("最新一集：Older") {
		t.Fatal("details should close when their button is pressed again")
	}
	tt.Frame()
	// The picture of a show comes from the list, not from its feed, so the
	// card shows one before the feed has been read.
	if a.thumbs.images[coverOf("https://podcasts.files.bbci.co.uk/p02nq0gn.rss")] == nil {
		t.Fatal("the cover of a recommended show is not shown")
	}
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	if err := tt.Click("发现"); err != nil || !tt.HasText("BBC Global News Podcast") {
		t.Fatalf("return: %v", err)
	}
}

func TestDiscoverRowsAlignAndMarkSubscribedShows(t *testing.T) {
	a, _ := newProviderApp(t)
	a.prefs.Region = regionGlobal
	a.thumbs.fetch = func(string) ([]byte, error) { return solidPNG(t, 120), nil }
	show, items := newShow("https://feeds.npr.org/510318/podcast.xml", source.Feed{Title: "Up First from NPR"})
	if _, err := a.store.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	a.page = pageDiscover
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		tt := newTester(a, size[0], size[1])
		settle(tt)
		left, lok := tt.Find("FT News Briefing")
		right, rok := tt.Find("The World in Brief")
		if !lok || !rok || right.X <= left.X || right.Y-left.Y > 2 || left.Y-right.Y > 2 {
			t.Fatalf("%v: first group should align its titles: %+v / %+v", size, left, right)
		}
		if vibrantOn {
			fourth, ok := tt.Find("BBC Global News Podcast")
			if !ok || fourth.X < .70*float32(size[0]) || fourth.Y != left.Y {
				t.Fatalf("expected four aligned recommendations: %v %v", left, fourth)
			}
		}
		if !tt.HasText("Up First") || !tt.HasText("已订阅") {
			t.Fatalf("%v: subscribed show should stay listed with its state: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "discover-subscribed", size)
		if err := tt.Click("节目详情 CNN 10"); err != nil {
			t.Fatalf("%v: open right-column details: %v", size, err)
		}
		tt.Frame()
		saveScreenshot(t, tt, "discover-details", size)
		if err := tt.Click("节目详情 CNN 10"); err != nil {
			t.Fatalf("%v: close right-column details: %v", size, err)
		}
	}
}

// A default show is one entry of the list with its region, so the page can
// offer it again after an unsubscribe; a default without a region is refused.
func TestDefaultsBelongToARegion(t *testing.T) {
	if _, err := parseRecommendations([]byte(`[{"name":"A","link":"https://a","group":"news","default":true}]`)); err == nil {
		t.Fatal("a default without a region was accepted")
	}
	for _, r := range recommendations {
		if r.Default && r.Region == "" {
			t.Fatalf("%s is a default of no region", r.Name)
		}
	}
}

// The four BBC Learning English feeds share one picture of their own, so the
// list gives each its own, and a subscription made from the feed keeps it.
func TestBBCLearningEnglishShowsHaveTheirOwnCovers(t *testing.T) {
	seen := map[string]string{}
	for _, r := range recommendations {
		if !strings.Contains(r.Link, "feeds.bbci.co.uk/learningenglish") {
			continue
		}
		if r.Cover == "" {
			t.Fatalf("%s has no cover", r.Name)
		}
		if other, dup := seen[r.Cover]; dup {
			t.Fatalf("%s and %s share a cover", r.Name, other)
		}
		seen[r.Cover] = r.Name
		show, _ := newShow(r.Link, source.Feed{Title: r.Name, Cover: "https://ichef.bbci.co.uk/images/ic/304xn/p027bv9k.jpg"})
		if show.Cover != r.Cover {
			t.Fatalf("%s: subscribed with cover %s", r.Name, show.Cover)
		}
	}
	if len(seen) != 4 {
		t.Fatalf("covers for %d BBC shows, want 4", len(seen))
	}
}

// One slow feed must not hold back the others: each show is published as soon
// as its own feed has been read.
func TestDiscoverShowsEachShowWithoutWaitingForTheSlowest(t *testing.T) {
	a, _ := newProviderApp(t)
	a.prefs.Region = regionGlobal
	slow := "https://podcasts.files.bbci.co.uk/p02nq0gn.rss"
	release := make(chan struct{})
	a.fetchLatest = func(_ context.Context, link string) (latestEpisode, error) {
		if link == slow {
			<-release
		}
		return latestEpisode{title: "x", published: time.Now().Unix()}, nil
	}
	want := len(a.offeredRecommendations()) - 1
	done := make(chan struct{})
	go func() { a.openDiscover(); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		a.discover.mu.Lock()
		got := len(a.discover.latest)
		a.discover.mu.Unlock()
		if got == want {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d of %d shows are shown while one feed is slow", got, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(release)
	<-done
	a.discover.mu.Lock()
	defer a.discover.mu.Unlock()
	if _, ok := a.discover.latest[slow]; !ok || len(a.discover.loading) != 0 {
		t.Fatalf("the slow show must arrive too: %v loading=%v", ok, a.discover.loading)
	}
}

// The recommendations page reads only the start of each show's feed, and still
// names the newest episode and the show's picture.
func TestDiscoverReadsOnlyTheHeadOfAFeed(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<rss version="2.0"><channel><title>Show</title><image><url>https://example.com/cover.jpg</url></image>`)
	now := time.Now()
	for i := 0; i < 400; i++ {
		// The newest is not always the first, so the head is compared by date.
		age := time.Duration(i) * time.Hour
		if i == 0 {
			age = 2 * time.Hour
		}
		fmt.Fprintf(&b, `<item><title>Ep %d</title><guid>g%d</guid><pubDate>%s</pubDate><description>%s</description><enclosure url="https://x.test/%d.mp3" type="audio/mpeg"/></item>`,
			i, i, now.Add(-age).Format(time.RFC1123Z), strings.Repeat("word ", 400), i)
	}
	b.WriteString(`</channel></rss>`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/feed.xml" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, b.String())
	}))
	defer srv.Close()
	resolver := source.NewResolver()
	resolver.HTTP = srv.Client()
	latest, err := resolveLatest(resolver)(context.Background(), srv.URL+"/feed.xml")
	if err != nil {
		t.Fatal(err)
	}
	if latest.title != "Ep 1" {
		t.Fatalf("newest episode is %q, want Ep 1", latest.title)
	}
	if latest.cover != "https://example.com/cover.jpg" {
		t.Fatalf("cover %q", latest.cover)
	}
	if latest.published == 0 {
		t.Fatal("the newest episode has no date")
	}
	if _, err := resolveLatest(resolver)(context.Background(), srv.URL+"/missing.xml"); err == nil {
		t.Fatal("a feed that cannot be read was reported as fresh")
	}
}

func TestDiscoverRegionFilter(t *testing.T) {
	for _, size := range homeSizes {
		a, _ := newProviderApp(t)
		a.prefs.Region = regionChina
		a.thumbs.fetch = func(string) ([]byte, error) { return solidPNG(t, 120), nil }
		a.fetchLatest = func(_ context.Context, link string) (latestEpisode, error) {
			return latestEpisode{title: "Latest episode", published: time.Now().Unix()}, nil
		}
		a.openSettings(settingsSources)
		tt := newTester(a, size[0], size[1])
		settle(tt)
		wantTexts(t, tt, "自动检查订阅")
		rejectTexts(t, tt, "所在地区", "国内", "国外")
		saveScreenshot(t, tt, "settings-update", size)
		studyClick(t, tt, "发现")
		settle(tt)
		for _, text := range tt.Texts() {
			if text == "国内" || text == "国外" {
				t.Fatalf("discover page still shows region switcher %q: %q", text, tt.Texts())
			}
		}
		rejectTexts(t, tt, "BBC Global News Podcast")
		wantTexts(t, tt, "CGTN Headline News", "BBC Newsround", "Planet Money", "This American Life")
		saveScreenshot(t, tt, "discover-china", size)
		studyClick(t, tt, "节目详情 CGTN Headline News")
		settle(tt)
		wantTexts(t, tt, "CEFR 听力参考 B1", "听新闻导语，找出人物和主要事件")
		studyClick(t, tt, "设置")
		settle(tt)
		studyClick(t, tt, "发现")
		settle(tt)
		if tt.HasText("CEFR 听力参考 B1") {
			t.Fatal("returning to the page should keep details closed")
		}
		a.prefs.Region = regionGlobal
		a.discover.list = ui.ListState{}
		a.loadRecommendations()
		settle(tt)
		for _, text := range tt.Texts() {
			if text == "国内" || text == "国外" {
				t.Fatalf("discover page still shows region switcher %q: %q", text, tt.Texts())
			}
		}
		rejectTexts(t, tt, "CGTN Headline News")
		wantTexts(t, tt, "BBC Global News Podcast")
		studyClick(t, tt, "节目详情 BBC Global News Podcast")
		settle(tt)
		wantTexts(t, tt, "最新一集：Latest episode", "CEFR 听力参考 B2", "听多条国际报道，辨认事件发生地")
	}
}

func TestListeningGuideForSubscriptions(t *testing.T) {
	for _, size := range homeSizes {
		a, _ := newProviderApp(t)
		show := library.Show{ID: "test", Title: "Renamed", FeedURL: "https://www.youtube.com/feeds/videos.xml?playlist_id=UULFajKaiBJSwYcDFbfMICpSpA"}
		a.shows = []library.Show{show}
		a.page = pageShows
		tt := newTester(a, size[0], size[1])
		settle(tt)
		const tip = "听两人闲聊，辨认美式口语中的连读"
		wantTexts(t, tt, "CEFR 听力参考 B2", tip)
		saveScreenshot(t, tt, "level-overview", size)
		studyClick(t, tt, show.Title)
		settle(tt)
		if a.showID != show.ID {
			t.Fatal("show did not open")
		}
		wantTexts(t, tt, "CEFR 听力参考 B2", tip)
		saveScreenshot(t, tt, "level-detail", size)
		a.shows[0].Title = "All Ears English"
		a.shows[0].FeedURL = "https://example.org/custom"
		tt.Frame()
		rejectTexts(t, tt, "CEFR 听力参考 B2", tip)
	}
}
