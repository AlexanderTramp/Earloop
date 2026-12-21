package desktop

import (
	"context"
	"fmt"
	"slices"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/ui"
)

// Categories of the 收藏 page.
const (
	collectWords = iota
	collectGrammar
	collectExpressions
	collectDifficulties
	collectCount
)

// collectionNames are the categories' names on the page's switch.
var collectionNames = [collectCount]string{"生词", "语法", "表达", "难点"}

var collectionPickKinds = [collectCount]string{"words", "grammar", "expressions", "difficulties"}

// collectionState is what the 收藏 page keeps, touched on the UI thread only.
type collectionState struct {
	// picks are the entries collected from every episode, by category, read
	// when the page is opened and after an entry is taken back.
	picks      [collectCount][]library.Pick
	loaded     bool
	list       [collectCount]ui.ListState
	links      *expressionLinks
	linkCounts map[string]int
}

// openCollection shows the 收藏 page on a category, reading the collection
// again so the page is current.
func (a *app) openCollection(tab int) {
	a.page, a.collectTab = pageCollection, tab
	a.collection.links = nil
	a.collection.loaded = false
	a.grammar.detail = nil
	a.grammar.book.loaded = false
}

// loadCollection reads the entries collected from every episode. The store is
// asked once per visit, not once per frame.
func (a *app) loadCollection() {
	if a.collection.loaded {
		return
	}
	a.collection.loaded = true
	for tab, kind := range collectionPickKinds {
		picks, err := a.store.AllPicks(kind)
		if err != nil {
			a.reportError("收藏无法读取：" + err.Error())
		}
		a.collection.picks[tab] = picks
	}
	a.collection.linkCounts = map[string]int{}
	exprs := slices.Clone(a.collection.picks[collectExpressions])
	if len(exprs) > 0 && len(a.items) > 1 {
		episodes := make([]study.Episode, len(a.items))
		for i, item := range a.items {
			episodes[i] = item.Episode
			episodes[i].Segments = slices.Clone(item.Episode.Segments)
		}
		var counts map[string]int
		a.background(func() {
			counts = make(map[string]int, len(exprs))
			for _, p := range exprs {
				if n := len(study.ExpressionLinks(p.Text, p.EpisodeID, episodes)); n > 0 {
					counts[pickID(p)] = n
				}
			}
		}, func() {
			a.collection.linkCounts = counts
		})
	}
}

// collectionPage is the 收藏 page: what the learner saved, in one place and
// sorted by what it is: words, grammar analyses, expressions and difficulties.
// Browsing does not change playback.
func (a *app) collectionPage(c *ui.Context) {
	if links := a.collection.links; links != nil {
		a.expressionLinksPage(c, links)
		return
	}
	if detail := a.grammar.detail; detail != nil && a.collectTab == collectGrammar {
		a.grammarDetailPage(c, *detail)
		return
	}
	if vibrantOn {
		a.vibrantCollectionLayout(c)
		return
	}
	listPageColumn(c, "collection-page", func() { a.collectionList(c) })
}

// vibrantCollectionLayout implements Figma 01C · 06 1:1:
// Left column: category pills with counts + 2-column crisp white word/pick cards.
// Right column: floating white "学习成果总览" card with 2 gradient hero stats,
// colorful monthly listening heatmap, and bottom emerald-teal CTA button.
func (a *app) vibrantCollectionLayout(c *ui.Context) {
	a.loadCollection()
	a.loadStars()
	grammar := a.grammarCollection()
	counts := [collectCount]int{collectWords: len(a.words().Words), collectGrammar: len(grammar)}
	for tab, picks := range a.collection.picks {
		counts[tab] += len(picks)
	}
	ui.Row(c.Key("vibrant-collection-shell")).Grow(1).FillWidth().Gap(22).AlignItems(ui.Stretch).Children(func() {
		// Left Column: Category pills + 2-col card deck
		ui.Column(c.Key("collection-left")).Grow(1).MinWidth(0).FillHeight().Gap(space4).Children(func() {
			ui.Row(c.Key("collection-tabs")).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				for i, name := range collectionNames {
					idx := i
					active := a.collectTab == idx
					pill := ui.ButtonBase(c.Key(fmt.Sprintf("collection-pill-%d", idx))).Label(name).
						Height(36).Padding(0, 14).Gap(6).Radius(999).Transition(colorTransition).Shrink(0)
					if active {
						pill.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF")).
							Shadow(0, 3, 0, 0, vibrantRoseLip)
					} else {
						bg := surface
						if appDark {
							bg = withAlpha(ui.Hex("#FFFFFF"), .07)
						}
						if pill.Hovered() {
							bg = well
						}
						pill.Background(bg).Border(1, vibrantBorder()).TextColor(ink)
					}
					pressFeedback(pill, pill.Pressed())
					if pill.Children(func() {
						ui.Text(c, name).FontSize(13).Bold().SingleLine()
						cntCol := muted
						if active {
							cntCol = withAlpha(ui.Hex("#FFFFFF"), .90)
						}
						ui.Text(c, fmt.Sprintf("%d", counts[idx])).FontSize(12).Bold().TextColor(cntCol).SingleLine()
					}).Clicked() {
						a.openCollection(idx)
					}
				}
				ui.Box(c).Grow(1)
				ui.Text(c, "按收藏时间排序").FontSize(12).Bold().TextColor(vibrantViolet).SingleLine()
			})

			tab := a.collectTab
			if counts[tab] == 0 {
				emptyState(c, "bookmark", "还没有收藏的"+collectionNames[tab]+"。", nil)
				return
			}
			var words []wordbook.Word
			if tab == collectWords && len(a.words().Words) > 0 {
				words = a.words().Newest()
			}
			picks := a.collection.picks[tab]
			key := func(i int) string {
				if i < len(picks) {
					return "pick-" + pickID(picks[i])
				}
				i -= len(picks)
				if tab == collectWords {
					return "word-row-" + words[i].ID
				}
				return "grammar-book-" + grammar[i].episode.ID + ":" + grammar[i].segment.ID
			}
			list := &a.collection.list[tab]
			cols := 2
			if w, _ := c.Size(); w < 1180 {
				cols = 1
			}
			rows := cardRows(counts[tab], cols)
			list.Key = func(r int) any { return key(rows[r][0]) }
			staggeredList(c, "collection-list-"+collectionPickKinds[tab], list, len(rows), 0, func(r int, entry listEntry) {
				span := rows[r]
				cardGrid(c, "collection-grid-"+key(span[0]), cols).Children(func() {
					for col, idx := 0, span[0]; idx < span[1]; col, idx = col+1, idx+1 {
						el := entry.apply(softCard(ui.Column(c.Key(key(idx))).FillWidth().Padding(18, 20).Radius(20)), r, col, cols)
						switch {
						case idx < len(picks):
							a.pickRow(c, el, tab, picks[idx])
						case tab == collectWords:
							a.wordRow(c, el, words[idx-len(picks)])
						default:
							a.grammarBookRow(c, el, grammar[idx-len(picks)])
						}
					}
				})
			}).Grow(1).FillWidth()
		})

		// Right Column: Figma 01C · 06 "学习成果总览" Floating White Card
		a.vibrantOutcomesSidebarCard(c)
	})
}

func (a *app) vibrantOutcomesSidebarCard(c *ui.Context) {
	summary := a.outcomeSummary()
	_, due := a.wordProgress(study.ReviewDay(time.Now()))
	now := time.Now()
	month := firstOfMonth(now)
	monthUnits := 0
	for _, week := range monthWeeks(month) {
		for _, day := range week {
			if !day.IsZero() {
				monthUnits += summary.DayOf(day.Format(dayFormat)).Units
			}
		}
	}
	card := ui.Column(c.Key("vibrant-outcomes-card")).Width(388).Shrink(0).FillHeight().
		Padding(24).Gap(18).Radius(26).Justify(ui.SpaceBetween)
	softCard(card)
	card.Children(func() {
		ui.Column(c).FillWidth().Gap(18).Children(func() {
			// Header
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "学习成果总览").FontSize(22).Bold().SingleLine()
				ui.Box(c).Grow(1)
				homeTextLink(c, "open-full-profile", "详细报表", "查看详细学习成果", func() { a.page = pageProfile })
			})

			// 2 Vibrant Gradient Hero Stat Cards
			ui.Row(c).FillWidth().Gap(14).Children(func() {
				ui.Column(c.Key("outcomes-days")).Grow(1).Basis(0).Padding(16, 18).Gap(4).Radius(18).
					LinearGradient(vibrantPrimaryGrad(135)).TextColor(ui.Hex("#FFFFFF")).
					Shadow(0, 10, 22, 0, withAlpha(vibrantRose, .22)).Children(func() {
					ui.Text(c, fmt.Sprintf("%d 天", summary.LearningDays)).FontSize(28).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
					ui.Text(c, "学习天数").FontSize(12).Bold().TextColor(withAlpha(ui.Hex("#FFFFFF"), .88)).SingleLine()
				})
				ui.Column(c.Key("outcomes-words")).Grow(1).Basis(0).Padding(16, 18).Gap(4).Radius(18).
					LinearGradient(vibrantTealBlueGrad(135)).TextColor(ui.Hex("#FFFFFF")).
					Shadow(0, 10, 22, 0, withAlpha(vibrantBlue, .22)).Children(func() {
					ui.Text(c, fmt.Sprintf("%d", summary.MasteredWords)).FontSize(28).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
					ui.Text(c, "已掌握词数").FontSize(12).Bold().TextColor(withAlpha(ui.Hex("#FFFFFF"), .88)).SingleLine()
				})
			})

			// Monthly Listening Heatmap Calendar Box
			calBg := ui.Hex("#F8F6FF")
			if appDark {
				calBg = withAlpha(ui.Hex("#FFFFFF"), .05)
			}
			ui.Column(c.Key("outcomes-heatmap-box")).FillWidth().Padding(16).Gap(12).Radius(20).Background(calBg).Border(1, vibrantBorder()).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("%d 年 %d 月精听日历", month.Year(), int(month.Month()))).FontSize(14).Bold().SingleLine()
					ui.Box(c).Grow(1)
					ui.Text(c, fmt.Sprintf("本月 %d 句", monthUnits)).FontSize(12).Bold().TextColor(ui.Hex("#059669")).SingleLine()
				})
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					for w, week := range monthWeeks(month) {
						ui.Row(c.Key(fmt.Sprintf("hm-w-%d", w))).FillWidth().Gap(8).Children(func() {
							for dIdx, day := range week {
								cell := ui.Box(c.Key(fmt.Sprintf("hm-%d-%d", w, dIdx))).Grow(1).Basis(0).Height(38).Radius(10)
								if day.IsZero() {
									cell.Opacity(0)
									continue
								}
								vol, _ := outcomeDayVolume(summary.DayOf(day.Format(dayFormat)))
								lvl := outcomeLevel(vol)
								switch lvl {
								case 0:
									bg := ui.Hex("#E6E1F7")
									if appDark {
										bg = withAlpha(ui.Hex("#FFFFFF"), .08)
									}
									cell.Background(bg)
								case 1:
									cell.Background(ui.Hex("#7DD3FC"))
								case 2:
									cell.Background(ui.Hex("#00D69F"))
								default:
									cell.LinearGradient(vibrantPrimaryGrad(135))
								}
							}
						})
					}
				})
			})
		})

		// Bottom Full-Width Glossy Emerald-Teal CTA
		ctaLabel := "开启生词专项刷卡 →"
		ctaAction := func() { a.page = pageProfile }
		if len(due) > 0 {
			ctaLabel = fmt.Sprintf("开启生词专项刷卡 (%d) →", len(due))
			ctaAction = func() { a.startWordReview(due) }
		}
		cta := ui.ButtonBase(c.Key("outcomes-cta")).Label(ctaLabel).FillWidth().Height(44).Radius(999).
			LinearGradient(ui.LinearGradient{
				Angle: 135,
				Stops: []ui.GradientStop{{Color: ui.Hex("#10B981"), At: 0}, {Color: ui.Hex("#059669"), At: 1}},
			}).TextColor(ui.Hex("#FFFFFF")).Shadow(0, 6, 18, 0, withAlpha(ui.Hex("#059669"), .30))
		pressFeedback(cta, cta.Pressed())
		if cta.Children(func() {
			ui.Text(c, ctaLabel).FontSize(14).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
		}).Clicked() {
			ctaAction()
		}
	})
}

func (a *app) collectionList(c *ui.Context) {
	a.loadCollection()
	grammar := a.grammarCollection()
	counts := [collectCount]int{collectWords: len(a.words().Words), collectGrammar: len(grammar)}
	for tab, picks := range a.collection.picks {
		counts[tab] += len(picks)
	}
	ui.Row(c.Key("collection-tabs")).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
		heading := "收藏"
		if vibrantOn {
			heading = "生词宝库"
		}
		ui.Text(c, heading).FontSize(fontHeading).LetterSpacing(trackingFor(fontHeading, heading)).Bold().SingleLine()
		if vibrantOn {
			button(c, "collection-open-profile", "学习成果", "star", secondaryButton).Height(34).OnClick(func() {
				a.page = pageProfile
			})
		}
		ui.Box(c).Grow(1)
		if clicked := headerSegmented(c, "collection-switch", collectionNames[:], a.collectTab); clicked >= 0 && clicked != a.collectTab {
			a.openCollection(clicked)
		}
	})
	tab := a.collectTab
	if vibrantOn {
		a.vibrantCollectionBanner(c)
	}
	if counts[tab] == 0 {
		emptyState(c, "bookmark", "还没有收藏的"+collectionNames[tab]+"。", nil)
		return
	}
	var words []wordbook.Word
	if tab == collectWords && len(a.words().Words) > 0 {
		if !vibrantOn {
			a.wordBookHeading(c)
		}
		words = a.words().Newest()
	}
	picks := a.collection.picks[tab]
	// Keep one scroll position per category. Overview excerpts and the
	// learner's review words or full analyses have different actions.
	key := func(i int) string {
		if i < len(picks) {
			return "pick-" + pickID(picks[i])
		}
		i -= len(picks)
		if tab == collectWords {
			return "word-row-" + words[i].ID
		}
		return "grammar-book-" + grammar[i].episode.ID + ":" + grammar[i].segment.ID
	}
	list := &a.collection.list[tab]
	if vibrantOn {
		cols := a.cardColumns(c, 420, 2)
		rows := cardRows(counts[tab], cols)
		list.Key = func(r int) any { return key(rows[r][0]) }
		staggeredList(c, "collection-list-"+collectionPickKinds[tab], list, len(rows), 0, func(r int, entry listEntry) {
			span := rows[r]
			cardGrid(c, "collection-grid-"+key(span[0]), cols).Children(func() {
				for col, idx := 0, span[0]; idx < span[1]; col, idx = col+1, idx+1 {
					el := entry.apply(softCard(ui.Column(c.Key(key(idx))).FillWidth().Padding(18, 20).Radius(20)), r, col, cols)
					switch {
					case idx < len(picks):
						a.pickRow(c, el, tab, picks[idx])
					case tab == collectWords:
						a.wordRow(c, el, words[idx-len(picks)])
					default:
						a.grammarBookRow(c, el, grammar[idx-len(picks)])
					}
				}
			})
		}).Grow(1).FillWidth()
		return
	}
	list.Key = func(i int) any { return key(i) }
	staggeredList(c, "collection-list-"+collectionPickKinds[tab], list, counts[tab], 0, func(i int, entry listEntry) {
		entry.apply(ui.Column(c.Key(key(i))).FillWidth(), i, 0, 1).Children(func() {
			el := ui.Column(c).FillWidth().Padding(space3, 0)
			switch {
			case i < len(picks):
				a.pickRow(c, el, tab, picks[i])
			case tab == collectWords:
				a.wordRow(c, el, words[i-len(picks)])
			default:
				a.grammarBookRow(c, el, grammar[i-len(picks)])
			}
			if i+1 < counts[tab] {
				divider(c)
			}
		})
	}).Grow(1).FillWidth()
}

// pickID identifies a collected entry.
func pickID(p library.Pick) string { return p.Kind + ":" + p.EpisodeID + ":" + p.Text }

// pickRow is one collected entry: the card of the study page's overview, the
// button that takes it back in its corner, and the sentence it came from with
// the means to hear it.
func (a *app) pickRow(c *ui.Context, el ui.Element, tab int, p library.Pick) {
	kind := overviewKinds[0]
	for _, k := range overviewKinds {
		if k.key == p.Kind {
			kind = k
		}
	}
	var episode study.Episode
	var seg study.Segment
	known := false
	if i := a.itemIndex(p.EpisodeID); i >= 0 {
		episode = a.items[i].Episode
		if p.Source != nil {
			seg, known = *p.Source, true
		}
		for _, s := range episode.Segments {
			if p.SegmentID != "" && s.ID == p.SegmentID && (p.Source == nil || s.Text == p.Source.Text) {
				seg, known = s, true
				break
			}
		}
	}
	at := ""
	if known {
		at = clock(seg.Start)
	}
	el.Gap(space2).Children(func() {
		if vibrantOn {
			pillBg, pillFg, pillLabel := vibrantLavender, vibrantViolet, collectionNames[tab]
			switch tab {
			case collectWords:
				pillBg, pillFg, pillLabel = ui.Hex("#FFF1F2"), ui.Hex("#E11D48"), "重点生词"
			case collectExpressions:
				pillBg, pillFg, pillLabel = ui.Hex("#ECFDF5"), ui.Hex("#047857"), "地道表达"
			case collectGrammar:
				pillBg, pillFg, pillLabel = ui.Hex("#EFF6FF"), ui.Hex("#0284C7"), "语法要点"
			case collectDifficulties:
				pillBg, pillFg, pillLabel = ui.Hex("#FFF7ED"), ui.Hex("#EA580C"), "听力难点"
			}
			if appDark {
				pillBg = withAlpha(pillFg, .18)
				pillFg = mix(pillFg, ui.Hex("#FFFFFF"), .42)
			}
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, p.Text).FontSize(18).Bold().Grow(1).MinWidth(0).MaxLines(2).TextAlign(ui.Start)
				ui.Row(c).Padding(3, 10).Radius(999).Background(pillBg).Shrink(0).Children(func() {
					ui.Text(c, pillLabel).FontSize(11).Bold().TextColor(pillFg).SingleLine()
				})
				if iconAction(c, "pick-remove-"+pickID(p), "取消收藏"+collectionNames[tab]+" "+p.Text, "trash").Size(24, 24).Clicked() {
					a.removePick(p)
				}
			})
			if p.Note != "" {
				noteCol := ui.Hex("#4B4666")
				if appDark {
					noteCol = ui.Hex("#D6D1F0")
				}
				ui.Text(c, p.Note).FillWidth().FontSize(13).LineHeight(1.45).TextColor(noteCol)
			}
			if known {
				qBg := ui.Hex("#F8F6FF")
				if appDark {
					qBg = withAlpha(ui.Hex("#FFFFFF"), .05)
				}
				ui.Column(c).FillWidth().Padding(10, 12).Radius(14).Background(qBg).Gap(4).Children(func() {
					a.pickSource(c, p, episode, seg)
					if episode.Title != "" {
						caption(c, episode.Title+" · "+at).SingleLine()
					}
				})
			} else if episode.Title != "" {
				caption(c, episode.Title).SingleLine()
			}
			if tab == collectExpressions {
				if n := a.collection.linkCounts[pickID(p)]; n > 0 {
					button(c, "expression-links-"+pickID(p), fmt.Sprintf("另见 %d 处", n), "", secondaryButton).
						Label("跨素材出处 " + p.Text).OnClick(func() { a.openExpressionLinks(p.Text, p.EpisodeID) })
				}
			}
			return
		}
		cardBody(c, kind, overviewCard{text: p.Text, note: p.Note, typ: p.Type, index: -1}, at, pickButtonSize)
		if known {
			a.pickSource(c, p, episode, seg)
		}
		if episode.Title != "" {
			caption(c, episode.Title).SingleLine()
		}
		if tab == collectExpressions {
			button(c, "expression-links-"+pickID(p), "跨素材出处", "", secondaryButton).
				Label("跨素材出处 " + p.Text).OnClick(func() { a.openExpressionLinks(p.Text, p.EpisodeID) })
		}
		rightOff, topOff := float32(0), space3
		if vibrantOn {
			rightOff, topOff = space4, space4
		}
		ui.Row(c).Absolute().Right(rightOff).Top(topOff).Children(func() {
			if iconAction(c, "pick-remove-"+pickID(p), "取消收藏"+collectionNames[tab]+" "+p.Text, "trash").Size(24, 24).Clicked() {
				a.removePick(p)
			}
		})
	})
}

// pickSource is the sentence a collected entry came from, with its
// translation and the speaker that plays it over the page.
func (a *app) pickSource(c *ui.Context, p library.Pick, episode study.Episode, seg study.Segment) {
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, seg.Text).Grow(1).FontSize(fontSmall).LineHeight(lineHeight)
			id := "pick:" + pickID(p)
			loading, playing := a.wordAudioState(id, true)
			label := "播放原句 " + p.Text
			if playing {
				label = "停止播放原句 " + p.Text
			}
			audioIconButton(c, "pick-audio-"+pickID(p), label, heightControl, loading, playing, func() {
				voice := a.reviewVoice()
				a.startAudio(id, true, false, func(ctx context.Context, started func()) error {
					return a.playEpisodeClip(ctx, episode, seg.Start, seg.End, seg.Text, voice, started)
				})
			})
		})
		if seg.Translation != "" {
			note(c, seg.Translation).FillWidth()
		}
	})
}

// removePick takes a collected entry back from the 收藏 page. The overview of
// the open episode reads its collection again.
func (a *app) removePick(p library.Pick) {
	if err := a.store.SetPick(p, false); err != nil {
		a.reportError("收藏未取消：" + err.Error())
		return
	}
	a.collection.loaded = false
	if item := a.item(); item != nil && item.Episode.ID == p.EpisodeID && a.overview.key != "" {
		if picks, err := a.store.Picks(p.EpisodeID); err == nil {
			a.overview.picks = picks
		}
	}
}

// vibrantCollectionBanner implements the Figma 01C · 06 top summary strip:
// 3 color-coded vocabulary metrics alongside the 学习成果 entry & quick review CTA.
func (a *app) vibrantCollectionBanner(c *ui.Context) {
	book := a.words()
	_, due := a.wordProgress(study.ReviewDay(time.Now()))
	ui.Row(c.Key("vibrant-collection-banner")).FillWidth().Gap(14).AlignItems(ui.Stretch).Children(func() {
		metric := func(key, num, label string, bg, border, fg ui.Color) {
			if appDark {
				bg = withAlpha(fg, .14)
				border = withAlpha(fg, .32)
			}
			ui.Column(c.Key(key)).Grow(1).Basis(0).Padding(16, 20).Gap(4).Radius(20).
				Background(bg).Border(1.5, border).Children(func() {
				ui.Text(c, num).FontSize(26).Bold().TextColor(fg).SingleLine()
				ui.Text(c, label).FontSize(12).Bold().TextColor(ink).SingleLine()
			})
		}
		metric("col-stat-words", fmt.Sprintf("%d", len(book.Words)), "累计收藏生词", ui.Hex("#FFF1F2"), ui.Hex("#FECDD3"), ui.Hex("#E11D48"))
		metric("col-stat-due", fmt.Sprintf("%d", len(due)), "今日到期复习", ui.Hex("#EFF6FF"), ui.Hex("#BAE6FD"), ui.Hex("#0284C7"))
		metric("col-stat-known", fmt.Sprintf("%d", len(book.Known)), "已掌握词库", ui.Hex("#ECFDF5"), ui.Hex("#A7F3D0"), ui.Hex("#047857"))

		// Right action card: Start Word Review or Open Learning Outcomes Calendar
		actionCard := ui.Column(c.Key("col-stat-outcomes")).Width(240).Shrink(0).Padding(16, 20).Gap(8).
			Justify(ui.Center).Radius(20).LinearGradient(vibrantTealBlueGrad(135)).TextColor(ui.Hex("#FFFFFF")).
			Shadow(0, 10, 24, 0, withAlpha(vibrantBlue, .22))
		actionCard.Children(func() {
			if len(due) > 0 {
				ui.Text(c, fmt.Sprintf("还有 %d 个生词待复习", len(due))).FontSize(13).Bold().TextColor(ui.Hex("#FEF08A")).SingleLine()
				btn := ui.ButtonBase(c.Key("words-review-start")).Label("立即刷生词").FillWidth().Height(34).Radius(999).
					Background(ui.Hex("#FFFFFF")).TextColor(ui.Hex("#047857")).Shadow(0, 3, 0, 0, ui.Hex("#99F6E4"))
				pressFeedback(btn, btn.Pressed())
				if btn.Children(func() {
					ui.Text(c, "立即刷生词").FontSize(12).Bold().SingleLine()
				}).Clicked() {
					a.startWordReview(due)
				}
			} else {
				ui.Text(c, "学习成果与月历").FontSize(14).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
				btn := ui.ButtonBase(c.Key("collection-outcomes-cta")).Label("查看学习成果").FillWidth().Height(34).Radius(999).
					Background(ui.Hex("#FFFFFF")).TextColor(ui.Hex("#047857")).Shadow(0, 3, 0, 0, ui.Hex("#99F6E4"))
				pressFeedback(btn, btn.Pressed())
				if btn.Children(func() {
					ui.Text(c, "查看学习成果 →").FontSize(12).Bold().SingleLine()
				}).Clicked() {
					a.page = pageProfile
				}
			}
		})
	})
}
