package desktop

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// historyItems lists the episodes with a playback record, most recently
// played first. An episode imported but never started has an empty session
// and stays out.
func (a *app) historyItems() []int {
	var items []int
	for _, i := range a.recentItems(len(a.items)) {
		item := a.items[i]
		if item.Session.SegmentID == "" && item.Session.Position <= 0 {
			continue
		}
		items = append(items, i)
	}
	return items
}

// historyPage is the playback record: every episode that has been played,
// with where it stopped. Opening one continues from that place.
func (a *app) historyPage(c *ui.Context) {
	items := a.historyItems()
	meta := ""
	if len(items) > 0 {
		meta = fmt.Sprintf("%d 条记录", len(items))
	}
	pageHeader(c, "播放记录", meta)
	if len(items) == 0 {
		emptyState(c, "history", "还没有播放记录。", nil)
		return
	}
	a.historyList.Key = func(i int) any { return a.items[items[i]].Episode.ID }
	staggeredRows(c, "history-list", &a.historyList, len(items), 0, func(row int) {
		a.historyRow(c, items[row])
	}).Grow(1).FillWidth()
}

func (a *app) historyRow(c *ui.Context, i int) {
	item := a.items[i]
	done, total := progressOf(item)
	pos := item.Session.Position
	if a.current == i && a.player != nil && a.player.Ready() {
		pos = a.player.Position().Seconds()
	}
	row := ui.ButtonBase(c.Key("history-open-" + item.Episode.ID)).Label("继续播放 " + item.Episode.Title).FillWidth().Padding(space3).Radius(radiusControl)
	if row.Hovered() {
		row.Background(well)
	}
	ui.Box(c.Key("history-" + item.Episode.ID)).FillWidth().Children(func() {
		if row.Children(func() {
			ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
				a.thumb(c, a.episodeThumb(item.Episode), "headphones", libraryThumbWidth, libraryThumbHeight)
				ui.Column(c).Grow(1).Gap(space1).Children(func() {
					ui.Text(c, item.Episode.Title).FontSize(fontTitle).Bold().LineHeight(lineHeight).MaxLines(2).TextAlign(ui.Start)
					caption(c, currentSentence(item)).SingleLine().TextAlign(ui.Start)
					progressBar(c, float32(done)/float32(max(total, 1)))
					ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
						caption(c, barProgress(done, total, nil))
						ui.Box(c).Grow(1)
						position := clock(pos)
						if length := durationText(episodeSeconds(item.Episode)); length != "" {
							position += " / " + length
						}
						caption(c, position).Font("monospace")
						if item.Updated > 0 {
							caption(c, "· "+agoText(time.Unix(item.Updated, 0), time.Now()))
						}
					})
				})
			})
		}).Clicked() {
			a.continueStudying(i)
		}
		divider(c)
	})
}
