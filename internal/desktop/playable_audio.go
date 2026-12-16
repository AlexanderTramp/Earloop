package desktop

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"earloop/internal/library"
	"earloop/internal/playback"
	"earloop/internal/study"
	"earloop/internal/tools"
)

// openMedia opens the media of an episode for study. Audio the app's own
// decoders cannot play, such as HE-AAC, which many podcasts use, is played from
// an AAC-LC copy that ffmpeg makes once and keeps.
func (a *app) openMedia(item *library.Item) {
	player, err := playback.Open(item.Episode.MediaPath)
	if err == nil {
		a.attachPlayer(player, item)
		return
	}
	if !playback.Streamed(item.Episode.MediaPath) {
		a.diagHookPlayFail(diagHookCodePlayOpen, diagHookDepMedia)
		a.reportError("媒体打开失败：" + err.Error())
		return
	}
	a.openConvertedAudio(item.Episode, err)
}

// attachPlayer makes player the open episode's player, paused at the place
// the session left off.
func (a *app) attachPlayer(player *playback.Player, item *library.Item) {
	a.diagHooks.forgetPlay()
	a.player = player
	a.player.Pause()
	a.playerOpened = time.Now()
	a.player.SetRate(item.Session.Rate)
	pos := item.Session.Position
	a.pendingSeek = &pos
}

// playableCopy is where the playable copy of an episode's audio is kept. It
// follows the original file, so a replaced file gets a new copy.
func (a *app) playableCopy(ep study.Episode) string {
	key := ep.MediaPath + "|" + strconv.FormatInt(ep.MediaSize, 10) + "|" + strconv.FormatInt(ep.MediaModified, 10)
	return filepath.Join(a.dataDir, "playable", study.Digest([]byte(key))[:16]+".m4a")
}

// openConvertedAudio plays the AAC-LC copy of an episode's audio, making it in
// the background first when there is none yet. opened is why the original
// could not be played; it is reported if the copy cannot be made either.
func (a *app) openConvertedAudio(ep study.Episode, opened error) {
	copyPath := a.playableCopy(ep)
	finish := func(err error) {
		if a.converting == ep.ID {
			a.converting = ""
		}
		item := a.item()
		if item == nil || item.Episode.ID != ep.ID || a.player != nil {
			return // the viewer moved on; the copy is kept for next time
		}
		if err != nil {
			a.diagHookPlayFail(diagHookCodePlayFail, diagHookDepMedia)
			a.reportError("媒体打开失败：" + opened.Error() + "；" + err.Error())
			return
		}
		player, err := playback.Open(copyPath)
		if err != nil {
			a.diagHookPlayFail(diagHookCodePlayOpen, diagHookDepMedia)
			a.reportError("媒体打开失败：" + err.Error())
			return
		}
		a.attachPlayer(player, item)
	}
	if _, err := os.Stat(copyPath); err == nil {
		finish(nil)
		return
	}
	a.converting = ep.ID
	var err error
	a.background(func() {
		ctx := context.Background()
		err = a.preparePlayableCopy(ctx, ep, copyPath)
	}, func() { finish(err) })
}

func (a *app) preparePlayableCopy(ctx context.Context, ep study.Episode, path string) error {
	ffmpeg, err := a.ensureTool(ctx, func(string) {}, tools.FFmpeg)
	if err != nil {
		return err
	}
	return playback.ConvertAudio(ctx, ffmpeg, ep.MediaPath, path)
}
