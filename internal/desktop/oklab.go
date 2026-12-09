package desktop

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// oklch is a colour in the Oklab polar form: perceptual lightness (0–1),
// chroma (0 is gray, a vivid sRGB colour is about 0.2) and hue in degrees.
type oklch struct{ l, c, h float64 }

func srgbToLinear(v uint8) float64 {
	x := float64(v) / 255
	if x <= .04045 {
		return x / 12.92
	}
	return math.Pow((x+.055)/1.055, 2.4)
}

func linearToSRGB(x float64) uint8 {
	x = math.Min(math.Max(x, 0), 1)
	if x <= .0031308 {
		return uint8(math.Round(x * 12.92 * 255))
	}
	return uint8(math.Round((1.055*math.Pow(x, 1/2.4) - .055) * 255))
}

// toOKLCH converts an sRGB colour to Oklab polar coordinates.
func toOKLCH(c ui.Color) oklch {
	r, g, b := srgbToLinear(c.R), srgbToLinear(c.G), srgbToLinear(c.B)
	l := math.Cbrt(.4122214708*r + .5363325363*g + .0514459929*b)
	m := math.Cbrt(.2119034982*r + .6806995451*g + .1073969566*b)
	s := math.Cbrt(.0883024619*r + .2817188376*g + .6299787005*b)
	a := 1.9779984951*l - 2.4285922050*m + .4505937099*s
	bb := .0259040371*l + .7827717662*m - .8086757660*s
	h := math.Atan2(bb, a) * 180 / math.Pi
	if h < 0 {
		h += 360
	}
	return oklch{.2104542553*l + .7936177850*m - .0040720468*s, math.Hypot(a, bb), h}
}

// color converts back to sRGB.
func (o oklch) color() ui.Color {
	a, b := o.c*math.Cos(o.h*math.Pi/180), o.c*math.Sin(o.h*math.Pi/180)
	l := math.Pow(o.l+.3963377774*a+.2158037573*b, 3)
	m := math.Pow(o.l-.1055613458*a-.0638541728*b, 3)
	s := math.Pow(o.l-.0894841775*a-1.2914855480*b, 3)
	return ui.RGBA(
		linearToSRGB(4.0767416621*l-3.3077115913*m+.2309699292*s),
		linearToSRGB(-1.2684380046*l+2.6097574011*m-.3413193965*s),
		linearToSRGB(-.0041960863*l-.7034186147*m+1.7076147010*s),
		1,
	)
}

// limitChroma returns c with its chroma at most max, keeping lightness and
// hue, so a colour is muted without turning lighter, darker or another hue.
func limitChroma(c ui.Color, max float64) ui.Color {
	o := toOKLCH(c)
	if o.c <= max {
		return c
	}
	o.c = max
	return o.color()
}
