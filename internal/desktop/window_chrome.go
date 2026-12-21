package desktop

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The window has no native title bar. The sidebar runs to the top edge and
// the window controls occupy the leading corner on macOS and the trailing
// corner on Windows. The sidebar actions keep clear of that reserved space.
//
// topBarHeight is that band, as tall as a page's own header so the controls,
// the sidebar actions and a page header share one centre line.
const topBarHeight = heightLarge + space2

// trafficLights puts the macOS window controls dead-center vertically inside
// the floating top navigation island (topPad=14, islandHeight=62 -> vertical
// centre Y=45, 12px buttons -> Y=39; X=46).
var trafficLights = &mygo.Point{X: 46, Y: 39}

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

// The study page pads its panes independently. Give the empty strip above
// them the same native title-bar behavior as the other pages, leaving the
// folded round menu and sentence-panel button at the right free to click.
func studyDragBand(c *ui.Context) {
	right := c.TitleBar().Right + foldedToolsClearance
	ui.Box(c.Key("study-drag-band")).Absolute().Top(0).Left(0).Right(right).
		Height(studyHeaderInset(c)).DragWindow()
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
