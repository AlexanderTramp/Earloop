package desktop

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
)

// A podcast without a transcript starts from the beginning of its audio: the
// first minutes are recognised from it, and the rest of the download then
// replaces it and recognition goes on from the whole file.
func TestPodcastBeginsFromTheStartOfItsAudio(t *testing.T) {
	body := bytes.Repeat([]byte("x"), 300000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		http.ServeContent(w, r, "big.mp3", time.Time{}, bytes.NewReader(body))
	}))
	t.Cleanup(srv.Close)
	a := newImportTestApp(t, srv)
	installFakeTools(t, a)
	t.Setenv("LISTING", "  Duration: 00:10:00.00, start: 0.000000, bitrate: 128 kb/s")
	t.Setenv("PIECES", "1")
	old := startBytes
	startBytes = 100000
	t.Cleanup(func() { startBytes = old })

	show := library.Show{Title: "Everyday English", FeedURL: srv.URL + "/feed"}
	item := library.ShowItem{Title: "Long talk", AudioURL: srv.URL + "/big.mp3", Duration: 1800}
	ep, rest, err := a.fetchPodcastEpisode(t.Context(), func(string) {}, show, item)
	if err != nil || rest == nil || !source.IsHead(ep.MediaPath) {
		t.Fatalf("the episode begins from the start of the file: %q, %+v, %v", ep.MediaPath, rest, err)
	}
	if ep.Pending == nil || ep.Pending.Total != 1800 || rest.Total != int64(len(body)) {
		t.Fatalf("the whole length is the feed's, not the start's: %+v", ep.Pending)
	}
	if err = a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	if a.items, err = a.store.List(); err != nil {
		t.Fatal(err)
	}
	a.current = -1

	a.prefs = a.jobPrefs
	a.queueRest(ep.ID, ep.SourceURL, rest)
	got, _ := a.itemByID(ep.ID)
	if source.IsHead(got.Episode.MediaPath) || got.Episode.MediaSize != int64(len(body)) {
		t.Fatalf("the whole file replaces the start: %q (%d bytes)", got.Episode.MediaPath, got.Episode.MediaSize)
	}
	if got.Episode.Pending != nil {
		t.Fatalf("recognition goes on from the whole file: %+v", got.Episode.Pending)
	}
	a.dropStartFiles()
	if _, err := os.Stat(rest.Path); err == nil {
		t.Fatal("the start is left behind")
	}
}

func TestStartIsNotUsedWhenItHoldsTooLittleSpeech(t *testing.T) {
	body := bytes.Repeat([]byte("x"), 300000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		http.ServeContent(w, r, "big.mp3", time.Time{}, bytes.NewReader(body))
	}))
	t.Cleanup(srv.Close)
	a := newImportTestApp(t, srv)
	installFakeTools(t, a)
	t.Setenv("LISTING", "  Duration: 00:01:00.00, start: 0.000000, bitrate: 128 kb/s")
	old := startBytes
	startBytes = 100000
	t.Cleanup(func() { startBytes = old })
	path, rest, err := a.downloadStart(t.Context(), func(string) {}, library.ShowItem{Title: "Short start", AudioURL: srv.URL + "/big.mp3"})
	if err != nil || rest != nil || source.IsHead(path) {
		t.Fatalf("a start of a minute is not enough to recognise from: %q, %+v, %v", path, rest, err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() != int64(len(body)) {
		t.Fatalf("the whole file is downloaded instead: %v", err)
	}
}

// Recognition never runs on the start alone, as it would take the end of the
// start for the end of the episode. Asked to, as after the app was closed in
// the middle of the download, it fetches the whole file first.
func TestRecognitionOfAStartFetchesTheWholeFileFirst(t *testing.T) {
	body := bytes.Repeat([]byte("x"), 300000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		http.ServeContent(w, r, "big.mp3", time.Time{}, bytes.NewReader(body))
	}))
	t.Cleanup(srv.Close)
	a := newImportTestApp(t, srv)
	installFakeTools(t, a)
	t.Setenv("LISTING", "  Duration: 00:10:00.00, start: 0.000000, bitrate: 128 kb/s")
	t.Setenv("PIECES", "1")
	old := startBytes
	startBytes = 100000
	t.Cleanup(func() { startBytes = old })
	a.prefs = a.jobPrefs

	item := library.ShowItem{Title: "Long talk", AudioURL: srv.URL + "/big.mp3", Duration: 1800}
	ep, rest, err := a.fetchPodcastEpisode(t.Context(), func(string) {}, library.Show{Title: "S"}, item)
	if err != nil || rest == nil {
		t.Fatalf("%+v, %v", rest, err)
	}
	if err = a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	if a.items, err = a.store.List(); err != nil {
		t.Fatal(err)
	}
	a.current = -1
	a.queueRecognition(ep.ID)
	got, _ := a.itemByID(ep.ID)
	if source.IsHead(got.Episode.MediaPath) || got.Episode.Pending != nil {
		t.Fatalf("the whole file comes first, then recognition: %q %+v", got.Episode.MediaPath, got.Episode.Pending)
	}
}
