package desktop

import (
	"context"
	"fmt"
	"math"
	"os"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

// With the list folded the upper row is the player. All three modes
// share the full lane below the toolbar for reading and answering.
const (
	audioDiscExpose float32 = 0.27
	audioCoverGap   float32 = space5 * 2
	audioWaveHeight float32 = 52
)

func (a *app) audioFoldedPlayback() bool {
	return a.hideSidebar && a.item() != nil && a.vinylStage()
}

func audioWatchCoverSize(height float32) float32 {
	return min(220, max(148, 192+(height-760)*28/140))
}

func audioCompactCoverSize(height float32) float32 {
	return min(156, max(96, 128+(height-760)/5))
}

func (a *app) audioPlayerStage(c *ui.Context, window float32, watch bool) {
	side := audioCompactCoverSize(window)
	if watch {
		side = audioWatchCoverSize(window)
	}
	top := min(96, max(0, 48+(window-760)/3))
	ui.Row(c.Key("stage")).FillWidth().Shrink(0).Padding(top, 0, top/2, 0).AlignItems(ui.Center).Gap(audioCoverGap).Children(func() {
		a.audioStageCover(c, side, space3)
		ui.Column(c.Key("audio-transport")).Grow(1).MinWidth(0).Gap(space3).Children(func() {
			ui.Row(c.Key("audio-source")).FillWidth().AlignItems(ui.Center).Gap(space3).Children(func() {
				ui.Text(c, "本句原声").FontSize(fontTitle).Bold().SingleLine()
				ui.Box(c).Grow(1)
				ui.Text(c, audioRangeLabel(a.segment())).FontSize(fontSmall).TextColor(muted).SingleLine()
			})
			a.audioWave(c, "audio-wave")
			a.stageControls(c)
			a.audioStatus(c)
		})
	})
}

// audioRangeLabel is the time range of the sentence on the page, e.g.
// "01:17 – 01:21".
func audioRangeLabel(s study.Segment) string {
	if s.End <= s.Start {
		return clock(s.Start)
	}
	return fmt.Sprintf("%s – %s", clock(s.Start), clock(s.End))
}

// audioStageCover draws the square cover and the record behind it, and toggles
// the sound when clicked. The record turns with playback as before; the cover
// itself stays square and whole.
func (a *app) audioStageCover(c *ui.Context, side, radius float32) {
	p := a.player
	ready, playing := p != nil && p.Ready(), p != nil && p.Playing()
	a.vinyl.set(c.Now(), playing, !c.Preferences().ReduceMotion)
	spin := a.vinyl
	cover := a.thumbImage(a.episodeThumb(a.item().Episode))
	width := side * (1 + audioDiscExpose)
	face := func(p *ui.Painter, r ui.Rect) {
		now := p.Now()
		if spin.spinning || spin.armMoving(now) {
			p.AnimationFrame()
		}
		paintAudioCover(p, r, cover, side, radius, spin.at(now))
	}
	label := "点击音频播放"
	if playing {
		label = "点击音频暂停"
	}
	ui.ButtonBase(c.Key("stage-audio-play")).Size(width, side).Radius(radius).Label(label).Disabled(!ready).Draw(face).Shrink(0).Transition(studyStageTransition(a.item().Episode.ID)).OnClick(a.togglePlay)
}

// paintAudioCover paints r, which holds the cover and the exposed crescent of
// the record to its right.
func paintAudioCover(p *ui.Painter, r ui.Rect, cover *ui.Bitmap, side, radius, angle float32) {
	center := ui.Point{X: r.X + side/2 + side*audioDiscExpose, Y: r.Y + side/2}
	paintVinylCrescent(p, center, side, angle)
	coverRect := ui.Rect{X: r.X, Y: r.Y, W: side, H: side}
	p.Shadow(coverRect, radius, 0, 6, 18, 0, shadowOf(.16))
	if cover != nil {
		p.Clip(coverRect, radius, func() { p.Image(cover, coverRect, ui.Cover) })
	} else {
		p.Fill(coverRect, well, radius)
		glyph := side * 0.24
		p.Icon(icons["headphones"], ui.Rect{X: r.X + (side-glyph)/2, Y: r.Y + (side-glyph)/2, W: glyph, H: glyph}, muted)
	}
	if appDark {
		p.Stroke(coverRect, line, radius, 1)
	}
}

// paintVinylCrescent draws the record behind the cover: only the crescent to
// the right of the cover shows. Its grooves and small highlights turn with
// angle, while the reflection across it stays put.
func paintVinylCrescent(p *ui.Painter, center ui.Point, d, angle float32) {
	circle := func(at ui.Point, diameter float32) ui.Rect {
		return ui.Rect{X: at.X - diameter/2, Y: at.Y - diameter/2, W: diameter, H: diameter}
	}
	halo, disc := circle(center, d*1.06), circle(center, d)
	p.Fill(halo, withAlpha(ink, .06), halo.W/2)
	p.Shadow(disc, d/2, 0, 4, 14, 0, shadowOf(.20))
	p.Fill(disc, ui.RGBA(0, 0, 0, .92), d/2)
	p.Transform(ui.Rotation(angle), center.X, center.Y, func() {
		groove := max(d*0.002, 1)
		for _, f := range vinylGrooves {
			p.Stroke(circle(center, d*f), ui.RGBA(255, 255, 255, .06), d*f/2, groove)
		}
		// Irregular short dashes along two grooves make the turn visible in
		// the crescent without changing the calm look of the record.
		for i, at := range [...]float32{0.35, 1.27, 2.08, 2.96, 3.72, 4.66, 5.41} {
			radius := d * (0.405 + 0.035*float32(i%2))
			mark := ui.Point{X: center.X + radius*float32(math.Cos(float64(at))), Y: center.Y + radius*float32(math.Sin(float64(at)))}
			p.Fill(circle(mark, max(d*0.014, 1.5)), ui.RGBA(255, 255, 255, .08), max(d*0.007, .75))
		}
	})
	gleam, clear := ui.RGBA(255, 255, 255, .10), ui.RGBA(255, 255, 255, 0)
	p.FillConicGradient(disc, ui.ConicGradient{Stops: []ui.GradientStop{
		{Color: clear, At: 0}, {Color: gleam, At: .08}, {Color: clear, At: .16},
		{Color: clear, At: .5}, {Color: gleam, At: .58}, {Color: clear, At: .66},
		{Color: clear, At: 1},
	}, Angle: 20}, d/2)
}

// audioWave draws the waveform of the current sentence with the played part
// in the accent. The bars are the design's motif, not the sound: this is a
// progress display.
func (a *app) audioWave(c *ui.Context, key string) ui.Element {
	progress := a.sentenceProgress()
	return ui.Box(c.Key(key)).FillWidth().Height(audioWaveHeight).Label("本句波形").IgnoreInput(true).
		Draw(func(p *ui.Painter, r ui.Rect) {
			paintWaveform(p, r, progress)
		})
}

// sentenceProgress is how far playback is through the current sentence, from
// 0 to 1.
func (a *app) sentenceProgress() float32 {
	s := a.segment()
	if s.End <= s.Start {
		return 0
	}
	pos := s.Start
	if p := a.player; p != nil && a.pendingSeek == nil && time.Now().After(a.seekSettles) {
		pos = p.Position().Seconds()
	}
	f := float32((pos - s.Start) / (s.End - s.Start))
	return min(max(f, 0), 1)
}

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
