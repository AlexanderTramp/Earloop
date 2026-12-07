package source

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// bbcServer stands in for the BBC: an episode page with a video that has no
// programme page, its playlist, and the media selector.
func bbcServer(t *testing.T) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/learningenglish/english/features/6-minute-english_2026/ep-1", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<img src="x.jpg" id="1_p0clip" data-type="video" data-pid="p0clip" data-title="T"/><img data-type="image" data-pid="p0other"/>`)
	})
	mux.HandleFunc("/programmes/p0clip/playlist.json", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"defaultAvailableVersion":{"pid":"p0version","smpConfig":{"title":"Is ignoring someone ever OK?"}}}`)
	})
	mux.HandleFunc("/select/p0version/format/json", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"media":[
			{"kind":"video","connection":[{"href":"%[1]s/plain.m3u8","transferFormat":"hls"},{"href":"%[1]s/video.m3u8","transferFormat":"hls"},{"href":"%[1]s/video.mpd","transferFormat":"dash"}]},
			{"kind":"captions","connection":[{"href":"%[1]s/captions.xml","transferFormat":"plain"}]}]}`, srv.URL)
	})
	mux.HandleFunc("/captions.xml", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `<tt><p begin="0s" end="1s">Hi</p></tt>`) })
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestBBCVideoWithoutProgrammePageIsFetchedByItsStream(t *testing.T) {
	srv := bbcServer(t)
	oldSite, oldSelector := bbcSite, bbcMediaSelector
	bbcSite, bbcMediaSelector = srv.URL, srv.URL+"/select/"
	t.Cleanup(func() { bbcSite, bbcMediaSelector = oldSite, oldSelector })

	dir := t.TempDir()
	ytdlp := filepath.Join(t.TempDir(), "yt-dlp")
	// The page address fails as yt-dlp does when the programme page is gone;
	// the stream address is downloaded.
	script := `#!/bin/sh
for last; do :; done
case "$last" in
*/learningenglish/*) echo 'ERROR: [bbc.co.uk] p0clip: Unable to download webpage: HTTP Error 404: Not Found' >&2; exit 1;;
esac
printf '%s\n' "$last" > "` + filepath.Join(dir, "stream") + `"
printf video > "` + filepath.Join(dir, "bbc-6-minute-english-2026-ep-1.mp4") + `"
`
	if err := os.WriteFile(ytdlp, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	video := Video{Origin: bbcOrigin, ID: "bbc-6-minute-english-2026-ep-1", PageURL: srv.URL + "/learningenglish/english/features/6-minute-english_2026/ep-1"}
	res, err := FetchVideo(context.Background(), ytdlp, video, dir, YouTubeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	stream, _ := os.ReadFile(filepath.Join(dir, "stream"))
	if got := strings.TrimSpace(string(stream)); got != srv.URL+"/plain.m3u8" {
		t.Fatalf("yt-dlp was given %q, want the HLS stream", got)
	}
	if res.Title != "Is ignoring someone ever OK?" || filepath.Base(res.SubtitlePath) != "bbc-6-minute-english-2026-ep-1.en.ttml" {
		t.Fatalf("result = %+v", res)
	}
}

func TestBBCVideoThatIsNotOnThePageIsReported(t *testing.T) {
	srv := bbcServer(t)
	oldSite := bbcSite
	bbcSite = srv.URL
	t.Cleanup(func() { bbcSite = oldSite })
	ytdlp := filepath.Join(t.TempDir(), "yt-dlp")
	if err := os.WriteFile(ytdlp, []byte("#!/bin/sh\necho 'ERROR: HTTP Error 404: Not Found' >&2\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	video := Video{Origin: bbcOrigin, ID: "x", PageURL: srv.URL + "/missing"}
	if _, err := FetchVideo(context.Background(), ytdlp, video, t.TempDir(), YouTubeOptions{}); err == nil || !strings.Contains(err.Error(), "BBC 没有公开这个视频") {
		t.Fatalf("err = %v", err)
	}
}
