package desktop

import (
	"math"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// A strong shadowing result is worth celebrating once, over the whole window.
const fireworksDuration = 2400 * time.Millisecond

var fireworkBursts = []struct {
	x, y    float32
	delay   time.Duration
	palette int
}{
	{.28, .34, 0, 0},
	{.72, .28, 110 * time.Millisecond, 1},
	{.50, .52, 220 * time.Millisecond, 2},
	{.20, .64, 330 * time.Millisecond, 3},
	{.80, .66, 440 * time.Millisecond, 4},
}

var fireworkPalettes = []ui.Color{
	ui.RGBA(255, 92, 141, 1),  // rose
	ui.RGBA(88, 210, 255, 1),  // sky
	ui.RGBA(255, 191, 71, 1),  // amber
	ui.RGBA(174, 128, 255, 1), // violet
	ui.RGBA(96, 224, 160, 1),  // mint
}

// celebrated says whether a result is high enough to deserve the fireworks.
func celebrated(speech study.Speech) bool {
	return speech.Accuracy >= 90 && speech.Completeness >= 90
}

// shadowFireworks paints the celebration above the practice page. It asks for
// frames only while it plays and never takes a click.
func shadowFireworks(c *ui.Context, started time.Time) {
	if started.IsZero() {
		return
	}
	ui.Overlay(c, func() {
		ui.Box(c.Key("shadow-fireworks")).Absolute().Left(0).Right(0).Top(0).Bottom(0).
			HitTest(func(float32, float32, ui.Rect) bool { return false }).
			Draw(func(p *ui.Painter, r ui.Rect) {
				elapsed := p.Now().Sub(started)
				if elapsed < 0 || elapsed > fireworksDuration {
					return
				}
				p.AnimationFrame()
				if c.Preferences().ReduceMotion {
					drawStaticFireworks(p, r, elapsed)
					return
				}
				for burst, spec := range fireworkBursts {
					drawBurst(p, r, burst, elapsed-spec.delay, spec.x, spec.y, fireworkPalettes[spec.palette])
				}
			})
	})
}

func drawBurst(p *ui.Painter, r ui.Rect, burst int, age time.Duration, fx, fy float32, color ui.Color) {
	const rings, perRing = 2, 22
	const life = 1450 * time.Millisecond
	if age <= 0 || age > life {
		return
	}
	t := age.Seconds()
	lifeSeconds := life.Seconds()
	fade := float32(math.Pow(1-t/lifeSeconds, .45))
	unit := min(r.W, r.H)
	cx, cy := r.X+r.W*fx, r.Y+r.H*fy

	// The bright flash only lasts a moment: the sparks carry the burst.
	if t < .1 {
		glow := float32(1 - t/.1)
		p.Fill(ui.Rect{X: cx - 9*glow, Y: cy - 9*glow, W: 18 * glow, H: 18 * glow}, ui.RGBA(255, 255, 255, .9*glow), 9*glow)
	}
	for ring := range rings {
		tint := color
		if ring == 1 {
			tint = lighter(color, .3)
		}
		for i := range perRing {
			angle := 2*math.Pi*float64(i)/perRing + float64(ring)*math.Pi/perRing/2
			spread := 0.14 + 0.18*rand01(burst*97+ring*41+i*13+7)
			if ring == 1 {
				spread += 0.14
			}
			speed := float64(unit) * spread
			vx, vy := math.Cos(angle)*speed, math.Sin(angle)*speed
			x := float64(cx) + vx*t
			y := float64(cy) + vy*t + 0.5*float64(unit)*0.35*t*t
			trail := max(t-0.06, 0)
			tx := float64(cx) + vx*trail
			ty := float64(cy) + vy*trail + 0.5*float64(unit)*0.35*trail*trail
			p.Fill(ui.Rect{X: float32(x) - 6, Y: float32(y) - 6, W: 12, H: 12}, withAlpha(tint, .18*fade), 6)
			var trailPath ui.Path
			trailPath.MoveTo(float32(tx), float32(ty)).LineTo(float32(x), float32(y))
			p.StrokePath(&trailPath, 3, withAlpha(tint, .95*fade))
			p.Fill(ui.Rect{X: float32(x) - 3.5, Y: float32(y) - 3.5, W: 7, H: 7}, withAlpha(tint, fade), 3.5)
		}
	}
}

func lighter(c ui.Color, amount float32) ui.Color {
	mix := func(v uint8) uint8 { return uint8(float32(v) + (255-float32(v))*amount) }
	return ui.RGBA(mix(c.R), mix(c.G), mix(c.B), 1)
}

// drawStaticFireworks keeps the colours of the celebration without movement
// when the system asks for reduced motion.
func drawStaticFireworks(p *ui.Painter, r ui.Rect, elapsed time.Duration) {
	fade := float32(1 - float64(elapsed)/float64(fireworksDuration))
	for _, spec := range fireworkBursts {
		cx, cy := r.X+r.W*spec.x, r.Y+r.H*spec.y
		color := fireworkPalettes[spec.palette]
		for k := range 8 {
			angle := 2 * math.Pi * float64(k) / 8
			x := cx + 22*float32(math.Cos(angle))
			y := cy + 22*float32(math.Sin(angle))
			p.Fill(ui.Rect{X: x - 2.5, Y: y - 2.5, W: 5, H: 5}, withAlpha(color, fade), 2.5)
		}
	}
}

func withAlpha(c ui.Color, alpha float32) ui.Color {
	return ui.RGBA(c.R, c.G, c.B, min(max(alpha, 0), 1))
}

// rand01 is a small deterministic hash, so every replay of a burst is alike.
func rand01(seed int) float64 {
	x := uint32(seed)*2654435761 + 1013904223
	x ^= x >> 16
	x *= 2246822519
	x ^= x >> 13
	return float64(x%10000) / 10000
}
