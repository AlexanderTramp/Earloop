package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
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
