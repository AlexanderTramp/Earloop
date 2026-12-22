package desktop

import (
	"fmt"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// Range loop: the learner picks a first and a last sentence in the sentence
// list, and playback then repeats everything between them (the "AB" loop of
// a language player). It applies to the watching mode; the single-sentence
// loop and the practice modes have their own stops.

type rangeState int

const (
	rangeOff   rangeState = iota
	rangeStart            // waiting for the first sentence
	rangeEnd              // waiting for the last sentence
	rangeOn               // looping from start to end
)

// loopRange is the chosen stretch of sentences, as indices into the
// episode's segments.
type loopRange struct {
	state      rangeState
	start, end int
}

func (a *app) picking() bool { return a.rng.state == rangeStart || a.rng.state == rangeEnd }

// rangeActive reports whether playback is confined to a chosen range.
func (a *app) rangeActive() bool {
	item := a.item()
	return item != nil && a.rng.state == rangeOn && item.Session.Mode == study.Watch && !item.Session.Loop &&
		a.rng.start >= 0 && a.rng.start <= a.rng.end && a.rng.end < len(item.Episode.Segments)
}

// inRange reports whether sentence i is inside the chosen range.
func (a *app) inRange(i int) bool {
	return a.rng.state == rangeOn && i >= a.rng.start && i <= a.rng.end
}

func (a *app) beginRange() {
	if item := a.item(); item != nil {
		item.Session.Loop = false
	}
	a.rng = loopRange{state: rangeStart}
}

func (a *app) clearRange() { a.rng = loopRange{} }

// pickSentence takes sentence i as an end of the range: the first pick
// is one end, the second the other, in whichever order they come.
func (a *app) pickSentence(i int) {
	switch a.rng.state {
	case rangeStart:
		a.rng.start, a.rng.end, a.rng.state = i, i, rangeEnd
		a.seek(i, false)
	case rangeEnd:
		a.rng.start, a.rng.end = min(a.rng.start, i), max(a.rng.start, i)
		a.rng.state = rangeOn
		a.seek(a.rng.start, true)
	}
}

// wrapRange sends playback back to the start of the range once it has
// played past the end. It reports whether it did.
func (a *app) wrapRange(pos float64) bool {
	if !a.rangeActive() {
		return false
	}
	segments := a.item().Episode.Segments
	if pos < segments[a.rng.end].End {
		return false
	}
	a.seek(a.rng.start, true)
	return true
}

// rangeLabel is the text of the range button for the state it is in.
func (a *app) rangeLabel() string {
	segments := a.item().Episode.Segments
	switch a.rng.state {
	case rangeStart:
		return "× 选起点 A"
	case rangeEnd:
		return "× 选终点 B"
	case rangeOn:
		if a.rng.end < len(segments) {
			return fmt.Sprintf("× %s–%s", clock(segments[a.rng.start].Start), clock(segments[a.rng.end].End))
		}
	}
	return "AB 循环"
}

// toggleRange starts picking a range, or cancels one that is being picked
// or looping.
func (a *app) toggleRange() {
	if a.rng.state == rangeOff {
		a.beginRange()
	} else {
		a.clearRange()
	}
}

// rangeButton is the pill next to the loop button: it starts picking a
// range, and cancels one that is being picked or looping.
func (a *app) rangeButton(c *ui.Context) {
	label := a.rangeLabel()
	b := ui.ButtonBase(c.Key("range")).Label(label).Height(28).Padding(0, space2).Radius(radiusControl).TextColor(ink).FontSize(fontSmall).Transition(colorTransition)
	switch {
	case a.rng.state == rangeOn:
		b.Background(accent).TextColor(onAccent)
	case a.rng.state != rangeOff:
		b.Background(well).Border(1, ink)
	case b.Hovered():
		b.Background(well)
	}
	if a.withShortcut(b, scRange, label).Children(func() { ui.Text(c, label).SingleLine() }).Clicked() {
		a.toggleRange()
	}
}

// rangePill is rangeButton as a vibrant pill of the quick controls row: a
// lavender secondary pill, a deeper lavender while picking and the accent
// while the range loops.
func (a *app) rangePill(c *ui.Context) {
	label := a.rangeLabel()
	b := ui.ButtonBase(c.Key("range")).Label(label).Height(32).Padding(0, space3).Radius(999).FontSize(fontSmall).TextColor(ink).Transition(colorTransition)
	switch a.rng.state {
	case rangeOn:
		applyVibrantPrimary(b, b.Hovered(), b.Pressed())
	case rangeOff:
		applyVibrantSecondary(b, b.Hovered(), b.Pressed())
	default:
		applyVibrantSecondary(b, b.Hovered(), b.Pressed())
		b.Border(1.5, accent).TextColor(accent)
	}
	if a.withShortcut(b, scRange, label).Children(func() { ui.Text(c, label).SingleLine() }).Clicked() {
		a.toggleRange()
	}
}

// pickHint is the line above the sentence list while a range is picked.
func pickHint(c *ui.Context) {
	ui.Box(c).FillWidth().Padding(space2, space3).Background(well).Radius(radiusControl).Border(1, ink).Children(func() {
		ui.Text(c, "请点击下方的句子，选择开始和结束").FillWidth().FontSize(fontSmall).Bold().TextAlign(ui.Center)
	})
}
