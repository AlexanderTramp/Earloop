package desktop

import (
	"context"
	"math"
	"os"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

// audioWaveHeight is the height of the sentence waveform the page paints.
const audioWaveHeight float32 = 52

// transportWaveHeights is the design's waveform motif: the fixed bar heights
// the transport and sentence wave draw, repeated across the width. The bars
// only show progress and never follow the sound.
var transportWaveHeights = [...]float32{
	14, 26, 38, 22, 42, 30, 18, 36, 44, 28, 16, 32, 40, 24, 34, 20, 38,
	26, 14, 28, 36, 22, 18, 30, 24, 16, 22, 14, 26, 18, 12, 20, 14, 18,
}

func paintWaveform(p *ui.Painter, r ui.Rect, progress float32) {
	const width, gap float32 = 7, 5
	if r.W < width || r.H <= 0 {
		return
	}
	bars := int((r.W + gap) / (width + gap))
	left := r.X + (r.W-(float32(bars)*(width+gap)-gap))/2
	unplayed := withAlpha(muted, .38)
	played := vibrantPrimaryGrad(90)
	if vibrantDefaultTheme {
		played = ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: ui.Hex("#FF3B7F")}, {At: 1, Color: vibrantCoral}}}
		if !appDark {
			unplayed = ui.Hex("#E5E0F5")
		}
	}
	for i := range bars {
		h := min(transportWaveHeights[i%len(transportWaveHeights)], r.H)
		bar := ui.Rect{X: left + float32(i)*(width+gap), Y: r.Y + (r.H-h)/2, W: width, H: h}
		if (float32(i)+.5)/float32(bars) <= progress {
			if vibrantOn {
				p.FillGradient(bar, played, width/2)
			} else {
				p.Fill(bar, accent, width/2)
			}
		} else {
			p.Fill(bar, unplayed, width/2)
		}
	}
}

// decodeSentencePeaks reads the frames of [start, end) from the audio file and
// summarizes them into at most buckets amplitude values.
func decodeSentencePeaks(path string, start, end float64, buckets int) []float32 {
	return decodeAudioPeaks(context.Background(), path, start, end, buckets)
}

func decodeAudioPeaks(ctx context.Context, path string, start, end float64, buckets int) []float32 {
	if buckets <= 0 || end <= start {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	d, _, err := audio.NewDecoder(f)
	if err != nil {
		return nil
	}
	rate, ch := d.SampleRate(), d.Channels()
	if rate <= 0 || ch <= 0 {
		return nil
	}
	first := int64(math.Round(start * float64(rate)))
	last := int64(math.Round(end * float64(rate)))
	if length := d.Len(); length > 0 {
		if first >= length {
			return nil
		}
		if last > length {
			last = length
		}
	}
	if last <= first {
		last = first + int64(rate)/2
	}
	if first > 0 {
		if err := d.SetPosition(first); err != nil {
			return nil
		}
	}
	total := last - first
	framesPer := int((total + int64(buckets) - 1) / int64(buckets))
	if framesPer < 1 {
		framesPer = 1
	}
	keep := min(ch, 2)
	buf := make([]float32, max(1024/ch, 1)*ch)
	peaks := make([]float32, 0, buckets)
	var peak float32
	pending, read := 0, int64(0)
	for read < total {
		if ctx.Err() != nil {
			return nil
		}
		want := min(int64(len(buf)/ch), total-read)
		n, err := d.Read(buf[:int(want)*ch])
		n -= n % ch
		frames := n / ch
		for i := range frames {
			for c := range keep {
				v := buf[i*ch+c]
				if v != v {
					v = 0
				}
				if v < 0 {
					v = -v
				}
				if v > peak {
					peak = v
				}
			}
			pending++
			read++
			if pending == framesPer {
				peaks = append(peaks, peak)
				peak, pending = 0, 0
			}
		}
		if err != nil || n == 0 {
			break
		}
	}
	if pending > 0 {
		peaks = append(peaks, peak)
	}
	var loudest float32
	for _, v := range peaks {
		if v > loudest {
			loudest = v
		}
	}
	if loudest > 1e-4 {
		for i, v := range peaks {
			peaks[i] = float32(math.Sqrt(float64(min(v/loudest, 1))))
		}
	}
	return peaks
}
