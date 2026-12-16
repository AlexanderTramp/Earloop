package desktop

import (
	"bytes"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// nowPlayingSync is what the system's media controls were last told, so
// that a frame only reports a change: a new episode, a play or pause, a
// jump the system cannot follow on its own, or a new rate.
type nowPlayingSync struct {
	key     string // episode id and media path of what is shown
	playing bool
	rate    float64
	pos     time.Duration // the position at the last report
	shown   bool
	artwork []byte
	// artAddr is the playback page's picture address for the episode, and
	// artSettled says its artwork is final: loaded, unusable, or none. A
	// remote picture still being fetched is reported once it arrives.
	artAddr    string
	artSettled bool
}

// enableNowPlaying starts reporting what the app plays to the system's
// media controls, and hearing their commands. Call once, from Run.
func (a *app) enableNowPlaying() {
	a.npOff = mygo.NowPlaying.OnCommand(a.mediaCommand)
}

// syncNowPlaying tells the system's media controls (Control Center and
// the menu bar on macOS, and their counterparts elsewhere) what the open
// episode is and whether it plays. It runs from the frame tick; the
// system advances the position itself while the state is playing, so a
// new report is made only when something jumps. With no usable player it
// shows nothing.
func (a *app) syncNowPlaying() {
	item, p := a.item(), a.player
	if item == nil || p == nil || a.media != mediaUsable {
		if a.np.shown {
			mygo.NowPlaying.Clear()
			a.np = nowPlayingSync{}
		}
		return
	}
	ep := item.Episode
	key := ep.ID + "|" + ep.MediaPath
	playing, rate, pos := p.Playing(), item.Session.Rate, p.Position()
	if a.np.key != key {
		a.np = nowPlayingSync{key: key, playing: playing, rate: rate, pos: pos, shown: true, artAddr: a.episodeThumb(ep)}
		a.np.artwork, a.np.artSettled = a.nowPlayingArtwork(a.np.artAddr)
		mygo.NowPlaying.Set(a.nowPlayingInfo(pos, rate, playing))
		return
	}
	if addr := a.episodeThumb(ep); addr != a.np.artAddr {
		// The episode's picture changed under the same episode, as when a
		// cover is set while it plays: report the new one when it is ready.
		a.np.artAddr, a.np.artwork, a.np.artSettled = addr, nil, false
	}
	if !a.np.artSettled {
		// A remote picture may only arrive after the episode was reported;
		// while it is on its way the state reports below go on without it.
		artwork, settled := a.nowPlayingArtwork(a.np.artAddr)
		if !settled {
			a.reportPlayback(playing, rate, pos)
			return
		}
		a.np.artwork, a.np.artSettled = artwork, true
		mygo.NowPlaying.Set(a.nowPlayingInfo(pos, rate, playing))
		a.np.playing, a.np.rate, a.np.pos = playing, rate, pos
		return
	}
	a.reportPlayback(playing, rate, pos)
}

// reportPlayback reports a rate change with a full report, and a play,
// pause or jump with the light one; the system advances the position
// itself while the state is playing.
func (a *app) reportPlayback(playing bool, rate float64, pos time.Duration) {
	switch {
	case a.np.rate != rate:
		mygo.NowPlaying.Set(a.nowPlayingInfo(pos, rate, playing))
		a.np.playing, a.np.rate, a.np.pos = playing, rate, pos
	case playing != a.np.playing || pos-a.np.pos > 2*time.Second || a.np.pos-pos > 2*time.Second:
		mygo.NowPlaying.SetPlayback(nowPlayingState(playing), pos)
		a.np.playing, a.np.pos = playing, pos
	default:
		a.np.pos = pos
	}
}

// nowPlayingInfo is what the system's media controls show of the open
// episode at a position, a rate and a state.
func (a *app) nowPlayingInfo(pos time.Duration, rate float64, playing bool) mygo.NowPlayingInfo {
	ep := a.item().Episode
	return mygo.NowPlayingInfo{
		Title:    ep.Title,
		Artist:   ep.Source,
		Artwork:  a.np.artwork,
		Duration: a.player.Duration(),
		Position: pos,
		Rate:     rate,
		State:    nowPlayingState(playing),
		Commands: mygo.MediaPlay | mygo.MediaPause | mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek,
	}
}

// nowPlayingState is the system state of a playing or paused player.
func nowPlayingState(playing bool) mygo.PlaybackState {
	if playing {
		return mygo.PlaybackPlaying
	}
	return mygo.PlaybackPaused
}

// nowPlayingArtwork is the picture at the playback page's address for an
// episode, as the PNG or JPEG bytes the system's controls can show. The
// second result is false while a remote picture is still being fetched,
// so that a later frame reports again once it has arrived; a picture that
// cannot be used settles empty at once.
func (a *app) nowPlayingArtwork(addr string) ([]byte, bool) {
	if addr == "" {
		return nil, true
	}
	if file, ok := strings.CutPrefix(addr, coverPrefix); ok {
		data, err := a.readCoverFile(file)
		if err != nil {
			return nil, true
		}
		return pngOrJPEG(data), true
	}
	if a.thumbImage(addr) == nil {
		return nil, false
	}
	data, err := os.ReadFile(a.thumbFile(addr))
	if err != nil {
		return nil, true
	}
	return pngOrJPEG(data), true
}

// pngOrJPEG keeps only the image kinds the system's media controls take,
// whichever name the stored file goes by.
func pngOrJPEG(data []byte) []byte {
	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) || bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}) {
		return data
	}
	return nil
}

// mediaCommand hears the media keys and the system's media controls. It
// comes on the main thread, but a window update keeps the app actions in
// the same order as the frames that report them.
func (a *app) mediaCommand(cmd mygo.MediaCommand, pos time.Duration) {
	if a.win != nil {
		a.win.Update(func() { a.handleMediaCommand(cmd, pos) })
		return
	}
	a.handleMediaCommand(cmd, pos)
}

// handleMediaCommand does what a command of the system's media controls
// asks: play and pause the open episode, move a sentence either way, or
// move to a position. The next frame reports the new state back.
func (a *app) handleMediaCommand(cmd mygo.MediaCommand, pos time.Duration) {
	p := a.player
	if p == nil || a.item() == nil {
		return
	}
	switch cmd {
	case mygo.MediaPlay:
		if !p.Playing() {
			a.togglePlay()
		}
	case mygo.MediaPause:
		p.Pause()
	case mygo.MediaNext:
		if !a.dictationHasNextAction() && a.canAdvanceSentence() {
			a.advanceSentence(true)
		}
	case mygo.MediaPrevious:
		if first, _ := a.sentenceBounds(); first > 0 {
			a.seek(first-1, true)
		}
	case mygo.MediaSeek:
		a.seekToPosition(pos.Seconds())
	}
	a.syncNowPlaying()
}
