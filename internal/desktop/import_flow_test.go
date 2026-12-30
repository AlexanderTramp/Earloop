package desktop

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"earloop/internal/library"
	"earloop/internal/source"
	"github.com/egoist/mygo/ui"
)

func testWAV() []byte {
	var pcm bytes.Buffer
	pcm.WriteString("RIFF")
	binary.Write(&pcm, binary.LittleEndian, uint32(36+16000))
	pcm.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(8000), uint32(16000), uint16(2), uint16(16)} {
		binary.Write(&pcm, binary.LittleEndian, v)
	}
	pcm.WriteString("data")
	binary.Write(&pcm, binary.LittleEndian, uint32(16000))
	pcm.Write(make([]byte, 16000))
	return pcm.Bytes()
}

func newImportTestApp(t *testing.T, srv *httptest.Server) *app {
	t.Helper()
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	a := &app{store: s, current: -1, bookmarks: map[string]bool{}, dataDir: t.TempDir(), resolver: source.Resolver{HTTP: srv.Client(), AppleLookup: srv.URL + "/lookup"}}
	t.Cleanup(a.close)
	t.Cleanup(a.diagFlush)
	return a
}

func podcastServer(t *testing.T) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/feed", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `<rss version="2.0" xmlns:podcast="https://podcastindex.org/namespace/1.0"><channel><title>Everyday English</title>
<item><title>Fill Me In</title><guid>ep-1</guid><enclosure url="%[1]s/ep1.wav" type="audio/wav"/><podcast:transcript url="%[1]s/ep1.srt" type="application/x-subrip"/></item>
</channel></rss>`, srv.URL)
	})
	mux.HandleFunc("/ep1.wav", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(testWAV())
	})
	mux.HandleFunc("/ep1.srt", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("1\n00:00:00,000 --> 00:00:01,000\nCould you fill me in?\n\n2\n00:00:01,000 --> 00:00:02,000\nSure.\n"))
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestSubscribeThenImportEpisodeFromLink(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	ctx := context.Background()
	noReport := func(string) {}

	out, err := a.workLink(ctx, noReport, srv.URL+"/feed")
	if err != nil || len(out.shows) != 1 || len(out.episodes) != 0 {
		t.Fatalf("link outcome %+v %v", out, err)
	}
	a.applyOutcome(out)
	if a.page != pageShows || a.currentShow() == nil || len(a.showItems) != 1 || len(a.shows) != 1 {
		t.Fatalf("a feed link must subscribe and open the show: page=%d items=%d", a.page, len(a.showItems))
	}
	if a.showItems[0].TranscriptURL == "" {
		t.Fatal("transcript link lost")
	}

	show, item := *a.currentShow(), a.showItems[0]
	out, err = a.workShowItem(ctx, noReport, show, item)
	if err != nil || len(out.episodes) != 1 {
		t.Fatalf("episode outcome %+v %v", out, err)
	}
	a.applyOutcome(out)
	if a.page != pageStudy || a.item() == nil || len(a.item().Episode.Segments) != 2 {
		t.Fatalf("imported episode must open for study: page=%d", a.page)
	}
	if a.item().Episode.Title != "Fill Me In" || a.item().Episode.Source != "播客 · Everyday English" {
		t.Fatalf("episode metadata: %+v", a.item().Episode)
	}
	if !strings.HasPrefix(a.item().Episode.MediaPath, filepath.Join(a.dataDir, "media")) {
		t.Fatalf("media must be kept under the data directory: %s", a.item().Episode.MediaPath)
	}
	// The homepage must use the imported episode, without making the learner
	// configure or select it again, and keep the already-open player.
	player := a.player
	tt := ui.NewTester(a.view, 1340, 900)
	if vibrantOn {
		a.page = pageHome
		tt.Frame()
	} else {
		if err := tt.Click("首页"); err != nil {
			t.Fatal(err)
		}
	}
	if err := tt.Click(startLabel(a)); err != nil || a.page != pageStudy || a.player != player || a.player == nil || a.player.Playing() || a.playWhenReady {
		t.Fatalf("imported media must open the normal page, paused, with its existing player: %v, page %d", err, a.page)
	}
	a.openShow(show.ID)
	if a.showItems[0].EpisodeID != a.item().Episode.ID || a.shows[0].Imported != 1 {
		t.Fatalf("show lost import state: %+v %+v", a.showItems[0], a.shows[0])
	}

	// Checking for updates keeps the episode import state.
	feed, err := source.FetchFeed(ctx, srv.Client(), show.FeedURL)
	if err != nil {
		t.Fatal(err)
	}
	updated, items := newShow(show.FeedURL, feed)
	a.applyOutcome(outcome{shows: []fetchedShow{{updated, items}}, refresh: true})
	if !strings.Contains(a.notice, "已更新《Everyday English》") || a.page != pageShows || a.showItems[0].EpisodeID == "" {
		t.Fatalf("refresh: notice %q page %d", a.notice, a.page)
	}
}

func TestOPMLImportReportsFailedFeeds(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	file := filepath.Join(t.TempDir(), "subs.opml")
	body := fmt.Sprintf(`<opml version="2.0"><body><outline text="Good" xmlUrl="%[1]s/feed"/><outline text="Broken" xmlUrl="%[1]s/missing"/></body></opml>`, srv.URL)
	if err := os.WriteFile(file, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := a.workPaths(context.Background(), func(string) {}, []string{file})
	if err != nil || len(out.shows) != 1 || len(out.problems) != 1 || !strings.Contains(out.problems[0], "Broken") {
		t.Fatalf("outcome %+v %v", out, err)
	}
	a.applyOutcome(out)
	if len(a.shows) != 1 || !strings.Contains(a.notice, "未处理") {
		t.Fatalf("shows %d notice %q", len(a.shows), a.notice)
	}
}

func TestLocalFilesPairAndImportSeveralEpisodes(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	sub := []byte("1\n00:00:00,000 --> 00:00:01,000\nHello there.\n")
	paths := []string{write("one.wav", testWAV()), write("one.en.srt", sub), write("lonely.wav", append(testWAV(), 0)), write("notes.txt", nil)}
	out, err := a.workPaths(context.Background(), func(string) {}, paths)
	if err != nil || len(out.episodes) != 1 || len(out.problems) != 2 {
		t.Fatalf("outcome %+v %v", out, err)
	}
	a.applyOutcome(out)
	if a.page != pageStudy || len(a.items) != 1 || a.items[0].Episode.Source != "本地文件" {
		t.Fatalf("page %d items %+v", a.page, a.items)
	}
	if !strings.Contains(a.notice, "lonely.wav：没有字幕，且自动转写未开启") {
		t.Fatalf("unpaired media must be reported: %q", a.notice)
	}
}

func TestImportPageLayout(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	a.page = pageImport
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		tt := newTester(a, size[0], size[1])
		wantTexts(t, tt, "添加素材", "在线链接", "搜索节目", "本地音视频", "文档与离线朗读")
		if _, ok := tt.AccessByRole(ui.RoleRadio, "本地音视频"); ok {
			t.Fatal("本地音视频 must not repeat in the top segmented switch")
		}
		if _, ok := tt.AccessByRole(ui.RoleRadio, "导入文档"); ok {
			t.Fatal("导入文档 must not repeat in the top segmented switch")
		}
		var last ui.Rect
		for i, name := range []string{"添加本地文件", "添加 OPML 订阅列表", "选择封面图片", "选择本地文档"} {
			info, ok := tt.AccessByRole(ui.RoleButton, name)
			if !ok || info.Bounds.W <= 0 || bottom(info.Bounds) > float32(size[1]) || right(info.Bounds) > float32(size[0]) {
				t.Fatalf("%v %s clipped: %v", size, name, info.Bounds)
			}
			if i > 0 {
				assertNear(t, "source action row", bottom(info.Bounds), bottom(last))
				if info.Bounds.X <= right(last) {
					t.Fatal("source actions overlap")
				}
			}
			last = info.Bounds
		}
		studyClick(t, tt, "搜索节目")
		if _, ok := tt.AccessByRole(ui.RoleTextField, "搜索节目"); !ok {
			t.Fatal("search field missing")
		}
		studyClick(t, tt, "在线链接")
		saveScreenshot(t, tt, "import-settings-style", size)
		if err := tt.Click("链接或 RSS 地址"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyEnter)
		if a.err != "请先粘贴链接或 RSS 地址。" {
			t.Fatalf("Enter did not submit the link field: %q", a.err)
		}
		a.err = ""
	}
}

func TestSidebarShowsImportProgressOnEveryPage(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	a.importing, a.importStatus = true, "正在下载音频 1.0 / 9.0 MB"
	cancelled := false
	a.importCancel = func() { cancelled = true }
	for _, p := range []page{pageStudy, pageLibrary, pageSettings} {
		a.page = p
		tt := newTester(a, 1120, 760)
		if p == pageStudy {
			// The study page shows the rail: its spinner names the progress and unfolds the sidebar.
			if _, ok := tt.AccessByRole(ui.RoleButton, "正在准备素材：正在下载音频 1.0 / 9.0 MB"); !ok {
				t.Fatal("the rail hides the import progress")
			}
			if err := tt.Click("正在准备素材：正在下载音频 1.0 / 9.0 MB"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
		}
		if !tt.HasText("正在下载音频 1.0 / 9.0 MB") {
			t.Fatalf("page %d hides the import progress", p)
		}
		if p == pageStudy {
			if err := tt.Click("取消准备"); err != nil || !cancelled {
				t.Fatalf("cancel did not reach the import: %v", err)
			}
		}
	}
}

func TestSingleEpisodeSubscribesToItsShowWithoutDownloading(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	feed, err := source.FetchFeed(context.Background(), srv.Client(), srv.URL+"/feed")
	if err != nil {
		t.Fatal(err)
	}
	// The second episode is older than anything the show page lists.
	unlisted := source.FeedItem{GUID: "ep-0", Title: "Older One", AudioURL: srv.URL + "/ep1.wav"}
	for _, item := range []source.FeedItem{feed.Items[0], unlisted} {
		out := workShowEpisode(source.Resolved{Kind: source.KindAudio, Show: srv.URL + "/feed", Item: item}, feed)
		if len(out.shows) != 1 || len(out.episodes) != 0 {
			t.Fatalf("nothing may be imported while adding: %+v", out)
		}
		a.applyOutcome(out)
		if a.page != pageShows || a.showFocus != item.GUID || !a.showScroll {
			t.Fatalf("the show page must point at the pasted episode %s: page=%d focus=%q", item.GUID, a.page, a.showFocus)
		}
	}
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	tt.Frame()
	if a.showScroll {
		t.Fatal("the page must have scrolled to the pasted episode")
	}
	if len(a.items) != 0 {
		t.Fatalf("no episode may be downloaded when adding: %d", len(a.items))
	}
	a.openShow(a.shows[0].ID)
	if len(a.showItems) != 2 {
		t.Fatalf("both episodes must be listed under the show: %d", len(a.showItems))
	}
}

func TestShowPageScrollsToThePastedEpisode(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	show := library.Show{ID: "s1", Title: "Long Show", FeedURL: "https://example.com/feed"}
	var items []library.ShowItem
	for i := range 60 {
		items = append(items, library.ShowItem{GUID: fmt.Sprintf("ep-%d", i), Title: fmt.Sprintf("Episode %d", i), Published: int64(1700000000 - i*86400)})
	}
	if _, err := a.store.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	a.openShow("s1")
	a.page = pageShows
	a.focusShowEpisode("ep-55")
	tt := ui.NewTester(a.view, 1340, 900)
	for range 3 {
		tt.Frame()
	}
	if !tt.HasText("Episode 55") || a.showScroll {
		t.Fatalf("the pasted episode must be on screen: scroll pending = %v", a.showScroll)
	}
}

func TestUnsubscribingDeletesWhatWasDownloadedFromTheShow(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	ctx := context.Background()
	noReport := func(string) {}
	out, err := a.workLink(ctx, noReport, srv.URL+"/feed")
	if err != nil {
		t.Fatal(err)
	}
	a.applyOutcome(out)
	show := *a.currentShow()
	if out, err = a.workShowItem(ctx, noReport, show, a.showItems[0]); err != nil {
		t.Fatal(err)
	}
	a.applyOutcome(out)
	media := a.items[0].Episode.MediaPath
	if _, err := os.Stat(media); err != nil {
		t.Fatalf("the episode must have been downloaded: %v", err)
	}
	a.openShow(show.ID)
	if a.importedCount() != 1 {
		t.Fatalf("imported = %d", a.importedCount())
	}
	a.unsubscribe(show)
	if len(a.shows) != 0 || len(a.items) != 0 || a.showID != "" {
		t.Fatalf("shows %d, items %d, show page %q", len(a.shows), len(a.items), a.showID)
	}
	if _, err := os.Stat(media); !os.IsNotExist(err) {
		t.Fatalf("the downloaded media must be deleted: %v", err)
	}
	if stored, _ := a.store.List(); len(stored) != 0 {
		t.Fatalf("the library must be empty: %d", len(stored))
	}
	if !strings.Contains(a.notice, "已取消订阅，并删除了已下载的 1 集") {
		t.Fatalf("notice = %q", a.notice)
	}
}

func TestXiaoyuzhouShowLoadsOlderEpisodesFromItsPodcastFeed(t *testing.T) {
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"results":[{"collectionName":"夜话","artistName":"夜话工作室","feedUrl":"%s/mirror.xml"}]}`, srv.URL)
	})
	mux.HandleFunc("/mirror.xml", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<rss version="2.0"><channel><title>夜话</title>
<item><title>第三期：新的</title><guid>m3</guid><pubDate>Mon, 03 Mar 2025 00:00:00 +0000</pubDate><enclosure url="https://example.com/3.mp3" type="audio/mpeg"/></item>
<item><title>第二期：旧的</title><guid>m2</guid><pubDate>Mon, 03 Feb 2025 00:00:00 +0000</pubDate><enclosure url="https://example.com/2.mp3" type="audio/mpeg"/></item>
<item><title>第一期：最早的</title><guid>m1</guid><pubDate>Mon, 03 Jan 2025 00:00:00 +0000</pubDate><enclosure url="https://example.com/1.mp3" type="audio/mpeg"/></item>
</channel></rss>`)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	a := newImportTestApp(t, srv)
	a.resolver.AppleSearch = srv.URL + "/search"

	show := library.Show{ID: "x1", Title: "夜话", Author: "夜话工作室", FeedURL: "https://www.xiaoyuzhoufm.com/podcast/abc"}
	// The page lists only the newest episode.
	if _, err := a.store.SaveShow(show, []library.ShowItem{{GUID: "eid3", Title: "第三期：新的", AudioURL: "https://cdn/3.m4a", Published: 1741000000}}); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	a.openShow("x1")
	if !a.canLoadMore(show) {
		t.Fatal("a 小宇宙 show must offer older episodes")
	}
	a.loadMoreEpisodes(show)
	a.openShow("x1")
	if len(a.showItems) != 3 {
		t.Fatalf("the newest episode must not be listed twice: %d items", len(a.showItems))
	}
	updated := *a.currentShow()
	if !updated.Complete || updated.Mirror != srv.URL+"/mirror.xml" || a.canLoadMore(updated) {
		t.Fatalf("show = %+v", updated)
	}
	if a.err != "" {
		t.Fatalf("err = %q", a.err)
	}
}
