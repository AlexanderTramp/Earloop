package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"earloop/internal/library"
	"earloop/internal/study"
)

// deletionApp has two episodes: "mine" was downloaded by the app, "own" was
// imported from the user's own folder.
func deletionApp(t *testing.T) (a *app, downloaded, own string) {
	t.Helper()
	a = newImportTestApp(t, podcastServer(t))
	media := filepath.Join(a.dataDir, "media")
	os.MkdirAll(media, 0700)
	downloaded = filepath.Join(media, "mine.mp4")
	own = filepath.Join(t.TempDir(), "own.mp3")
	for _, f := range []string{downloaded, filepath.Join(media, "mine.info.json"), filepath.Join(media, "mine.en.vtt"), own} {
		if err := os.WriteFile(f, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, ep := range []study.Episode{
		{ID: "mine", Title: "Downloaded talk", MediaPath: downloaded, TranscriptVersion: "v", Segments: []study.Segment{{ID: "a", Start: 0, End: 1, Text: "Hello."}}},
		{ID: "own", Title: "My own file", MediaPath: own, TranscriptVersion: "v", Segments: []study.Segment{{ID: "b", Start: 0, End: 1, Text: "Bye."}}},
	} {
		if err := a.store.SaveEpisode(ep); err != nil {
			t.Fatal(err)
		}
	}
	items, err := a.store.List()
	if err != nil {
		t.Fatal(err)
	}
	a.items, a.page = items, pageHome
	return a, downloaded, own
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func TestPlaylistDeletesAnEpisodeAfterConfirmation(t *testing.T) {
	a, downloaded, own := deletionApp(t)
	tt := newTester(a, 1340, 900)
	if err := tt.Click("播放列表"); err != nil {
		t.Fatal(err)
	}
	tt = newTester(a, 1340, 900)
	if err := tt.Click("删除 Downloaded talk"); err != nil {
		t.Fatal(err)
	}
	if len(a.items) != 2 || !exists(downloaded) {
		t.Fatal("the first click only asks")
	}
	tt = newTester(a, 1340, 900)
	if !tt.HasText("确认删除") {
		t.Fatal("confirmation must be offered in place")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if a.confirmDelete != "" || len(a.items) != 2 {
		t.Fatal("cancel keeps everything")
	}

	for _, label := range []string{"删除 Downloaded talk", "确认删除"} {
		tt = newTester(a, 1340, 900)
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	newTester(a, 1340, 900) // the deletion happens when the frame ends
	if len(a.items) != 1 || a.items[0].Episode.ID != "own" {
		t.Fatalf("items = %d", len(a.items))
	}
	if exists(downloaded) || exists(filepath.Join(a.dataDir, "media", "mine.info.json")) || exists(filepath.Join(a.dataDir, "media", "mine.en.vtt")) {
		t.Fatal("the downloaded media and its sidecar files go with the episode")
	}
	if !exists(own) {
		t.Fatal("a file the user imported from their own folder is never deleted")
	}
	if saved, _ := a.store.List(); len(saved) != 1 {
		t.Fatalf("stored episodes: %d", len(saved))
	}
}

func TestDeletingTheEpisodeInStudyLeavesNothingSelectedAndKeepsOthersSelected(t *testing.T) {
	a, _, _ := deletionApp(t)
	a.selectEpisode(1) // "own" — items are listed newest first, check by ID
	current := a.item().Episode.ID
	other := "mine"
	if current == "mine" {
		other = "own"
	}
	a.deleteMaterial(other)
	if a.item() == nil || a.item().Episode.ID != current {
		t.Fatalf("deleting another episode must not change the one being studied: %+v", a.item())
	}
	a.deleteMaterial(current)
	if a.item() != nil || a.player != nil {
		t.Fatal("deleting the episode being studied clears the selection")
	}
	if len(a.items) != 0 {
		t.Fatalf("items = %d", len(a.items))
	}
	if a.notice == "" {
		t.Fatal("tell the user")
	}
}

func TestLibraryRowsOfferDelete(t *testing.T) {
	a, _, _ := deletionApp(t)
	a.page = pageLibrary
	tt := newTester(a, 1340, 900)
	if err := tt.Click("更多 My own file"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	newTester(a, 1340, 900)
	if len(a.items) != 1 || a.items[0].Episode.ID != "mine" {
		t.Fatalf("items = %+v", a.items)
	}
}

func TestPlayerBarShowsThePictureAndTheProgress(t *testing.T) {
	a, _, _ := deletionApp(t)
	var asked []string
	a.thumbs.fetch = func(url string) ([]byte, error) {
		asked = append(asked, url)
		return solidPNG(t, 60), nil
	}
	show := library.Show{ID: "show", Title: "Talks", Cover: "https://x/cover.jpg", FeedURL: "https://x/feed"}
	if _, err := a.store.SaveShow(show, []library.ShowItem{{GUID: "g", Title: "Downloaded talk", AudioURL: "https://x/a.mp3", Thumb: "https://x/talk.jpg"}}); err != nil {
		t.Fatal(err)
	}
	if err := a.store.MarkImported("show", "g", "mine"); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	for i := range a.items {
		if a.items[i].Episode.ID == "mine" {
			a.items[i].Session.SegmentID = a.items[i].Episode.Segments[0].ID
		}
	}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	// The sidebar asks for the show's cover; the bar for the episode's own.
	if !slices.Contains(asked, "https://x/talk.jpg") || len(asked) != 2 {
		t.Fatalf("pictures asked for: %v", asked)
	}
	if !tt.HasText("·   已学 100%") || !tt.HasText("Talks") || !tt.HasText("00:00 / 00:01") {
		t.Fatal("the bar must say how far the episode has been studied and where it stopped")
	}
}

func TestSidebarHasNoSeparateCurrentStudyEntry(t *testing.T) {
	a, _, _ := deletionApp(t)
	a.selectEpisode(0)
	if newTester(a, 1340, 900).HasText("当前学习") {
		t.Fatal("continuing is done from the home page")
	}
}

func TestPlaylistOpensFromTheBarAndPicksAnEpisode(t *testing.T) {
	a, _, _ := deletionApp(t)
	tt := newTester(a, 1340, 900)
	if tt.HasText("播放列表") && tt.HasText("2 个项目") {
		t.Fatal("the playlist is not shown until its button is pressed")
	}
	if err := tt.Click("播放列表"); err != nil {
		t.Fatal(err)
	}
	tt = newTester(a, 1340, 900)
	if !tt.HasText("2 个项目") {
		t.Fatal("pressing the button opens the playlist")
	}
	if err := tt.Click("学习 My own file"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageStudy || a.item() == nil || a.item().Episode.ID != "own" || a.playlistOpen {
		t.Fatalf("page %d, item %+v, open %v", a.page, a.item(), a.playlistOpen)
	}
	if newTester(a, 1340, 900).HasText("播放这一集") {
		t.Fatal("the study page has its own controls, not the bar")
	}
}

func TestPlayerBarIsAbsentWithoutAnyStudy(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	a.page = pageHome
	if newTester(a, 1340, 900).HasText("播放这一集") {
		t.Fatal("nothing has been studied yet")
	}
}

func TestBarPlaysInPlaceAndItsPreviewOpensTheStudyPage(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	media := filepath.Join(t.TempDir(), "talk.wav")
	if err := os.WriteFile(media, testWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	ep := study.Episode{ID: "talk", Title: "A talk", MediaPath: media, TranscriptVersion: "v", Segments: []study.Segment{{ID: "a", Start: 0, End: 1, Text: "Hello."}}}
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	items, err := a.store.List()
	if err != nil {
		t.Fatal(err)
	}
	a.items, a.page = items, pageHome

	tt := newTester(a, 1340, 900)
	if err = tt.Click("播放这一集"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageHome || a.player == nil || a.item() == nil || a.item().Episode.ID != "talk" {
		t.Fatalf("playing from the bar must open the episode and stay: page %d, player %v", a.page, a.player)
	}
	tt = newTester(a, 1340, 900)
	if err = tt.Click("继续学习 A talk"); err != nil || a.page != pageStudy {
		t.Fatalf("clicking the preview opens the study page: %v, page %d", err, a.page)
	}
	if a.player == nil {
		t.Fatal("the open episode keeps its player when the page changes")
	}
}

// A video becomes ready only once a frame builds its picture, so the bar
// must build the preview while the video loads: otherwise "play" waits for
// a picture that nothing asks for, and the load times out with "媒体未能加载".
func TestBarBuildsTheVideoWhileItLoads(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is needed to make a test video")
	}
	a := newImportTestApp(t, podcastServer(t))
	media := filepath.Join(t.TempDir(), "clip.mp4")
	out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "testsrc=size=160x90:rate=10:duration=2", "-pix_fmt", "yuv420p", "-c:v", "libx264", media).CombinedOutput()
	if err != nil {
		t.Skipf("cannot make a test video: %v %s", err, out)
	}
	ep := study.Episode{ID: "clip", Title: "A clip", MediaPath: media, TranscriptVersion: "v", Segments: []study.Segment{{ID: "a", Start: 0, End: 1, Text: "Hello."}}}
	if err = a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	if a.items, err = a.store.List(); err != nil {
		t.Fatal(err)
	}
	a.page = pageHome

	tt := newTester(a, 1340, 900)
	if tt.HasText("播放预览") {
		t.Fatal("nothing is loaded yet")
	}
	if err = tt.Click("播放这一集"); err != nil {
		t.Fatal(err)
	}
	if a.player == nil || a.player.Video() == nil {
		t.Fatal("the video was not opened")
	}
	// Whether the engine is ready yet or not, the preview is in the frame.
	if _, ok := tt.Find("播放预览"); !ok {
		t.Fatal("the loading video is not built, so it can never become ready")
	}
}
