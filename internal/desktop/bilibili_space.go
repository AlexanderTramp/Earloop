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

func (a *app) biliListsPage(c *ui.Context, show library.Show) {
	if p := a.biliSpace.preview; p != nil {
		a.biliPreviewPage(c, p)
		return
	}
	columns := columnsOf(show)
	count := (len(show.BiliLists) + columns - 1) / columns
	staggeredList(c, "bili-directory-"+show.ID, &a.biliSpace.directory, 1+max(count, 1), 0, func(row int, entry listEntry) {
		ui.Column(c).FillWidth().MaxWidth(showPageWidth).Children(func() {
			if row == 0 {
				a.showHead(c, show)
				a.biliTabs(c, show)
				divider(c)
				return
			}
			if count == 0 {
				msg := "还没有合集或系列。"
				if show.BiliLists == nil {
					msg = "合集和系列暂未加载。"
				}
				emptyListRow(c, "rss", msg)
				return
			}
			ui.Row(c).FillWidth().Gap(space4).AlignItems(ui.Start).Padding(space3, 0).Children(func() {
				for col := 0; col < columns; col++ {
					i := (row-1)*columns + col
					if i >= len(show.BiliLists) {
						ui.Box(c).Grow(1).Basis(0)
						continue
					}
					list := show.BiliLists[i]
					box := entry.apply(ui.Box(c.Key(list.URL)).Grow(1).Basis(0), row, col, columns)
					box.Children(func() {
						card := ui.ButtonBase(c.Key("open-list")).Label(list.Title).FillWidth().Padding(space1).Radius(radiusCard)
						if card.Hovered() {
							card.Background(surface)
						}
						card.Children(func() {
							ui.Column(c).FillWidth().Gap(space2).Children(func() {
								a.wideThumb(c, list.Cover, "rss", 0, fmt.Sprintf("%d 个视频", list.Total))
								ui.Text(c, list.Title).FontSize(fontBody).Bold().MaxLines(2).TextAlign(ui.Start)
								label := "合集"
								if strings.HasSuffix(list.URL, "?type=series") {
									label = "系列"
								}
								if subscribed := a.showByID(source.FeedID(list.URL)); subscribed != nil {
									label += fmt.Sprintf(" · 已订阅 · 已下载 %d", subscribed.Imported)
								}
								caption(c, label)
							})
						}).OnClick(func() { a.previewBiliList(list) })
					})
				}
			})
		})
	}).FillWidth().Grow(1)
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

func (a *app) fillBiliSpace() {
	show := a.currentShow()
	if show == nil || !source.IsBilibiliSpace(show.FeedURL) {
		return
	}
	var missing []string
	for _, it := range a.showItems {
		if it.Title == "" || it.GUID == "bilibili-"+it.Title+"-p1" {
			missing = append(missing, it.AudioURL)
			if len(missing) == moreBatch {
				break
			}
		}
	}
	if len(missing) == 0 && (!show.Partial || show.BiliFilled || len(show.BiliLists) == 0) {
		return
	}
	lists := biliListsOf(*show)
	if a.biliSpace.details != nil {
		a.biliSpace.details()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	a.biliSpace.details = cancel
	id, partial := show.ID, show.Partial
	var items []library.ShowItem
	a.background(func() {
		items = showItems(a.resolver.BiliDetails(ctx, lists, missing, partial))
	}, func() {
		defer cancel()
		current := a.currentShow()
		if ctx.Err() == context.Canceled || current == nil || current.ID != id || len(items) == 0 {
			return
		}
		updated := *current
		updated.BiliFilled = partial
		if _, err := a.store.SaveShow(updated, items); err != nil {
			a.reportError(err.Error())
			return
		}
		a.reloadShows()
		a.reloadShowItems()
	})
}

func biliListsOf(show library.Show) []source.BiliList {
	lists := make([]source.BiliList, len(show.BiliLists))
	for i, l := range show.BiliLists {
		lists[i] = source.BiliList(l)
	}
	return lists
}
