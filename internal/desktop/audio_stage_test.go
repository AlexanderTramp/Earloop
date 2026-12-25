package desktop

import (
	"bytes"
	"encoding/binary"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The waveform peaks are read from the media itself: a louder half makes
// taller bars than a quiet half.
func TestAudioWaveformDecodesRealPeaks(t *testing.T) {
	const rate = 8000
	samples := make([]int16, rate)
	for i := range samples {
		amp := 0.05
		if i >= rate/2 {
			amp = 0.8
		}
		samples[i] = int16(math.Round(amp * 32767 * math.Sin(2*math.Pi*440*float64(i)/rate)))
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+len(samples)*2))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(len(samples)*2))
	binary.Write(&b, binary.LittleEndian, samples)
	path := filepath.Join(t.TempDir(), "tone.wav")
	if err := os.WriteFile(path, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	peaks := decodeSentencePeaks(path, 0, 1, 40)
	if len(peaks) < 30 {
		t.Fatalf("peaks = %v", peaks)
	}
	var quiet, loud float32
	for i, v := range peaks {
		if i < len(peaks)/4 {
			quiet += v
		} else if i >= len(peaks)*3/4 {
			loud += v
		}
	}
	quiet /= float32(len(peaks) / 4)
	loud /= float32(len(peaks) / 4)
	if loud <= quiet*2 {
		t.Fatalf("the louder half must make taller peaks: quiet %.2f, loud %.2f (%v)", quiet, loud, peaks)
	}

	// Progress moves the accent across the waveform.
	render := func(progress float32) *image.RGBA {
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Size(240, audioWaveHeight).Draw(func(p *ui.Painter, r ui.Rect) {
				paintWaveform(p, r, progress)
			})
		}, 240, int(audioWaveHeight))
		tt.Frame()
		return tt.Image()
	}
	start, middle, end := render(0), render(.5), render(1)
	for x := range 240 {
		for y := range int(audioWaveHeight) {
			want := start
			if x < 120 {
				want = end
			}
			if middle.RGBAAt(x, y) != want.RGBAAt(x, y) {
				t.Fatalf("incorrect half-played waveform at %d,%d", x, y)
			}
		}
	}
	for _, x := range []int{6, 234} {
		if start.RGBAAt(x, 26) == end.RGBAAt(x, 26) {
			t.Fatalf("bar at x=%d did not change with playback", x)
		}
	}
}
