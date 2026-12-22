package desktop

import (
	"net/url"
	"strings"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// The merged workbench: a centred reading width, the practice card beside
// today's review, then the recent episodes and subscription updates in two
// columns.
const (
	workspaceContentWidth float32 = 964
	workspaceTopPadding   float32 = space5*3 + space1
	workspaceSectionGap   float32 = space5 * 2
	workspaceReviewWidth  float32 = 264
	workspaceCoverWide    float32 = 256
	workspaceCoverNarrow  float32 = 200
	workspaceSplitWidth   float32 = 760 // the two bottom columns stack below this
)

// homePage is layout 04 (and, with an empty library, 05). In the vibrant
// theme it renders the full Figma 01C / 01B Learning Arena with the dual hero
// cards and the five-column 3:4 colorful poster deck.
func (a *app) homePage(c *ui.Context) {
	if vibrantOn {
		a.vibrantHomePage(c)
		return
	}
	ui.Scroll(c.Key("home-scroll")).Grow(1).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			ui.Column(c.Key("home-content")).FillWidth().MaxWidth(workspaceContentWidth).MinWidth(0).
				Gap(workspaceSectionGap).Padding(workspaceTopPadding, 0, space5, 0).Children(func() {
				ui.Text(c, "Earloop").FontSize(fontHeading).Bold()
				a.workspaceTop(c)
				if len(a.items) == 0 {
					if len(a.shows) > 0 || len(a.updates) > 0 {
						divider(c)
						a.workspaceUpdates(c)
					}
					divider(c)
					a.homeRecommendedSection(c)
					return
				}
				divider(c)
				a.workspaceColumns(c)
			})
		})
	})
}

// vibrantHomePage implements Figma 01C (Light Default) / 01B (Dark):
// Top 2-column Arena (White Hero Practice Card + Teal-Blue Review Challenge Card)
// followed by a five-column colorful 3:4 poster deck.
func (a *app) vibrantHomePage(c *ui.Context) {
	top, bottom := space1, space5
	if a.floatingChrome() {
		top += floatingNavClear(c)
		bottom += floatingPlayerClear()
	}
	ui.Scroll(c.Key("home-scroll")).Grow(1).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			ui.Column(c.Key("home-content")).FillWidth().MaxWidth(1440).MinWidth(0).
				Gap(space4).Padding(top, 0, bottom, 0).Children(func() {
				a.vibrantHomeArena(c)
				if len(a.items) == 0 {
					a.homeRecommendedSection(c)
					return
				}
				a.vibrantPosterDeck(c)
				if len(a.updates) > 0 {
					a.vibrantHomeUpdates(c)
				}
			})
		})
	})
}

func homeHeroHeight(height float32) float32 {
	return max(248, min(330, height*.55-165))
}

func (a *app) vibrantHomeArena(c *ui.Context) {
	s := a.suggestedPractice()
	preparing := a.homePreparing()
	var h homeReview
	var known bool
	if len(a.items) > 0 {
		h, known = a.homeReviewState(c)
	}
	wide := a.homeWidth(c) >= homeSplitMinWidth
	if s.index < 0 {
		a.workspaceFallback(c, preparing)
		if known {
			a.vibrantReviewChallengeCard(c, h, true)
		}
		return
	}
	if wide {
		width, height := c.Size()
		ui.Row(c.Key("home-top")).FillWidth().MinHeight(homeHeroHeight(height)).Gap(24).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() { a.vibrantPracticeCard(c, s, preparing) })
			ui.Column(c).Width(min(416, width*.31)).Shrink(0).Children(func() { a.vibrantReviewChallengeCard(c, h, false) })
		})
		return
	}
	ui.Column(c.Key("home-top")).FillWidth().Gap(space4).Children(func() {
		a.vibrantPracticeCard(c, s, preparing)
		a.vibrantReviewChallengeCard(c, h, true)
	})
}

func (a *app) vibrantPracticeCard(c *ui.Context, s homePractice, preparing bool) {
	item := a.items[s.index]
	card := a.homeCardOf(s)
	bg := surface
	border := accent
	shadowCol := withAlpha(ui.Hex("#4C1D95"), .09)
	if appDark {
		shadowCol = withAlpha(vibrantRose, .24)
	}
	ui.Row(c.Key("home-practice")).FillWidth().Grow(1).Padding(30, 34).Gap(20).AlignItems(ui.Start).Clip().
		Radius(26).Background(bg).Border(2, border).Shadow(0, 16, 38, 0, shadowCol).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(space3).Children(func() {
			// Pill Badges Row
			ui.Row(c).Gap(space2).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Row(c).Padding(4, 12).Radius(999).Background(accentSoft).Children(func() {
					ui.Text(c, "本轮冲刺中 · "+a.workspaceModeLabel(item)).FontSize(12).Bold().TextColor(accentFg).SingleLine()
				})
				ui.Row(c).Padding(4, 12).Radius(999).Background(vibrantLavender).Children(func() {
					ui.Text(c, card.progress).FontSize(12).Bold().TextColor(vibrantViolet).SingleLine()
				})
			})
			width, _ := c.Size()
			ui.Text(c, item.Episode.Title).FillWidth().FontSize(min(34, max(26, width*.025))).Bold().MaxLines(2).Tooltip(item.Episode.Title)
			caption(c, card.source).FillWidth().MaxLines(1)
			ui.Box(c.Key("home-progress")).FillWidth().MaxWidth(440).Children(func() { progressBar(c, card.fraction) })
			ui.Row(c).Wrap().Gap(space2).Padding(space1, 0, 0, 0).Children(func() {
				button(c, "home-practice-start", card.action, "play", primaryButton).OnClick(func() { a.startHomeRound(s) })
				if card.free {
					button(c, "home-practice-free", "自由精听", "headphones", secondaryButton).Height(heightLarge).OnClick(func() { a.openFreePractice(s) })
				}
				button(c, "home-practice-choose", "换一份素材", "library", secondaryButton).Height(heightLarge).OnClick(func() { a.page = pageLibrary })
			})
			if preparing {
				caption(c, "新素材仍在准备，可以先练习这份。")
			}
		})
		ui.Box(c.Key("home-practice-cover")).Size(184, 184).Shrink(0).Radius(20).Label("练习素材封面").Children(func() {
			if addr := a.episodeThumb(item.Episode); addr != "" {
				if bmp := a.thumbImageAt(addr, 368); bmp != nil {
					ui.Box(c).Fill().Radius(20).Clip().Children(func() { ui.Image(c, bmp).Fill().Fit(ui.Cover) })
					return
				}
			}
			ui.Image(c, heroPlanet).Absolute().Left(-6).Top(3).Size(320, 320).IgnoreInput(true)
			ui.Image(c, heroOrbit).Absolute().Left(-35).Top(166).Size(390, 98).Rotate(16).IgnoreInput(true)
		})
	})
}

func (a *app) vibrantReviewChallengeCard(c *ui.Context, h homeReview, compact bool) {
	card := ui.Column(c.Key("home-reviews")).FillWidth().Grow(1).Padding(26).Gap(space3).Justify(ui.SpaceBetween).
		Radius(26).LinearGradient(vibrantTealBlueGrad(140)).TextColor(ui.Hex("#FFFFFF")).
		Shadow(0, 16, 36, 0, withAlpha(vibrantBlue, .26))
	if compact {
		card.Grow(0)
	}
	card.Children(func() {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Text(c, "今日复习").FontSize(13).Bold().TextColor(ui.Hex("#FEF08A"))
			if total := h.sentences + h.words; total > 0 {
				ui.Text(c, stringNum(total)+" 项待复习").FontSize(28).Bold()
				if len(h.wordIDs) > 0 {
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						for _, id := range h.wordIDs[:min(3, len(h.wordIDs))] {
							word := a.words().Words[id].Word
							if word == "" {
								continue
							}
							ui.Box(c).MinWidth(0).Padding(5, 9).Radius(999).Background(withAlpha(ui.Hex("#FFFFFF"), .22)).Children(func() { ui.Text(c, word).FontSize(12).Bold().SingleLine() })
						}
					})
				}
			}
		})
		row := func(key, count, action string, open func()) {
			btn := ui.ButtonBase(c.Key(key)).Label(action).FillWidth().Height(44).Padding(0, 12).Radius(999).Background(ui.Hex("#FFFFFF")).TextColor(ui.Hex("#047857")).Shadow(0, 4, 0, 0, ui.Hex("#99F6E4"))
			pressFeedback(btn, btn.Pressed())
			btn.Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Children(func() {
					if count != "" {
						ui.Text(c, count).FontSize(12).SingleLine()
					}
					ui.Box(c).Grow(1)
					ui.Text(c, action).FontSize(13).Bold().SingleLine()
					icon(c, "chevron", 14)
				})
			}).OnClick(open)
		}
		if h.sentences > 0 {
			row("home-review-sentences", reviewDueText(h.sentences, "句", h.workedSentences), reviewAction("句", len(h.keys), h.sentences, h.resumeSentences), func() { a.startReview(h.keys, true, false) })
		}
		if h.words > 0 {
			row("home-review-words", reviewDueText(h.words, "个生词", h.workedWords), reviewAction("个生词", len(h.wordIDs), h.words, h.resumeWords), func() { a.startWordReview(h.wordIDs) })
		}
		if h.sentences+h.words == 0 {
			say := "今天没有到期的复习。"
			if h.workedWords || h.workedSentences {
				say = "今天的复习已完成。"
			}
			ui.Text(c, say).FontSize(16).Bold()
			row("home-review-cta", "", "去复习清单", func() { a.page = pageReviews })
		}
	})
}

func stringNum(n int) string {
	if n <= 0 {
		return "0"
	}
	buf := make([]byte, 0, 10)
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}
	return string(buf)
}

func (a *app) vibrantPosterDeck(c *ui.Context) {
	recent := a.recentIndices()
	if len(recent) == 0 {
		return
	}
	palettes := []ui.LinearGradient{
		{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#FF5C93"), At: 0}, {Color: ui.Hex("#7C3AED"), At: 1}}},
		{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#38BDF8"), At: 0}, {Color: ui.Hex("#2563EB"), At: 1}}},
		{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#10B981"), At: 0}, {Color: ui.Hex("#047857"), At: 1}}},
		{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#FF9F43"), At: 0}, {Color: ui.Hex("#EA580C"), At: 1}}},
		{Angle: 155, Stops: []ui.GradientStop{{Color: ui.Hex("#A855F7"), At: 0}, {Color: ui.Hex("#4F46E5"), At: 1}}},
	}
	ui.Column(c.Key("vibrant-posters")).FillWidth().Gap(space3).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "最近学习").FontSize(18).Bold()
			ui.Box(c).Grow(1)
			homeTextLink(c, "open-library-all", "查看全部素材库", "打开素材库", func() { a.page = pageLibrary })
		})
		// Leave the action visible above the persistent mini player.
		_, height := c.Size()
		posterHeight := min(344, max(210, height-homeHeroHeight(height)-playerBarHeight-222))
		ui.Grid(c).Columns(5).FillWidth().Gap(16).Children(func() {
			for slot, idx := range recent {
				item := a.items[idx]
				done, total := progressOf(item)
				frac := float32(0)
				if total > 0 {
					frac = float32(done) / float32(total)
				}
				pctText := stringNum(percent(done, total)) + "%"
				grad := palettes[slot%len(palettes)]
				epIdx := idx
				card := ui.ButtonBase(c.Key("poster-"+item.Episode.ID)).Label("打开 "+item.Episode.Title).Tooltip(item.Episode.Title).
					Grow(1).Basis(0).MinWidth(0).Height(posterHeight).Radius(22).Clip().
					Background(surface).Border(1, vibrantBorder()).
					Shadow(0, 14, 28, 0, withAlpha(ui.Hex("#171429"), .14))
				if card.Hovered() {
					card.Border(2, accent).Shadow(0, 18, 34, 0, withAlpha(accent, .22))
				}
				pressFeedback(card, card.Pressed())
				if card.Children(func() {
					ui.Column(c).Fill().LinearGradient(grad).Children(func() {
						ui.Box(c).FillWidth().Height(posterHeight - 128).Shrink(0).Clip().Children(func() {
							if addr := a.episodeThumb(item.Episode); addr != "" {
								if bmp := a.thumbImageAt(addr, 640); bmp != nil {
									ui.Image(c, bmp).Fill().Fit(ui.Cover)
								}
							}
							ui.Box(c).Absolute().Left(0).Right(0).Top(0).Height(52).LinearGradient(ui.LinearGradient{
								Angle: 180,
								Stops: []ui.GradientStop{
									{Color: withAlpha(ui.Hex("#0B071C"), .52), At: 0},
									{Color: withAlpha(ui.Hex("#0B071C"), 0), At: 1},
								},
							})
							ui.Row(c).Absolute().Left(12).Right(12).Top(12).AlignItems(ui.Center).Children(func() {
								ui.Row(c).Padding(4, 10).Radius(999).Background(withAlpha(ui.Hex("#0B071C"), .56)).Children(func() {
									ui.Text(c, modeName(item.Session.Mode)).FontSize(11).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
								})
								ui.Box(c).Grow(1)
								ui.Row(c).Padding(4, 9).Radius(999).Background(withAlpha(ui.Hex("#0B071C"), .56)).Children(func() {
									ui.Text(c, pctText).FontSize(11).Bold().TextColor(ui.Hex("#FEF08A")).SingleLine()
								})
							})
						})
						ui.Column(c).FillWidth().Grow(1).Padding(14, 16).Justify(ui.SpaceBetween).Children(func() {
							ui.Text(c, item.Episode.Title).FillWidth().FontSize(14).Bold().LineHeight(1.35).TextColor(ui.Hex("#FFFFFF")).MaxLines(2).TextAlign(ui.Start).Tooltip(item.Episode.Title)
							ui.Column(c).FillWidth().Gap(9).Children(func() {
								ui.Row(c).FillWidth().Height(10).Radius(999).Background(withAlpha(ui.Hex("#FFFFFF"), .28)).Clip().Children(func() {
									if frac > 0 {
										ui.Box(c).Grow(frac).FillHeight().Radius(999).Background(ui.Hex("#FEF08A"))
									}
									ui.Box(c).Grow(max(1-frac, .001))
								})
								ui.Row(c).FillWidth().Height(32).Radius(999).Background(withAlpha(ui.Hex("#FFFFFF"), .24)).Justify(ui.Center).AlignItems(ui.Center).Gap(6).Children(func() {
									ui.Icon(c, icons["play"]).Size(12, 12).TextColor(ui.Hex("#FFFFFF"))
									ui.Text(c, "立即开练").FontSize(12).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
								})
							})
						})
					})
				}).Clicked() {
					a.selectEpisode(epIdx)
					a.showStudy()
				}
			}
		})
	})
}

// vibrantHomeUpdates renders fresh subscription updates below the poster deck
// in a crisp 2-column (3-column on ultra-wide) vibrant card grid.
func (a *app) vibrantHomeUpdates(c *ui.Context) {
	shown := min(len(a.updates), 6)
	cols := 2
	if w, _ := c.Size(); w >= 1560 {
		cols = 3
	}
	ui.Column(c.Key("vibrant-home-updates")).FillWidth().Gap(space3).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "订阅更新").FontSize(18).Bold().SingleLine()
			ui.Box(c).Grow(1)
			label := "检查全部更新"
			if a.refreshing {
				label = "正在检查…"
			}
			b := homeTextLink(c, "home-refresh", label, label, func() {
				if !a.refreshing {
					a.refreshAllShows(true)
				}
			})
			b.Disabled(a.refreshing)
		})
		ui.Grid(c.Key("vibrant-updates-grid")).Columns(cols).Gap(14).FillWidth().Children(func() {
			for i := 0; i < shown; i++ {
				u := a.updates[i]
				show := a.showByID(u.ShowID)
				if show == nil {
					continue
				}
				sh := *show
				meta := homeUpdateMeta(u.Item, a.itemSeconds(u.Item), c.Now())
				card := ui.Row(c.Key("home-update-"+u.ShowID+u.Item.GUID)).FillWidth().Padding(12, 14).Gap(12).
					AlignItems(ui.Center).Radius(18)
				softCard(card)
				card.Children(func() {
					body := ui.ButtonBase(c.Key("open-update-" + u.ShowID + u.Item.GUID)).Label("播放 " + u.Item.Title).
						Tooltip(u.Item.Title).Grow(1).MinWidth(0).Radius(12).Justify(ui.Start)
					body.Children(func() {
						ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(56, 56).Radius(12).Clip().Shrink(0).Children(func() {
								a.thumb(c, itemThumb(&sh, u.Item), "headphones", 56, 56)
							})
							ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
								ui.Text(c, u.Item.Title).FontSize(14).Bold().LineHeight(1.3).MaxLines(2).TextAlign(ui.Start)
								caption(c, meta).SingleLine().TextAlign(ui.Start)
							})
						})
					})
					if body.Clicked() {
						a.studyNow(sh, u.Item)
					}
					if a.libraryIndexOf(u.Item) < 0 {
						a.downloadControl(c, sh, u.Item)
					}
				})
			}
		})
	})
}

// workspaceTop puts the practice beside today's review when the width holds
// both, and under it otherwise.
func (a *app) workspaceTop(c *ui.Context) {
	s := a.suggestedPractice()
	preparing := a.homePreparing()
	var h homeReview
	var known bool
	if len(a.items) > 0 {
		h, known = a.homeReviewState(c)
	}
	task := known && (h.sentences > 0 || h.words > 0)
	if s.index >= 0 {
		switch {
		case task && a.homeWidth(c) >= homeSplitMinWidth:
			ui.Row(c.Key("home-top")).FillWidth().Gap(workspaceSectionGap).AlignItems(ui.Start).Children(func() {
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() { a.workspacePractice(c, s, preparing) })
				ui.Column(c).Width(workspaceReviewWidth).Shrink(0).Children(func() { a.workspaceReview(c, h) })
			})
		default:
			ui.Column(c.Key("home-top")).FillWidth().Gap(space4).Children(func() {
				a.workspacePractice(c, s, preparing)
				if task {
					a.workspaceReview(c, h)
				} else if known {
					a.homeReviewIdle(c, h)
				}
			})
		}
		return
	}
	a.workspaceFallback(c, preparing)
	if known {
		if task {
			a.workspaceReview(c, h)
		} else {
			a.homeReviewIdle(c, h)
		}
	}
}

// workspaceCoverSide is the cover side of the practice card.
func workspaceCoverSide(room float32) float32 {
	if room >= 900 {
		return workspaceCoverWide
	}
	return workspaceCoverNarrow
}

// workspacePractice is the episode to go on with: cover, title, source, way of
// practising, where the learner is, the bar and the actions.
func (a *app) workspacePractice(c *ui.Context, s homePractice, preparing bool) {
	item := a.items[s.index]
	card := a.homeCardOf(s)
	side := workspaceCoverSide(a.homeRoom(c))
	wrap := ui.Row(c.Key("home-practice")).FillWidth().Gap(space5).AlignItems(ui.Center)
	if vibrantOn {
		wrap.Padding(space5).Radius(24).Background(surface).Border(2, accent).Shadow(0, 14, 34, 0, withAlpha(ui.Hex("#4C1D95"), .09))
		if appDark {
			wrap.Shadow(0, 18, 42, 0, withAlpha(vibrantRose, .24))
		}
	}
	wrap.Children(func() {
		ui.Box(c.Key("home-practice-cover")).Size(side, side).Shrink(0).Label("练习素材封面").Children(func() {
			a.thumb(c, a.episodeThumb(item.Episode), "headphones", side, side)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(space3).Children(func() {
			width, _ := c.Size()
			ui.Text(c, item.Episode.Title).FillWidth().FontSize(min(34, max(26, width*.025))).LetterSpacing(trackingFor(fontDisplay, item.Episode.Title)).Bold().MaxLines(2).Tooltip(item.Episode.Title)
			caption(c, card.source).FillWidth().MaxLines(2)
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons[modeIcons[item.Session.Mode]]).Size(14, 14).TextColor(muted)
				ui.Text(c, a.workspaceModeLabel(item)).FontSize(fontSmall).TextColor(muted).SingleLine()
				ui.Box(c).Grow(1)
				ui.Text(c, card.progress).FontSize(fontSmall).TextColor(muted).TextAlign(ui.End).SingleLine().Tooltip(card.progress)
			})
			ui.Box(c.Key("home-progress")).FillWidth().MaxWidth(360).Children(func() { progressBar(c, card.fraction) })
			ui.Row(c).Wrap().Gap(space2).Children(func() {
				button(c, "home-practice-start", card.action, "play", primaryButton).OnClick(func() { a.startHomeRound(s) })
				if card.free {
					button(c, "home-practice-free", "自由练习", "headphones", secondaryButton).Height(heightLarge).OnClick(func() { a.openFreePractice(s) })
				}
				choose := func() { a.page = pageLibrary }
				if card.free {
					iconButton(c, "home-practice-choose", "换一份素材", "library", onCanvas(), false).Size(heightLarge, heightLarge).OnClick(choose)
				} else {
					button(c, "home-practice-choose", "换一份素材", "library", secondaryButton).Height(heightLarge).OnClick(choose)
				}
			})
			if preparing {
				caption(c, "新素材仍在准备，可以先练习这份。")
			}
		})
	})
}

// workspaceModeLabel names the way the card continues.
func (a *app) workspaceModeLabel(item library.Item) string {
	if item.Session.Mode == study.Watch && item.Session.Drafts != nil && item.Session.Drafts[item.Session.SegmentID] != "" {
		return a.methodNameOf(study.Dictation)
	}
	return modeName(item.Session.Mode)
}

// workspaceReview is the compact today's review column of the workbench: one
// row for each kind that is due, carrying its count and starting its batch.
func (a *app) workspaceReview(c *ui.Context, h homeReview) {
	ui.Column(c.Key("home-reviews")).FillWidth().Gap(space3).Children(func() {
		ui.Text(c, "今日复习").FontSize(fontTitle).Bold()
		if h.sentences > 0 {
			a.workspaceReviewRow(c, "sentences", "headphones", "句子",
				reviewDueText(h.sentences, "句", h.workedSentences),
				reviewAction("句", len(h.keys), h.sentences, h.resumeSentences),
				func() { a.startReview(h.keys, true, false) })
		}
		if h.words > 0 {
			a.workspaceReviewRow(c, "words", "book", "生词",
				reviewDueText(h.words, "个生词", h.workedWords),
				reviewAction("个生词", len(h.wordIDs), h.words, h.resumeWords),
				func() { a.startWordReview(h.wordIDs) })
		}
	})
}

func (a *app) workspaceReviewRow(c *ui.Context, key, glyph, label, count, action string, start func()) {
	b := ui.ButtonBase(c.Key("home-review-"+key)).Label(action).Tooltip(label+" · "+count).FillWidth().Padding(space4, space4).Radius(20).Justify(ui.Start)
	if vibrantOn {
		b.LinearGradient(vibrantTealBlueGrad(140)).TextColor(ui.Hex("#FFFFFF")).Shadow(0, 12, 26, 0, withAlpha(vibrantBlue, .24))
		if b.Hovered() {
			b.Shadow(0, 16, 32, 0, withAlpha(vibrantBlue, .32))
		}
	} else {
		softCard(b)
		if b.Hovered() {
			b.Background(well)
		}
	}
	pressFeedback(b, b.Pressed())
	b.Children(func() {
		fg := ink
		sub := muted
		if vibrantOn {
			fg = ui.Hex("#FFFFFF")
			sub = ui.Hex("#E0F2FE")
		}
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons[glyph]).Size(18, 18).TextColor(sub)
			ui.Text(c, label).FontSize(fontBody).Bold().TextColor(fg).Shrink(0)
			ui.Box(c).Grow(1)
			ui.Text(c, count).FontSize(fontBody).Bold().TextColor(fg).SingleLine()
			ui.Icon(c, icons["chevron"]).Size(14, 14).TextColor(sub)
		})
	})
	if b.Clicked() {
		start()
	}
}

// workspaceFallback is the card of an empty or still preparing library: the
// first lesson, the real preparation status, or the way to the library.
func (a *app) workspaceFallback(c *ui.Context, preparing bool) {
	switch {
	case len(a.items) == 0 && (a.firstLessonJob() != nil || !preparing):
		a.firstLessonCard(c)
	case preparing:
		ui.Column(c.Key("home-pending")).FillWidth().Gap(space3).Children(func() {
			ui.Icon(c, icons["headphones"]).Size(28, 28)
			ui.Text(c, "素材准备中").FontSize(fontHeading).Bold()
			if a.importing && a.importStatus != "" {
				caption(c, a.importStatus).MaxLines(2)
			}
			for _, job := range a.jobs {
				if job.cancelling {
					continue
				}
				caption(c, job.item.Title+" · "+job.status).MaxLines(2)
			}
			for _, item := range a.items {
				if item.Episode.Pending != nil && len(item.Episode.Segments) == 0 {
					caption(c, item.Episode.Title+" · 字幕准备中").MaxLines(2)
				}
			}
			button(c, "home-pending-import", "添加其他素材", "plus", secondaryButton).OnClick(func() { a.page = pageImport })
		})
	default:
		emptyState(c, "headphones", "还没有可练习的素材", func() {
			ui.Row(c).Gap(space2).Wrap().Justify(ui.Center).Children(func() {
				button(c, "home-check-library", "查看已下载", "library", secondaryButton).OnClick(func() { a.page = pageLibrary })
				button(c, "home-other-import", "添加其他素材", "plus", primaryButton).OnClick(func() { a.page = pageImport })
			})
		})
	}
}

// workspaceColumns puts recent learning beside subscription updates, stacking
// them when the width is too narrow for two readable columns.
func (a *app) workspaceColumns(c *ui.Context) {
	recent := a.recentIndices()
	sideBySide := len(recent) > 0 && a.homeRoom(c) >= workspaceSplitWidth
	if !sideBySide {
		if len(recent) > 0 {
			a.workspaceRecent(c, recent)
		}
		a.workspaceUpdates(c)
		return
	}
	ui.Row(c.Key("home-columns")).FillWidth().Gap(workspaceSectionGap + space2).AlignItems(ui.Start).Children(func() {
		ui.Column(c.Key("home-recent-column")).Grow(1).Basis(0).MinWidth(0).Children(func() { a.workspaceRecent(c, recent) })
		ui.Column(c.Key("home-updates-column")).Grow(1).Basis(0).MinWidth(0).Children(func() { a.workspaceUpdates(c) })
	})
}

func (a *app) workspaceRecent(c *ui.Context, recent []int) {
	ui.Column(c.Key("home-recent")).FillWidth().Gap(space2).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "最近学习").FontSize(fontTitle).Bold()
			ui.Box(c).Grow(1)
			homeTextLink(c, "home-open-history", "播放记录", "播放记录", func() { a.page = pageHistory })
		})
		a.recentRows(c, recent)
	})
}

func (a *app) workspaceUpdates(c *ui.Context) {
	ui.Column(c.Key("home-updates")).FillWidth().Gap(space2).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "订阅更新").FontSize(fontTitle).Bold()
			ui.Box(c).Grow(1)
			if len(a.shows) == 0 {
				homeTextLink(c, "home-find-shows", "浏览推荐订阅", "浏览推荐订阅", a.openDiscover)
			} else {
				label := "检查全部更新"
				if a.refreshing {
					label = "正在检查…"
				}
				b := homeTextLink(c, "home-refresh", label, label, func() {
					if !a.refreshing {
						a.refreshAllShows(true)
					}
				})
				b.Disabled(a.refreshing)
			}
		})
		switch {
		case len(a.shows) == 0:
			note(c, "还没有订阅。")
		case len(a.updates) == 0:
			note(c, "订阅里没有待下载的新内容。")
		default:
			shown := min(len(a.updates), homeUpdateShown)
			for i := 0; i < shown; i++ {
				if i > 0 {
					insetDivider(c)
				}
				a.homeUpdateRow(c, a.updates[i])
			}
		}
	})
}

const homeUpdateShown = 4

// homeUpdateRow is one subscription update as a compact row: who published it,
// when and how long, with its own download action at the end.
func (a *app) homeUpdateRow(c *ui.Context, u library.RecentItem) {
	show := a.showByID(u.ShowID)
	if show == nil {
		return
	}
	meta := homeUpdateMeta(u.Item, a.itemSeconds(u.Item), c.Now())
	ui.Column(c.Key("home-update-" + u.ShowID + u.Item.GUID)).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			body := ui.ButtonBase(c.Key("open-update-"+u.ShowID+u.Item.GUID)).Label("播放 "+u.Item.Title).Tooltip(u.Item.Title).
				Grow(1).MinWidth(0).MinHeight(52).Padding(space2, 0).Radius(radiusControl).Justify(ui.Start)
			if body.Hovered() {
				body.Background(well)
			}
			body.Children(func() {
				ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(48, 48).Shrink(0).Children(func() {
						a.thumb(c, itemThumb(show, u.Item), "headphones", 48, 48)
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, u.Item.Title).FontSize(fontBody).Bold().MaxLines(1).Tooltip(u.Item.Title).TextAlign(ui.Start)
						caption(c, meta).SingleLine()
					})
				})
			})
			if body.Clicked() {
				a.studyNow(*show, u.Item)
			}
			if a.libraryIndexOf(u.Item) < 0 {
				a.downloadControl(c, *show, u.Item)
			}
		})
		a.downloadLine(c, *show, u.Item)
	})
}

// homeRecommendedSection is the way into recommendations shown with the first
// lesson (05): a few real offers from the embedded list, never samples.
func (a *app) homeRecommendedSection(c *ui.Context) {
	recs := a.offeredRecommendations()
	if len(recs) > 3 {
		recs = recs[:3]
	}
	ui.Column(c.Key("home-recommended")).FillWidth().Gap(space3).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "推荐订阅").FontSize(fontTitle).Bold()
			ui.Box(c).Grow(1)
			homeTextLink(c, "home-browse-recommended", "浏览推荐订阅", "浏览推荐订阅", a.openDiscover)
		})
		if len(recs) == 0 {
			note(c, "推荐的节目都已经订阅了。")
			return
		}
		ui.Grid(c.Key("home-recommended-row")).Columns(len(recs)).Gap(space3).FillWidth().Children(func() {
			for _, r := range recs {
				a.homeRecommendedCard(c, r)
			}
		})
	})
}

func (a *app) homeRecommendedCard(c *ui.Context, r recommendation) {
	b := ui.ButtonBase(c.Key("home-recommend-" + r.Link)).Label("查看推荐 " + r.Name).Tooltip(r.Name).
		FillWidth().Padding(space2).Radius(radiusControl).Justify(ui.Start)
	if b.Hovered() {
		b.Background(well)
	}
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(72, 72).Shrink(0).Children(func() {
				a.thumb(c, r.Cover, "rss", 72, 72)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
				ui.Text(c, r.Name).FontSize(fontBody).Bold().SingleLine().Tooltip(r.Name).TextAlign(ui.Start)
				caption(c, recommendationSource(r)).SingleLine()
			})
		})
	})
	if b.Clicked() {
		a.openDiscover()
	}
}

// recommendationSource names the publisher of a recommended show from its
// real feed address.
func recommendationSource(r recommendation) string {
	u, err := url.Parse(r.Link)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case strings.Contains(host, "bbci"):
		return channelBBC
	case strings.Contains(host, "npr"):
		return "NPR"
	case strings.Contains(host, "youtube"):
		return "YouTube"
	case strings.Contains(host, "xiaoyuzhou"):
		return "小宇宙"
	case strings.Contains(host, "bilibili"):
		return "哔哩哔哩"
	}
	return host
}
