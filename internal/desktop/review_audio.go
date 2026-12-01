package desktop

import (
	"context"
	"os"
	"time"

	"earloop/internal/playback"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

type reviewAudio struct {
	player          *playback.Player
	cancel          context.CancelFunc
	err             string
	opened, settles time.Time
	end             time.Duration
}

func (p *reviewAudio) pause() {
	if p.player != nil {
		p.player.Pause()
	}
}

func (p *reviewAudio) close() {
	if p.cancel != nil {
		p.cancel()
	}
	if p.player != nil {
		p.player.Close()
	}
	*p = reviewAudio{}
}

func (a *app) openReviewAudio(r *reviewRound) {
	card, ok := a.reviewCard(r.key())
	i, valid := a.reviewEpisode(r.key())
	if !ok || !valid {
		r.audio.err = "原句已变更，作答记录仍保留。"
		return
	}
	ep := a.items[i].Episode
	prompt, ok := study.ReviewPrompt(ep, card.ReviewKey, card.SourceIDs)
	if !ok || prompt.Text != card.Prompt.Text || prompt.Start != card.Prompt.Start || prompt.End != card.Prompt.End {
		r.audio.err = "原句已变更，作答记录仍保留。"
		return
	}
	info, err := os.Stat(ep.MediaPath)
	if err != nil || (ep.MediaModified != 0 && (info.Size() != ep.MediaSize || info.ModTime().UnixNano() != ep.MediaModified)) {
		r.audio.err = "原声文件不可用。"
		return
	}
	attach := func(player *playback.Player, err error) {
		if err != nil {
			r.audio.err = "原声无法播放：" + err.Error()
			return
		}
		r.audio.player, r.audio.opened = player, time.Now()
	}
	player, err := playback.Open(ep.MediaPath)
	if err == nil || !playback.Streamed(ep.MediaPath) {
		attach(player, err)
		return
	}
	path := a.playableCopy(ep)
	if _, err := os.Stat(path); err == nil {
		attach(playback.Open(path))
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.audio.cancel = cancel
	a.background(func() { err = a.preparePlayableCopy(ctx, ep, path) }, func() {
		if ctx.Err() != nil {
			return
		}
		cancel()
		r.audio.cancel = nil
		if err != nil {
			attach(nil, err)
			return
		}
		attach(playback.Open(path))
	})
}

func (p *reviewAudio) play(start, end, rate float64) {
	if p.player == nil || !p.player.Ready() {
		return
	}
	p.player.SetRate(rate)
	p.player.Seek(seconds(start))
	p.end = seconds(end)
	p.settles = time.Now().Add(80 * time.Millisecond)
	p.player.Play()
}

func (p *reviewAudio) tick(c *ui.Context) {
	if p.player == nil {
		return
	}
	if !p.player.Ready() {
		if err := p.player.Err(); err != nil {
			p.close()
			p.err = "原声无法播放：" + err.Error()
		} else if time.Since(p.opened) > 15*time.Second {
			p.close()
			p.err = "原声加载超时。"
		} else {
			c.After(50 * time.Millisecond)
		}
		return
	}
	if p.player.Playing() {
		if time.Now().After(p.settles) && p.player.Position() >= p.end {
			p.pause()
		} else {
			c.After(20 * time.Millisecond)
		}
	}
}
