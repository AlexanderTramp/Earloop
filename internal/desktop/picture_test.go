package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
	"earloop/internal/study"
	"earloop/internal/tools"
)

// A YouTube episode begins as its sound, and its picture is fetched afterwards
// and takes the sound's place without changing the episode.
func TestYouTubeEpisodeBeginsAsSoundThenGainsItsPicture(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	installFakeTools(t, a)
	ytdlp, _ := a.toolbox().Find(tools.YtDlp)
	script := `#!/bin/sh
dir="` + a.dataDir + `/media"
case "$*" in
*picture.%\(ext\)s*) printf picture > "$dir/ZUk7GSNqLmQ.picture.mp4";;
*merge-output-format*) printf video > "$dir/ZUk7GSNqLmQ.mp4";;
*)
  printf sound > "$dir/ZUk7GSNqLmQ.m4a"
  printf '{"title":"Talk"}' > "$dir/ZUk7GSNqLmQ.info.json"
  printf '1\n00:00:00,000 --> 00:00:02,000\nHello there.\n' > "$dir/ZUk7GSNqLmQ.en.vtt";;
esac
`
	if err := os.WriteFile(ytdlp, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	ffmpeg, _ := a.toolbox().Find(tools.FFmpeg)
	if err := os.WriteFile(ffmpeg, []byte("#!/bin/sh\nfor last; do :; done\nprintf joined > \"$last\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	video := source.YouTubeVideo("ZUk7GSNqLmQ")
	ep, err := a.fetchVideo(t.Context(), func(string) {}, video, false)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(ep.MediaPath) != ".m4a" || pictureOwed(ep, video) == nil {
		t.Fatalf("the lesson begins with the sound: %s", ep.MediaPath)
	}
	if err = a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	if a.items, err = a.store.List(); err != nil {
		t.Fatal(err)
	}
	a.current = -1

	a.queuePicture(ep.ID, video)
	got, ok := a.itemByID(ep.ID)
	if !ok || filepath.Ext(got.Episode.MediaPath) != ".mp4" || got.Episode.ID != ep.ID || len(got.Episode.Segments) != len(ep.Segments) {
		t.Fatalf("the picture must replace the sound and keep the episode: %+v", got.Episode.MediaPath)
	}
	stored, _, _ := a.store.Episode(ep.ID)
	if filepath.Ext(stored.MediaPath) != ".mp4" || stored.MediaSize != int64(len("joined")) {
		t.Fatalf("the swap is stored with the new file's size: %+v", stored)
	}
	if len(a.pictures.cancels) != 0 || len(a.pictures.status) != 0 || len(a.pictures.ready) != 0 {
		t.Fatalf("nothing is left pending: %+v", a.pictures)
	}

	a.removeDownloadedMedia(got.Episode.MediaPath)
	for _, name := range []string{"ZUk7GSNqLmQ.mp4", "ZUk7GSNqLmQ.m4a", "ZUk7GSNqLmQ.info.json"} {
		if _, err := os.Stat(filepath.Join(a.dataDir, "media", name)); err == nil {
			t.Fatalf("%s is left after the episode is deleted", name)
		}
	}
}

// The episode being heard keeps its sound until playback stops.
func TestPictureWaitsForTheEpisodeBeingPlayed(t *testing.T) {
	a := docsApp(t)
	ep := a.items[0].Episode
	a.pictures.ready = map[string]fingerprint{ep.ID: {path: ep.MediaPath, size: 1}}
	a.current = a.indexOf(ep.ID)
	a.player = nil // nothing to carry on from: wait for the end of playback
	a.playWhenReady = true
	a.applyPictures()
	if len(a.pictures.ready) != 1 {
		t.Fatal("playing episode must not be switched under the listener")
	}
	a.playWhenReady = false
	a.applyPictures()
	if len(a.pictures.ready) != 0 {
		t.Fatal("once stopped, the picture is put in place")
	}
}

// Every line yt-dlp prints before the download is logged with the time since
// the line before, so the log shows which request the waiting was in.
func TestYtDlpStepsAreLoggedWithTheirDurations(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	installFakeTools(t, a)
	ytdlp, _ := a.toolbox().Find(tools.YtDlp)
	script := `#!/bin/sh
echo '[youtube] ZUk7GSNqLmQ: Downloading webpage'
sleep 0.05
echo '[youtube] Sleeping 0.75 seconds ...'
echo '[download]  50.0% of 1.00MiB at 1.00MiB/s ETA 00:01'
for a in "$@"; do case "$a" in */*.%\(ext\)s) out="$(dirname "$a")";; esac; done
printf sound > "$out/ZUk7GSNqLmQ.m4a"
`
	if err := os.WriteFile(ytdlp, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := a.downloadVideo(t.Context(), func(string) {}, source.YouTubeVideo("ZUk7GSNqLmQ")); err != nil {
		t.Fatal(err)
	}
	var steps []performanceLogEntry
	for _, entry := range performanceEntries(t, a.dataDir) {
		if entry.Event == "yt_dlp_step" {
			steps = append(steps, entry)
		}
	}
	if len(steps) != 2 || steps[0].Status != "[youtube] ZUk7GSNqLmQ: Downloading webpage" || steps[1].StepMS < 40 || steps[1].ElapsedMS < steps[1].StepMS {
		t.Fatalf("steps = %+v", steps)
	}
}

// While the video is still arriving, the stage shows the video's own picture
// with the download's progress, and the sound still plays and pauses from it;
// once the video is in place the poster goes, and until then it stays.
func TestStageShowsThePosterWhileTheVideoArrives(t *testing.T) {
	a := docsApp(t)
	a.thumbs.fetch = func(string) ([]byte, error) { return solidPNG(t, 90), nil }
	a.items[0].Episode.SourceURL = "https://www.youtube.com/watch?v=ZUk7GSNqLmQ"
	id := a.items[0].Episode.ID
	a.pictures = pictureState{cancels: map[string]context.CancelFunc{id: func() {}}, status: map[string]string{id: "正在下载视频 12.0%"}, ready: map[string]fingerprint{}}
	a.media = mediaUsable
	a.showStudy()
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		tt := newTester(a, size[0], size[1])
		for range 5 {
			tt.Frame()
			time.Sleep(20 * time.Millisecond)
		}
		if !tt.HasText("视频画面下载中 · 正在下载视频 12.0%") {
			t.Fatalf("%v: the poster has no progress: %v", size, tt.Texts())
		}
		if _, ok := tt.Find("点击播放"); !ok {
			t.Fatalf("%v: the sound must play from the poster", size)
		}
	}
	a.pictures = pictureState{}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if tt.HasText("视频画面下载中") {
		t.Fatal("the progress must go once nothing is pending")
	}
	if _, ok := tt.Find("重新获取视频画面"); !ok {
		t.Fatal("a video that is still owed offers to be fetched again")
	}
}

// An episode imported while another page is open shows as downloaded on its
// subscription's page when that page is shown again, without reopening it.
func TestDownloadedTagFollowsAnImportMadeElsewhere(t *testing.T) {
	a := docsApp(t)
	ep := a.items[0].Episode
	show := library.Show{ID: "s1", Title: "S", FeedURL: "https://e/feed"}
	item := library.ShowItem{GUID: "g1", Title: "Listed", AudioURL: "https://e/a.mp3", Published: time.Now().Unix()}
	if _, err := a.store.SaveShow(show, []library.ShowItem{item}); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	a.openShow("s1")
	if a.showItems[0].EpisodeID != "" {
		t.Fatal("not imported yet")
	}
	a.page = pageStudy
	a.applyOutcome(outcome{episodes: []importedEpisode{{episode: ep, showID: "s1", guid: "g1"}}, stay: true})
	if a.showItems[0].EpisodeID != ep.ID {
		t.Fatalf("the subscription's list is stale: %+v", a.showItems[0])
	}
}

// The video that arrives while the sound plays takes over at the same moment
// and keeps playing.
func TestPictureTakesOverAPlayingEpisodeWithoutStopping(t *testing.T) {
	a := docsApp(t)
	dir := t.TempDir()
	sound, video := filepath.Join(dir, "a.wav"), filepath.Join(dir, "b.wav")
	for _, path := range []string{sound, video} {
		if err := os.WriteFile(path, testWAV(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a.items[0].Episode.MediaPath = sound
	a.current = 0
	a.items[0].Session.Position = 0
	a.openMedia(a.item())
	old := a.player
	for range 100 {
		if a.player.Ready() {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !a.player.Ready() {
		t.Skip("no audio device ready in this environment")
	}
	a.player.Seek(300 * time.Millisecond)
	a.pendingSeek = nil // the tick would have applied the opening seek
	a.player.Play()
	if !a.player.Playing() {
		t.Skip("playback cannot start in this environment")
	}
	info, _ := os.Stat(video)
	id := a.items[0].Episode.ID
	a.pictures.ready = map[string]fingerprint{id: {path: video, size: info.Size(), modified: info.ModTime().UnixNano()}}
	a.applyPictures()
	defer a.player.Close()
	if a.player == old || a.item().Episode.MediaPath != video || len(a.pictures.ready) != 0 {
		t.Fatalf("the player must be reopened on the video: %s", a.item().Episode.MediaPath)
	}
	if a.pendingSeek == nil || *a.pendingSeek < .2 || !a.playWhenReady {
		t.Fatalf("playback must resume where it was: seek %v, resume %t", *a.pendingSeek, a.playWhenReady)
	}
}

// An episode of a publisher's video page that came as sound alone (its page
// could not be reached) shows the listing's picture, never the record, on both
// the playback page and the focus page, and offers to fetch the video again.
func TestUnreachedVideoShowsItsPosterAndRetries(t *testing.T) {
	const page = "https://www.bbc.co.uk/learningenglish/english/features/real-easy-english/261202"
	for _, mode := range []string{"playback", "focus"} {
		a := docsApp(t)
		a.thumbs.fetch = func(string) ([]byte, error) { return solidPNG(t, 90), nil }
		ep := &a.items[0].Episode
		ep.SourceURL = page
		a.imported = map[string]library.RecentItem{ep.ID: {Item: library.ShowItem{AudioURL: page, Thumb: "https://ichef.bbci.co.uk/images/ic/144xn/p0.jpg"}}}
		a.media = mediaUsable
		if mode == "playback" {
			a.showStudy()
		} else {
			a.enterFocus()
		}
		if a.vinylStage() || !a.focus.Video && mode == "focus" {
			t.Fatalf("%s: a video's episode must not fall back to the record", mode)
		}
		for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
			tt := newTester(a, size[0], size[1])
			for range 5 {
				tt.Frame()
				time.Sleep(20 * time.Millisecond)
			}
			if _, ok := tt.Find("重新获取视频画面"); !ok {
				t.Fatalf("%s %v: no way to fetch the video again: %v", mode, size, tt.Texts())
			}
		}
	}
}

// A page's video takes the sound's place only when it is as long, so the
// subtitles stay on the picture.
func TestPageVideoReplacesTheSoundOnlyWhenAsLong(t *testing.T) {
	const page = "https://www.bbc.co.uk/learningenglish/english/features/real-easy-english/261202"
	video, _ := source.VideoOf(page)
	for _, test := range []struct {
		name, seconds string
		ok            bool
	}{{"same length", "10.50", true}, {"much longer", "40.00", false}} {
		t.Run(test.name, func(t *testing.T) {
			a := newImportTestApp(t, podcastServer(t))
			installFakeTools(t, a)
			ytdlp, _ := a.toolbox().Find(tools.YtDlp)
			script := "#!/bin/sh\nprintf video > \"" + a.dataDir + "/media/" + video.ID + ".mp4\"\n"
			ffmpeg, _ := a.toolbox().Find(tools.FFmpeg)
			listing := "#!/bin/sh\ncase \"$*\" in *.mp4*) echo 'Duration: 00:00:" + test.seconds + ", start' >&2;; *) echo 'Duration: 00:00:10.00, start' >&2;; esac\nexit 1\n"
			if err := os.WriteFile(ytdlp, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(ffmpeg, []byte(listing), 0700); err != nil {
				t.Fatal(err)
			}
			sound := filepath.Join(a.dataDir, "media", video.ID+".mp3")
			if err := os.MkdirAll(filepath.Dir(sound), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(sound, []byte("sound"), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := a.downloadPageVideo(t.Context(), func(string) {}, video, study.Episode{MediaPath: sound})
			if (err == nil) != test.ok {
				t.Fatalf("err = %v, want success %t", err, test.ok)
			}
		})
	}
}

// Failing to reach a site is told from a page that has no video.
func TestUnreachableTellsOfflineFromNoVideo(t *testing.T) {
	if !unreachable(errors.New("[bbc] 261202: Unable to download webpage: Connection to www.bbc.co.uk timed out")) {
		t.Fatal("a timeout is a failure to reach the site")
	}
	if unreachable(errors.New("There is no video in this page")) {
		t.Fatal("a page without a video is not an outage")
	}
}

// A video's episode whose listing has no picture shows no record either, and
// still offers to fetch the video.
func TestUnreachedVideoWithoutPosterStillOffersRetry(t *testing.T) {
	const page = "https://www.bbc.co.uk/learningenglish/english/features/learning-english-from-the-news_2026/261202"
	a := docsApp(t)
	ep := &a.items[0].Episode
	ep.SourceURL = page
	a.imported = nil
	a.media = mediaUsable
	a.showStudy()
	if a.vinylStage() {
		t.Fatal("a video's episode must not fall back to the record")
	}
	tt := newTester(a, 1120, 760)
	for range 3 {
		tt.Frame()
	}
	if _, ok := tt.Find("重新获取视频画面"); !ok {
		t.Fatalf("no way to fetch the video: %v", tt.Texts())
	}
}
