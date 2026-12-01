package desktop

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The window has no native title bar. The sidebar runs to the top edge and
// the window controls sit over its top-left corner, on the same row as its
// quiet actions, the way editors such as Cursor lay out their top: one band
// holds the controls, the sidebar toggle and, on a page without a sidebar,
// the page header.
//
// topBarHeight is that band, as tall as a page's own header so the controls,
// the sidebar actions and a page header share one centre line.
const topBarHeight = heightLarge + space2

// trafficLights puts the macOS window controls on the band's centre line
// (a control is about 12 DIPs tall) and clear of the folded sidebar's edge.
var trafficLights = &mygo.Point{X: 12, Y: int(topBarHeight/2) - 6}

// windowOptions is the main window: native UI, hidden title bar.
func windowOptions(content mygo.Content) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title: "Earloop", Width: 1340, Height: 900, MinWidth: 1120, MinHeight: 760,
		TitleBarStyle: mygo.TitleBarHidden, TrafficLightPosition: trafficLights,
		Content: content,
	}
}

// dragBand is an empty strip that moves the window, where the sidebar has no
// controls of its own to hold the place.
func dragBand(c *ui.Context, key string, height float32) ui.Element {
	return ui.Box(c.Key(key)).FillWidth().Height(height).Shrink(0).DragWindow()
}

// mainTopBand is the strip above every page's header, the same on all of them
// so that headers start at one height. It replaces the page's top padding so
// that the band is draggable, and grows to clear the window buttons at the top
// right where the platform puts them there.
func mainTopBand(c *ui.Context, gap float32) ui.Element {
	height := space5
	if bar := c.TitleBar(); bar.Right > 0 {
		height = max(height, bar.Height)
	}
	// The column that holds the band spaces its children by gap.
	return dragBand(c, "main-top-band", max(height-gap, 0))
}

// headerTopBand is mainTopBand for a page without a sidebar. Where the window
// controls sit at the left (macOS) the page's header takes their band, to
// their right and on their centre line, so it needs no band of its own.
func headerTopBand(c *ui.Context, gap float32) {
	if c.TitleBar().Left > 0 {
		return
	}
	mainTopBand(c, gap)
}

// headerInset is how far a sidebar-less page's header starts from the page's
// own left padding, so that it clears the window controls with room to spare.
func headerInset(c *ui.Context) float32 {
	return max(c.TitleBar().Left+space2-space5, 0)
}
