package desktop

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"earloop/internal/library"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The system's media controls show the open episode, follow its state,
// and their commands press the same transport as the playback area.
func TestNowPlayingShowsAndHearsThePlayer(t *testing.T) {
	defer mygo.NowPlaying.Clear()
	a := studyApp(t)
	a.syncNowPlaying()
	info, shown := mygo.NowPlaying.Info()
	if !shown || info.Title != a.item().Episode.Title || info.Artist != a.item().Episode.Source {
		t.Fatalf("what is shown: %+v, %v", info, shown)
	}
	if info.State != mygo.PlaybackPaused || info.Commands&mygo.MediaNext == 0 || info.Commands&mygo.MediaSeek == 0 {
		t.Fatalf("a paused episode with next and seek must show: %+v", info)
	}
	start := a.item().Session.SegmentID
	a.handleMediaCommand(mygo.MediaPlay, 0)
	if !a.player.Playing() {
		t.Fatal("the play command must play")
	}
	a.syncNowPlaying()
	if info, _ := mygo.NowPlaying.Info(); info.State != mygo.PlaybackPlaying {
		t.Fatalf("playing must be reported: %+v", info)
	}
	a.handleMediaCommand(mygo.MediaNext, 0)
	if a.item().Session.SegmentID == start {
		t.Fatal("the next command must move a sentence on")
	}
	a.handleMediaCommand(mygo.MediaPrevious, 0)
	if a.item().Session.SegmentID != start {
		t.Fatalf("the previous command must move back, at %q", a.item().Session.SegmentID)
	}
	a.handleMediaCommand(mygo.MediaSeek, 12*time.Second)
	if got := a.player.Position(); got < 9*time.Second || got > 14*time.Second {
		t.Fatalf("the seek command must land in the sentence at 12s, at %v", got)
	}
	a.handleMediaCommand(mygo.MediaPause, 0)
	if a.player.Playing() {
		t.Fatal("the pause command must pause")
	}
	// With the player gone the system shows nothing of the app.
	a.player.Close()
	a.player = nil
	a.syncNowPlaying()
	if _, shown := mygo.NowPlaying.Info(); shown {
		t.Fatal("nothing may be shown without a player")
	}
}

// The system's media controls show the episode's own picture, fetched the
// same way the playback page fetches it; a picture that arrives after the
// episode was reported is sent with a later report.
func TestNowPlayingShowsTheEpisodeCover(t *testing.T) {
	defer mygo.NowPlaying.Clear()
	a := studyApp(t)
	epID := a.item().Episode.ID
	cover := solidPNG(t, 90)
	a.imported = map[string]library.RecentItem{
		epID: {Item: library.ShowItem{Thumb: "https://covers.test/episode.png"}},
	}
	a.thumbs.fetch = func(string) ([]byte, error) { return cover, nil }
	a.syncNowPlaying()
	info, shown := mygo.NowPlaying.Info()
	if !shown || !bytes.Equal(info.Artwork, cover) {
		t.Fatalf("artwork = %d bytes, want the episode cover", len(info.Artwork))
	}

	// A picture still on its way leaves the report without artwork; once
	// it has arrived the next report carries it.
	late := solidPNG(t, 160)
	addr := "https://covers.test/late.png"
	a.imported[epID] = library.RecentItem{Item: library.ShowItem{Thumb: addr}}
	a.thumbs.requested[addr] = true
	a.syncNowPlaying()
	if len(a.np.artwork) != 0 {
		t.Fatalf("artwork before the picture arrives = %d bytes", len(a.np.artwork))
	}
	bmp, err := ui.DecodeBitmapScaled(late, thumbMaxSide)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(a.thumbFile(addr)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.thumbFile(addr), late, 0o600); err != nil {
		t.Fatal(err)
	}
	a.thumbs.images[addr] = bmp
	a.syncNowPlaying()
	if info, _ := mygo.NowPlaying.Info(); !bytes.Equal(info.Artwork, late) {
		t.Fatalf("artwork after the picture arrives = %d bytes, want the late cover", len(info.Artwork))
	}
}
