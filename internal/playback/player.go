// Package playback hides the different readiness and rate semantics of native
// video and streamed audio behind one study transport. Use it on the UI thread.
package playback

import (
	"os"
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
		return &Player{sound: p}, nil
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
		p.sound.Close()
	} else {
		p.picture.Close()
	}
}
func (p *Player) Seek(t time.Duration) {
	if p.sound != nil {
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
