package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/assistant"
	"earloop/internal/providers"
	"earloop/internal/study"

	"github.com/egoist/mygo/ui"
)

const (
	summaryTabNotes = iota
	summaryTabWorksheet
)

const (
	summaryFilterAll = iota
	summaryFilterWords
	summaryFilterExpressions
	summaryFilterLong
	summaryFilterListening
	summaryFilterCount
)

var summaryFilterNames = [summaryFilterCount]string{
	summaryFilterAll:         "全部",
	summaryFilterWords:       "词汇",
	summaryFilterExpressions: "表达",
	summaryFilterLong:        "长难句",
	summaryFilterListening:   "听音难点",
}

func (o *overviewState) totalCount() int {
	if o.data == nil {
		return 0
	}
	return len(o.data.KeyWords) + len(o.data.HardWords) + len(o.data.TechnicalWords) +
		len(o.data.LongSentences) + len(o.data.Collocations) + len(o.data.Informal) + len(o.data.Listening)
}

func (a *app) openSummary() {
	if a.item() == nil {
		return
	}
	if a.page != pageSummary {
		a.overview.summaryFrom = a.page
	}
	a.overview.summaryTab = summaryTabNotes
	a.page = pageSummary
	a.pageSwapped = true
	a.syncOverview()
}

func (a *app) openSummaryWorksheet() {
	if a.item() == nil {
		return
	}
	if a.page != pageSummary {
		a.overview.summaryFrom = a.page
	}
	a.overview.summaryTab = summaryTabWorksheet
	a.page = pageSummary
	a.pageSwapped = true
}

func (a *app) closeSummary() {
	a.stopWordAudio()
	a.cancelSummaryVoice()
	back := a.overview.summaryFrom
	if back == pageSummary || back == 0 && a.item() != nil {
		back = pageStudy
	}
	a.page = back
	a.pageSwapped = true
}

func (a *app) summaryJumpToLine(index int) {
	if index < 0 {
		return
	}
	a.stopWordAudio()
	a.cancelSummaryVoice()
	a.page = pageStudy
	a.pageSwapped = true
	a.seek(index, true)
}

type summaryCounts struct {
	all, words, exprs, long, listening, missed int
}

type summaryEntryItem struct {
	kind overviewKind
	card overviewCard
}

func (a *app) summaryBuckets(o *overviewState, missed map[int]map[string]bool) (summaryCounts, []summaryEntryItem, []summaryEntryItem, []summaryEntryItem, []summaryEntryItem) {
	var counts summaryCounts
	var words, exprs, long, listening []summaryEntryItem
	if o.data == nil {
		return counts, words, exprs, long, listening
	}
	for _, kind := range overviewKinds {
		cards := a.overviewCards(o, kind.key, missed)
		for _, card := range cards {
			item := summaryEntryItem{kind: kind, card: card}
			if card.missed {
				counts.missed++
			}
			switch kind.key {
			case "key_words", "hard_words", "technical_words":
				words = append(words, item)
			case "collocations", "informal":
				exprs = append(exprs, item)
			case "long_sentences":
				long = append(long, item)
			case "listening":
				listening = append(listening, item)
			}
		}
	}
	counts.words = len(words)
	counts.exprs = len(exprs)
	counts.long = len(long)
	counts.listening = len(listening)
	counts.all = counts.words + counts.exprs + counts.long + counts.listening
	return counts, words, exprs, long, listening
}

// summaryPage renders the full-width 本期总结 detail view matching Figma artboards
// 19 (54:2) and 20 (57:2): floating capsule header, hero episode card, category
// count pills, airy softCard grids, and annotated long-sentence/listening cards.
func (a *app) summaryPage(c *ui.Context) {
	if a.item() == nil {
		a.closeSummary()
		return
	}
	o := a.syncOverview()
	a.syncOverviewLinkCounts(o)
	ep := a.item().Episode
	hasWorksheet := a.worksheetOffered()
	hasPractice := !hasWorksheet && o.data != nil && len(o.data.Questions) > 0
	if !hasWorksheet && !hasPractice {
		o.summaryTab = summaryTabNotes
	}
	if a.shortcutPressed(c, scPlay) && a.player != nil && a.player.Ready() && a.media == mediaUsable {
		a.togglePlay()
	}

	ui.Column(c.Key("summary-page")).FillWidth().Grow(1).MinHeight(0).Children(func() {
		a.summaryTopBar(c, o, ep, hasWorksheet, hasPractice)

		if o.summaryTab == summaryTabWorksheet && hasWorksheet {
			ui.Column(c.Key("summary-worksheet-wrap")).FillWidth().Grow(1).MinHeight(0).Padding(space2, vibrantPageInset(c), space5, vibrantPageInset(c)).Children(func() {
				card := softCard(ui.Column(c).FillWidth().Grow(1).MinHeight(0).Padding(space4, space5).Radius(24))
				card.Children(func() { a.worksheetPane(c) })
			})
			return
		}
		if o.summaryTab == summaryTabWorksheet && hasPractice {
			a.summaryPracticePane(c, o)
			return
		}

		ui.Scroll(c.Key("summary-scroll")).FillWidth().Grow(1).Children(func() {
			ui.Column(c.Key("summary-body")).FillWidth().Padding(space2, vibrantPageInset(c), space5, vibrantPageInset(c)).Gap(space4).Children(func() {
				if o.data == nil {
					a.summaryHeroCard(c, o, ep, summaryCounts{}, hasWorksheet, hasPractice)
					a.summaryMissingState(c, o)
					return
				}
				missed := a.overviewMissedWords()
				counts, words, exprs, long, listening := a.summaryBuckets(o, missed)
				if o.summaryFilter == summaryFilterAll {
					a.summaryHeroCard(c, o, ep, counts, hasWorksheet, hasPractice)
					a.summaryGistOutlineCard(c, o, ep)
				}
				a.summaryFilterBar(c, o, counts)

				switch o.summaryFilter {
				case summaryFilterWords:
					a.summarySectionHeading(c, "重点与难点词汇", counts.words)
					a.summaryCardGrid(c, "summary-words", words)
				case summaryFilterExpressions:
					a.summarySectionHeading(c, "精选表达", counts.exprs)
					a.summaryCardGrid(c, "summary-exprs", exprs)
				case summaryFilterLong:
					a.summarySectionHeading(c, "长难句拆解", counts.long)
					a.summaryLongSentences(c, long)
				case summaryFilterListening:
					a.summarySectionHeading(c, "听音难点", counts.listening)
					a.summaryListeningGrid(c, listening)
				default:
					if len(words) > 0 {
						a.summarySectionHeading(c, "重点与难点词汇", counts.words)
						a.summaryCardGrid(c, "summary-all-words", words)
					}
					if len(exprs) > 0 {
						a.summarySectionHeading(c, "精选表达", counts.exprs)
						a.summaryCardGrid(c, "summary-all-exprs", exprs)
					}
					if len(long) > 0 {
						a.summarySectionHeading(c, "长难句拆解", counts.long)
						a.summaryLongSentences(c, long)
					}
					if len(listening) > 0 {
						a.summarySectionHeading(c, "听音难点", counts.listening)
						a.summaryListeningGrid(c, listening)
					}
				}
			})
		})
	})
}

func (a *app) summaryTopBar(c *ui.Context, o *overviewState, ep study.Episode, hasWorksheet, hasPractice bool) {
	gutter := float32(0)
	title := "本期总结"
	if o.summaryTab == summaryTabNotes && o.summaryFilter != summaryFilterAll {
		title = ep.Title
	}
	windowChrome(c.Key("summary-top-bar"), navigationChrome, gutter, func() {
		start := func() {
			bk := ui.ButtonBase(c.Key("summary-back")).Label("返回播放").Height(32).Padding(0, 12).Gap(6).Radius(999).TextColor(ink).Shrink(0)
			bkBg := well
			if vibrantOn && !appDark {
				bkBg = ui.Hex("#F4F1FC")
			} else if appDark {
				bkBg = withAlpha(ui.Hex("#FFFFFF"), .10)
			}
			bk.Background(bkBg)
			if bk.Hovered() {
				bk.Background(pressed)
			}
			pressFeedback(bk, bk.Pressed())
			if a.withShortcut(bk, scBack, "返回播放").Children(func() {
				icon(c, "back", 13)
				ui.Text(c, "返回播放").FontSize(12).Bold().SingleLine()
			}).Clicked() {
				a.closeSummary()
			}
			ui.Text(c, title).FontSize(15).Bold().SingleLine().Shrink(1).MinWidth(0).MaxWidth(340).Tooltip(title)
		}
		var middle func()
		if hasWorksheet || hasPractice {
			middle = func() {
				var secondLabel string
				if hasWorksheet {
					secondLabel = "课后练习"
					if a.worksheet.sheet != nil {
						secondLabel = fmt.Sprintf("课后练习 · %d 题", a.worksheet.sheet.Total())
					}
				} else {
					secondLabel = fmt.Sprintf("复述与思考 · %d 题", len(o.data.Questions))
				}
				trackBg := well
				if vibrantOn && !appDark {
					trackBg = ui.Hex("#F3F0FA")
				} else if appDark {
					trackBg = withAlpha(ui.Hex("#FFFFFF"), .08)
				}
				ui.Row(c.Key("summary-tabs")).Padding(4).Gap(4).Radius(999).Background(trackBg).Shrink(0).Children(func() {
					for i, name := range []string{"总结笔记", secondLabel} {
						active := o.summaryTab == i
						b := ui.ButtonBase(c.Key(fmt.Sprintf("summary-tab-%d", i))).Label(name).Height(28).Padding(0, 14).Radius(999).Shrink(0).Transition(colorTransition)
						if active {
							if vibrantOn {
								b.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF"))
							} else {
								b.Background(accent).TextColor(onAccent)
							}
						} else {
							b.TextColor(muted)
							if b.Hovered() {
								b.TextColor(ink)
							}
						}
						if b.Children(func() { ui.Text(c, name).FontSize(12).Bold().SingleLine() }).Clicked() {
							o.summaryTab = i
						}
					}
				})
			}
		}
		end := func() {
			if o.summaryTab == summaryTabNotes && o.summaryFilter != summaryFilterAll {
				ctaLabel := "继续练习"
				if pos := a.item().Session.Position; pos > 0 {
					ctaLabel = "继续练习 · " + clock(pos)
				}
				a.summaryPrimaryPill(c, "summary-top-play", ctaLabel, "play", 34, func() { a.closeSummary() })
			} else if o.data != nil && o.state != noteLoading {
				tagBg := ui.Hex("#F4F1FC")
				if appDark {
					tagBg = withAlpha(ui.Hex("#FFFFFF"), .08)
				}
				ui.Row(c).Padding(5, 10).Radius(999).Background(tagBg).Shrink(0).Children(func() {
					ui.Text(c, "AI 生成 · 已缓存").FontSize(11).Bold().TextColor(muted).SingleLine()
				})
			}
			a.summaryPlaybackPill(c)
			if _, _, err := a.prov.settings.Resolve(providers.TaskOverview); err == nil {
				label := "重新生成"
				if o.state == noteLoading {
					label = "正在生成…"
				}
				b := ui.ButtonBase(c.Key("summary-regenerate")).Label(label).Height(34).Padding(0, 14).Gap(6).Radius(999).Disabled(o.state == noteLoading).Shrink(0)
				bg, fg := vibrantLavender, vibrantViolet
				if !vibrantOn {
					bg, fg = well, ink
				} else if appDark {
					bg, fg = withAlpha(vibrantViolet, .22), ui.Hex("#C4B5FD")
				}
				b.Background(bg).TextColor(fg)
				if b.Hovered() && o.state != noteLoading {
					b.Background(pressed)
				}
				if b.Children(func() {
					if o.state == noteLoading {
						ui.Spinner(c).Size(12, 12)
					} else {
						icon(c, "refresh", 13)
					}
					ui.Text(c, label).FontSize(12).Bold().SingleLine()
				}).Clicked() {
					a.requestOverview(true, o.data != nil)
				}
			}
		}
		subpageHeaderRow(c, "summary-header-row", start, middle, end)
	})
}

func (a *app) summaryPlaybackPill(c *ui.Context) {
	if a.player == nil || !a.player.Ready() || a.media != mediaUsable {
		return
	}
	playing := a.player.Playing()
	label, iconName, tip := "播放", "play", "继续播放"
	if playing {
		label, iconName, tip = "暂停", "pause", "暂停播放"
	}
	b := ui.ButtonBase(c.Key("summary-playback")).Label(tip).Height(34).Padding(0, 14).Gap(6).Radius(999).Shrink(0).Transition(colorTransition)
	bg, fg := well, ink
	if vibrantOn && !appDark {
		bg = ui.Hex("#F4F1FC")
		if playing {
			bg, fg = vibrantLavender, vibrantViolet
		}
	} else if appDark {
		bg = withAlpha(ui.Hex("#FFFFFF"), .10)
		if playing {
			bg, fg = withAlpha(vibrantViolet, .22), ui.Hex("#C4B5FD")
		}
	} else if playing {
		bg, fg = accentSoft, accent
	}
	b.Background(bg).TextColor(fg)
	if b.Hovered() {
		b.Background(pressed)
	}
	pressFeedback(b, b.Pressed())
	if a.withShortcut(b, scPlay, tip).Children(func() {
		icon(c, iconName, 12)
		ui.Text(c, label).FontSize(12).Bold().SingleLine()
	}).Clicked() {
		a.togglePlay()
	}
}

func (a *app) summaryPrimaryPill(c *ui.Context, key, label, iconName string, height float32, onClick func()) {
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(height).Padding(0, 18).Gap(6).Radius(999).Shrink(0).Transition(colorTransition)
	if vibrantOn {
		b.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF")).Shadow(0, 4, 12, 0, withAlpha(vibrantRose, .28))
	} else {
		b.Background(accent).TextColor(onAccent)
	}
	pressFeedback(b, b.Pressed())
	if b.Children(func() {
		if iconName != "" {
			icon(c, iconName, 12)
		}
		ui.Text(c, label).FontSize(13).Bold().SingleLine()
	}).Clicked() {
		onClick()
	}
}

func summaryEpisodeDuration(ep study.Episode) float64 {
	if ep.Pending != nil && ep.Pending.Total > 0 {
		return ep.Pending.Total
	}
	if n := len(ep.Segments); n > 0 && ep.Segments[n-1].End > 0 {
		return ep.Segments[n-1].End
	}
	return 0
}

func (a *app) summaryHeroCard(c *ui.Context, o *overviewState, ep study.Episode, counts summaryCounts, hasWorksheet, hasPractice bool) {
	dur := summaryEpisodeDuration(ep)
	card := softCard(ui.Row(c.Key("summary-hero")).FillWidth().Padding(16, 22).Gap(20).Radius(24).AlignItems(ui.Center))
	card.Children(func() {
		// 16:9 cover thumbnail or vibrant gradient tile
		cover := ui.Box(c.Key("summary-cover")).Size(168, 96).Radius(16).Clip().Shrink(0)
		if thumb := a.episodeThumb(ep); thumb != "" {
			if bmp := a.thumbImageAt(thumb, 480); bmp != nil {
				cover.Children(func() {
					ui.Image(c, bmp).Fill().Fit(ui.Cover)
					if dur > 0 {
						ui.Row(c).Absolute().Right(8).Bottom(8).Padding(2, 8).Radius(999).Background(withAlpha(ui.Hex("#000000"), .52)).Children(func() {
							ui.Text(c, clock(dur)).Font("monospace").FontSize(11).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
						})
					}
				})
			} else {
				summaryCoverPlaceholder(c, cover, ep, dur)
			}
		} else {
			summaryCoverPlaceholder(c, cover, ep, dur)
		}

		// Title, meta and count pills
		ui.Column(c).Grow(1).MinWidth(0).Gap(7).Children(func() {
			ui.Text(c, ep.Title).FontSize(20).Bold().SingleLine().Tooltip(ep.Title)
			meta := sourceLabel(ep)
			if pos := a.item().Session.Position; pos > 0 {
				if meta != "" {
					meta += " · "
				}
				meta += "已练至 " + clock(pos)
			}
			if meta != "" {
				caption(c, meta).FontSize(13).SingleLine()
			}
			if o.data != nil {
				ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
					if counts.words > 0 {
						summaryTintBadge(c, fmt.Sprintf("词汇 %d", counts.words), ui.Hex("#FFF1F2"), ui.Hex("#E11D48"))
					}
					if counts.exprs > 0 {
						summaryTintBadge(c, fmt.Sprintf("表达 %d", counts.exprs), ui.Hex("#ECFDF5"), ui.Hex("#047857"))
					}
					if counts.long > 0 {
						summaryTintBadge(c, fmt.Sprintf("长难句 %d", counts.long), ui.Hex("#EFF6FF"), ui.Hex("#0284C7"))
					}
					if counts.listening > 0 {
						summaryTintBadge(c, fmt.Sprintf("听音难点 %d", counts.listening), ui.Hex("#FFF7ED"), ui.Hex("#EA580C"))
					}
					if counts.missed > 0 {
						summaryTintBadge(c, fmt.Sprintf("听错过 %d 个", counts.missed), badSoft, bad)
					}
				})
			}
		})

		// Right actions
		ui.Row(c).Gap(10).Shrink(0).AlignItems(ui.Center).Children(func() {
			if hasWorksheet || hasPractice {
				actionLabel := "去做课后题"
				if !hasWorksheet {
					actionLabel = "去复述练习"
				}
				b := ui.ButtonBase(c.Key("summary-go-worksheet")).Label(actionLabel).Height(40).Padding(0, 18).Radius(999).Shrink(0)
				bg, fg := vibrantLavender, vibrantViolet
				if !vibrantOn {
					bg, fg = well, ink
				} else if appDark {
					bg, fg = withAlpha(vibrantViolet, .22), ui.Hex("#C4B5FD")
				}
				b.Background(bg).TextColor(fg)
				if b.Hovered() {
					b.Background(pressed)
				}
				if b.Children(func() { ui.Text(c, actionLabel).FontSize(13).Bold().SingleLine() }).Clicked() {
					o.summaryTab = summaryTabWorksheet
				}
			}
			ctaLabel := "继续练习"
			if a.item().Session.Position <= 0 {
				ctaLabel = "开始练习"
			}
			a.summaryPrimaryPill(c, "summary-hero-play", ctaLabel, "play", 40, func() { a.closeSummary() })
		})
	})
}

func summaryCoverPlaceholder(c *ui.Context, cover ui.Element, ep study.Episode, dur float64) {
	cover.LinearGradient(ui.LinearGradient{
		Angle: 135,
		Stops: []ui.GradientStop{
			{Color: ui.Hex("#8F3CD6"), At: 0},
			{Color: ui.Hex("#E8346D"), At: 1},
		},
	}).Children(func() {
		ui.Column(c).Fill().Padding(12, 14).Justify(ui.SpaceBetween).Children(func() {
			src := strings.TrimSpace(sourceLabel(ep))
			if src == "" {
				src = "Earloop"
			}
			ui.Row(c).Padding(2, 8).Radius(999).Background(withAlpha(ui.Hex("#FFFFFF"), .22)).AlignSelf(ui.Start).Children(func() {
				ui.Text(c, src).FontSize(10).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine().MaxWidth(120)
			})
			if dur > 0 {
				ui.Text(c, clock(dur)).Font("monospace").FontSize(11).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine().AlignSelf(ui.End)
			}
		})
	})
}

func summaryTintBadge(c *ui.Context, label string, lightBg, lightFg ui.Color) {
	bg, fg := lightBg, lightFg
	if appDark {
		bg = withAlpha(lightFg, .20)
		fg = mix(lightFg, ui.Hex("#FFFFFF"), .42)
	}
	ui.Row(c).Padding(3, 10).Radius(999).Background(bg).Shrink(0).Children(func() {
		ui.Text(c, label).FontSize(11).Bold().TextColor(fg).SingleLine()
	})
}

func (a *app) summaryFilterBar(c *ui.Context, o *overviewState, counts summaryCounts) {
	vals := [summaryFilterCount]int{counts.all, counts.words, counts.exprs, counts.long, counts.listening}
	if o.summaryFilter != summaryFilterAll && vals[o.summaryFilter] == 0 {
		o.summaryFilter = summaryFilterAll
	}
	ui.Row(c.Key("summary-filter-row")).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		for i, name := range summaryFilterNames {
			if i != summaryFilterAll && vals[i] == 0 {
				continue
			}
			idx := i
			active := o.summaryFilter == idx
			pill := ui.ButtonBase(c.Key(fmt.Sprintf("summary-filter-%d", idx))).Label(name).Height(34).Padding(0, 15).Gap(6).Radius(999).Shrink(0).Transition(colorTransition)
			if active {
				if vibrantOn {
					pill.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF")).Shadow(0, 3, 10, 0, withAlpha(vibrantRose, .26))
				} else {
					pill.Background(accent).TextColor(onAccent)
				}
			} else {
				bg := surface
				if appDark {
					bg = withAlpha(ui.Hex("#FFFFFF"), .07)
				}
				pill.Background(bg).TextColor(ink)
				if vibrantOn {
					pill.Border(1, vibrantBorder())
				} else {
					pill.Border(1, line)
				}
				if pill.Hovered() {
					pill.Background(well)
				}
			}
			pressFeedback(pill, pill.Pressed())
			if pill.Children(func() {
				ui.Text(c, name).FontSize(13).Bold().SingleLine()
				cntCol := muted
				if active {
					cntCol = withAlpha(ui.Hex("#FFFFFF"), .90)
				}
				ui.Text(c, fmt.Sprint(vals[idx])).FontSize(12).Bold().TextColor(cntCol).SingleLine()
			}).Clicked() {
				o.summaryFilter = idx
			}
		}
		ui.Box(c).Grow(1)
		if o.summaryFilter == summaryFilterLong || o.summaryFilter == summaryFilterListening {
			summaryAnnotationLegend(c)
		} else if counts.missed > 0 {
			fg := vibrantViolet
			if !vibrantOn {
				fg = muted
			} else if appDark {
				fg = ui.Hex("#C4B5FD")
			}
			ui.Text(c, "听错过优先排序").FontSize(12).Bold().TextColor(fg).SingleLine()
		}
	})
}

func summaryAnnotationLegend(c *ui.Context) {
	item := func(swatch ui.Color, label string) {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Box(c).Size(12, 12).Radius(4).Background(swatch)
			caption(c, label).FontSize(12).SingleLine()
		})
	}
	ui.Row(c.Key("summary-legend")).Gap(14).AlignItems(ui.Center).Shrink(0).Children(func() {
		item(ui.Hex("#BAE6FD"), "主干")
		item(ui.Hex("#FECDD3"), "易漏从句")
		item(ui.Hex("#DDD6FE"), "路标词")
		item(ui.Hex("#FED7AA"), "连读")
	})
}

func (a *app) summarySectionHeading(c *ui.Context, name string, count int) {
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, name).FontSize(15).Bold().SingleLine()
		caption(c, fmt.Sprint(count)).FontSize(13).Bold().SingleLine()
	})
}

func (a *app) summaryMissingState(c *ui.Context, o *overviewState) {
	softCard(ui.Column(c.Key("summary-missing")).FillWidth().Padding(space5).Radius(24).AlignItems(ui.Center).Gap(space3)).Children(func() {
		a.overviewMissing(c, o)
	})
}

func (a *app) summaryCardGrid(c *ui.Context, key string, items []summaryEntryItem) {
	cols := 3
	if w, _ := c.Size(); w < 1180 {
		cols = 2
	}
	rows := cardRows(len(items), cols)
	ui.Column(c.Key(key)).FillWidth().Gap(14).Children(func() {
		for r, span := range rows {
			cardGrid(c, fmt.Sprintf("%s-row-%d", key, r), cols).Children(func() {
				for _, it := range items[span[0]:span[1]] {
					a.summaryNoteCard(c, it)
				}
			})
		}
	})
}

func summaryKindBadgeColors(key string) (string, ui.Color, ui.Color) {
	switch key {
	case "key_words":
		return "重点词", ui.Hex("#FFF1F2"), ui.Hex("#E11D48")
	case "hard_words":
		return "难点词", ui.Hex("#FFF7ED"), ui.Hex("#EA580C")
	case "technical_words":
		return "专业词", ui.Hex("#EFF6FF"), ui.Hex("#0284C7")
	case "collocations":
		return "固定搭配", ui.Hex("#ECFDF5"), ui.Hex("#047857")
	case "informal":
		return "口语表达", ui.Hex("#F3E8FF"), ui.Hex("#7E22CE")
	default:
		return "要点", ui.Hex("#F4F1FC"), ui.Hex("#5B4CE0")
	}
}

func (a *app) summaryNoteCard(c *ui.Context, item summaryEntryItem) {
	kind, card := item.kind, item.card
	key := "summary-card-" + kind.key + "-" + card.text
	tagLabel, tagBg, tagFg := summaryKindBadgeColors(kind.key)
	el := softCard(ui.Column(c.Key(key)).FillWidth().Padding(16, 20).Radius(20).Gap(10))
	el.Children(func() {
		// Header row: bold term + quiet POS + optional 听错过 + category badge
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, card.text).FontSize(17).Bold().MaxLines(1).Shrink(1).MinWidth(0).Tooltip(card.text)
			if isWordKind(kind.key) && card.typ != "" {
				caption(c, card.typ).FontSize(11).SingleLine().Shrink(0)
			}
			ui.Box(c).Grow(1)
			if card.missed {
				missedChip(c)
			}
			summaryTintBadge(c, tagLabel, tagBg, tagFg)
		})

		// Explanation
		if card.note != "" {
			noteCol := ui.Hex("#4B4666")
			if appDark {
				noteCol = ui.Hex("#D6D1F0")
			}
			ui.Text(c, card.note).FillWidth().FontSize(13).LineHeight(1.5).TextColor(noteCol)
		}

		// Original sentence quote box + monospace timestamp
		if card.source != "" {
			qBg := ui.Hex("#F7F5FF")
			if appDark {
				qBg = withAlpha(ui.Hex("#FFFFFF"), .06)
			}
			ui.Row(c).FillWidth().Padding(8, 12).Radius(12).Background(qBg).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, card.source).Grow(1).MinWidth(0).FontSize(12).LineHeight(1.4).TextColor(muted).MaxLines(2)
				if card.index >= 0 {
					timecode(c, clock(a.item().Episode.Segments[card.index].Start)).Shrink(0)
				}
			})
		}

		// Footer action bar: speaker + play source + optional 另见 N 处 (only n > 0!) + bookmark
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if overviewSpeaks(kind) && a.canSpeak() {
				a.summarySpeakPill(c, key+"-say", kind, card)
			}
			if card.index >= 0 {
				a.summaryPlayPill(c, key+"-play", "原句", card.index, card.text)
			}
			if n := a.overviewEntryLinkCount(kind, card.text); n > 0 {
				origin := a.item().Episode.ID
				b := ui.ButtonBase(c.Key(key+"-links")).Label("跨素材出处 "+card.text).Height(26).Padding(0, 10).Gap(4).Radius(999).Shrink(0)
				bg, fg := ui.Hex("#ECFDF5"), ui.Hex("#047857")
				if appDark {
					bg, fg = withAlpha(fg, .20), mix(fg, ui.Hex("#FFFFFF"), .42)
				}
				b.Background(bg).TextColor(fg)
				if b.Hovered() {
					b.Background(mix(bg, fg, .10))
				}
				if b.Children(func() {
					icon(c, "link", 11)
					ui.Text(c, fmt.Sprintf("另见 %d 处", n)).FontSize(11).Bold().SingleLine()
				}).Clicked() {
					a.openExpressionLinks(card.text, origin)
				}
			}
			ui.Box(c).Grow(1)
			a.summaryBookmarkPill(c, key+"-pick", kind, card)
		})
	})
}

func (a *app) summarySpeakPill(c *ui.Context, key string, kind overviewKind, card overviewCard) {
	id := "overview:" + a.item().Episode.ID + ":" + kind.key + ":" + card.text
	_, playing := a.wordAudioState(id, false)
	noun := "读词"
	if !isWordKind(kind.key) {
		noun = "朗读"
	}
	if playing {
		noun = "停止"
	}
	bg, fg := ui.Hex("#F4F1FC"), ui.Hex("#5B4CE0")
	if !vibrantOn {
		bg, fg = well, ink
	} else if appDark {
		bg, fg = withAlpha(vibrantViolet, .22), ui.Hex("#C4B5FD")
	}
	b := ui.ButtonBase(c.Key(key)).Label("播放"+overviewSpeechNoun(kind)+" "+card.text).Height(26).Padding(0, 10).Gap(4).Radius(999).Background(bg).TextColor(fg).Shrink(0)
	if b.Hovered() {
		b.Background(pressed)
	}
	if b.Children(func() {
		icon(c, "volume", 12)
		ui.Text(c, noun).FontSize(11).Bold().SingleLine()
	}).Clicked() {
		if isWordKind(kind.key) {
			a.speakWordOver(id, card.text)
		} else {
			a.speakPhrase(id, card.text)
		}
	}
}

func (a *app) summaryPlayPill(c *ui.Context, key, label string, index int, text string) {
	seg := a.item().Episode.Segments[index]
	bg := ui.Hex("#F4F1FC")
	if !vibrantOn {
		bg = well
	} else if appDark {
		bg = withAlpha(ui.Hex("#FFFFFF"), .09)
	}
	b := ui.ButtonBase(c.Key(key)).Label("播放原句 "+seg.ID+"："+text).Height(26).Padding(0, 10).Gap(5).Radius(999).Background(bg).TextColor(ink).Shrink(0)
	if b.Hovered() {
		b.Background(pressed)
	}
	if b.Children(func() {
		ui.Icon(c, icons["play"]).Size(10, 10)
		ui.Text(c, label).FontSize(11).Bold().SingleLine()
	}).Clicked() {
		a.summaryJumpToLine(index)
	}
}

func (a *app) summaryBookmarkPill(c *ui.Context, key string, kind overviewKind, card overviewCard) {
	saved := a.overview.picked(kind.key, card.text)
	label, iconName := "收藏"+kind.heading()+" "+card.text, "bookmark"
	if saved {
		label, iconName = "取消收藏"+kind.heading()+" "+card.text, "bookmark-on"
	}
	b := ui.ButtonBase(c.Key(key)).Label(label).Size(28, 28).Radius(999).Shrink(0)
	if saved {
		b.Background(accent).TextColor(onAccent)
	} else {
		bg := ui.Hex("#F4F1FC")
		if !vibrantOn {
			bg = well
		} else if appDark {
			bg = withAlpha(ui.Hex("#FFFFFF"), .09)
		}
		b.Background(bg).TextColor(muted)
		if b.Hovered() {
			b.Background(pressed).TextColor(ink)
		}
	}
	if b.Children(func() { icon(c, iconName, 13) }).Clicked() {
		a.togglePick(kind.key, card)
	}
}

func (a *app) summaryLongSentences(c *ui.Context, items []summaryEntryItem) {
	ui.Column(c.Key("summary-long-list")).FillWidth().Gap(14).Children(func() {
		for idx, item := range items {
			a.summaryLongCard(c, idx+1, item)
		}
	})
}

func (a *app) summaryLongCard(c *ui.Context, num int, item summaryEntryItem) {
	kind, card := item.kind, item.card
	key := fmt.Sprintf("summary-long-%d", num)
	spans := resolvedSentenceSpans(card)
	core, trap, meaning := resolvedSentencePoints(card)
	w, _ := c.Size()
	wide := w >= 1040

	el := softCard(ui.Column(c.Key(key)).FillWidth().Padding(16, 22).Radius(20).Gap(12))
	el.Children(func() {
		// Top row: badge + pattern + play + bookmark
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			summaryTintBadge(c, fmt.Sprintf("长难句 %02d", num), ui.Hex("#EFF6FF"), ui.Hex("#0284C7"))
			if card.pattern != "" {
				summaryTintBadge(c, card.pattern, ui.Hex("#F5F2FF"), ui.Hex("#5B4CE0"))
			}
			ui.Box(c).Grow(1)
			if card.index >= 0 {
				t := clock(a.item().Episode.Segments[card.index].Start)
				a.summaryPlayPill(c, key+"-play", t+" 播放原句", card.index, card.text)
			}
			a.summaryBookmarkPill(c, key+"-pick", kind, card)
		})

		buildEnglish := func() {
			boxBg, boxBorder := ui.Hex("#FAF9FE"), ui.Hex("#EFEBF8")
			if appDark {
				boxBg, boxBorder = withAlpha(ui.Hex("#FFFFFF"), .05), withAlpha(ui.Hex("#FFFFFF"), .10)
			}
			box := ui.Column(c).Padding(12, 14).Radius(14).Background(boxBg).Border(1, boxBorder)
			if wide {
				box.Grow(1).MinWidth(0)
			} else {
				box.FillWidth()
			}
			box.Children(func() {
				annotatedSpanRow(c, spans, 14)
			})
		}

		buildPoints := func() {
			col := ui.Column(c).Gap(8)
			if wide {
				col.Grow(1).MinWidth(0)
			} else {
				col.FillWidth()
			}
			col.Children(func() {
				if core != "" {
					summaryPointRow(c, "主干", ui.Hex("#E0F2FE"), ui.Hex("#0369A1"), core, true)
				}
				if trap != "" {
					summaryPointRow(c, "难点", ui.Hex("#FFE4EA"), ui.Hex("#BE123C"), trap, false)
				}
				if meaning != "" {
					summaryPointRow(c, "意译", ui.Hex("#F3F0FA"), ui.Hex("#645F80"), meaning, false)
				}
			})
		}

		if wide {
			ui.Row(c).FillWidth().Gap(22).AlignItems(ui.Start).Children(func() {
				buildEnglish()
				buildPoints()
			})
		} else {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				buildEnglish()
				buildPoints()
			})
		}
	})
}

func summaryPointRow(c *ui.Context, label string, lightBg, lightFg ui.Color, text string, bold bool) {
	bg, fg := lightBg, lightFg
	if appDark {
		bg = withAlpha(lightFg, .20)
		fg = mix(lightFg, ui.Hex("#FFFFFF"), .42)
	}
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
		ui.Row(c).Width(44).Height(22).Radius(6).Background(bg).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			ui.Text(c, label).FontSize(11).Bold().TextColor(fg).SingleLine()
		})
		t := ui.Text(c, text).Grow(1).MinWidth(0).FontSize(13).LineHeight(1.5)
		if bold {
			t.Bold().TextColor(ink)
		} else {
			t.TextColor(muted)
		}
	})
}

func (a *app) summaryListeningGrid(c *ui.Context, items []summaryEntryItem) {
	cols := 2
	if w, _ := c.Size(); w < 1040 {
		cols = 1
	}
	rows := cardRows(len(items), cols)
	ui.Column(c.Key("summary-listening-grid")).FillWidth().Gap(14).Children(func() {
		for r, span := range rows {
			cardGrid(c, fmt.Sprintf("summary-listen-row-%d", r), cols).Children(func() {
				for _, it := range items[span[0]:span[1]] {
					a.summaryListeningCard(c, it)
				}
			})
		}
	})
}

func (a *app) summaryListeningCard(c *ui.Context, item summaryEntryItem) {
	kind, card := item.kind, item.card
	key := "summary-listen-" + card.text
	tag := card.typ
	if tag == "" {
		tag = "听音"
	}
	tagBg, tagFg := ui.Hex("#FFF7ED"), ui.Hex("#EA580C")
	if tag == "弱读" || tag == "省音" {
		tagBg, tagFg = ui.Hex("#F3E8FF"), ui.Hex("#7E22CE")
	}
	spans := resolvedListeningSpans(card)
	heard, tip := resolvedListeningHeardAndTip(card)

	el := softCard(ui.Column(c.Key(key)).FillWidth().Padding(16, 20).Radius(18).Gap(10))
	el.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			summaryTintBadge(c, tag, tagBg, tagFg)
			if card.missed {
				missedChip(c)
			}
			ui.Box(c).Grow(1)
			if card.index >= 0 {
				t := clock(a.item().Episode.Segments[card.index].Start)
				a.summaryPlayPill(c, key+"-play", t, card.index, card.text)
			}
			a.summaryBookmarkPill(c, key+"-pick", kind, card)
		})

		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			annotatedSpanRow(c, spans, 14)
			if heard != "" {
				ui.Text(c, "→").FontSize(14).Bold().TextColor(muted).SingleLine()
				bg, fg := vibrantLavender, vibrantViolet
				if !vibrantOn {
					bg, fg = well, ink
				} else if appDark {
					bg, fg = withAlpha(vibrantViolet, .22), ui.Hex("#C4B5FD")
				}
				ui.Row(c).Padding(3, 10).Radius(8).Background(bg).Shrink(0).Children(func() {
					ui.Text(c, heard).FontSize(12).Bold().TextColor(fg).SingleLine()
				})
			}
		})

		if tip != "" {
			note(c, tip).FillWidth()
		}
	})
}

func annotatedSpanRow(c *ui.Context, spans []assistant.OverviewSpan, size float32) {
	ui.Row(c).Gap(4).Wrap().AlignItems(ui.Center).Children(func() {
		for _, sp := range spans {
			bg, fg, bold := ui.Color{}, muted, false
			hasBg := false
			switch sp.Kind {
			case "core":
				bg, fg, bold, hasBg = ui.Hex("#E0F2FE"), ui.Hex("#0369A1"), true, true
			case "trap":
				bg, fg, bold, hasBg = ui.Hex("#FFE4EA"), ui.Hex("#BE123C"), true, true
			case "link":
				bg, fg, bold, hasBg = ui.Hex("#EDE9FE"), ui.Hex("#5B21B6"), true, true
			case "sound":
				bg, fg, bold, hasBg = ui.Hex("#FFEDD5"), ui.Hex("#C2410C"), true, true
			case "weak":
				bg, fg, hasBg = ui.Hex("#F1EFF7"), ui.Hex("#7E789B"), true
			case "stress":
				fg, bold = ink, true
			default:
				fg = ui.Hex("#4F496B")
				if appDark {
					fg = ui.Hex("#D6D1F0")
				}
			}
			if appDark && hasBg {
				bg = withAlpha(fg, .22)
				fg = mix(fg, ui.Hex("#FFFFFF"), .42)
			}
			if hasBg {
				ui.Row(c).Padding(2, 6).Radius(6).Background(bg).Shrink(0).Children(func() {
					t := ui.Text(c, sp.Text).FontSize(size).TextColor(fg)
					if bold {
						t.Bold()
					}
				})
			} else {
				t := ui.Text(c, sp.Text).FontSize(size).TextColor(fg)
				if bold {
					t.Bold()
				}
			}
		}
	})
}

// Deterministic fallbacks keep previously cached overviews rich and scannable
// even before the learner clicks 重新生成 to fetch structured spans.
var fallbackLinkWords = map[string]bool{
	"that": true, "and": true, "so": true, "if": true, "when": true,
	"which": true, "because": true, "although": true, "while": true, "but": true,
}

func resolvedSentenceSpans(card overviewCard) []assistant.OverviewSpan {
	if len(card.spans) > 0 {
		return card.spans
	}
	words := strings.Fields(card.text)
	if len(words) == 0 {
		return nil
	}
	var out []assistant.OverviewSpan
	var buf []string
	flush := func() {
		if len(buf) > 0 {
			out = append(out, assistant.OverviewSpan{Text: strings.Join(buf, " "), Kind: "plain"})
			buf = nil
		}
	}
	for _, w := range words {
		clean := strings.ToLower(strings.Trim(w, ".,;:!?\"'()"))
		if fallbackLinkWords[clean] {
			flush()
			out = append(out, assistant.OverviewSpan{Text: w, Kind: "link"})
			continue
		}
		buf = append(buf, w)
	}
	flush()
	return out
}

func resolvedSentencePoints(card overviewCard) (core, trap, meaning string) {
	if card.core != "" || card.trap != "" || card.meaning != "" {
		return card.core, card.trap, card.meaning
	}
	note := strings.TrimSpace(card.note)
	if note == "" {
		return "", "", ""
	}
	// Extract "意思：..." if present (common in existing cached summaries).
	if idx := strings.Index(note, "意思："); idx >= 0 {
		meaning = strings.TrimSpace(note[idx+len("意思："):])
		note = strings.TrimSpace(note[:idx])
	}
	// Extract "主干是...；" if present.
	if strings.HasPrefix(note, "主干是") {
		if sep := strings.IndexAny(note, "；;。"); sep >= 0 {
			core = strings.TrimSpace(strings.TrimPrefix(note[:sep], "主干是"))
			note = strings.TrimSpace(note[sep+len("；"):])
		}
	}
	if note != "" {
		trap = note
	} else if core == "" && meaning == "" {
		trap = card.note
	}
	return core, trap, meaning
}

func resolvedListeningSpans(card overviewCard) []assistant.OverviewSpan {
	if len(card.spans) > 0 {
		return card.spans
	}
	kind := "sound"
	if card.typ == "弱读" || card.typ == "省音" {
		kind = "weak"
	}
	return []assistant.OverviewSpan{{Text: card.text, Kind: kind}}
}

func resolvedListeningHeardAndTip(card overviewCard) (heard, tip string) {
	if card.heard != "" {
		return card.heard, card.note
	}
	note := strings.TrimSpace(card.note)
	for _, marker := range []string{"读成 ", "读成", "听感接近 ", "听感接近"} {
		if idx := strings.Index(note, marker); idx >= 0 {
			rest := strings.TrimSpace(note[idx+len(marker):])
			if end := strings.IndexAny(rest, "，,。；;"); end >= 0 {
				heard = strings.TrimSpace(rest[:end])
			} else {
				heard = rest
			}
			return heard, note
		}
	}
	return "", note
}
