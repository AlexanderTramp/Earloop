package desktop

import (
	"fmt"
	"strings"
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

// historyDayLabel names the local day of a playback record: today, yesterday,
// or the date itself for anything earlier.
func historyDayLabel(at, now time.Time) string {
	at, now = at.Local(), now.Local()
	ay, am, ad := at.Date()
	ny, nm, nd := now.Date()
	yesterday := now.AddDate(0, 0, -1)
	yy, ym, yd := yesterday.Date()
	switch {
	case ay == ny && am == nm && ad == nd:
		return "今天"
	case ay == yy && am == ym && ad == yd:
		return "昨天"
	case ay == ny:
		return fmt.Sprintf("%d月%d日", int(am), ad)
	default:
		return fmt.Sprintf("%d年%d月%d日", ay, int(am), ad)
	}
}

// historyRows flattens the records into day headings and the records under
// them, in the order they were last played.
type historyRow struct {
	heading string
	item    int // -1 for a day heading
}

func (a *app) historyRows(items []int, now time.Time) []historyRow {
	var rows []historyRow
	last := ""
	for _, i := range items {
		label := historyDayLabel(time.Unix(a.items[i].Updated, 0), now)
		if label != last {
			rows = append(rows, historyRow{heading: label, item: -1})
			last = label
		}
		rows = append(rows, historyRow{item: i})
	}
	return rows
}

// historyPage is the playback record: every episode that has been played,
// grouped by the local day it was last played, with where it stopped. Opening
// one continues from that place.
func (a *app) historyPage(c *ui.Context) {
	items := a.historyItems()
	body := func() {

		ui.Column(c).FillWidth().Gap(space1).Children(func() {
			ui.Text(c, "播放记录").FontSize(fontHeading).LetterSpacing(trackingFor(fontHeading, "播放记录")).Bold().SingleLine()
			if !vibrantOn {
				ui.Text(c, "最近打开的素材").FontSize(fontSmall).TextColor(muted).SingleLine()
			}
		})
		if len(items) == 0 {
			emptyState(c, "history", "还没有播放记录。", nil)
			return
		}
		rows := a.historyRows(items, c.Now())
		a.historyList.Key = func(i int) any {
			if rows[i].item < 0 {
				return "history-day-" + rows[i].heading
			}
			return a.items[rows[i].item].Episode.ID
		}
		staggeredRows(c, "history-list", &a.historyList, len(rows), 0, func(row int) {
			if rows[row].item < 0 {
				ui.Row(c.Key("history-heading-"+rows[row].heading)).FillWidth().
					Padding(space4, 0, space2, 0).Children(func() {
					if vibrantOn {
						pillBg, pillFg := vibrantLavender, vibrantViolet
						if appDark {
							pillBg, pillFg = withAlpha(vibrantViolet, .22), ui.Hex("#C4B5FD")
						}
						ui.Row(c).Padding(4, 12).Radius(999).Background(pillBg).Children(func() {
							ui.Text(c, rows[row].heading).FontSize(12).Bold().TextColor(pillFg).SingleLine()
						})
						return
					}
					ui.Text(c, rows[row].heading).FontSize(fontBody).Bold().SingleLine()
				})
				return
			}
			a.historyRow(c, rows[row].item)
		}).Grow(1).FillWidth()
	}
	if vibrantOn {
		width, _ := c.Size()
		ui.Row(c.Key("history-page")).Grow(1).FillWidth().Gap(20).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).FillHeight().Gap(space3).Children(body)
			ui.Scroll(c.Key("history-tasks")).Width(min(450, width*.34)).FillHeight().Children(func() { a.vibrantTaskCenterCard(c) })
		})
		return
	}
	listPageColumn(c, "history-page", body)
}

func (a *app) vibrantTaskCenterCard(c *ui.Context) {
	groups := a.taskGroups()
	card := ui.Column(c.Key("vibrant-task-center")).FillWidth().MinHeight(440).Padding(28).Gap(space4).Radius(26)
	softCard(card).Border(2, accent)
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(34, 34).Radius(10).LinearGradient(vibrantTealBlueGrad(135)).Center().Shrink(0).Children(func() {
				ui.Icon(c, icons["tasks"]).Size(17, 17).TextColor(ui.Hex("#FFFFFF"))
			})
			ui.Text(c, "后台任务中心").FontSize(16).Bold().SingleLine()
			ui.Box(c).Grow(1)
			if len(groups) == 0 {
				bg, fg := ui.Hex("#ECFDF5"), ui.Hex("#047857")
				if appDark {
					bg, fg = withAlpha(vibrantMint, .16), vibrantMint
				}
				ui.Row(c).Padding(4, 12).Radius(999).Background(bg).Children(func() {
					ui.Text(c, "系统就绪 · 无排队任务").FontSize(12).Bold().TextColor(fg).SingleLine()
				})
			} else {
				ui.Row(c).Padding(4, 12).Radius(999).LinearGradient(vibrantPrimaryGrad(90)).Children(func() {
					ui.Text(c, fmt.Sprintf("%d 项进行中", len(groups))).FontSize(12).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
				})
			}
		})
		for i, g := range groups {
			if i > 0 {
				insetDivider(c)
			}
			a.taskGroupView(c, g)
		}
	})
}

// historySource names where a played episode came from, without the kind
// prefix the library stores in the source label.
func historySource(source string) string {
	if _, rest, ok := strings.Cut(source, " · "); ok && rest != "" {
		return rest
	}
	return source
}

func (a *app) historyRow(c *ui.Context, i int) {
	item := a.items[i]
	pos := item.Session.Position
	if a.current == i && a.player != nil && a.player.Ready() {
		pos = a.player.Position().Seconds()
	}
	at := time.Unix(item.Updated, 0).Local()
	parts := []string{}
	if source := historySource(item.Episode.Source); source != "" {
		parts = append(parts, source)
	}
	position := clock(pos)
	if length := durationText(episodeSeconds(item.Episode)); length != "" {
		position += " / " + length
	}
	parts = append(parts, position)
	meta := strings.Join(parts, " · ")
	if vibrantOn {
		done, total := progressOf(item)
		var frac float32
		if total > 0 {
			frac = float32(done) / float32(total)
		}
		card := ui.ButtonBase(c.Key("history-open-"+item.Episode.ID)).Label("继续播放 "+item.Episode.Title).
			Tooltip(meta).FillWidth().Padding(14, 16).Radius(18).Margin(0, 0, space2, 0).Transition(colorTransition)
		softCard(card)
		if card.Hovered() {
			card.Border(1.5, accent)
		}
		card.Children(func() {
			ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(libraryThumbWidth, libraryThumbHeight).Radius(12).Clip().Shrink(0).Children(func() {
					a.thumb(c, a.episodeThumb(item.Episode), "headphones", libraryThumbWidth, libraryThumbHeight)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
					ui.Text(c, item.Episode.Title).FontSize(15).Bold().LineHeight(1.3).MaxLines(1).TextAlign(ui.Start)
					caption(c, meta).SingleLine().TextAlign(ui.Start)
					if frac > 0 {
						ui.Box(c).FillWidth().MaxWidth(260).Children(func() { progressBar(c, frac) })
					}
				})
				if item.Updated > 0 {
					timecode(c, at.Format("15:04")).Shrink(0)
				}
				ui.Box(c).Size(36, 36).Radius(999).LinearGradient(vibrantPrimaryGrad(135)).Center().Shrink(0).Children(func() {
					ui.Icon(c, icons["play"]).Size(14, 14).TextColor(ui.Hex("#FFFFFF"))
				})
			})
		})
		if card.Clicked() {
			a.continueStudying(i)
		}
		return
	}
	row := ui.ButtonBase(c.Key("history-open-"+item.Episode.ID)).Label("继续播放 "+item.Episode.Title).
		Tooltip(meta).FillWidth().Padding(space3, 0).Radius(radiusControl).Transition(colorTransition)
	if row.Hovered() {
		row.Background(well)
	}
	ui.Column(c.Key("history-" + item.Episode.ID)).FillWidth().Children(func() {
		row.Children(func() {
			ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
				a.thumb(c, a.episodeThumb(item.Episode), "headphones", libraryThumbWidth, libraryThumbHeight)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, item.Episode.Title).FontSize(fontTitle).Bold().LineHeight(lineHeight).MaxLines(2).TextAlign(ui.Start)
					caption(c, meta).SingleLine().TextAlign(ui.Start)
				})
				if item.Updated > 0 {
					timecode(c, at.Format("15:04")).Shrink(0)
				}
				ui.Icon(c, icons["play"]).Size(14, 14).TextColor(muted).Shrink(0)
			})
		})
		if row.Clicked() {
			a.continueStudying(i)
		}
		divider(c)
	})
}
