package desktop

import (
	"context"
	"math"
	"path/filepath"
	"strconv"
	"time"

	"earloop/internal/study"
	"earloop/internal/subprocess"
	"earloop/internal/tools"
)

// The samples never leave the decoder. Keep a fixed number of peak values,
// even for a long episode, and never install a tool to draw a waveform.
type mediaEnvelope struct {
	path            string
	modified, size  int64
	start, duration float64
	peaks           []float32
	decoded         bool
	cancel          context.CancelFunc
}

const envelopeRate = 8000

type peakWriter struct {
	peaks        []float32
	count, total int64
}

func (w *peakWriter) Write(samples []byte) (int, error) {
	for _, sample := range samples {
		if w.count >= w.total {
			break
		}
		i := w.count * int64(len(w.peaks)) / w.total
		level := float32(absSample(int(sample)-128)) / 128
		w.peaks[i] = max(w.peaks[i], level)
		w.count++
	}
	return len(samples), nil
}

func absSample(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (a *app) mediaPeaks(ep study.Episode, start, duration float64, n int) []float32 {
	if !filepath.IsAbs(ep.MediaPath) || duration <= 0 || duration > 4*60*60 || math.IsNaN(duration) || n <= 0 {
		return nil
	}
	old := a.envelope
	if old != nil {
		if old.path == ep.MediaPath && old.modified == ep.MediaModified && old.size == ep.MediaSize && old.start == start && math.Abs(old.duration-duration) < .05 && len(old.peaks) == n {
			if old.decoded {
				return old.peaks
			}
			return nil
		}
		old.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	next := &mediaEnvelope{path: ep.MediaPath, modified: ep.MediaModified, size: ep.MediaSize, start: start, duration: duration, peaks: make([]float32, n), cancel: cancel}
	a.envelope = next
	peaks := make([]float32, n)
	decoded := false
	manager := a.toolbox()
	a.background(func() {
		defer cancel()
		if native := decodeAudioPeaks(ctx, ep.MediaPath, start, start+duration, n); len(native) > 0 {
			copy(peaks, native)
			decoded = true
			return
		}
		if ctx.Err() != nil {
			return
		}
		ffmpeg, ok := manager.Find(tools.FFmpeg)
		if !ok {
			return
		}
		value := func(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }
		cmd := subprocess.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-protocol_whitelist", "file,pipe", "-ss", value(start), "-i", ep.MediaPath, "-t", value(duration), "-vn", "-ac", "1", "-ar", "8000", "-f", "u8", "pipe:1")
		writer := &peakWriter{peaks: peaks, total: int64(duration * envelopeRate)}
		cmd.Stdout = writer
		decoded = cmd.Run() == nil && writer.count > 0
	}, func() {
		if a.envelope == next {
			next.peaks = peaks
			next.decoded = decoded
		}
	})
	return nil
}
