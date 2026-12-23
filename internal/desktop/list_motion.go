package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	listEntryDuration = 200 * time.Millisecond
	listRowDelay      = 34 * time.Millisecond
	gridRowDelay      = 42 * time.Millisecond
	gridColumnDelay   = 28 * time.Millisecond
	listMaxDelay      = 170 * time.Millisecond
	listEntryTotal    = listEntryDuration + listMaxDelay
)

var listEntryClock = []ui.Keyframe{
	{Value: 0},
	// A change of Run starts from the previous value. Reset the playhead
	// before the next rendered frame when a transcript tab changes.
	{At: time.Nanosecond, Value: 0},
	{At: listEntryTotal, Value: float32(listEntryTotal)},
}

// A single clock belongs to the whole list. Rows built later by the virtual
// scroller read the current playhead instead of starting a fresh animation.
type listEntry struct {
	elapsed time.Duration
	first   int
}

func listOpening(c *ui.Context, list ui.Element, run uint64) listEntry {
	entry := listEntry{elapsed: time.Duration(list.Keyframes("list-opening", listEntryClock, ui.KeyframeOptions{Run: run}))}
	if c.Instant() {
		entry.elapsed = listEntryTotal
	}
	return entry
}

func (entry listEntry) apply(el ui.Element, row, column, columns int) ui.Element {
	if entry.elapsed >= listEntryTotal {
		return el
	}
	row = max(row-entry.first, 0)
	delay := time.Duration(row) * listRowDelay
	if columns > 1 {
		delay = time.Duration(row)*gridRowDelay + time.Duration(column)*gridColumnDelay
	}
	// Compress later delays towards the limit so a dense list keeps its
	// order without waiting longer for its last visible entries.
	delay = time.Duration(float64(listMaxDelay) * float64(delay) / float64(listMaxDelay+delay))
	t := min(max(float32(entry.elapsed-delay)/float32(listEntryDuration), 0), 1)
	if t >= 1 {
		return el
	}
	remaining := (1 - t) * (1 - t) * (1 - t)
	el.Opacity(1 - remaining)
	if columns > 1 {
		scale := 1 - 0.035*remaining
		return el.Scale(scale, scale)
	}
	return el.Translate(0, 6*remaining)
}

func staggeredList(c *ui.Context, key string, state *ui.ListState, count int, run uint64, build func(int, listEntry)) ui.Element {
	if ghostBuild {
		return ui.List(c.Key(key), nil, count, func(i int) {
			build(i, listEntry{elapsed: listEntryTotal})
		})
	}
	list := ui.List(c.Key(key), state, count)
	entry := listOpening(c, list, run)
	type listStart struct {
		run   uint64
		first int
	}
	start := ui.Local(list, "list-start", func() listStart {
		first, _ := state.Visible()
		return listStart{run: run, first: first}
	})
	if start.run != run {
		start.run = run
		start.first, _ = state.Visible()
	}
	entry.first = start.first
	return list.Rows(func(row ui.ListRow) { build(row.Index, entry) })
}

func staggeredRows(c *ui.Context, key string, state *ui.ListState, count int, run uint64, build func(int)) ui.Element {
	return staggeredList(c, key, state, count, run, func(index int, entry listEntry) {
		entry.apply(ui.Column(c.Key("list-entry")).FillWidth(), index, 0, 1).Children(func() { build(index) })
	})
}
