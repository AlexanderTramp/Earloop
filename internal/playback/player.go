// Package playback hides the different readiness and rate semantics of native
// video and streamed audio behind one study transport. Use it on the UI thread.
package playback

import (
	"os"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/mp3"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

type Player struct {
	picture *ui.VideoPlayer
	sound   *audio.Player

	// soundEnded is set by the audio engine when the sound plays to its end,
	// and cleared by Ended, Play and Seek. A pause never sets it.
	soundEnded atomic.Bool
	// stopListening removes the audio engine's end listener.
	stopListening func()
	// endReported is whether Ended has told of the end the video stands at.
	endReported bool
}

func Open(path string) (*Player, error) {
	if Streamed(path) {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		p, err := audio.OpenStream(f)
		if err != nil {
			f.Close()
			return nil, err
		}
		p.SetPreservesPitch(true)
		player := &Player{sound: p}
		player.stopListening = p.OnEnd(func() { player.soundEnded.Store(true) })
		return player, nil
	}
	p, err := video.Open(path)
	if err != nil {
		return nil, err
	}
	p.Pause()
	return &Player{picture: p}, nil
}

func (p *Player) Video() *ui.VideoPlayer { return p.picture }
func (p *Player) Ready() bool {
	if p.sound != nil {
		return true
	}
	return p.picture.Ready()
}
func (p *Player) Err() error {
	if p.sound != nil {
		return audio.Err()
	}
	return p.picture.Err()
}
func (p *Player) Play() {
	if p.sound != nil {
		p.soundEnded.Store(false)
		p.sound.Play()
	} else {
		p.picture.Play()
	}
}
func (p *Player) Pause() {
	if p.sound != nil {
		p.sound.Pause()
	} else {
		p.picture.Pause()
	}
}
func (p *Player) Playing() bool {
	if p.sound != nil {
		return p.sound.Playing()
	}
	return p.picture.Playing()
}
func (p *Player) Close() {
	if p.sound != nil {
		if p.stopListening != nil {
			p.stopListening()
		}
		p.sound.Close()
	} else {
		p.picture.Close()
	}
}
func (p *Player) Seek(t time.Duration) {
	if p.sound != nil {
		p.soundEnded.Store(false)
		p.sound.Seek(t)
	} else {
		p.picture.Seek(t)
	}
}
func (p *Player) Position() time.Duration {
	if p.sound != nil {
		return p.sound.Position()
	}
	return p.picture.Position()
}
func (p *Player) Duration() time.Duration {
	if p.sound != nil {
		return p.sound.Duration()
	}
	return p.picture.Duration()
}
func (p *Player) SetRate(rate float64) {
	if p.sound != nil {
		p.sound.SetSpeed(rate)
	} else {
		p.picture.SetRate(rate)
	}
}

// Ended reports once that the media played to its end on its own since the
// last call. A pause, a seek or a new player is not an end, however close to
// the end it comes, and an end is told however briefly the player rested
// there before the caller looked. Call it on the UI thread.
func (p *Player) Ended() bool {
	if p.sound != nil {
		return p.soundEnded.Swap(false)
	}
	if !p.picture.Ended() {
		p.endReported = false
		return false
	}
	if p.endReported {
		return false
	}
	p.endReported = true
	return true
}
