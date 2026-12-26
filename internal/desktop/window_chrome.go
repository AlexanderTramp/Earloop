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
const (
	topBarHeight              = heightLarge + space2
	navigationIslandBarHeight = 62
)

// Native controls live in window coordinates. Their anchor must never
// depend on a theme, the width of a page or the height of a toolbar.
const (
	macCloseX       = 60
	macCloseY       = 44
	macLeadingSpace = 20
	controlGap      = 14
)

type chromeKind uint8

const (
	navigationChrome chromeKind = iota
	studyChrome
	grammarChrome
	reviewChrome
	wordReviewChrome
	detailChrome
	subpageChrome
)

// WindowChrome owns the draggable frame. Page callbacks supply only content.
// TitleBar.Left and Right are window-relative, not padding inside the row.
func WindowChrome(c *ui.Context, kind chromeKind, content func()) {
	windowChrome(c, kind, 0, content)
}

// windowChrome lays out the frame when its container already keeps gutter DIPs
// from the window's trailing edge beside it (the study body's right padding).
// The clearance for native controls on that corner is measured from the window,
// so the gutter counts toward it instead of pushing the actions further in.
func windowChrome(c *ui.Context, kind chromeKind, gutter float32, content func()) {
	if kind == studyChrome {
		ui.Column(c).FillWidth().Shrink(0).Padding(studyChromeTop(c.TitleBar()), 0, 0, 0).DragWindow().Children(func() {
			ui.Row(c).FillWidth().Height(topBarHeight).Shrink(0).AlignItems(ui.Center).Gap(space3).DragWindow().Children(content)
		})
		return
	}
	// These rows sit below the native title bar via detailHeaderInset.
	if kind == reviewChrome || kind == wordReviewChrome || kind == detailChrome {
		row := ui.Row(c).FillWidth().Shrink(0).AlignItems(ui.Center).DragWindow().Gap(space3)
		switch kind {
		case reviewChrome:
			row.Height(topBarHeight)
		case wordReviewChrome:
			row.MaxWidth(1260).Height(54).Gap(space4)
		case detailChrome:
			row.Height(44)
		}
		row.Children(content)
		return
	}
	bar := c.TitleBar()
	var top, inset, bottom, height, pad float32
	switch kind {
	case navigationChrome:
		top, inset, bottom, height, pad = navigationIslandTop(bar), vibrantPageInset(c), space2, navigationIslandBarHeight, 18
	case subpageChrome:
		top, inset, bottom, height, pad = 20, vibrantPageInset(c), space2, topBarHeight, 18
	case grammarChrome:
		// The detail shell has already reserved the top and side margins.
		height, pad = 56, 16
	}
	edge := inset
	if kind == grammarChrome {
		edge = space5
		if bar.Left > 0 {
			height = max(topBarHeight, bar.Height-2*detailContentTop(bar))
		}
	} else if bar.Left > 0 {
		// MyGo reports a symmetric title bar around the actual AppKit frames.
		top = max(0, (bar.Height-height)/2)
		inset = macCloseX - macLeadingSpace
		edge = inset
	}
	left := max(pad, bar.Left-edge+controlGap)
	right := pad
	if top < bar.Bottom {
		right = max(pad, bar.Right+space4-edge-gutter)
	}
	ui.Column(c).FillWidth().Shrink(0).Padding(top, inset, bottom, inset).DragWindow().Children(func() {
		row := ui.Row(c).FillWidth().Height(height).Shrink(0).Padding(0, right, 0, left).Gap(space3).AlignItems(ui.Center).DragWindow()
		switch kind {
		case navigationChrome:
			bg, border, shadow := withAlpha(ui.Hex("#FFFFFF"), .94), vibrantLightBorder, withAlpha(ui.Hex("#4C1D95"), .08)
			if appDark {
				bg, border, shadow = withAlpha(ui.Hex("#FFFFFF"), .08), withAlpha(ui.Hex("#FFFFFF"), .16), withAlpha(ui.Hex("#000000"), .35)
			}
			row.Radius(999).Background(bg).Border(1, border).Shadow(0, 10, 28, 0, shadow)
		case grammarChrome:
			row.Background(surface).Radius(22)
		}
		row.Children(content)
	})
}

// navigationIslandTop is the top offset of the floating navigation island.
// When native window controls sit on the top-right edge (Windows), the island
// drops below them so they share no vertical band and trailing actions stay
// aligned to the island's own padding.
func navigationIslandTop(bar ui.TitleBar) float32 {
	if bar.Left > 0 {
		return max(0, (bar.Height-navigationIslandBarHeight)/2)
	}
	if bar.Right > 0 && bar.Bottom > 0 {
		return max(20, bar.Bottom+space1)
	}
	return 20
}

// studyChromeTop keeps the round result's toolbar below the native controls.
// The study and opening pages use the window-level subpageChrome band instead.
func studyChromeTop(bar ui.TitleBar) float32 {
	return max(space3, bar.Bottom+space1)
}

// windowOptions is the main window: native UI, hidden title bar.
func windowOptions(content mygo.Content) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title: "Earloop", Width: 1340, Height: 900, MinWidth: 1120, MinHeight: 760,
		TitleBarStyle: mygo.TitleBarHidden, TrafficLightPosition: &mygo.Point{X: macCloseX, Y: macCloseY},
		Content: content,
	}
}

// dragBand is an empty strip that moves the window, where the sidebar has no
// controls of its own to hold the place.
func dragBand(c *ui.Context, key string, height float32) ui.Element {
	return ui.Box(c.Key(key)).FillWidth().Height(height).Shrink(0).DragWindow()
}

// Reviews and media details start below the controls. Grammar shares
// their outer inset and uses WindowChrome for its first row.
func detailContentTop(bar ui.TitleBar) float32 {
	if bar.Right > 0 {
		return max(space5, bar.Height)
	}
	return space5
}

func detailHeaderInset(c *ui.Context, target float32) float32 {
	bar := c.TitleBar()
	return max(0, max(target, bar.Bottom+space2)-detailContentTop(bar))
}

// mainTopBand is the strip above every page's header, the same on all of them
// so that headers start at one height. It replaces the page's top padding so
// that the band is draggable, and grows to clear the window buttons at the top
// right where the platform puts them there.
func mainTopBand(c *ui.Context, gap float32) ui.Element {
	height := detailContentTop(c.TitleBar())
	// The column that holds the band spaces its children by gap.
	return dragBand(c, "main-top-band", max(height-gap, 0))
}
