package source

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const sampleFeed = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd" xmlns:podcast="https://podcastindex.org/namespace/1.0" xmlns:atom="http://www.w3.org/2005/Atom">
<channel>
  <title>Everyday English</title>
  <link>https://example.com</link>
  <atom:link href="https://example.com/feed.xml" rel="self"/>
  <itunes:author>Example Author</itunes:author>
  <itunes:image href="https://example.com/cover.jpg"/>
  <item>
    <title>Fill Me In</title>
    <guid>ep-2</guid>
    <pubDate>Mon, 02 Nov 2026 08:00:00 +0000</pubDate>
    <description><![CDATA[<p>Learn <b>this</b> phrase.</p>]]></description>
    <enclosure url="https://cdn.example.com/ep2.mp3" type="audio/mpeg" length="10"/>
    <podcast:transcript url="https://example.com/ep2.json" type="application/json"/>
    <podcast:transcript url="https://example.com/ep2.srt" type="application/x-subrip"/>
  </item>
  <item>
    <title>No audio</title>
    <guid>ep-1</guid>
  </item>
  <item>
    <title>Old episode</title>
    <enclosure url="https://cdn.example.com/ep0.m4a" type="audio/x-m4a"/>
  </item>
</channel></rss>`

func TestParseFeed(t *testing.T) {
	feed, err := ParseFeed(strings.NewReader(sampleFeed))
	if err != nil {
		t.Fatal(err)
	}
	if feed.Title != "Everyday English" || feed.Author != "Example Author" || feed.Cover != "https://example.com/cover.jpg" {
		t.Fatalf("bad show: %+v", feed)
	}
	if len(feed.Items) != 2 {
		t.Fatalf("items without audio must be skipped: %+v", feed.Items)
	}
	first := feed.Items[0]
	if first.GUID != "ep-2" || first.AudioURL != "https://cdn.example.com/ep2.mp3" || first.TranscriptURL != "https://example.com/ep2.srt" {
		t.Fatalf("bad item: %+v", first)
	}
	if first.Description != "Learn this phrase." || first.Published.Year() != 2026 {
		t.Fatalf("bad metadata: %+v", first)
	}
	if feed.Items[1].GUID != "https://cdn.example.com/ep0.m4a" {
		t.Fatalf("missing guid must fall back to the audio URL: %+v", feed.Items[1])
	}
	if _, err = ParseFeed(strings.NewReader("<html><body>hi</body></html>")); err == nil {
		t.Fatal("HTML is not a feed")
	}
}

func TestParseOPML(t *testing.T) {
	subs, err := ParseOPML(strings.NewReader(`<opml version="2.0"><body>
<outline text="Learning"><outline type="rss" text="A" xmlUrl="https://a.example/feed"/><outline type="rss" title="B" text="b" xmlUrl="https://b.example/feed"/></outline>
<outline type="rss" text="A again" xmlUrl="https://A.example/feed"/></body></opml>`))
	if err != nil {
		t.Fatal(err)
	}
	want := []Subscription{{"A", "https://a.example/feed"}, {"B", "https://b.example/feed"}}
	if !reflect.DeepEqual(subs, want) {
		t.Fatalf("got %+v", subs)
	}
	if _, err = ParseOPML(strings.NewReader(`<opml><body></body></opml>`)); err == nil {
		t.Fatal("empty OPML must fail")
	}
}

func TestYouTubeID(t *testing.T) {
	for raw, want := range map[string]string{
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=x": "dQw4w9WgXcQ",
		"https://youtu.be/dQw4w9WgXcQ?t=3":                   "dQw4w9WgXcQ",
		"https://www.youtube.com/shorts/dQw4w9WgXcQ":         "dQw4w9WgXcQ",
		"https://www.youtube.com/playlist?list=PL1":          "",
		"https://www.youtube.com/@channel":                   "",
	} {
		u, _ := url.Parse(raw)
		if got := YouTubeID(u); got != want {
			t.Errorf("%s: got %q want %q", raw, got, want)
		}
	}
}

func TestResolve(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/feed", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(sampleFeed)) })
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<html></html>")) })
	mux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Write([]byte("x"))
	})
	var srv *httptest.Server
	mux.HandleFunc("/lookup", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("id") != "12345" {
			t.Errorf("bad lookup: %s", r.URL)
		}
		w.Write([]byte(`{"results":[{"feedUrl":"` + srv.URL + `/feed"}]}`))
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()
	r := Resolver{HTTP: srv.Client(), AppleLookup: srv.URL + "/lookup"}
	ctx := context.Background()

	got, err := r.Resolve(ctx, srv.URL+"/feed")
	if err != nil || got.Kind != KindFeed || got.Feed.Title != "Everyday English" {
		t.Fatalf("feed: %+v %v", got, err)
	}
	if got, err = r.Resolve(ctx, srv.URL+"/stream"); err != nil || got.Kind != KindAudio {
		t.Fatalf("audio by content type: %+v %v", got, err)
	}
	if got, err = r.Resolve(ctx, "https://cdn.example.com/a.mp3"); err != nil || got.Kind != KindAudio {
		t.Fatalf("audio by extension: %+v %v", got, err)
	}
	if got, err = r.Resolve(ctx, "youtu.be/dQw4w9WgXcQ"); err != nil || got.Kind != KindYouTube || got.VideoID != "dQw4w9WgXcQ" {
		t.Fatalf("youtube without scheme: %+v %v", got, err)
	}
	if _, err = r.Resolve(ctx, srv.URL+"/page"); err == nil {
		t.Fatal("a web page is not importable")
	}
	if _, err = r.Resolve(ctx, "not a link"); err == nil {
		t.Fatal("plain text must be rejected")
	}
	apple, _ := url.Parse("https://podcasts.apple.com/us/podcast/x/id12345")
	if got, err = r.resolveApple(ctx, apple); err != nil || got.Kind != KindFeed || len(got.Feed.Items) != 2 {
		t.Fatalf("apple: %+v %v", got, err)
	}
}

func TestDownloadReusesFinishedFile(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Write([]byte("audio-bytes"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	var last int64
	path, err := Download(context.Background(), srv.Client(), srv.URL+"/ep/one?token=1", dir, func(done, total int64) { last = done })
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(path) != ".mp3" || last != int64(len("audio-bytes")) {
		t.Fatalf("path %s progress %d", path, last)
	}
	if data, _ := os.ReadFile(path); string(data) != "audio-bytes" {
		t.Fatal("wrong content")
	}
	again, err := Download(context.Background(), srv.Client(), srv.URL+"/ep/one?token=1", dir, nil)
	if err != nil || again != path || hits != 1 {
		t.Fatalf("download was not reused: %s %v hits=%d", again, err, hits)
	}
	if parts, _ := filepath.Glob(filepath.Join(dir, "*.part")); len(parts) != 0 {
		t.Fatalf("partial files left behind: %v", parts)
	}
}

func TestDownloadCancelLeavesNoFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Write([]byte("partial"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	_, err := Download(ctx, srv.Client(), srv.URL+"/a.mp3", dir, func(done, total int64) { cancel() })
	if err == nil {
		t.Fatal("cancelled download must fail")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 0 {
		t.Fatalf("cancelled download left files: %v", left)
	}
}

func TestPairFiles(t *testing.T) {
	got := PairFiles([]string{"/m/a.mp3", "/m/b.mp4", "/m/c.m4a", "/m/a.srt", "/m/b.en.vtt", "/m/b.zh.srt", "/m/z.srt", "/m/list.opml", "/m/notes.txt"})
	want := []Pair{{"/m/a.mp3", "/m/a.srt"}, {"/m/b.mp4", "/m/b.en.vtt"}}
	if !reflect.DeepEqual(got.Pairs, want) {
		t.Fatalf("pairs %+v", got.Pairs)
	}
	if !reflect.DeepEqual(got.Unpaired, []string{"/m/c.m4a"}) || !reflect.DeepEqual(got.Orphans, []string{"/m/b.zh.srt", "/m/z.srt"}) {
		t.Fatalf("unpaired %v orphans %v", got.Unpaired, got.Orphans)
	}
	if !reflect.DeepEqual(got.OPML, []string{"/m/list.opml"}) || !reflect.DeepEqual(got.Ignored, []string{"/m/notes.txt"}) {
		t.Fatalf("opml %v ignored %v", got.OPML, got.Ignored)
	}
	single := PairFiles([]string{"/x/lesson.mp3", "/y/other-name.srt"})
	if len(single.Pairs) != 1 || len(single.Unpaired) != 0 {
		t.Fatalf("one media and one subtitle pair regardless of name: %+v", single)
	}
}

func TestFetchYouTubeWithFakeBinary(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(t.TempDir(), "yt-dlp")
	body := `#!/bin/sh
for last; do :; done
id="${last##*v=}"
out="$(dirname "$0")"
for a in "$@"; do case "$a" in */*.%\(ext\)s) out="$(dirname "$a")";; esac; done
printf audio > "$out/$id.m4a"
printf '1\n00:00:00,000 --> 00:00:01,000\nHi\n' > "$out/$id.en.vtt"
printf '{"title":"Fake Title"}' > "$out/$id.info.json"
`
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	res, err := FetchVideo(context.Background(), script, YouTubeVideo("dQw4w9WgXcQ"), dir, YouTubeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Title != "Fake Title" || filepath.Base(res.MediaPath) != "dQw4w9WgXcQ.m4a" || filepath.Base(res.SubtitlePath) != "dQw4w9WgXcQ.en.vtt" {
		t.Fatalf("bad result: %+v", res)
	}
	failing := filepath.Join(t.TempDir(), "yt-dlp")
	os.WriteFile(failing, []byte("#!/bin/sh\necho 'ERROR: Video unavailable' >&2\nexit 1\n"), 0700)
	if _, err = FetchVideo(context.Background(), failing, YouTubeVideo("dQw4w9WgXcQ"), dir, YouTubeOptions{}); err == nil || !strings.Contains(err.Error(), "Video unavailable") {
		t.Fatalf("yt-dlp failure must be reported: %v", err)
	}
}

func TestFetchYouTubePassesBrowserCookiesAndExplainsBotCheck(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args")
	script := filepath.Join(t.TempDir(), "yt-dlp")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argsFile + "\necho \"ERROR: [youtube] x: Sign in to confirm you're not a bot\" >&2\nexit 1\n"
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	_, err := FetchVideo(context.Background(), script, YouTubeVideo("dQw4w9WgXcQ"), dir, YouTubeOptions{Login: YouTubeLogin{Browser: "chrome"}})
	if err == nil || !strings.Contains(err.Error(), "验证身份") {
		t.Fatalf("bot check must explain what to do: %v", err)
	}
	args, _ := os.ReadFile(argsFile)
	if !strings.Contains(string(args), "--cookies-from-browser\nchrome\n") {
		t.Fatalf("browser cookies were not requested:\n%s", args)
	}
	if _, err = FetchVideo(context.Background(), script, YouTubeVideo("dQw4w9WgXcQ"), dir, YouTubeOptions{}); err == nil {
		t.Fatal("expected failure")
	}
	if args, _ = os.ReadFile(argsFile); strings.Contains(string(args), "cookies") {
		t.Fatalf("cookies must be opt-in:\n%s", args)
	}
}

// TestFetchYouTubeHandsYtDlpTheScriptEngine guards the fix for "Requested
// format is not available": YouTube lists no formats until yt-dlp solves a
// script, and an app started from the Finder has no bun on its PATH, so the
// path of the app's own is passed explicitly, for a video that needs it.
func TestFetchYouTubeHandsYtDlpTheScriptEngine(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args")
	script := filepath.Join(t.TempDir(), "yt-dlp")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argsFile + "\nexit 1\n"
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	for _, runtime := range []string{"/app/tools/bun", ""} {
		_, _ = FetchVideo(context.Background(), script, YouTubeVideo("dQw4w9WgXcQ"), dir, YouTubeOptions{JSRuntime: runtime})
		args, _ := os.ReadFile(argsFile)
		if got := strings.Contains(string(args), "--js-runtimes\nbun:/app/tools/bun\n"); got != (runtime != "") {
			t.Fatalf("runtime %q: --js-runtimes passed=%v\n%s", runtime, got, args)
		}
	}
}

func TestYouTubeVideoID(t *testing.T) {
	for raw, want := range map[string]string{
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ": "dQw4w9WgXcQ",
		"https://youtu.be/dQw4w9WgXcQ":                "dQw4w9WgXcQ",
		"https://example.com/watch?v=dQw4w9WgXcQ":     "",
		"https://cdn.example.com/a.mp3":               "",
	} {
		if got := YouTubeVideoID(raw); got != want {
			t.Errorf("%s: got %q, want %q", raw, got, want)
		}
	}
}

func TestFetchYouTubePrefersTheCookieFileAndFallsBackWhenTheBrowserIsUnreadable(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args")
	script := filepath.Join(t.TempDir(), "yt-dlp")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" >> " + argsFile + "\necho 'ERROR: Video unavailable' >&2\nexit 1\n"
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	FetchVideo(context.Background(), script, YouTubeVideo("dQw4w9WgXcQ"), dir, YouTubeOptions{Login: YouTubeLogin{CookieFile: "/tmp/jar.txt", Browser: "chrome"}})
	args, _ := os.ReadFile(argsFile)
	if !strings.Contains(string(args), "--cookies\n/tmp/jar.txt\n") || strings.Contains(string(args), "from-browser") {
		t.Fatalf("the app's own sign-in wins:\n%s", args)
	}

	os.Remove(argsFile)
	unreadable := filepath.Join(t.TempDir(), "yt-dlp")
	body = "#!/bin/sh\nprintf '%s\\n' \"$@\" >> " + argsFile + "\ncase \"$*\" in *from-browser*) echo 'ERROR: could not find chrome cookies database in \"/x\"' >&2; exit 1;; esac\nout=\"$(dirname \"$0\")\"\nfor a in \"$@\"; do case \"$a\" in */*.%\\(ext\\)s) out=\"$(dirname \"$a\")\";; esac; done\nprintf audio > \"$out/dQw4w9WgXcQ.m4a\"\n"
	if err := os.WriteFile(unreadable, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := FetchVideo(context.Background(), unreadable, YouTubeVideo("dQw4w9WgXcQ"), dir, YouTubeOptions{Login: YouTubeLogin{Browser: "chrome"}}); err != nil {
		t.Fatalf("an unreadable browser must not fail the download: %v", err)
	}
}

func TestFetchYouTubeKeepsTheVideoAndMergesOnlyWithFFmpeg(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args")
	script := filepath.Join(t.TempDir(), "yt-dlp")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argsFile + "\nfor last; do :; done\nid=\"${last##*v=}\"\nprintf video > \"" + dir + "/$id.mp4\"\nprintf audio > \"" + dir + "/$id.m4a\"\n"
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	res, err := FetchVideo(context.Background(), script, YouTubeVideo("dQw4w9WgXcQ"), dir, YouTubeOptions{FFmpeg: "/opt/ffmpeg"})
	if err != nil {
		t.Fatal(err)
	}
	args, _ := os.ReadFile(argsFile)
	if filepath.Ext(res.MediaPath) != ".mp4" {
		t.Fatalf("the video must win over the audio: %s", res.MediaPath)
	}
	for _, want := range []string{"--concurrent-fragments\n4\n", "--ffmpeg-location\n/opt/ffmpeg\n", "--merge-output-format\nmp4\n", "bv*[height<=720][vcodec^=avc1][ext=mp4]+ba[ext=m4a]/"} {
		if !strings.Contains(string(args), want) {
			t.Fatalf("missing %q in\n%s", want, args)
		}
	}
	if _, err = FetchVideo(context.Background(), script, YouTubeVideo("dQw4w9WgXcQ"), dir, YouTubeOptions{}); err != nil {
		t.Fatal(err)
	}
	args, _ = os.ReadFile(argsFile)
	if strings.Contains(string(args), "+ba") || strings.Contains(string(args), "ffmpeg") {
		t.Fatalf("without ffmpeg only a single file with sound can be asked for:\n%s", args)
	}
}

func TestFetchYouTubeReportsEachDownloadsProgress(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(t.TempDir(), "yt-dlp")
	body := `#!/bin/sh
echo '[download] Destination: x.f136.mp4'
echo '[download]   0.0% of 10.00MiB at 1.00MiB/s ETA 00:10'
echo '[download]  50.0% of 10.00MiB at 1.00MiB/s ETA 00:05'
echo '[download] 100.0% of 10.00MiB at 1.00MiB/s ETA 00:00'
echo '[download] Destination: x.f140.m4a'
echo '[download]  25.5% of 1.00MiB at 1.00MiB/s ETA 00:01'
echo '[Merger] Merging formats into "video.mp4"'
for last; do :; done
id="${last##*v=}"
printf video > "` + dir + `/$id.mp4"
`
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	var got []string
	opts := YouTubeOptions{Progress: func(text string) { got = append(got, text) }}
	if _, err := FetchVideo(context.Background(), script, YouTubeVideo("dQw4w9WgXcQ"), dir, opts); err != nil {
		t.Fatal(err)
	}
	want := "正在下载视频 0.0% · 1.00MiB/s · 剩余 00:10,正在下载视频 50.0% · 1.00MiB/s · 剩余 00:05,正在下载视频 100.0% · 1.00MiB/s · 剩余 00:00,正在下载音频 25.5% · 1.00MiB/s · 剩余 00:01,正在合并视频和音频…"
	if strings.Join(got, ",") != want {
		t.Fatalf("got %v", got)
	}
}

func TestFetchYouTubeCancelsWhileHelperKeepsOutputOpen(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "yt-dlp")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nsleep 4 &\necho '[Merger] Merging formats'\nwait\n"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := FetchVideo(ctx, script, YouTubeVideo("dQw4w9WgXcQ"), dir, YouTubeOptions{Progress: func(string) { cancel() }})
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("download returned %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancel waited for the helper to close its output")
	}
}

// TestFeedItemsWithOnlyAPageAreListedAndDownloaded: BBC Learning English lists
// each episode's page and no enclosure; the audio is found on the page.
func TestFeedItemsWithOnlyAPageAreListedAndDownloaded(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ep/1" {
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, `<a href="`+srv.URL+`/files/one_download.mp3?a=1&amp;b=2">Download Audio</a>`)
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		io.WriteString(w, "audio-bytes")
	}))
	defer srv.Close()
	feed, err := ParseFeed(strings.NewReader(`<rss version="2.0"><channel><title>Show</title>
<item><title>One</title><link>` + srv.URL + `/ep/1</link><guid>g1</guid></item>
<item><title>No link</title></item></channel></rss>`))
	if err != nil || len(feed.Items) != 1 || feed.Items[0].AudioURL != srv.URL+"/ep/1" {
		t.Fatalf("feed: %+v %v", feed, err)
	}
	path, err := Download(context.Background(), srv.Client(), feed.Items[0].AudioURL, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "audio-bytes" || filepath.Ext(path) != ".mp3" {
		t.Fatalf("downloaded %s %q", path, data)
	}
}

func TestDownloadOfAPageWithoutAudioSaysSo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, "<p>nothing here</p>")
	}))
	defer srv.Close()
	if _, err := Download(context.Background(), srv.Client(), srv.URL+"/p", t.TempDir(), nil); err == nil || !strings.Contains(err.Error(), "没有找到音频") {
		t.Fatalf("err = %v", err)
	}
}

func TestFeedItemsWithoutADateTakeItFromThePageAddress(t *testing.T) {
	feed, err := ParseFeed(strings.NewReader(`<rss version="2.0"><channel><title>Show</title><link>https://www.bbc.co.uk/learningenglish/english/features/real-easy-english</link>
<item><title>A</title><link>https://www.bbc.co.uk/learningenglish/english/features/real-easy-english/261120</link></item>
<item><title>The show's own page</title><link>https://www.bbc.co.uk/learningenglish/english/features/real-easy-english/</link></item>
<item><title>B</title><link>https://www.bbc.co.uk/learningenglish/english/features/the-english-we-speak_2026/ep-261123</link></item>
<item><title>C</title><link>https://example.com/post/999999</link></item>
<item><title>D</title><link>https://example.com/ep/1</link><pubDate>Tue, 03 Mar 2026 10:00:00 +0000</pubDate></item>
</channel></rss>`))
	if err != nil || len(feed.Items) != 4 {
		t.Fatalf("feed: %+v %v", feed, err)
	}
	want := []string{"2026-11-20", "2026-11-23", "", "2026-03-03"}
	for i, item := range feed.Items {
		got := ""
		if !item.Published.IsZero() {
			got = item.Published.Format("2006-01-02")
		}
		if got != want[i] {
			t.Errorf("item %s: date %q, want %q", item.Title, got, want[i])
		}
	}
}
