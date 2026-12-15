package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
	"github.com/egoist/mygo/ui"
)

type biliSpaceView struct {
	details   context.CancelFunc
	tab       int
	directory ui.ListState
	preview   *biliPreview
}

type biliPreview struct {
	list   library.BiliList
	cancel context.CancelFunc
	show   library.Show
	items  []library.ShowItem
	err    error
	scroll ui.ListState
}

func (s *biliSpaceView) reset() {
	if s.details != nil {
		s.details()
	}
	if s.preview != nil {
		s.preview.cancel()
	}
	*s = biliSpaceView{}
}

func (a *app) biliTabs(c *ui.Context, show library.Show) {
	ui.Row(c.Key("bili-tabs")).FillWidth().AlignItems(ui.Center).Gap(space3).Padding(0, 0, space3, 0).Children(func() {
		if tab := segmented(c, "bili-view", []string{"投稿", "合集和系列"}, a.biliSpace.tab); tab >= 0 {
			a.biliSpace.tab = tab
		}
		if a.biliSpace.tab == 0 {
			ui.Box(c).Grow(1)
			if i := segmented(c, "bili-order", []string{"最新发布", "最多播放"}, a.showFilter.biliOrder); i >= 0 {
				a.showFilter.biliOrder = i
			}
		}
		if a.biliSpace.tab == 0 && show.Partial {
			caption(c, fmt.Sprintf("部分投稿 · %d 个", len(a.showItems)))
		} else if a.biliSpace.tab == 1 && show.BiliLists != nil {
			caption(c, fmt.Sprintf("共 %d 个", len(show.BiliLists)))
		}
	})
}

// biliDirRow is one row of the collection directory: the page head, a
// collection heading, a line of its preview videos, a separator or the empty
// message.
type biliDirRow struct {
	kind  int // 0 head, 1 section, 2 cards, 3 divider, 4 empty
	list  int
	start int
	count int
}

func (a *app) biliListsPage(c *ui.Context, show library.Show) {
	if p := a.biliSpace.preview; p != nil {
		a.biliPreviewPage(c, p)
		return
	}
	columns := a.cardColumns(c, 190, 5)
	rows := []biliDirRow{{kind: 0}}
	for i, list := range show.BiliLists {
		rows = append(rows, biliDirRow{kind: 1, list: i})
		if len(list.Items) == 0 {
			rows = append(rows, biliDirRow{kind: 2, list: i, start: -1, count: 1})
		} else {
			for start := 0; start < len(list.Items); start += columns {
				rows = append(rows, biliDirRow{kind: 2, list: i, start: start, count: min(columns, len(list.Items)-start)})
			}
		}
		if i < len(show.BiliLists)-1 {
			rows = append(rows, biliDirRow{kind: 3})
		}
	}
	if len(show.BiliLists) == 0 {
		rows = append(rows, biliDirRow{kind: 4})
	}
	now := time.Now()
	staggeredList(c, "bili-directory-"+show.ID, &a.biliSpace.directory, len(rows), 0, func(row int, entry listEntry) {
		r := rows[row]
		ui.Column(c).FillWidth().MaxWidth(showPageWidth).Children(func() {
			switch r.kind {
			case 0:
				a.showHead(c, show)
				a.biliTabs(c, show)
				divider(c)
			case 1:
				a.biliSectionHead(c, show.BiliLists[r.list], r.list)
			case 2:
				list := show.BiliLists[r.list]
				ui.Row(c).FillWidth().Gap(space4).AlignItems(ui.Start).Padding(0, 0, space3, 0).Children(func() {
					if r.start < 0 {
						box := entry.apply(ui.Box(c.Key("bili-list-"+list.URL)).Grow(1).Basis(0), row, 0, columns)
						box.Children(func() {
							card := ui.ButtonBase(c.Key("open-list")).Label(list.Title).FillWidth().Padding(space1).Radius(radiusCard)
							if card.Hovered() {
								card.Background(surface)
							}
							card.Children(func() {
								ui.Column(c).FillWidth().Gap(space2).Children(func() {
									a.wideThumb(c, list.Cover, "rss", 0, fmt.Sprintf("%d 个视频", list.Total))
									ui.Text(c, list.Title).FontSize(fontBody).Bold().MaxLines(2).TextAlign(ui.Start)
								})
							}).OnClick(func() { a.previewBiliList(list) })
						})
						for range columns - 1 {
							ui.Box(c).Grow(1).Basis(0)
						}
						return
					}
					for offset := 0; offset < r.count; offset++ {
						item := list.Items[r.start+offset]
						a.biliDirectoryCard(c, list, item, now, entry, row, offset, columns)
					}
					for range columns - r.count {
						ui.Box(c).Grow(1).Basis(0)
					}
				})
			case 3:
				ui.Column(c).FillWidth().Padding(space2, 0).Children(func() { divider(c) })
			case 4:
				msg := "还没有合集或系列。"
				if show.BiliLists == nil {
					msg = "合集和系列暂未加载。"
				}
				emptyListRow(c, "rss", msg)
			}
		})
	}).FillWidth().Grow(1)
}

func (a *app) biliSectionHead(c *ui.Context, list library.BiliList, index int) {
	prefix := "合集·"
	if strings.HasSuffix(list.URL, "?type=series") {
		prefix = "系列·"
	}
	ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Padding(space5, 0, space3, 0).Children(func() {
		ui.Text(c, fmt.Sprintf("%s%s · %d", prefix, list.Title, list.Total)).Grow(1).MinWidth(0).FontSize(fontHeading).Bold().MaxLines(1)
		if subscribed := a.showByID(source.FeedID(list.URL)); subscribed != nil {
			caption(c, fmt.Sprintf("已订阅 · 已下载 %d", subscribed.Imported))
		}
		if len(list.Items) > 0 {
			if button(c, fmt.Sprintf("play-list-%d", index), "播放全部", "play", secondaryButton).Clicked() {
				a.playBiliList(list)
			}
		}
		if button(c, fmt.Sprintf("open-list-%d", index), "查看更多", "chevron", secondaryButton).Clicked() {
			a.previewBiliList(list)
		}
	})
}

func (a *app) biliListShow(list library.BiliList) library.Show {
	if saved := a.showByID(source.FeedID(list.URL)); saved != nil {
		return *saved
	}
	return library.Show{ID: source.FeedID(list.URL), FeedURL: list.URL, Title: list.Title, Cover: list.Cover}
}

func (a *app) localizedBiliItem(item library.ShowItem) library.ShowItem {
	if item.EpisodeID != "" {
		return item
	}
	for _, local := range a.items {
		if local.Episode.SourceURL == item.AudioURL {
			item.EpisodeID = local.Episode.ID
			break
		}
	}
	return item
}

func (a *app) playBiliList(list library.BiliList) {
	if len(list.Items) == 0 {
		a.previewBiliList(list)
		return
	}
	item := a.localizedBiliItem(list.Items[0])
	if idx := a.libraryIndexOf(item); idx >= 0 {
		a.selectEpisode(idx)
		a.showStudy()
		return
	}
	a.studyNow(a.biliListShow(list), item)
}

func (a *app) biliDirectoryCard(c *ui.Context, list library.BiliList, item library.ShowItem, now time.Time, entry listEntry, row, column, columns int) {
	item = a.localizedBiliItem(item)
	box := entry.apply(ui.Box(c.Key("bili-item-"+item.GUID)).Grow(1).Basis(0), row, column, columns)
	box.Children(func() {
		card := ui.ButtonBase(c.Key("bili-open-" + item.GUID)).Label(item.Title).FillWidth().Padding(space1).Radius(radiusCard)
		if card.Hovered() {
			card.Background(surface)
		}
		card.Children(func() {
			ui.Column(c).FillWidth().Gap(space2).Children(func() {
				show := a.biliListShow(list)
				a.wideThumb(c, itemThumb(&show, item), "headphones", 0, durationText(a.itemSeconds(item)))
				ui.Text(c, item.Title).FontSize(fontBody).Bold().LineHeight(lineHeight).MaxLines(2).TextAlign(ui.Start)
				if line := a.episodeLine(item, now, false); line != "" {
					ui.Text(c, line).FontSize(fontCaption).TextColor(muted).MaxLines(1)
				}
			})
		}).OnClick(func() {
			if idx := a.libraryIndexOf(item); idx >= 0 {
				a.selectEpisode(idx)
				a.showStudy()
				return
			}
			a.studyNow(a.biliListShow(list), item)
		})
	})
}

func (a *app) previewBiliList(list library.BiliList) {
	if old := a.biliSpace.preview; old != nil {
		old.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	p := &biliPreview{list: list, cancel: cancel}
	a.biliSpace.preview = p
	if saved := a.showByID(source.FeedID(list.URL)); saved != nil {
		p.show = *saved
		p.items, p.err = a.store.ShowItems(saved.ID)
		cancel()
		return
	}
	var feed source.Feed
	var err error
	a.background(func() {
		defer cancel()
		feed, err = a.resolver.BiliCollection(ctx, list.URL)
	}, func() {
		if a.biliSpace.preview != p {
			return
		}
		if err != nil {
			p.err = err
			return
		}
		feed.Title = list.Title
		if list.Cover != "" {
			feed.Cover = list.Cover
		}
		p.show, p.items = newShow(list.URL, feed)
	})
}

func (a *app) biliPreviewPage(c *ui.Context, p *biliPreview) {
	ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Padding(0, 0, space3, 0).Children(func() {
		button(c, "back-lists", "返回合集和系列", "back", secondaryButton).OnClick(func() {
			p.cancel()
			a.biliSpace.preview = nil
		})
		ui.Text(c, p.list.Title).Grow(1).MinWidth(0).FontSize(fontTitle).Bold().MaxLines(2)
		if p.err != nil {
			button(c, "retry-list", "重试", "refresh", secondaryButton).OnClick(func() { a.previewBiliList(p.list) })
		} else if p.show.ID == "" {
			caption(c, "正在加载…")
		} else if a.showByID(p.show.ID) != nil {
			caption(c, "已订阅")
		} else {
			button(c, "subscribe-list", "订阅此列表", "plus", secondaryButton).OnClick(func() {
				if _, err := a.store.SaveShow(p.show, p.items); err != nil {
					a.reportError(err.Error())
					return
				}
				a.reloadShows()
			})
		}
	})
	if p.err != nil {
		note(c, p.err.Error())
		return
	}
	if len(p.items) == 0 {
		return
	}
	columns := columnsOf(p.show)
	now := time.Now()
	staggeredList(c, "preview-"+p.show.ID, &p.scroll, (len(p.items)+columns-1)/columns, 0, func(row int, entry listEntry) {
		ui.Row(c).FillWidth().MaxWidth(showPageWidth).Gap(space4).AlignItems(ui.Start).Padding(space3, 0).Children(func() {
			for col := 0; col < columns; col++ {
				i := row*columns + col
				if i >= len(p.items) {
					ui.Box(c).Grow(1).Basis(0)
					continue
				}
				item := p.items[i]
				for _, local := range a.items {
					if local.Episode.SourceURL == item.AudioURL {
						item.EpisodeID = local.Episode.ID
						break
					}
				}
				a.episodeCard(c, p.show, item, now, entry, row, col, columns)
			}
		})
	}).FillWidth().Grow(1)
}

// biliItemPending reports whether a space item is still only its video id,
// waiting for the metadata request that failed.
func biliItemPending(it library.ShowItem) bool {
	return it.Title == "" || it.GUID == "bilibili-"+it.Title+"-p1"
}

func (a *app) hasBiliPending() bool {
	for _, it := range a.showItems {
		if biliItemPending(it) {
			return true
		}
	}
	return false
}

func (a *app) fillBiliSpace(manual bool) {
	show := a.currentShow()
	if show == nil || !source.IsBilibiliSpace(show.FeedURL) {
		return
	}
	var missing []string
	for _, it := range a.showItems {
		if biliItemPending(it) {
			missing = append(missing, it.AudioURL)
			if len(missing) == moreBatch {
				break
			}
		}
	}
	lists := biliListsOf(*show)
	needFill := len(missing) > 0 || (show.Partial && !show.BiliFilled && len(show.BiliLists) > 0)
	needOrder := !show.BiliOrdered
	needDir := !show.BiliDirReady
	if !needFill && !needOrder && !needDir {
		return
	}
	currentItems := append([]library.ShowItem(nil), a.showItems...)
	if a.biliSpace.details != nil {
		a.biliSpace.details()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	a.biliSpace.details = cancel
	id, partial, loaded, feedURL := show.ID, show.Partial, show.Loaded, show.FeedURL
	var items []library.ShowItem
	dirLists := show.BiliLists
	var changed, ordered, dirReady bool
	a.background(func() {
		items = currentItems
		if needDir {
			if fetched, err := a.resolver.BiliDirectory(ctx, feedURL); err == nil {
				dirLists = libraryBiliLists(fetched)
				dirReady = true
				changed = true
			}
		}
		if needOrder {
			count := max(loaded, moreBatch)
			if positions := a.resolver.BiliUploadPositions(ctx, feedURL, count); len(positions) > 0 {
				for i := range items {
					if p := positions[items[i].GUID]; p > 0 && items[i].Position != p {
						items[i].Position = p
						changed = true
					}
				}
				ordered = true
			}
		}
		if needFill {
			details := showItems(a.resolver.BiliDetails(ctx, lists, missing, partial))
			if len(details) > 0 {
				index := make(map[string]int, len(items))
				for i, it := range items {
					index[it.GUID] = i
				}
				for _, it := range details {
					if i, ok := index[it.GUID]; ok {
						if it.Position == 0 {
							it.Position = items[i].Position
						}
						items[i] = it
					} else {
						index[it.GUID] = len(items)
						items = append(items, it)
					}
				}
				changed = true
			}
		}
	}, func() {
		defer cancel()
		current := a.currentShow()
		if ctx.Err() == context.Canceled || current == nil || current.ID != id || !changed {
			return
		}
		updated := *current
		if needFill {
			updated.BiliFilled = partial
		}
		if ordered {
			updated.BiliOrdered = true
		}
		if dirReady {
			updated.BiliLists, updated.BiliDirReady = dirLists, true
		}
		if _, err := a.store.SaveShow(updated, items); err != nil {
			a.reportError(err.Error())
			return
		}
		a.reloadShows()
		a.reloadShowItems()
		if manual {
			pending := 0
			for _, it := range items {
				if biliItemPending(it) {
					pending++
				}
			}
			if pending > 0 {
				a.notice = fmt.Sprintf("%d 个视频的信息仍未补全", pending)
			} else {
				a.notice = "视频信息已补全。"
			}
		}
	})
}

func biliListsOf(show library.Show) []source.BiliList {
	lists := make([]source.BiliList, len(show.BiliLists))
	for i, l := range show.BiliLists {
		lists[i] = source.BiliList{Title: l.Title, URL: l.URL, Cover: l.Cover, Total: l.Total}
	}
	return lists
}
