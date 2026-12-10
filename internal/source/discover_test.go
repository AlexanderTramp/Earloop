package source

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

const channelFeedXML = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns:yt="http://www.youtube.com/xml/schemas/2015" xmlns:media="http://search.yahoo.com/mrss/" xmlns="http://www.w3.org/2005/Atom">
 <title>Videos</title>
 <author><name>Daily English</name></author>
 <entry>
  <id>yt:video:abcDEF12345</id>
  <yt:videoId>abcDEF12345</yt:videoId>
  <title>Fill me in</title>
  <published>2026-11-20T10:00:00+00:00</published>
  <media:group>
   <media:thumbnail url="https://i.ytimg.com/vi/abcDEF12345/hqdefault.jpg" width="480" height="360"/>
   <media:description>Learn &lt;b&gt;one&lt;/b&gt; phrase.</media:description>
  </media:group>
 </entry>
</feed>`

const xiaoyuzhouPodcastPage = `<html><body><script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"podcast":{"title":"Next Token","author":"Yang","image":{"picUrl":"https://img/p.png"},"episodes":[{"eid":"e1","title":"#011 Models","description":"About <b>AI</b>","pubDate":"2026-11-22T01:00:00.000Z","enclosure":{"url":"https://media/e1.m4a"}},{"eid":"e0","title":"private","enclosure":{"url":""}}]}}}}</script></body></html>`

const xiaoyuzhouEpisodePage = `<html><script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"episode":{"eid":"e1","title":"#011 Models","enclosure":{"url":"https://media/e1.m4a"},"podcast":{"pid":"p1","title":"Next Token"}}}}}</script></html>`

func TestParseAtomUsesChannelNameAndWatchLinks(t *testing.T) {
	feed, err := ParseFeed(strings.NewReader(channelFeedXML))
	if err != nil {
		t.Fatal(err)
	}
	if feed.Title != "Daily English" || feed.Author != "Daily English" || feed.Cover != "https://i.ytimg.com/vi/abcDEF12345/hqdefault.jpg" {
		t.Fatalf("bad show: %+v", feed)
	}
	item := feed.Items[0]
	if item.GUID != "yt:video:abcDEF12345" || item.AudioURL != "https://www.youtube.com/watch?v=abcDEF12345" || item.Description != "Learn one phrase." || item.Published.Year() != 2026 {
		t.Fatalf("bad item: %+v", item)
	}
}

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
func site(t *testing.T) (Resolver, *httptest.Server) {
	t.Helper()
	const id = "UCajKaiBJSwYcDFbfMICpSpA"
	mux := http.NewServeMux()
	mux.HandleFunc("/@daily", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<link rel="canonical" href="https://www.youtube.com/channel/` + id + `">`))
	})
	mux.HandleFunc("/channel/"+id, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<meta property="og:image" content="https://yt3.example/avatar=s900-c-k-no-rj?a=1&amp;b=2">`))
	})
	mux.HandleFunc("/feeds/videos.xml", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.RawQuery {
		case "playlist_id=UULF" + id[2:], "playlist_id=PL123":
			w.Write([]byte(channelFeedXML))
		default:
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/podcast/p1", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(xiaoyuzhouPodcastPage)) })
	mux.HandleFunc("/episode/e1", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(xiaoyuzhouEpisodePage)) })
	mux.HandleFunc("/results", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<script>var ytInitialData = {"contents":[{"channelRenderer":{"channelId":"` + id + `","title":{"simpleText":"Daily English"},"subscriberCountText":{"simpleText":"@daily"},"thumbnail":{"thumbnails":[{"url":"//yt3/x.jpg"}]}}},{"channelRenderer":{"channelId":"bad"}}]};</script><script>other()</script>`))
	})
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"results":[{"collectionName":"Pod","artistName":"Host","feedUrl":"https://feeds/pod","artworkUrl100":"https://art/1.jpg"},{"collectionName":"No feed"}]}`))
	})
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return Resolver{HTTP: s.Client(), YouTubeSite: s.URL, AppleSearch: s.URL + "/search"}, s
}

func TestChannelsAreShownByTheirAvatarNotAVideo(t *testing.T) {
	r, _ := site(t)
	const id = "UCajKaiBJSwYcDFbfMICpSpA"
	for name, path := range map[string]string{"handle": "/@daily/videos", "channel": "/channel/" + id} {
		got, err := r.resolveYouTubeCollection(context.Background(), mustParse("https://www.youtube.com"+path))
		if err != nil || got.Feed.Cover != "https://yt3.example/avatar=s240-c-k-no-rj?a=1&b=2" {
			t.Fatalf("%s: cover %q, %v", name, got.Feed.Cover, err)
		}
	}
	// A playlist is not a channel: it keeps the picture of its first video.
	got, err := r.resolveYouTubeCollection(context.Background(), mustParse("https://www.youtube.com/playlist?list=PL123"))
	if err != nil || strings.Contains(got.Feed.Cover, "avatar") || got.Feed.Cover == "" {
		t.Fatalf("playlist cover %q, %v", got.Feed.Cover, err)
	}
	// Refreshing a stored subscription finds the avatar from its feed address.
	feed, err := r.FetchFeed(context.Background(), r.YouTubeSite+"/feeds/videos.xml?playlist_id=UULF"+id[2:])
	if err != nil || feed.Cover != "https://yt3.example/avatar=s240-c-k-no-rj?a=1&b=2" {
		t.Fatalf("refreshed cover %q, %v", feed.Cover, err)
	}
}

func TestChannelOfFeed(t *testing.T) {
	const id = "UCajKaiBJSwYcDFbfMICpSpA"
	for feed, want := range map[string]string{
		"https://www.youtube.com/feeds/videos.xml?channel_id=" + id:          id,
		"https://www.youtube.com/feeds/videos.xml?playlist_id=UULF" + id[2:]: id,
		"https://www.youtube.com/feeds/videos.xml?playlist_id=PL123":         "",
		"https://example.com/feed.xml":                                       "",
	} {
		if got := channelOfFeed(feed, "https://www.youtube.com"); got != want {
			t.Errorf("channelOfFeed(%q) = %q, want %q", feed, got, want)
		}
	}
}

func TestResolveYouTubeChannelsAndPlaylists(t *testing.T) {
	r, _ := site(t)
	// Exercise the collection resolver directly, as Resolve routes by host.
	for name, path := range map[string]string{"handle": "/@daily/videos", "channel": "/channel/UCajKaiBJSwYcDFbfMICpSpA", "playlist": "/playlist?list=PL123"} {
		u := mustParse("https://www.youtube.com" + path)
		got, err := r.resolveYouTubeCollection(context.Background(), u)
		if err != nil || got.Kind != KindFeed || got.Feed.Title != "Daily English" || len(got.Feed.Items) != 1 {
			t.Fatalf("%s: %+v, %v", name, got, err)
		}
	}
	if _, err := r.resolveYouTubeCollection(context.Background(), mustParse("https://www.youtube.com/feed/trending")); err == nil {
		t.Fatal("unrecognised YouTube pages must be rejected")
	}
}

func TestChannelFeedFallsBackToFullChannelFeed(t *testing.T) {
	const id = "UCfallbackfallbackfallba"
	mux := http.NewServeMux()
	mux.HandleFunc("/feeds/videos.xml", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery == "channel_id="+id {
			w.Write([]byte(channelFeedXML))
			return
		}
		http.NotFound(w, r)
	})
	s := httptest.NewServer(mux)
	defer s.Close()
	got, err := Resolver{HTTP: s.Client(), YouTubeSite: s.URL}.channelFeed(context.Background(), id)
	if err != nil || !strings.HasSuffix(got.URL, "channel_id="+id) {
		t.Fatalf("%+v, %v", got, err)
	}
}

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

func TestSearchCombinesPodcastsAndChannels(t *testing.T) {
	r, _ := site(t)
	got, err := r.Search(context.Background(), "daily english")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("results: %+v", got)
	}
	if got[0] != (SearchResult{Title: "Pod", Author: "Host", Cover: "https://art/1.jpg", Link: "https://feeds/pod", Kind: "播客"}) {
		t.Fatalf("podcast: %+v", got[0])
	}
	if got[1].Title != "Daily English" || got[1].Author != "@daily" || got[1].Cover != "https://yt3/x.jpg" || got[1].Kind != "YouTube" || !strings.HasSuffix(got[1].Link, "/channel/UCajKaiBJSwYcDFbfMICpSpA") {
		t.Fatalf("channel: %+v", got[1])
	}
}

func TestSearchSurvivesOneFailingCatalogue(t *testing.T) {
	r, s := site(t)
	r.YouTubeSite = s.URL + "/nowhere"
	got, err := r.Search(context.Background(), "x")
	if err != nil || len(got) != 1 || got[0].Kind != "播客" {
		t.Fatalf("%+v, %v", got, err)
	}
	r.AppleSearch = s.URL + "/nowhere"
	if _, err = r.Search(context.Background(), "x"); err == nil {
		t.Fatal("expected failure when both catalogues fail")
	}
	if _, err = r.Search(context.Background(), "  "); err == nil {
		t.Fatal("empty query must be rejected")
	}
}

// rewrite sends every request to target, keeping the path and query.
type rewrite struct{ target string }

func (rw rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	u := mustParse(rw.target)
	clone := req.Clone(req.Context())
	clone.URL.Scheme, clone.URL.Host = u.Scheme, u.Host
	return http.DefaultTransport.RoundTrip(clone)
}

func mustParse(raw string) *url.URL {
	u, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}
	return u
}

func TestChannelProfileReadsBannerHandleAndSize(t *testing.T) {
	page := `<script>var ytInitialData = {"metadata":{"channelMetadataRenderer":{"description":"Join the club\n"}},"header":{"banner":{"imageBannerViewModel":{"image":{"sources":[{"url":"small","width":1060},{"url":"big","width":2560},{"url":"huge","width":3200}]}}},"metadata":{"contentMetadataViewModel":{"metadataRows":[{"metadataParts":[{"text":{"content":"@daily"}}]},{"metadataParts":[{"text":{"content":"41.9万位订阅者"}},{"text":{"content":"44 个视频"}}]}]}}}};</script><script>other()</script>`
	got := channelProfile([]byte(page))
	want := Profile{Banner: "big", Handle: "@daily", About: "Join the club", Stats: "41.9万位订阅者 · 44 个视频"}
	if got != want {
		t.Fatalf("profile = %+v, want %+v", got, want)
	}
	if channelProfile([]byte("<html>no data</html>")) != (Profile{}) {
		t.Fatal("a page without data has no profile")
	}
}

func TestAtomReadsViewCounts(t *testing.T) {
	feed, err := ParseFeed(strings.NewReader(strings.Replace(channelFeedXML, `<media:description>`, `<media:community><media:statistics views="50138"/></media:community><media:description>`, 1)))
	if err != nil || feed.Items[0].Views != 50138 {
		t.Fatalf("views: %+v, %v", feed.Items, err)
	}
}

func TestPlaylistOfFeed(t *testing.T) {
	r := Resolver{YouTubeSite: "https://www.youtube.com"}
	const id = "UCajKaiBJSwYcDFbfMICpSpA"
	for feed, want := range map[string]string{
		"https://www.youtube.com/feeds/videos.xml?playlist_id=UULF" + id[2:]: "UULF" + id[2:],
		"https://www.youtube.com/feeds/videos.xml?playlist_id=PL123":         "PL123",
		"https://www.youtube.com/feeds/videos.xml?channel_id=" + id:          "UULF" + id[2:],
		"https://example.com/feed.xml":                                       "",
	} {
		if got := r.PlaylistOf(feed); got != want {
			t.Errorf("PlaylistOf(%q) = %q, want %q", feed, got, want)
		}
	}
}

func TestParsePlaylistKeepsVideosWithDatesAndViews(t *testing.T) {
	out := `{"id":"SkQzl3kO0cA","title":"The best TV shows","view_count":128000,"timestamp":1787529600}
not json
{"id":"short","title":"bad id"}
{"id":"aP9fXhqI6vI","title":"Accent","view_count":null,"timestamp":null}
`
	items := parsePlaylist([]byte(out))
	if len(items) != 2 || items[0].GUID != "yt:video:SkQzl3kO0cA" || items[0].Views != 128000 || items[0].Published.Unix() != 1787529600 || items[0].AudioURL != youtubeWatch+"SkQzl3kO0cA" {
		t.Fatalf("items = %+v", items)
	}
	if !items[1].Published.IsZero() || items[1].Views != 0 {
		t.Fatalf("a video without date or views keeps them empty: %+v", items[1])
	}
}

// A channel's newest video is read from its own feed: the channel page, which
// carries the avatar, banner and description a subscription keeps, is not read
// for a line that says which video came last.
func TestHeadReadsAChannelFeedNotItsPage(t *testing.T) {
	const id = "UCajKaiBJSwYcDFbfMICpSpA"
	var mu sync.Mutex
	var asked []string
	mux := http.NewServeMux()
	mux.HandleFunc("/channel/"+id, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path)
		mu.Unlock()
		w.Write([]byte(`<meta property="og:image" content="https://yt3.example/avatar">`))
	})
	mux.HandleFunc("/feeds/videos.xml", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.RawQuery)
		mu.Unlock()
		w.Write([]byte(channelFeedXML))
	})
	s := httptest.NewServer(mux)
	defer s.Close()
	// The resolver routes by host, so the YouTube form is asked directly.
	r := Resolver{HTTP: s.Client(), YouTubeSite: s.URL}
	feed, ok, err := r.headYouTube(context.Background(), mustParse("https://www.youtube.com/channel/"+id))
	if err != nil || !ok || feed.Title != "Daily English" || len(feed.Items) != 1 {
		t.Fatalf("%q, %d items, ok %v, err %v", feed.Title, len(feed.Items), ok, err)
	}
	if len(asked) != 1 || asked[0] != "playlist_id=UULF"+id[2:] {
		t.Fatalf("read %v, want only the channel's videos feed", asked)
	}
	// A handle names its channel number only on its page, so it is not read here.
	if _, ok, err := r.headYouTube(context.Background(), mustParse("https://www.youtube.com/@daily")); ok || err != nil {
		t.Fatalf("a handle was read as a feed: ok %v, err %v", ok, err)
	}
}
