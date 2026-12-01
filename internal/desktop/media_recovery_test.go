package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"earloop/internal/library"
	"earloop/internal/study"
)

// lostEpisodeApp opens an episode whose media file is gone.
func lostEpisodeApp(t *testing.T, sourceURL string) (*app, string) {
	t.Helper()
	a := newImportTestApp(t, podcastServer(t))
	path := filepath.Join(a.dataDir, "media", "gone.wav")
	ep := study.Episode{ID: "lost", Title: "Fill Me In", MediaPath: path, SourceURL: sourceURL, TranscriptVersion: "v1",
		Segments: []study.Segment{{ID: "a", Text: "Could you fill me in?", Start: 0, End: 1}, {ID: "b", Text: "Sure.", Start: 1, End: 2}}}
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a.items = []library.Item{{Episode: ep, Session: study.Session{Mode: study.Watch, SegmentID: "b", Position: 1, Rate: 1}}}
	a.page = pageStudy
	a.selectEpisode(0)
	return a, path
}

func TestMissingMediaOffersToDownloadAgain(t *testing.T) {
	srv := podcastServer(t)
	a, path := lostEpisodeApp(t, srv.URL+"/ep1.wav")
	a.resolver.HTTP = srv.Client()
	tt := newTester(a, 1340, 900)
	if !tt.HasText("找不到这一集的媒体文件") || a.err != "" {
		t.Fatalf("the study page says what is wrong, without an error toast: %q", a.err)
	}
	if err := tt.Click("重新下载"); err != nil {
		t.Fatal(err)
	}
	if a.err != "" {
		t.Fatal(a.err)
	}
	ep := a.item().Episode
	if ep.ID != "lost" || ep.MediaPath == path {
		t.Fatalf("the same episode now points at the new file: %+v", ep)
	}
	if _, err := os.Stat(ep.MediaPath); err != nil {
		t.Fatal(err)
	}
	if a.media != mediaUsable || tt.HasText("找不到这一集的媒体文件") {
		t.Fatal("the video comes back")
	}
	if got := a.item().Session; got.SegmentID != "b" || got.Position != 1 {
		t.Fatalf("progress survives: %+v", got)
	}
	saved, _ := a.store.List()
	if saved[0].Episode.MediaPath != ep.MediaPath {
		t.Fatal("the new place is stored")
	}
}

func TestMissingMediaWithoutALinkOnlyAsksForTheFile(t *testing.T) {
	a, _ := lostEpisodeApp(t, "")
	tt := newTester(a, 1340, 900)
	if !tt.HasText("选择文件…") || tt.HasText("重新下载") {
		t.Fatal("a local file can only be found again by the user")
	}
}

func TestReplacedMediaCanBeKept(t *testing.T) {
	a, path := lostEpisodeApp(t, "")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, testWAV(), 0o600); err != nil {
		t.Fatal(err)
	}
	a.items[0].Episode.MediaSize, a.items[0].Episode.MediaModified = 1, 1
	a.selectEpisode(0)
	tt := newTester(a, 1340, 900)
	if a.media != mediaReplaced || !tt.HasText("媒体文件已被替换") {
		t.Fatalf("state %v", a.media)
	}
	if err := tt.Click("继续使用这个文件"); err != nil {
		t.Fatal(err)
	}
	if a.media != mediaUsable || a.item().Episode.MediaSize != int64(len(testWAV())) {
		t.Fatalf("the file is accepted: %v %+v", a.media, a.item().Episode)
	}
}
