package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/library"
	"earloop/internal/source"
	"github.com/egoist/mygo/ui"
)

const (
	douyinAvatarSize   float32 = 84
	douyinCoverRatio   float32 = 0.75 // 3:4 portrait preview matching Douyin's profile grid
	douyinCoverRadius  float32 = 12
	douyinCardMinWidth float32 = 190
	douyinCardMaxCols          = 5
)

var douyinFilters = []struct {
	label string
	kind  episodeFilter
}{
	{"全部", filterAll},
	{"未学完", filterUnfinished},
	{"已下载", filterDownloaded},
}

// douyinShowHead renders the Douyin creator header: circular avatar, nickname
// with source pill, handle/work stats and bio on the left, actions on the right.
func (a *app) douyinShowHead(c *ui.Context, show library.Show) {
	ui.Row(c.Key("douyin-head")).FillWidth().Gap(space5).Padding(0, 0, space4, 0).AlignItems(ui.Center).Children(func() {
		a.avatar(c, show.Cover, "douyin", douyinAvatarSize)
		ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
			ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, show.Title).FontSize(fontHeading).Bold().LineHeight(1.3).MaxLines(1)
				episodeTagPill(c, source.Douyin)
			})
			if meta := a.douyinCreatorMeta(show); meta != "" {
				ui.Text(c, meta).FontSize(fontSmall).TextColor(muted).MaxLines(1)
			}
			if about := strings.Join(strings.Fields(show.About), " "); about != "" {
				ui.Text(c, about).FontSize(fontBody).TextColor(ink).LineHeight(lineHeight).MaxLines(2)
			}
			if show.Error != "" {
				ui.Text(c, "上次更新失败："+show.Error).FontSize(fontSmall).Bold()
			}
		})
		ui.Row(c).Gap(space2).AlignItems(ui.Center).Shrink(0).Children(func() {
			a.douyinHeadActions(c, show)
		})
	})
}

func (a *app) douyinCreatorMeta(show library.Show) string {
	var parts []string
	if show.Handle != "" {
		parts = append(parts, show.Handle)
	}
	total := len(a.showItems)
	if total == 0 {
		total = show.Total
	}
	if total > 0 {
		parts = append(parts, fmt.Sprintf("%d 个作品", total))
	}
	if practiced := a.douyinPracticedCount(); practiced > 0 {
		parts = append(parts, fmt.Sprintf("已练 %d 条", practiced))
	}
	return strings.Join(parts, " · ")
}

func (a *app) douyinPracticedCount() int {
	n := 0
	for _, it := range a.showItems {
		idx := a.libraryIndexOf(it)
		if idx < 0 {
			continue
		}
		if done, _ := progressOf(a.items[idx]); done > 0 {
			n++
		}
	}
	return n
}

func (a *app) douyinHeadActions(c *ui.Context, show library.Show) {
	label := "检查更新"
	if a.refreshing {
		label = "正在检查…"
	}
	if button(c, "refresh-show", label, "refresh", secondaryButton).Height(heightLarge).Disabled(a.importing || a.refreshing).Clicked() {
		a.refreshShow(show)
	}
	if button(c, "douyin-continue", "继续学习", "play", primaryButton).Height(heightLarge).Disabled(len(a.showItems) == 0).Clicked() {
		a.continueDouyinCreator(show)
	}
	if button(c, "show-more", "", "more", secondaryButton).Label("更多操作").Size(heightLarge, heightLarge).TextColor(muted).Clicked() {
		a.showMore, a.confirmUnsubscribe = !a.showMore, false
	}
	if !a.showMore {
		return
	}
	unsub := "取消订阅"
	if a.confirmUnsubscribe {
		unsub = "确认取消"
	}
	if button(c, "unsubscribe", unsub, "trash", secondaryButton).Height(heightLarge).TextColor(muted).Clicked() {
		if !a.confirmUnsubscribe {
			a.confirmUnsubscribe = true
		} else {
			a.unsubscribe(show)
		}
	}
}

// continueDouyinCreator resumes the most recent in-progress work of this creator,
// or opens and downloads the newest work if none has been started yet.
func (a *app) continueDouyinCreator(show library.Show) {
	if len(a.showItems) == 0 {
		return
	}
	for _, item := range a.showItems {
		idx := a.libraryIndexOf(item)
		if idx < 0 {
			continue
		}
		done, total := progressOf(a.items[idx])
		if done > 0 && done < total {
			a.selectEpisode(idx)
			a.showStudy()
			return
		}
	}
	first := a.showItems[0]
	if idx := a.libraryIndexOf(first); idx >= 0 {
		a.selectEpisode(idx)
		a.showStudy()
		return
	}
	a.studyNow(show, first)
}

// douyinFiltersBar mirrors Douyin's "作品 N" underline tab alongside Earloop's
// quiet filter pills and right-aligned search input.
func (a *app) douyinFiltersBar(c *ui.Context, show library.Show) {
	total := len(a.showItems)
	if total == 0 {
		total = show.Total
	}
	ui.Column(c.Key("douyin-filters-wrap")).FillWidth().Gap(space3).Padding(0, 0, space2, 0).Children(func() {
		ui.Row(c).FillWidth().Gap(space4).AlignItems(ui.Center).Children(func() {
			// Left: "作品 N" tab with accent indicator bar
			ui.Column(c).Gap(space1).Shrink(0).Children(func() {
				ui.Row(c).Gap(space1).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "作品").FontSize(fontTitle).Bold().TextColor(ink)
					ui.Text(c, fmt.Sprintf("%d", total)).FontSize(fontBody).TextColor(muted)
				})
				ui.Box(c).Width(48).Height(2.5).Radius(2).Background(accent)
			})

			// Filter pills: 全部 / 未学完 / 已下载
			names, selected := make([]string, len(douyinFilters)), 0
			for i, f := range douyinFilters {
				names[i] = f.label
				if a.showFilter.kind == f.kind {
					selected = i
				}
			}
			if idx := segmented(c, "douyin-filter", names, selected); idx >= 0 {
				a.showFilter.kind = douyinFilters[idx].kind
			}

			ui.Spacer(c)

			// Right: search input
			ui.TextInput(c.Key("douyin-search"), &a.showFilter.query).
				Placeholder("搜索 Ta 的作品").
				Label("搜索 Ta 的作品").
				Width(200).Height(heightControl)
		})
		ui.Divider(c)
	})
}

// douyinEpisodeCard renders one 3:4 portrait cover card without extra outer
// card chrome. The bottom-left badge shows study progress instead of likes.
func (a *app) douyinEpisodeCard(c *ui.Context, show library.Show, item library.ShowItem, entry listEntry, row, column, columns int) {
	idx := a.libraryIndexOf(item)
	imported := idx >= 0
	box := entry.apply(ui.Box(c.Key("show-item-"+item.GUID)).Grow(1).Basis(0), row, column, columns)
	box.Children(func() {
		btn := ui.ButtonBase(c.Key("episode-" + item.GUID)).FillWidth().Label(item.Title).Transition(colorTransition)
		btn.Children(func() {
			ui.Column(c).FillWidth().Gap(space2).Children(func() {
				a.douyinCover(c, show, item, idx, imported)
				ui.Text(c, item.Title).FontSize(fontBody).Bold().TextColor(ink).LineHeight(1.4).MaxLines(1).TextAlign(ui.Start)
				a.downloadLine(c, show, item)
			})
		}).OnClick(func() {
			if imported {
				a.selectEpisode(idx)
				a.showStudy()
			} else {
				a.studyNow(show, item)
			}
		})
		if !imported {
			a.downloadControl(c, show, item).Absolute().Top(space2).Right(space2)
		}
	})
}

func (a *app) douyinCover(c *ui.Context, show library.Show, item library.ShowItem, libraryIdx int, imported bool) {
	frame := ui.Box(c.Key("douyin-cover-" + item.GUID)).FillWidth().AspectRatio(douyinCoverRatio).Radius(douyinCoverRadius).Background(well).Clip().Center()
	if item.GUID == a.showFocus {
		frame.Border(2, accent)
	}
	frame.Children(func() {
		if bmp := a.thumbImage(itemThumb(&show, item)); bmp != nil {
			ui.Box(c.Key("thumb-image")).Fill().Transition(thumbFade).Children(func() {
				ui.Image(c, bmp).Fill().Fit(ui.Cover)
			})
		} else {
			ui.Icon(c, icons["douyin"]).Size(24, 24).TextColor(muted)
		}
		if imported {
			ui.Text(c, "已下载").FontSize(10).TextColor(onAccent).
				Padding(2, 6).Background(ui.RGBA(0, 0, 0, .52)).Radius(6).SingleLine().
				Absolute().Top(space2).Right(space2)
		}
		a.douyinProgressBadge(c, item, libraryIdx)
	})
}

// douyinProgressBadge sits in the bottom-left corner of the 3:4 cover, replacing
// Douyin's like counter with real study progress or duration.
func (a *app) douyinProgressBadge(c *ui.Context, item library.ShowItem, libraryIdx int) {
	var done, total int
	if libraryIdx >= 0 {
		done, total = progressOf(a.items[libraryIdx])
	}
	switch {
	case total > 0 && done >= total:
		ui.Row(c).Gap(4).Padding(3, 8).Radius(999).Background(good).AlignItems(ui.Center).
			Absolute().Left(space2).Bottom(space2).Children(func() {
			ui.Icon(c, icons["check"]).Size(11, 11).TextColor(onAccent)
			ui.Text(c, "已完成").FontSize(fontCaption).Bold().TextColor(onAccent).SingleLine()
		})
	case done > 0 && total > 0:
		ui.Row(c).Gap(4).Padding(3, 8).Radius(999).Background(accent).AlignItems(ui.Center).
			Absolute().Left(space2).Bottom(space2).Children(func() {
			ui.Icon(c, icons["play"]).Size(10, 10).TextColor(onAccent)
			ui.Text(c, fmt.Sprintf("%d/%d 句", done, total)).FontSize(fontCaption).Bold().TextColor(onAccent).SingleLine()
		})
	default:
		if dur := durationText(a.itemSeconds(item)); dur != "" {
			ui.Text(c, dur).FontSize(fontCaption).TextColor(onAccent).
				Padding(3, 8).Background(ui.RGBA(0, 0, 0, .55)).Radius(999).SingleLine().
				Absolute().Left(space2).Bottom(space2)
		}
	}
}
