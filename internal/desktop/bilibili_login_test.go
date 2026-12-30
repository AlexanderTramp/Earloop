package desktop

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
	"earloop/internal/study"
)

type biliTransport func(*http.Request) (*http.Response, error)

func (f biliTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestBilibiliLogin(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := newImportTestApp(t, podcastServer(t))
		jar := &changingJar{}
		a.bili = &biliLogin{jar: jar, client: &http.Client{Transport: biliTransport(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Cookie") != "SESSDATA=test" {
				t.Fatal("unexpected cookie scope")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":{"isLogin":true,"uname":"Alex","mid":42}}`))}, nil
		})}}
		a.bili.reset()
		a.openSettings(settingsSources)
		tt := newTester(a, size[0], size[1])
		if !tt.HasText("在应用内登录哔哩哔哩") {
			t.Fatal("missing login")
		}
		if _, _, err := a.biliCredentials(context.Background(), func(string) {}); err != errBiliLogin {
			t.Fatal(err)
		}
		jar.cookies = fakeJar{{Domain: ".bilibili.com", Name: "SESSDATA", Value: "test"}, {Domain: ".youtube.com", Name: "LOGIN_INFO", Value: "other"}}
		a.checkBiliLogin()
		tt.Frame()
		if !tt.HasText("Alex · UID 42") {
			t.Fatal("missing account")
		}
		ctx, stop := a.bili.job(context.Background())
		defer stop()
		auth, remove, err := a.biliCredentials(ctx, func(string) {})
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(auth.CookieFile)
		remove()
		if err != nil || strings.Contains(string(data), "other") || !strings.Contains(string(data), "SESSDATA") {
			t.Fatal("invalid cookie scope")
		}
		if err := tt.Click("首页"); err != nil {
			t.Fatal(err)
		}
		a.openSettings(settingsSources)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Scroll(float32(size[0])*0.75, float32(size[1])/2, 0, 10000)
		tt.Advance(time.Second)
		tt.Frame()
		sidebarLayoutScreenshot(t, tt, "bili", size)
		if err := tt.Click("退出登录"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.HasText("在应用内登录哔哩哔哩") {
			t.Fatal("missing login after logout")
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
			t.Fatal("active job survived logout")
		}
	}
}

func TestBilibiliCollectionPage(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	v, _ := source.BilibiliVideo("https://www.bilibili.com/video/BV1GJ411x7h7")
	show, items := newShow("https://space.bilibili.com/42/lists/3?type=season", source.Feed{Title: "英语合集", Items: []source.FeedItem{{Title: "Listening", GUID: v.ID, AudioURL: v.PageURL}}})
	if err := a.store.SaveEpisode(study.Episode{ID: "ep", SourceURL: v.PageURL, TranscriptVersion: "v1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	a.openShow(show.ID)
	if len(a.showItems) != 1 || a.showItems[0].EpisodeID != "ep" || layoutOf(show).columns != 3 {
		t.Fatal(a.showItems)
	}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		tt := newTester(a, size[0], size[1])
		tt.Advance(time.Second)
		tt.Frame()
		if !tt.HasText("Listening") {
			t.Fatal("missing collection entry")
		}
		sidebarLayoutScreenshot(t, tt, "collection", size)
	}
	a.unsubscribe(show)
	if _, ok, err := a.store.Episode("ep"); err != nil || !ok {
		t.Fatal("lost episode", err)
	}
}

func TestBilibiliExpiredLogin(t *testing.T) {
	l := &biliLogin{jar: fakeJar{{Domain: ".bilibili.com", Name: "SESSDATA", Value: "expired"}}, client: &http.Client{Transport: biliTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":-101,"data":{"isLogin":false}}`))}, nil
	})}}
	if _, _, err := l.verify(context.Background()); err != errBiliLogin {
		t.Fatal(err)
	}
}

func TestBilibiliSpaceTabs(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := newImportTestApp(t, podcastServer(t))
		a.resolver.HTTP = &http.Client{Transport: biliTransport(func(req *http.Request) (*http.Response, error) {
			body := ""
			switch req.URL.Path {
			case "/x/web-interface/card":
				body = `{"card":{"name":"VolkaEnglish","sign":"我只想让学英语变得有趣！"},"archive_count":167}`
			case "/x/polymer/web-space/seasons_series_list":
				body = `{"items_lists":{"page":{"total":2},"seasons_list":[{"meta":{"season_id":5547416,"title":"英语中最常用的3000个单词 3000 English Words","total":2},"archives":[{"bvid":"BV16M7uzSENV","title":"今天就开始说英语的技巧","duration":1041,"stat":{"view":149215}}]}],"series_list":[{"meta":{"series_id":4721301,"name":"Volka","total":7}}]}}`
			case "/x/series/series":
				body = `{"meta":{"series_id":4721301,"name":"Volka","total":1}}`
			case "/x/series/archives":
				body = `{"page":{"total":1},"archives":[{"bvid":"BV16M7uzSENV","title":"今天就开始说英语的技巧","pubdate":1748775600,"duration":1041,"stat":{"view":149215}}]}`
			case "/x/polymer/web-space/seasons_archives_list":
				body = `{"page":{"total":2},"meta":{"title":"英语中最常用的3000个单词 3000 English Words"},"archives":[{"bvid":"BV16M7uzSENV","title":"今天就开始说英语的技巧","pubdate":1748775600,"duration":1041,"stat":{"view":149215}},{"bvid":"BV1LqjizQE4f","title":"我的晨间日常","pubdate":1748875600,"duration":545,"stat":{"view":22000}}]}`
			default:
				return nil, fmt.Errorf("unexpected path %s", req.URL.Path)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":` + body + "}"))}, nil
		})}
		a.importURL = "https://space.bilibili.com/3546896268266167"
		a.importLink()
		if len(a.shows) != 1 || len(a.showItems) != 2 || a.shows[0].Title != "VolkaEnglish" {
			t.Fatalf("space: %+v %s", a.shows, a.err)
		}
		parent := a.showID
		// Failure on a later page must not consume the page or reset the view.
		page := a.shows[0]
		page.Partial, page.BiliFilled, page.Loaded = false, false, 30
		a.showFilter.query = "晨间"
		a.loadMoreEpisodes(page)
		if !a.shows[0].Partial || a.shows[0].Loaded != 30 || !a.canLoadMore(a.shows[0]) || a.showFilter.query != "晨间" {
			t.Fatal("lost pagination or search")
		}
		a.showFilter.query = ""
		tt := newTester(a, size[0], size[1])
		tt.Advance(time.Second)
		sidebarLayoutScreenshot(t, tt, "space", size)
		studyClick(t, tt, "最多播放")
		rows := a.showRows(a.showItems, a.showFilter, 3, false)
		if len(rows) < 3 || a.showItems[rows[2].items[0]].Views != 149215 {
			t.Fatal("views order")
		}
		studyClick(t, tt, "最新发布")
		if a.showFilter.biliOrder != 0 {
			t.Fatal("latest order")
		}
		studyClick(t, tt, "合集和系列")
		tt.Advance(time.Second)
		wantTexts(t, tt, "Volka", "系列", "合集", "播放全部", "查看更多", "今天就开始说英语的技巧")
		sidebarLayoutScreenshot(t, tt, "directory", size)
		studyClick(t, tt, "查看更多")
		tt.Advance(time.Second)
		wantTexts(t, tt, "我的晨间日常", "订阅此列表")
		if len(a.shows) != 1 {
			t.Fatal("preview subscribed")
		}
		sidebarLayoutScreenshot(t, tt, "preview", size)
		studyClick(t, tt, "订阅此列表")
		if len(a.shows) != 2 || a.showID != parent {
			t.Fatal("lost space")
		}
		studyClick(t, tt, "返回合集和系列")
		studyClick(t, tt, "投稿")
		tt.Advance(time.Second)
		wantTexts(t, tt, "今天就开始说英语的技巧")
		a.importURL += "/upload/video"
		a.importLink()
		if len(a.shows) != 2 || a.showID != parent {
			t.Fatal("duplicate subscription")
		}
	}
}

func TestBilibiliPendingMetadataShowsTagAndRetries(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	v, _ := source.BilibiliVideo("https://www.bilibili.com/video/BV17FySzaEEx")
	v2, _ := source.BilibiliVideo("https://www.bilibili.com/video/BV1GJ411x7h7")
	show := library.Show{ID: "space", FeedURL: "https://space.bilibili.com/454755309/video", Title: "英语", BiliOrdered: true}
	if _, err := a.store.SaveShow(show, []library.ShowItem{
		{GUID: v.ID, Title: "BV17FySzaEEx", AudioURL: v.PageURL, Position: 1},
		{GUID: v2.ID, Title: "已有标题", AudioURL: v2.PageURL, Published: 100, Position: 2},
	}); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	var ok bool
	a.resolver.HTTP = &http.Client{Transport: biliTransport(func(req *http.Request) (*http.Response, error) {
		if !ok {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":-404}`))}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":{"bvid":"BV17FySzaEEx","title":"慢速英语播客","pubdate":1795687200,"duration":600}}`))}, nil
	})}
	a.openShow(show.ID)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if !tt.HasText("待补全") || !tt.HasText("补全信息") {
		t.Fatal("missing pending state or retry")
	}
	ok = true
	if err := tt.Click("补全信息"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("慢速英语播客") || tt.HasText("待补全") || a.showItems[0].Title != "慢速英语播客" {
		t.Fatalf("retry did not fill metadata: %+v", a.showItems)
	}
}

func TestBilibiliDirectoryBackfillsPreviewVideos(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.resolver.HTTP = &http.Client{Transport: biliTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/x/polymer/web-space/seasons_series_list" {
			return nil, fmt.Errorf("unexpected path %s", req.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":{"items_lists":{"page":{"total":1},"seasons_list":[{"meta":{"season_id":7,"title":"BBC六分钟","total":2},"archives":[{"bvid":"BV17FySzaEEx","title":"慢速英语播客","pubdate":1795687200,"duration":600,"stat":{"view":12000}}]}]}}}`))}, nil
	})}
	show := library.Show{ID: "space", FeedURL: "https://space.bilibili.com/454755309/video", Title: "英语", BiliOrdered: true,
		BiliLists: []library.BiliList{{Title: "BBC六分钟", URL: "https://space.bilibili.com/454755309/lists/7?type=season", Total: 2}}}
	if _, err := a.store.SaveShow(show, nil); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	a.openShow(show.ID)
	current := a.currentShow()
	if current == nil || !current.BiliDirReady || len(current.BiliLists) != 1 || len(current.BiliLists[0].Items) != 1 || current.BiliLists[0].Items[0].Title != "慢速英语播客" {
		t.Fatalf("directory preview not saved: %+v", current)
	}
}
