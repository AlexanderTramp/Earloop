package desktop

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

//go:embed artwork/*.svg
var vibrantArtwork embed.FS

func vibrantAsset(name string) *ui.SVG {
	data, err := vibrantArtwork.ReadFile("artwork/" + name + ".svg")
	if err != nil {
		panic(err)
	}
	svg, err := ui.ParseSVG(data)
	if err != nil {
		panic(err)
	}
	return svg
}

// The native SVG renderer ignores Gaussian blur filters.
func canvasGlow(tone ui.Color) ui.RadialGradient {
	return ui.RadialGradient{Radius: 340, Stops: []ui.GradientStop{
		{Color: withAlpha(tone, .14)}, {At: .35, Color: withAlpha(tone, .13)}, {At: .68, Color: withAlpha(tone, .06)}, {At: 1, Color: withAlpha(tone, 0)},
	}}
}

var heroPlanet = vibrantAsset("planet")
var heroOrbit = vibrantAsset("orbit")

func vibrantPageInset(c *ui.Context) float32 {
	width, _ := c.Size()
	return min(40, max(space5, (width-1040)/7.5))
}
