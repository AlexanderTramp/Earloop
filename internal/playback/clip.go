package playback

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/egoist/mygo/audio"

	"earloop/internal/subprocess"
)

func PlayAudioClip(ctx context.Context, ffmpeg, media string, start, end time.Duration, onStart ...func()) error {
	if start < 0 || end <= start {
		return errors.New("原句的时间范围无效")
	}
	temp, err := os.CreateTemp("", "earloop-sentence-*.wav")
	if err != nil {
		return err
	}
	path := temp.Name()
	defer os.Remove(path)
	if err := temp.Close(); err != nil {
		return err
	}
	out, err := subprocess.CommandContext(ctx, ffmpeg, "-nostdin", "-y", "-loglevel", "error",
		"-ss", fmt.Sprintf("%.3f", start.Seconds()), "-i", media,
		"-t", fmt.Sprintf("%.3f", (end-start).Seconds()), "-vn", "-ac", "2", "-c:a", "pcm_s16le", path).CombinedOutput()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("无法提取原句音频：%w %s", err, lastLine(string(out)))
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	return PlayAudio(ctx, file, onStart...)
}

func PlayAudio(ctx context.Context, source io.ReadSeeker, onStart ...func()) error {
	player, err := audio.OpenStream(source)
	if err != nil {
		if closer, ok := source.(io.Closer); ok {
			_ = closer.Close()
		}
		return err
	}
	return playAudioPlayer(ctx, player, onStart...)
}

// PlaySound reuses decoded samples, with a fresh playback position for each click.
func PlaySound(ctx context.Context, sound *audio.Sound, started func()) error {
	return playAudioPlayer(ctx, sound.NewPlayer(), started)
}

type audioProgressKey struct{}

// WithAudioProgress binds a notifier to ctx. While an audio player plays under
// this context, notify is called once after the player's position first moves
// past zero. It is a progress signal, not evidence that the user heard sound.
func WithAudioProgress(ctx context.Context, notify func()) context.Context {
	if notify == nil {
		return ctx
	}
	return context.WithValue(ctx, audioProgressKey{}, notify)
}

func audioProgressNotify(ctx context.Context) func() {
	notify, _ := ctx.Value(audioProgressKey{}).(func())
	return notify
}

const audioProgressInterval = 50 * time.Millisecond

// waitPlayback waits for the player's end or the context while, only when a
// progress notifier is bound, sampling the position at a low frequency until
// the first actual advance.
func waitPlayback(ctx context.Context, done <-chan struct{}, position func() time.Duration, interval time.Duration) error {
	notify := audioProgressNotify(ctx)
	if notify == nil {
		select {
		case <-done:
			return audio.Err()
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	tick := ticker.C
	for {
		select {
		case <-done:
			return audio.Err()
		case <-ctx.Done():
			return ctx.Err()
		case <-tick:
			if position() > 0 {
				notify()
				ticker.Stop()
				tick = nil
			}
		}
	}
}

func playAudioPlayer(ctx context.Context, player *audio.Player, onStart ...func()) error {
	defer player.Close()
	if player.Duration() == 0 {
		return errors.New("没有可播放的音频")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	done := make(chan struct{})
	off := player.OnEnd(func() { close(done) })
	defer off()
	player.Play()
	for _, start := range onStart {
		if start != nil {
			start()
		}
	}
	return waitPlayback(ctx, done, player.Position, audioProgressInterval)
}
