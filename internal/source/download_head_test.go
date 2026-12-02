package source

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func rangedServer(t *testing.T, body []byte, honourRange bool) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		if !honourRange {
			r.Header.Del("Range")
			w.Header().Set("Content-Length", "")
			w.Write(body)
			return
		}
		http.ServeContent(w, r, "ep.mp3", time.Time{}, bytes.NewReader(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// The start of a file comes first, and the rest is joined to it afterwards
// into the file a plain download would have left.
func TestDownloadHeadThenFinishMakesTheWholeFile(t *testing.T) {
	body := bytes.Repeat([]byte("0123456789"), 1000)
	srv := rangedServer(t, body, true)
	dir := t.TempDir()
	url := srv.URL + "/ep.mp3"
	p, err := DownloadHead(context.Background(), srv.Client(), url, dir, 2500, nil)
	if err != nil || p.Complete || p.Size != 2500 || p.Total != int64(len(body)) || !IsHead(p.Path) {
		t.Fatalf("head: %+v, %v", p, err)
	}
	if got, _ := os.ReadFile(p.Path); !bytes.Equal(got, body[:2500]) {
		t.Fatal("the head is the first bytes of the file")
	}
	var last int64
	path, err := p.Finish(context.Background(), srv.Client(), func(done, total int64) { last = done })
	if err != nil || IsHead(path) || filepath.Base(path) != filepath.Base(p.Final) {
		t.Fatalf("finish: %q, %v", path, err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, body) || last != int64(len(body)) {
		t.Fatalf("the finished file differs from the original (progress %d)", last)
	}
	again, err := Download(context.Background(), srv.Client(), url, dir, nil)
	if err != nil || again != path {
		t.Fatalf("a later download reuses the finished file: %q, %v", again, err)
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, "*.part")); len(matches) != 0 {
		t.Fatalf("part files left: %v", matches)
	}
}

func TestDownloadHeadWithoutRangeSupportDownloadsEverything(t *testing.T) {
	body := bytes.Repeat([]byte("ab"), 3000)
	srv := rangedServer(t, body, false)
	p, err := DownloadHead(context.Background(), srv.Client(), srv.URL+"/ep.mp3", t.TempDir(), 1000, nil)
	if err != nil || !p.Complete || IsHead(p.Path) {
		t.Fatalf("%+v, %v", p, err)
	}
	if got, _ := os.ReadFile(p.Path); !bytes.Equal(got, body) {
		t.Fatal("the file must be whole")
	}
}

func TestDownloadHeadOfAShortFileIsComplete(t *testing.T) {
	body := []byte("short")
	srv := rangedServer(t, body, true)
	p, err := DownloadHead(context.Background(), srv.Client(), srv.URL+"/ep.mp3", t.TempDir(), 1000, nil)
	if err != nil || !p.Complete {
		t.Fatalf("%+v, %v", p, err)
	}
	if path, err := p.Finish(context.Background(), srv.Client(), nil); err != nil || path != p.Path {
		t.Fatalf("a complete download has nothing to finish: %q, %v", path, err)
	}
}
