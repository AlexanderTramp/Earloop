package desktop

import (
	"fmt"
	"strings"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
	"github.com/egoist/mygo/ui"
)

const (
	showPageWidth float32 = 1100 // the subscription page never gets wider
	bannerRatio   float32 = 6    // a channel banner is about six times wider than tall
	showAvatar    float32 = 128
)

// showDetail is a subscription's page, laid out like a channel page: banner,
// avatar with name and actions, tabs, and a grid of episodes. It all scrolls
// as one list.
func (a *app) showDetail(c *ui.Context, show library.Show) {
	// Douyin creators use vertical 3:4 portrait video posters (Figma 01C · 05);
	// YouTube / Bilibili / Podcast / NCE keep their widescreen/calendar/series
	// layout styled in the vibrant theme.
	if vibrantOn && source.IsDouyinSpace(show.FeedURL) {
		a.vibrantShowDetail(c, show)
		return
	}
	if a.showList == nil {
		a.showList = &ui.ListState{}
	}
	if source.IsBilibiliSpace(show.FeedURL) && a.biliSpace.tab == 1 {
		a.biliListsPage(c, show)
		return
	}
	a.prepareBlurbs(show.ID, a.showItems)
	now := time.Now()
	columns := a.columnsFor(c, show)
	rows := a.showRows(a.showItems, a.showFilter, columns, a.canLoadMore(show))
	a.showList.Key = func(i int) any { return rows[i].key() }
	a.scrollToFocus(rows)
	// Built-in course cards enter again whenever another book or level is chosen.
	var run uint64
	if isBuiltinCourse(show) {
		run = uint64(a.showFilter.book) + 1
	}
	staggeredList(c, "show-items-"+show.ID, a.showList, len(rows), run, func(i int, entry listEntry) {
		box := ui.Box(c.Key("show-row-" + rows[i].key())).FillWidth()
		// Cards of a grid enter one by one; any other row enters as a whole,
		// except a built-in course's heading and filters, which stay as they
		// are while its books or levels are switched.
		if !a.rowEntersByCard(rows[i], columns) && !(isBuiltinCourse(show) && rows[i].kind <= rowFilters) {
			entry.apply(box, i, 0, 1)
		}
		box.Children(func() {
			if rows[i].kind == rowNothing {
				emptyListRow(c, "rss", rows[i].text)
				return
			}
			column := ui.Column(c).FillWidth()
			if !vibrantOn || channelOf(show) != channelPodcast || isBuiltinCourse(show) {
				column.MaxWidth(showPageWidth)
			}
			column.Children(func() {
				a.showRow(c, show, rows[i], now, columns, entry, i)
			})
		})
	}).Grow(1).FillWidth()
}

// rowEntersByCard says that a row is a line of cards in a grid, each of which
// enters on its own.
func (a *app) rowEntersByCard(row showRow, columns int) bool {
	return row.kind == rowEpisodes && columns > 1
}

// scrollToFocus brings the row of the pointed-at episode into view, and stops
// trying once it is there so that browsing away is left alone.
func (a *app) scrollToFocus(rows []showRow) {
	if !a.showScroll {
		return
	}
	for r, row := range rows {
		if row.kind != rowEpisodes || !a.rowHasFocus(row) {
			continue
		}
		a.showList.ScrollTo(r, ui.Center)
		if first, last := a.showList.Visible(); r >= first && r <= last {
			a.showScroll = false
		}
		return
	}
	a.showScroll = false
}

func (a *app) rowHasFocus(row showRow) bool {
	for _, i := range row.items {
		if a.showItems[i].GUID == a.showFocus {
			return true
		}
	}
	return false
}

func (a *app) showRow(c *ui.Context, show library.Show, row showRow, now time.Time, columns int, entry listEntry, index int) {
	switch row.kind {
	case rowHead:
		if source.IsDouyinSpace(show.FeedURL) {
			a.douyinShowHead(c, show)
		} else {
			a.showHead(c, show)
		}
	case rowCalendar:
		a.monthCalendar(c, now)
	case rowFilters:
		if source.IsDouyinSpace(show.FeedURL) {
			a.douyinFiltersBar(c, show)
			return
		}
		if source.IsBilibiliSpace(show.FeedURL) {
			a.biliTabs(c, show)
		}
		a.episodeFilters(c)
	case rowEpisodes:
		a.episodeRow(c, show, row.items, now, columns, entry, index)
	case rowMore:
		a.loadMore(c, show)
	}
}

// showHead is the banner, picture, name and actions of the subscription.
func (a *app) showHead(c *ui.Context, show library.Show) {
	head := ui.Column(c).FillWidth().Gap(space4)
	if vibrantOn {
		head.Padding(20, 24).Radius(24).Margin(0, 0, space4, 0)
		softCard(head)
	} else {
		head.Padding(0, 0, space4, 0)
	}
	head.Children(func() {
		if show.Banner != "" {
			bannerRad := radiusCard
			if vibrantOn {
				bannerRad = 16
			}
			ui.Box(c).FillWidth().AspectRatio(bannerRatio).Radius(bannerRad).Background(well).Clip().Children(func() {
				if bmp := a.thumbImageAt(show.Banner, bannerMaxSide); bmp != nil {
					ui.Image(c, bmp).Fill().Fit(ui.Cover)
				}
			})
		}
		ui.Row(c).FillWidth().Gap(space5).AlignItems(ui.Center).Children(func() {
			podcast := vibrantOn && channelOf(show) == channelPodcast && !isBuiltinCourse(show)
			if podcast {
				ui.Box(c).Size(112, 112).Radius(22).Clip().Shrink(0).Children(func() { a.thumb(c, show.Cover, "rss", 112, 112) })
			} else {
				a.avatar(c, show.Cover, "rss", showAvatar)
			}
			ui.Column(c).Grow(1).Gap(space2).Children(func() {
				ui.Text(c, show.Title).FontSize(fontDisplay).LetterSpacing(trackingFor(fontDisplay, show.Title)).Bold().LineHeight(1.2).MaxLines(2)
				if meta := showMeta(show); meta != "" {
					ui.Text(c, meta).FontSize(fontSmall).TextColor(muted).MaxLines(1)
				}
				if about := strings.Join(strings.Fields(show.About), " "); about != "" {
					note(c, about).MaxLines(2)
				}
				listeningGuide(c, recommendationForFeed(show.FeedURL))
				if show.Error != "" {
					ui.Text(c, "上次更新失败："+show.Error).FontSize(fontSmall).Bold()
				}
				// Built-in courses have nothing to refresh or to unsubscribe from.
				if !isBuiltinCourse(show) && !podcast {
					ui.Row(c).Gap(space2).Padding(space1, 0, 0, 0).AlignItems(ui.Center).Children(func() {
						a.showActions(c, show)
					})
				}
			})
			if podcast {
				ui.Row(c).Gap(space2).AlignItems(ui.Center).Shrink(0).Children(func() { a.showActions(c, show) })
			}
		})
	})
}

// loadMore is the foot of the list: the button that reads older videos.
func (a *app) loadMore(c *ui.Context, show library.Show) {
	ui.Column(c).FillWidth().Gap(space2).AlignItems(ui.Center).Padding(space4, 0, space5, 0).Children(func() {
		if len(a.showItems) == 0 {
			emptyListRow(c, "rss", "还没有单集。")
		}
		label, unit := "加载更多视频", "个视频"
		if isXiaoyuzhou(show) {
			label, unit = "加载更早的单集", "集"
		}
		if button(c, "load-more", label, "arrow-down", secondaryButton).Disabled(a.importing).Clicked() {
			a.loadMoreEpisodes(show)
		}
		caption(c, fmt.Sprintf("已有 %d %s", len(a.showItems), unit))
	})
}

// showMeta is the line under the name: handle and size for a channel, author
// and episode count for anything else.
func showMeta(show library.Show) string {
	var parts []string
	if show.Handle != "" {
		parts = append(parts, show.Handle)
	} else if show.Author != "" {
		parts = append(parts, show.Author)
	}
	switch {
	case show.Stats != "":
		parts = append(parts, show.Stats)
	case isBuiltinCourse(show):
		noun := "篇课文"
		if bc, ok := builtinCourseByID(show.ID); ok && bc.unitNoun != "" {
			noun = bc.unitNoun
		}
		parts = append(parts, fmt.Sprintf("%d %s / 已下载 %d", show.Total, noun, show.Imported))
	default:
		parts = append(parts, fmt.Sprintf("%d 集 / 已下载 %d", show.Total, show.Imported))
	}
	return strings.Join(parts, " · ")
}

func (a *app) showActions(c *ui.Context, show library.Show) {
	label := "检查更新"
	if a.refreshing {
		label = "正在检查…"
	}
	newest := a.latestEpisodeIndex(show)
	if vibrantOn {
		// Primary 3D Coral-Rose CTA: 学习最新一集 (disabled when newest episode is not yet downloaded).
		if button(c, "play-newest", "学习最新一集", "play", primaryButton).Height(38).Disabled(newest < 0).Clicked() {
			a.selectEpisode(newest)
			a.showStudy()
		}
		// Sky-Blue Glossy Pill: 检查更新
		rf := ui.ButtonBase(c.Key("refresh-show")).Label(label).Height(38).Padding(0, 16).Gap(6).Radius(999).
			LinearGradient(ui.LinearGradient{
				Angle: 135,
				Stops: []ui.GradientStop{{Color: vibrantSky, At: 0}, {Color: vibrantBlue, At: 1}},
			}).TextColor(ui.Hex("#FFFFFF")).Shadow(0, 5, 14, 0, withAlpha(vibrantBlue, .28)).
			Disabled(a.importing || a.refreshing).Shrink(0)
		pressFeedback(rf, rf.Pressed())
		if rf.Children(func() {
			ui.Icon(c, icons["refresh"]).Size(14, 14).TextColor(ui.Hex("#FFFFFF"))
			ui.Text(c, label).FontSize(13).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
		}).Clicked() {
			a.refreshShow(show)
		}
		if source.IsBilibiliSpace(show.FeedURL) && a.hasBiliPending() {
			if button(c, "fill-bili", "补全信息", "refresh", secondaryButton).Height(38).Clicked() {
				a.fillBiliSpace(true)
			}
		}
		if button(c, "show-more", "更多", "more", secondaryButton).Height(38).Clicked() {
			a.showMore, a.confirmUnsubscribe = !a.showMore, false
		}
	} else {
		if button(c, "refresh-show", label, "refresh", secondaryButton).Disabled(a.importing || a.refreshing).Clicked() {
			a.refreshShow(show)
		}
		if source.IsBilibiliSpace(show.FeedURL) && a.hasBiliPending() {
			if button(c, "fill-bili", "补全信息", "refresh", secondaryButton).Clicked() {
				a.fillBiliSpace(true)
			}
		}
		if button(c, "play-newest", "学习最新一集", "play", secondaryButton).Disabled(newest < 0).Clicked() {
			a.selectEpisode(newest)
			a.showStudy()
		}
		if button(c, "show-more", "更多", "more", secondaryButton).TextColor(muted).Clicked() {
			a.showMore, a.confirmUnsubscribe = !a.showMore, false
		}
	}
	if !a.showMore {
		return
	}
	label = "取消订阅"
	imported := a.importedCount()
	if a.confirmUnsubscribe {
		label = "确认取消"
		if imported > 0 && source.BilibiliFeedURL(show.FeedURL) == "" {
			label = fmt.Sprintf("确认取消并删除已下载的 %d 集", imported)
		}
	}
	if vibrantOn {
		ub := ui.ButtonBase(c.Key("unsubscribe")).Label(label).Height(38).Padding(0, 16).Gap(6).Radius(999).Transition(colorTransition).Shrink(0)
		if a.confirmUnsubscribe {
			ub.Background(ui.Hex("#E11D48")).TextColor(ui.Hex("#FFFFFF")).Shadow(0, 3, 0, 0, ui.Hex("#9F1239"))
		} else {
			bg, border, fg := ui.Hex("#FFF1F2"), ui.Hex("#FECDD3"), ui.Hex("#E11D48")
			if appDark {
				bg, border, fg = withAlpha(ui.Hex("#E11D48"), .18), withAlpha(ui.Hex("#FB7185"), .38), ui.Hex("#FDA4AF")
			}
			if ub.Hovered() {
				bg = mix(bg, ui.Hex("#E11D48"), .10)
			}
			ub.Background(bg).Border(1.5, border).TextColor(fg).Shadow(0, 2, 0, 0, border)
		}
		pressFeedback(ub, ub.Pressed())
		if ub.Children(func() {
			icon(c, "trash", 14)
			ui.Text(c, label).FontSize(13).Bold().SingleLine()
		}).Clicked() {
			if !a.confirmUnsubscribe {
				a.confirmUnsubscribe = true
			} else {
				a.unsubscribe(show)
			}
		}
		return
	}
	if button(c, "unsubscribe", label, "trash", secondaryButton).TextColor(muted).Clicked() {
		if !a.confirmUnsubscribe {
			a.confirmUnsubscribe = true
		} else {
			a.unsubscribe(show)
		}
	}
}

// ShowItems keeps feeds newest first, including upload positions for
// partially populated Bilibili channels. A collection alone is in publisher
// order. Filters and view-count sorting apply only to the displayed rows.
func (a *app) latestEpisodeIndex(show library.Show) int {
	if len(a.showItems) == 0 {
		return -1
	}
	newest := a.showItems[0]
	if strings.Contains(source.BilibiliFeedURL(show.FeedURL), "/lists/") {
		for _, item := range a.showItems[1:] {
			if item.Published > newest.Published {
				newest = item
			}
		}
	}
	return a.libraryIndexOf(newest)
}

// monthCalendar counts the year's episodes per month; a month can be picked
// to list only its episodes.
func (a *app) monthCalendar(c *ui.Context, now time.Time) {
	f := &a.showFilter
	first, last := yearSpan(a.showItems, now)
	counts := monthCounts(a.showItems, f.year)
	total, busiest := 0, 1
	for _, n := range counts {
		total += n
		busiest = max(busiest, n)
	}
	padY, padX, bodyGap, cellGap, cardRad := space3, space4, space2, space1, radiusCard
	if vibrantOn {
		padY, padX, bodyGap, cellGap, cardRad = space4, space5, space3+2, space2, 20
	}
	ui.Box(c.Key("month-calendar-wrap")).FillWidth().Padding(0, 0, space4, 0).Children(func() {
		softCard(ui.Column(c.Key("month-calendar-card")).FillWidth().Padding(padY, padX).Gap(bodyGap).Radius(cardRad)).Children(func() {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				if vibrantOn {
					ui.Icon(c, icons["calendar"]).Size(15, 15).TextColor(vibrantSecondaryText()).Shrink(0)
					yearStep := func(key, label, glyph string, disabled bool, delta int) {
						b := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).Size(28, 28).Radius(999).
							Shrink(0).Disabled(disabled).Transition(colorTransition)
						applyVibrantSecondary(b, b.Hovered() && !disabled, b.Pressed() && !disabled)
						if disabled {
							b.Opacity(.4)
						} else {
							pressFeedback(b, b.Pressed())
						}
						if b.Children(func() { icon(c, glyph, 13) }).Clicked() {
							f.year, f.month = f.year+delta, 0
						}
					}
					yearStep("year-before", "上一年", "back", f.year <= first, -1)
					ui.Text(c, fmt.Sprint(f.year)).FontSize(fontTitle).Bold().SingleLine().Padding(0, space1)
					yearStep("year-after", "下一年", "chevron", f.year >= last, 1)
					pillBg, pillFg := vibrantLavender, vibrantViolet
					if appDark {
						pillBg, pillFg = withAlpha(vibrantViolet, .22), ui.Hex("#C4B5FD")
					} else if !vibrantDefaultTheme {
						pillBg, pillFg = well, muted
					}
					ui.Row(c).Padding(3, 10).Radius(999).Background(pillBg).Margin(0, 0, 0, space1).Shrink(0).Children(func() {
						ui.Text(c, fmt.Sprintf("%d 期", total)).FontSize(fontCaption).Bold().TextColor(pillFg).SingleLine()
					})
					return
				}
				icon(c, "calendar", 15)
				if iconAction(c, "year-before", "上一年", "back").Disabled(f.year <= first).Clicked() {
					f.year, f.month = f.year-1, 0
				}
				ui.Text(c, fmt.Sprint(f.year)).FontSize(fontBody).Bold()
				if iconAction(c, "year-after", "下一年", "chevron").Disabled(f.year >= last).Clicked() {
					f.year, f.month = f.year+1, 0
				}
				caption(c, fmt.Sprintf("%d 期", total))
			})
			ui.Row(c).FillWidth().Gap(cellGap).Children(func() {
				for m := 1; m <= 12; m++ {
					a.monthCell(c, m, counts[m-1], busiest)
				}
			})
		})
	})
}

func (a *app) monthCell(c *ui.Context, month, count, busiest int) {
	f := &a.showFilter
	selected := f.month == month
	b := ui.ButtonBase(c.Key(fmt.Sprintf("month-%d", month))).Label(fmt.Sprintf("%d月 %d 期", month, count)).Grow(1).Basis(0).Disabled(count == 0)
	if vibrantOn {
		b.Padding(space2+2, space1).Radius(12).Border(1, ui.Transparent).Transition(colorTransition)
		if count > 0 {
			pressFeedback(b, b.Pressed())
		}
		switch {
		case selected:
			lipCol, glowCol := vibrantRoseLip, vibrantRose
			if !vibrantDefaultTheme {
				lipCol, glowCol = mix(accent, ui.Hex("#000000"), .28), accent
			}
			lipY := float32(2)
			if b.Pressed() {
				lipY = 0
			}
			b.LinearGradient(vibrantPrimaryGrad(135)).
				Shadow(0, lipY, 0, 0, lipCol).
				Shadow(0, 6, 14, 0, withAlpha(glowCol, .22))
		case b.Hovered() && count > 0:
			if appDark {
				b.Background(withAlpha(ui.Hex("#FFFFFF"), .10)).Border(1, withAlpha(ui.Hex("#FFFFFF"), .18))
			} else if !vibrantDefaultTheme {
				b.Background(well).Border(1, line)
			} else {
				b.Background(ui.Hex("#F5F1FF")).Border(1, ui.Hex("#DDD6FE"))
			}
		}
		b.Children(func() {
			ui.Column(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				labelColor, textColor := muted, ink
				if count == 0 {
					labelColor, textColor = withAlpha(muted, .6), withAlpha(muted, .4)
				} else if selected {
					labelColor, textColor = withAlpha(onAccent, .88), onAccent
				}
				ui.Text(c, fmt.Sprintf("%d月", month)).FontSize(fontCaption).TextColor(labelColor).SingleLine()
				ui.Text(c, countText(count)).FontSize(fontBody).Bold().TextColor(textColor).SingleLine()
				bar := ui.Box(c).Width(32).Height(4).Radius(999)
				if count > 0 {
					ratio := float32(count) / float32(busiest)
					switch {
					case selected:
						bar.Background(withAlpha(onAccent, .92))
					case appDark && vibrantDefaultTheme:
						bar.Background(withAlpha(ui.Hex("#C4B5FD"), .28+.55*ratio))
					case vibrantDefaultTheme:
						bar.Background(withAlpha(vibrantViolet, .22+.58*ratio))
					default:
						bar.Background(withAlpha(accent, .25+.60*ratio))
					}
				}
			})
		})
	} else {
		b.Padding(space2, 0).Radius(radiusControl)
		switch {
		case selected:
			b.Background(pressed)
		case b.Hovered() && count > 0:
			b.Background(well)
		}
		b.Children(func() {
			ui.Column(c).FillWidth().Gap(space1).AlignItems(ui.Center).Children(func() {
				textColor := ink
				if count == 0 {
					textColor = line
				}
				ui.Text(c, fmt.Sprintf("%d月", month)).FontSize(fontCaption).TextColor(muted)
				ui.Text(c, countText(count)).FontSize(fontBody).Bold().TextColor(textColor)
				bar := ui.Box(c).Width(28).Height(3).Radius(2)
				if count > 0 {
					bar.Background(withAlpha(ink, .25+.6*float32(count)/float32(busiest)))
				}
			})
		})
	}
	if b.Clicked() {
		if selected {
			f.month = 0
		} else {
			f.month = month
		}
	}
}

func countText(n int) string {
	if n == 0 {
		return "-"
	}
	return fmt.Sprint(n)
}

// episodeFilters is the tab bar of the episode list: the viewing filter on the
// left, search and the calendar switch on the right.
func (a *app) episodeFilters(c *ui.Context) {
	f := &a.showFilter
	// No rule under the filters: the episode cards below carry their own
	// faces, so the bar is parted from them by room alone.
	ui.Column(c).FillWidth().Gap(space3).Padding(0, 0, space3, 0).Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			if bc, ok := a.currentBuiltinCourse(); ok {
				a.courseUnitSwitch(c, bc)
			}
			if i := segmented(c, "episode-filter", filterNames, int(f.kind)); i >= 0 {
				f.kind = episodeFilter(i)
			}
			ui.Box(c).Grow(1)
			q := ui.TextInput(c.Key("episode-query"), &f.query).Width(220).Height(heightControl).Placeholder("搜索本节目").Label("搜索单集").FontSize(fontSmall)
			if vibrantOn {
				q.Height(36).Radius(999).Background(surface).Border(1.5, vibrantBorder()).Padding(0, 14)
			}
			// A listing with no dates, the course's, has no months to pick.
			if anyDated(a.showItems) {
				if vibrantOn {
					var cal ui.Element
					if f.calendar {
						cal = ui.ButtonBase(c.Key("calendar-toggle")).Label("按月份查看").Tooltip("按月份查看").
							Size(heightLarge, heightLarge).Radius(999).Transition(colorTransition).Shrink(0)
						applyVibrantPrimaryCircle(cal, cal.Pressed())
						pressFeedback(cal, cal.Pressed())
						cal.Children(func() { icon(c, "calendar", 16) })
					} else {
						cal = vibrantIconPill(c, "calendar-toggle", "按月份查看", "按月份查看", "calendar", heightLarge)
					}
					if cal.Clicked() {
						f.calendar = !f.calendar
						if !f.calendar {
							f.month = 0
						}
					}
				} else {
					cal := toneIconAction(c, "calendar-toggle", "按月份查看", "calendar", onCanvas())
					if f.calendar {
						cal.Background(well).TextColor(ink)
					}
					if cal.Clicked() {
						f.calendar = !f.calendar
						if !f.calendar {
							f.month = 0
						}
					}
				}
			}
		})
	})
}

// episodeRow is one row of episodes: cards side by side for a video channel,
// a single list entry for a podcast.
func (a *app) episodeRow(c *ui.Context, show library.Show, items []int, now time.Time, columns int, entry listEntry, row int) {
	if columns == 1 {
		a.episodeListItem(c, show, a.showItems[items[0]], now)
		return
	}
	ui.Row(c).FillWidth().Gap(space4).AlignItems(ui.Start).Padding(space3, 0, space3, 0).Children(func() {
		for column, i := range items {
			if source.IsDouyinSpace(show.FeedURL) {
				a.douyinEpisodeCard(c, show, a.showItems[i], entry, row, column, columns)
			} else {
				a.episodeCard(c, show, a.showItems[i], now, entry, row, column, columns)
			}
		}
		// Short rows keep their cells as wide as the others.
		for range columns - len(items) {
			ui.Box(c).Grow(1).Basis(0)
		}
	})
}

// episodeListItem is a podcast episode as a card of its own: rounded
// artwork, date, title, description and where it stands, with room between
// it and the next card. The card is the button that opens the episode; the
// download of one that is not in the library stays beside it, inset into
// the card's top corner in line with the date.
func (a *app) episodeListItem(c *ui.Context, show library.Show, item library.ShowItem, now time.Time) {
	idx := a.libraryIndexOf(item)
	imported := idx >= 0
	focused := item.GUID == a.showFocus
	box := ui.Box(c.Key("show-item-"+item.GUID)).FillWidth().Padding(0, 0, space3, 0)
	box.Children(func() {
		cardRad := radiusCard
		if vibrantOn {
			cardRad = 20
		}
		card := softCard(ui.ButtonBase(c.Key("episode-" + item.GUID)).FillWidth().Padding(space4).Radius(cardRad).Label(item.Title).Transition(colorTransition))
		cardHovered := card.Hovered()
		cardPressed := card.Pressed()
		switch {
		case focused:
			card.Background(well).Border(2, accent)
		case cardPressed:
			card.Background(pressed)
		case cardHovered:
			if vibrantOn {
				card.Border(1, accent)
			} else {
				card.Background(well)
			}
		}
		card.Children(func() {
			row := ui.Row(c).FillWidth().Gap(space4).AlignItems(ui.Center)
			if !imported {
				row.Padding(0, heightLarge, 0, 0)
			}
			row.Children(func() {
				a.framedThumb(c, itemThumb(&show, item), "headphones", episodeArtwork, episodeArtwork, episodeArtworkRadius)
				ui.Column(c).Grow(1).MinWidth(0).Gap(space2).Children(func() {
					if line := a.episodeLine(item, now, true); line != "" {
						caption(c, line).Bold()
					}
					ui.Text(c, item.Title).FontSize(fontTitle).Bold().LineHeight(lineHeight).MaxLines(2)
					if text, aiMade := a.itemBlurb(show, item); text != "" {
						if aiMade {
							text = "AI 摘要 · " + text
						}
						note(c, text).MaxLines(2)
					}
					ui.Row(c).Gap(space1).Padding(space1, 0, 0, 0).AlignItems(ui.Center).Children(func() {
						a.focusTag(c, item)
						for _, tag := range a.itemTags(item, imported) {
							episodeTagPill(c, tag)
						}
					})
					a.downloadLine(c, show, item)
					if fraction := a.progressFraction(idx); fraction > 0 {
						progressBar(c, fraction)
					}
				})
				if imported {
					openBadge := ui.Box(c.Key("episode-open-"+item.GUID)).Size(heightControl, heightControl).Radius(999).Center().Shrink(0).Transition(colorTransition)
					if vibrantOn {
						iconFg := vibrantSecondaryText()
						if cardHovered || cardPressed || focused {
							applyVibrantPrimaryCircle(openBadge, cardPressed)
							iconFg = onAccent
						} else {
							applyVibrantSecondary(openBadge, false, false)
						}
						openBadge.Children(func() {
							ui.Icon(c, icons["chevron"]).Size(15, 15).TextColor(iconFg)
						})
					} else {
						openBadge.Radius(heightControl / 2).Background(well).Children(func() {
							ui.Icon(c, icons["chevron"]).Size(14, 14).TextColor(muted)
						})
					}
				}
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
			a.downloadControl(c, show, item).Absolute().Top(space4).Right(space4)
		}
	})
}

// episodeArtwork is the side of a list episode's picture and its corner: a
// softer cut than a control's, as artwork takes in the system lists.
const (
	episodeArtwork       float32 = 88
	episodeArtworkRadius float32 = 12
)

// episodeTagPill is one fact about an episode (视频, 音频, 已下载): a colorful
// rounded pill in vibrant mode, or a quiet gray capsule in classic mode.
func episodeTagPill(c *ui.Context, tag string) {
	if vibrantOn {
		bg, fg := vibrantLavender, vibrantViolet
		switch {
		case strings.Contains(tag, "已下载") || strings.Contains(tag, "已看") || strings.Contains(tag, "已学"):
			bg, fg = ui.Hex("#ECFDF5"), ui.Hex("#047857")
		case strings.Contains(tag, "视频"):
			bg, fg = ui.Hex("#EFF6FF"), ui.Hex("#0284C7")
		case strings.Contains(tag, "字幕"):
			bg, fg = ui.Hex("#FFF7ED"), ui.Hex("#EA580C")
		}
		if appDark {
			bg = withAlpha(fg, .18)
			fg = mix(fg, ui.Hex("#FFFFFF"), .45)
		}
		ui.Row(c).Padding(3, 10).Radius(999).Background(bg).Children(func() {
			ui.Text(c, tag).FontSize(11).Bold().TextColor(fg).SingleLine()
		})
		return
	}
	ui.Text(c, tag).FontSize(fontCaption).TextColor(muted).Padding(2, space2).Background(well).Radius(radiusControl).SingleLine()
}

// episodeCard is one episode: its picture with progress, title, and how often
// and when it was published. Clicking opens its study page at once, whether it
// is in the library or still to be downloaded (studyNow); the download icon at
// the corner only prepares it in the background.
func (a *app) episodeCard(c *ui.Context, show library.Show, item library.ShowItem, now time.Time, entry listEntry, row, column, columns int) {
	idx := a.libraryIndexOf(item)
	imported := idx >= 0
	box := entry.apply(ui.Box(c.Key("show-item-"+item.GUID)).Grow(1).Basis(0), row, column, columns)
	box.Children(func() {
		cardRad := radiusCard
		cardPad := space2
		if vibrantOn {
			cardRad = 20
			cardPad = 12
		}
		card := softCard(ui.ButtonBase(c.Key("episode-" + item.GUID)).FillWidth().Padding(cardPad).Radius(cardRad).Label(item.Title).Transition(colorTransition))
		if item.GUID == a.showFocus {
			card.Background(well).Border(2, accent)
		} else if card.Hovered() {
			if vibrantOn {
				card.Border(1.5, accent).Shadow(0, 12, 28, 0, withAlpha(accent, .14))
			} else {
				card.Background(well)
			}
		}
		card.Children(func() {
			ui.Column(c).FillWidth().Gap(space2).Children(func() {
				a.wideThumb(c, itemThumb(&show, item), "headphones", a.progressFraction(idx), durationText(a.itemSeconds(item)))
				ui.Text(c, item.Title).FontSize(fontBody).Bold().LineHeight(lineHeight).MaxLines(2).TextAlign(ui.Start)
				if line := a.episodeLine(item, now, false); line != "" {
					ui.Text(c, line).FontSize(fontCaption).TextColor(muted).MaxLines(1)
				}
				ui.Row(c).Gap(space1).Children(func() {
					a.focusTag(c, item)
					for _, tag := range a.itemTags(item, imported) {
						episodeTagPill(c, tag)
					}
				})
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
			a.downloadControl(c, show, item).Absolute().Top(space3).Right(space3)
		}
	})
}

// progressFraction is how far into its sentences an imported episode is; zero
// for one that is not imported.
func (a *app) progressFraction(libraryIdx int) float32 {
	if libraryIdx < 0 {
		return 0
	}
	done, total := progressOf(a.items[libraryIdx])
	if total == 0 {
		return 0
	}
	return float32(done) / float32(total)
}

// wideThumb is a 16:9 picture that fills the width it is given, with a thin
// progress bar along its foot when progress is above zero, and the episode's
// length over its corner when known. It sits inside a grid card (radiusCard
// with space2 of padding), so its own corner is radiusControl: the two
// corners run parallel instead of one bulging inside the other.
func (a *app) wideThumb(c *ui.Context, url, iconName string, progress float32, length string) {
	rad := radiusControl
	if vibrantOn {
		// Concentric with the card's 20px radius and 12px padding: 20 - 12 = 8.
		rad = 8
	}
	frame := ui.Box(c).FillWidth().AspectRatio(stageRatio).Radius(rad).Background(well).Clip().Center()
	load := a.thumbImage
	if source.IsNCEImage(url) || source.IsVOALLEImage(url) {
		load = a.orderedThumbImage // built-in course pictures arrive one by one
	}
	frame.Children(func() {
		if bmp := load(url); bmp != nil {
			ui.Box(c.Key("thumb-image")).Fill().Transition(thumbFade).Children(func() {
				ui.Image(c, bmp).Fill().Fit(ui.Cover)
			})
		} else {
			ui.Icon(c, icons[iconName]).Size(20, 20).TextColor(muted)
		}
		durationBadge(c, length)
		if progress > 0 {
			ui.Box(c.Key("thumb-progress")).Absolute().Left(0).Right(0).Bottom(0).Height(3).Children(func() {
				progressBar(c, progress)
			})
		}
	})
}

// episodeLine is the grey line under a title: views and age, led by the length
// when withLength is set (a card shows its length on the picture instead).
func (a *app) episodeLine(item library.ShowItem, now time.Time, withLength bool) string {
	var parts []string
	if d := durationText(a.itemSeconds(item)); withLength && d != "" {
		parts = append(parts, d)
	}
	if v := viewsText(item.Views); v != "" {
		parts = append(parts, v)
	}
	if t, ok := published(item); ok {
		parts = append(parts, agoText(t, now))
	}
	return strings.Join(parts, " · ")
}

// focusTag marks the episode the page was opened for: a dark pill ahead of
// the other tags, which is all the colour this interface has.
func (a *app) focusTag(c *ui.Context, item library.ShowItem) {
	if item.GUID == a.showFocus {
		ui.Text(c.Key("focus-tag"), "刚粘贴的").FontSize(fontCaption).Bold().TextColor(onAccent).Padding(2, space2).Background(accent).Radius(radiusControl).SingleLine()
	}
}

// itemTags adds the pending state to an item whose metadata has not arrived.
func (a *app) itemTags(item library.ShowItem, imported bool) []string {
	tags := a.episodeTags(item, imported)
	if !imported && biliItemPending(item) {
		tags = append(tags, "待补全")
	}
	return tags
}

func (a *app) episodeTags(item library.ShowItem, imported bool) []string {
	var tags []string
	if isVideo(item) {
		tags = append(tags, "视频")
	} else {
		tags = append(tags, "音频")
	}
	if item.TranscriptURL != "" {
		tags = append(tags, "含字幕")
	}
	if imported {
		tags = append(tags, "已下载")
	}
	return tags
}
