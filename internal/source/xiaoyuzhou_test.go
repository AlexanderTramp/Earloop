package source

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

const xiaoyuzhouEpisodePage = `<html><script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"episode":{"eid":"e1","title":"#011 Models","enclosure":{"url":"https://media/e1.m4a"},"podcast":{"pid":"p1","title":"Next Token"}}}}}</script></html>`

const xiaoyuzhouPodcastPage = `<html><body><script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"podcast":{"title":"Next Token","author":"Yang","image":{"picUrl":"https://img/p.png"},"episodes":[{"eid":"e1","title":"#011 Models","description":"About <b>AI</b>","pubDate":"2026-11-22T01:00:00.000Z","enclosure":{"url":"https://media/e1.m4a"}},{"eid":"e0","title":"private","enclosure":{"url":""}}]}}}}</script></body></html>`

func TestParseXiaoyuzhouPodcastSkipsEpisodesWithoutAudio(t *testing.T) {
	feed, err := ParseFeed(strings.NewReader(xiaoyuzhouPodcastPage))
	if err != nil {
		t.Fatal(err)
	}
	if feed.Title != "Next Token" || feed.Author != "Yang" || feed.Cover != "https://img/p.png" || len(feed.Items) != 1 {
		t.Fatalf("bad show: %+v", feed)
	}
	if it := feed.Items[0]; it.GUID != "e1" || it.AudioURL != "https://media/e1.m4a" || it.Description != "About AI" {
		t.Fatalf("bad item: %+v", it)
	}
}

// site fakes YouTube, 小宇宙 and the iTunes search in one server.
func TestResolveXiaoyuzhou(t *testing.T) {
	r, s := site(t)
	// Resolve reads the real site, so serve it through the test transport.
	r.HTTP = &http.Client{Transport: rewrite{target: s.URL}}
	got, err := r.Resolve(context.Background(), "https://www.xiaoyuzhoufm.com/podcast/p1")
	if err != nil || got.Kind != KindFeed || got.Feed.Title != "Next Token" || len(got.Feed.Items) != 1 {
		t.Fatalf("podcast: %+v, %v", got, err)
	}
	got, err = r.Resolve(context.Background(), "https://www.xiaoyuzhoufm.com/episode/e1")
	if err != nil || got.Kind != KindAudio || got.URL != "https://media/e1.m4a" || got.Title != "#011 Models · Next Token" || got.Origin != "小宇宙" || got.Show != "https://www.xiaoyuzhoufm.com/podcast/p1" || got.Item.GUID != "e1" || got.Item.Title != "#011 Models" {
		t.Fatalf("episode: %+v, %v", got, err)
	}
	if _, err = r.Resolve(context.Background(), "https://www.xiaoyuzhoufm.com/user/u1"); err == nil {
		t.Fatal("unsupported 小宇宙 pages must be rejected")
	}
}

type rewrite struct{ target string }

func (rw rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	u := mustParse(rw.target)
	clone := req.Clone(req.Context())
	clone.URL.Scheme, clone.URL.Host = u.Scheme, u.Host
	return http.DefaultTransport.RoundTrip(clone)
}
