package desktop

import (
	"fmt"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
	"github.com/egoist/mygo/ui"
)

func (a *app) reloadShows() {
	shows, err := a.store.Shows()
	if err != nil {
		a.reportError(err.Error())
		return
	}
	a.shows, a.courses, a.course = splitCourses(shows)
	if a.imported, err = a.store.ImportedItems(); err != nil {
		a.reportError(err.Error())
	}
	// Built-in courses list all of their lessons for good, which are not updates.
	if a.updates, err = a.store.RecentShowItems(updateEntries, builtinCourseIDs()...); err != nil {
		a.reportError(err.Error())
	}
}

func (a *app) currentShow() *library.Show { return a.showByID(a.showID) }

// openShow selects a subscription and loads its episodes. The list state is
// replaced rather than reset: the previous frame may still read the old one.
func (a *app) openShow(id string) {
	items, err := a.store.ShowItems(id)
	if err != nil {
		a.reportError(err.Error())
		return
	}
	a.biliSpace.reset()
	a.page, a.showID, a.showItems = pageShows, id, items
	a.showList = &ui.ListState{}
	a.confirmUnsubscribe, a.showMore = false, false
	a.showFocus, a.showScroll = "", false
	_, newest := yearSpan(items, time.Now())
	a.showFilter = showFilter{year: newest}
	a.fillBiliSpace(false)
}

// focusShowEpisode points the open subscription page at one episode: the
// calendar moves to its year and the list scrolls to it and marks it.
func (a *app) focusShowEpisode(guid string) {
	item, found := findShowItem(a.showItems, guid)
	if !found {
		return
	}
	a.showFocus, a.showScroll = guid, true
	if t, ok := published(item); ok {
		a.showFilter.year = t.Year()
	}
}

// reloadShowItems re-reads the open subscription's episodes without touching
// the list's scroll position or filters.
func (a *app) reloadShowItems() {
	items, err := a.store.ShowItems(a.showID)
	if err != nil {
		a.reportError(err.Error())
		return
	}
	a.showItems = items
}

func (a *app) showsPage(c *ui.Context) {
	if show := a.currentShow(); show != nil {
		a.showDetail(c, *show)
		return
	}
	ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Grow(1).MinWidth(0).Children(func() {
			pageHeader(c, "订阅", fmt.Sprintf("%d 个节目 / %s", len(a.shows), a.lastCheckText()))
		})
		if len(a.shows) > 0 {
			label := "检查全部更新"
			if a.refreshing {
				label = "正在检查…"
			}
			if button(c, "refresh-all-shows", label, "refresh", secondaryButton).Disabled(a.refreshing).Clicked() {
				a.refreshAllShows(true)
			}
		}
	})
	if len(a.shows) == 0 {
		emptyState(c, "rss", "还没有订阅。", func() {
			button(c, "shows-import", "添加素材", "plus", primaryButton).OnClick(func() { a.page = pageImport })
		})
		return
	}
	rows := showsRows(a.shows)
	a.showsList.Key = func(i int) any {
		if rows[i].show < 0 {
			return "channel-" + rows[i].heading
		}
		return a.shows[rows[i].show].ID
	}
	staggeredRows(c, "shows-list", &a.showsList, len(rows), 0, func(i int) {
		if rows[i].show < 0 {
			ui.Row(c.Key("channel-"+rows[i].heading)).FillWidth().Gap(space2).AlignItems(ui.Center).Padding(space4, 0, space2, space1).Children(func() {
				subscriptionMark(c, rows[i].icon)
				ui.Text(c, rows[i].heading).FontSize(fontBody).Bold()
				caption(c, fmt.Sprint(rows[i].count))
			})
			return
		}
		show := a.shows[rows[i].show]
		listRow(c, show.Title, false, func() {
			ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
				a.thumb(c, show.Cover, "rss", 56, 56)
				ui.Column(c).Grow(1).Gap(space1).Children(func() {
					ui.Text(c, subscriptionTitle(show)).FontSize(fontTitle).LineHeight(lineHeight).MaxLines(2)
					meta := fmt.Sprintf("%d 集 / 已下载 %d", show.Total, show.Imported)
					if show.Author != "" {
						meta = show.Author + " / " + meta
					}
					listeningGuide(c, recommendationForFeed(show.FeedURL))
					caption(c, meta)
				})
			})
		}).OnClick(func() { a.openShow(show.ID) })
	}).Grow(1).FillWidth()
}

// showsRow is one line of the subscriptions page: a channel's heading, or a
// show (an index into the list; negative for a heading).
type showsRow struct {
	show    int
	icon    string
	heading string
	count   int
}

// showsRows lists the subscriptions under a heading for each channel.
func showsRows(shows []library.Show) []showsRow {
	var rows []showsRow
	for _, group := range groupByKind(shows) {
		rows = append(rows, showsRow{show: -1, heading: group.name, icon: group.icon, count: len(group.shows)})
		for _, i := range group.shows {
			rows = append(rows, showsRow{show: i})
		}
	}
	return rows
}

// itemMeta describes an episode's date and where its subtitles will come from.
func (a *app) itemMeta(item library.ShowItem) string {
	var meta string
	switch {
	case item.TranscriptURL != "":
		meta = "含字幕"
	case isSiteVideo(item.AudioURL):
		meta = "官方字幕优先，没有则" + a.fallbackHint()
	default:
		meta = "无字幕，" + a.fallbackHint()
	}
	if item.Published > 0 {
		meta = time.Unix(item.Published, 0).Format("2006-01-02") + " / " + meta
	}
	if d := durationText(a.itemSeconds(item)); d != "" {
		meta = d + " / " + meta
	}
	return meta
}

func (a *app) fallbackHint() string {
	if a.prefs.Transcribe {
		return "下载后自动转写"
	}
	return "下载后选择字幕文件"
}

// libraryIndex finds an imported episode in the library, or -1.
func (a *app) libraryIndex(episodeID string) int {
	for i := range a.items {
		if a.items[i].Episode.ID == episodeID {
			return i
		}
	}
	return -1
}

// isSiteVideo reports whether link is a video page yt-dlp downloads from.
func isSiteVideo(link string) bool {
	_, ok := source.VideoOf(link)
	return ok
}
