package desktop

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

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
		a.openSettings(settingsTools)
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
		a.openSettings(settingsTools)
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
