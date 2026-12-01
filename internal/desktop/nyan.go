package desktop

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// The flying cat of the prize: a gray cat with a pink pastry for a body,
// leaving a rainbow behind. It is drawn in a 48×30 box and shown at nyanScale
// pixels to a unit.
const (
	nyanScale   = 3
	nyanWidth   = 48 * nyanScale
	nyanHeight  = 30 * nyanScale
	nyanCats    = 10
	nyanStagger = 2.0  // seconds between the first cat setting out and the last
	nyanSegment = 24   // width of a piece of the rainbow, which waves piece by piece
	nyanStripe  = 7    // height of one colour of the rainbow
	nyanWave    = 4    // how far a piece moves up and down
	nyanTrail   = 1100 // how far behind the cat the rainbow reaches
	// nyanBody is where the pastry begins in the cat's picture: the rainbow
	// leaves from its middle.
	nyanBodyTop  = 6 * nyanScale
	nyanBodyLeft = 7 * nyanScale
)

const nyanDrawing = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 30">` +
	// tail and legs, behind the body
	`<g fill="#9B9BA5" stroke="#2B2B33" stroke-width="1.1" stroke-linejoin="round">` +
	`<rect x="0.8" y="14" width="8" height="4" rx="2"/>` +
	`<rect x="10" y="21" width="4" height="6" rx="1.4"/><rect x="17" y="21" width="4" height="6" rx="1.4"/>` +
	`<rect x="27" y="21" width="4" height="6" rx="1.4"/><rect x="34" y="21" width="4" height="6" rx="1.4"/></g>` +
	// the pastry: crust, filling and sprinkles
	`<rect x="7" y="6" width="28" height="18" rx="3" fill="#F7D3A0" stroke="#2B2B33" stroke-width="1.2"/>` +
	`<rect x="9.6" y="8.6" width="22.8" height="12.8" rx="2" fill="#FF8DB8"/>` +
	`<g fill="#FF4F8B"><rect x="12" y="10.5" width="1.8" height="1.8"/><rect x="19" y="9.8" width="1.8" height="1.8"/><rect x="27" y="11" width="1.8" height="1.8"/><rect x="15" y="16.5" width="1.8" height="1.8"/><rect x="23" y="17" width="1.8" height="1.8"/><rect x="29" y="18.2" width="1.8" height="1.8"/></g>` +
	`<g fill="#FFFFFF"><rect x="16" y="12.6" width="1.8" height="1.8"/><rect x="24" y="12" width="1.8" height="1.8"/><rect x="11.4" y="18" width="1.8" height="1.8"/><rect x="20" y="19" width="1.8" height="1.8"/></g>` +
	// the head
	`<g fill="#9B9BA5" stroke="#2B2B33" stroke-width="1.2" stroke-linejoin="round"><path d="M31 11 31 5.4 35.6 9.4Z"/><path d="M44.6 11 44.6 5.4 40 9.4Z"/>` +
	`<rect x="29" y="9" width="17" height="13.5" rx="4.5"/></g>` +
	`<g fill="#111111"><rect x="33.2" y="13.2" width="2.2" height="2.8" rx="1"/><rect x="40.2" y="13.2" width="2.2" height="2.8" rx="1"/></g>` +
	`<g fill="#FF9BB8"><circle cx="32.6" cy="18.6" r="1.7"/><circle cx="43.6" cy="18.6" r="1.7"/></g>` +
	`<path d="M35.6 18.4q2.2 2 4.4 0" stroke="#111111" stroke-width="1" fill="none" stroke-linecap="round"/>` +
	`</svg>`

var nyanSVG *ui.SVG

// nyanPicture parses the cat once. It is used on the UI thread only.
func nyanPicture() *ui.SVG {
	if nyanSVG == nil {
		nyanSVG = ui.MustParseSVG([]byte(nyanDrawing))
	}
	return nyanSVG
}

// nyanRainbow is one piece of the rainbow: the colours as sharp bands, top to
// bottom.
func nyanRainbow() ui.LinearGradient {
	count := float32(len(rainbowColors))
	var stops []ui.GradientStop
	for i, color := range rainbowColors {
		from, to := float32(i)/count, float32(i+1)/count
		stops = append(stops, ui.GradientStop{Color: color, At: from}, ui.GradientStop{Color: color, At: to})
	}
	return ui.LinearGradient{Angle: 180, Stops: stops}
}

// nyanSpeed is how many pixels a second cat i flies.
func nyanSpeed(i int) float64 { return 420 + 60*float64(i%4) }

// nyanDelay is the time cat i waits before setting out.
func nyanDelay(i int) float64 { return math.Mod(float64(i)*0.377, 1) * nyanStagger }

// nyanTravel is how far a cat flies, from just outside the left edge until its
// rainbow has left by the right edge.
func nyanTravel(width float32) float64 { return float64(width) + 2*nyanWidth + nyanTrail }

// nyanDuration is the time until the last cat and its rainbow have crossed the
// whole window.
func nyanDuration(width float32) float64 {
	var last float64
	for i := range nyanCats {
		last = math.Max(last, nyanDelay(i)+nyanTravel(width)/nyanSpeed(i))
	}
	return last
}

// nyanCat is cat i of the flock. Each flies once along a row of its own, from
// the left edge of the window to the right, and is followed by its rainbow; it
// and the rainbow bob up and down in steps.
func nyanCat(c *ui.Context, i int, t float64, height float32) {
	flown := t - nyanDelay(i)
	if flown < 0 {
		return
	}
	x := float32(-nyanWidth + flown*nyanSpeed(i))
	row := (float32(i) + 0.5) / nyanCats
	y := row*height - nyanHeight/2
	step := int(t*6) + i
	bob := float32(nyanWave)
	if step%2 == 0 {
		bob = -bob
	}
	front := x + nyanBodyLeft + nyanSegment
	for index := int(math.Max(0, float64(front-nyanTrail)) / nyanSegment); float32(index*nyanSegment) < front; index++ {
		lift := float32(nyanWave)
		if (index/2+step)%2 == 0 {
			lift = -lift
		}
		ui.Box(c).Size(nyanSegment, nyanStripe*float32(len(rainbowColors))).Absolute().Left(float32(index * nyanSegment)).Top(y + nyanBodyTop + lift).LinearGradient(nyanRainbow())
	}
	ui.Image(c, nyanPicture()).Size(nyanWidth, nyanHeight).Absolute().Left(x).Top(y + bob)
}
