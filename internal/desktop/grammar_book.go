package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/grammar"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// grammarBook is the collection of saved analyses behind the 语法 category of the
// 收藏 page: every analysed sentence of every episode, newest episode first.
type grammarBook struct {
	entries []grammarEntry
	// loaded says entries were read since the page was last opened or an
	// analysis was saved or deleted.
	loaded bool
}

// grammarEntry is one saved analysis and the sentence it belongs to.
type grammarEntry struct {
	episode  study.Episode
	segment  study.Segment
	analysis grammar.Analysis
}

// grammarCollection reads the saved analyses of every episode. The store is
// asked once per visit, not once per frame.
func (a *app) grammarCollection() []grammarEntry {
	if a.grammar.book.loaded {
		return a.grammar.book.entries
	}
	entries := []grammarEntry{}
	for _, item := range a.items {
		saved, err := a.store.GrammarNotes(item.Episode)
		if err != nil {
			a.reportError(err.Error())
			continue
		}
		for _, s := range item.Episode.Segments {
			document, ok := saved[s.ID]
			if !ok {
				continue
			}
			analysis, err := grammar.ParseAnalysis(s.Text, document)
			if err != nil {
				continue
			}
			entries = append(entries, grammarEntry{episode: item.Episode, segment: s, analysis: analysis})
		}
	}
	a.grammar.book.entries, a.grammar.book.loaded = entries, true
	return entries
}

// grammarBookRow is one analysed sentence. The whole row opens its analysis;
// the trash in its corner deletes the analysis on its own, so the two actions
// never share a target.
func (a *app) grammarBookRow(c *ui.Context, el ui.Element, e grammarEntry) {
	key := e.episode.ID + ":" + e.segment.ID
	el.Padding(0).Clip().Children(func() {
		row := ui.ButtonBase(c.Key("grammar-book-open-" + key)).Label("查看分析 " + e.segment.ID).FillWidth().Padding(space4).Radius(radiusCard)
		if row.Hovered() {
			row.Background(well)
		}
		if row.Children(func() {
			ui.Column(c).FillWidth().Gap(space2).Children(func() {
				ui.Row(c).FillWidth().Padding(0, heightControl+space2, 0, 0).Gap(space2).AlignItems(ui.Center).Children(func() {
					if vibrantOn {
						tBg, tFg := ui.Hex("#EFF6FF"), ui.Hex("#0284C7")
						if appDark {
							tBg, tFg = withAlpha(vibrantSky, .18), vibrantSky
						}
						ui.Row(c).Padding(2, 9).Radius(999).Background(tBg).Shrink(0).Children(func() {
							ui.Text(c, clock(e.segment.Start)).Font("monospace").FontSize(11).Bold().TextColor(tFg).SingleLine()
						})
					} else {
						ui.Text(c, clock(e.segment.Start)).Font("monospace").FontSize(fontCaption).TextColor(muted).Padding(1, space2).Background(pressed).Radius(space2)
					}
					caption(c, e.episode.Title).Grow(1).SingleLine().TextAlign(ui.Start)
				})
				sentSize := float32(fontBody)
				if vibrantOn {
					sentSize = 16
				}
				sent := ui.Text(c, e.segment.Text).FillWidth().FontSize(sentSize).LineHeight(lineHeight).MaxLines(3).TextAlign(ui.Start)
				if vibrantOn {
					sent.FontWeight(600)
				}
				translation := strings.TrimSpace(e.segment.Translation)
				if translation == "" {
					translation = e.analysis.Translation
				}
				if translation != "" {
					note(c, translation).FillWidth().TextAlign(ui.Start)
				}
				if len(e.analysis.Expressions) > 0 {
					ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
						for _, expr := range e.analysis.Expressions {
							if vibrantOn {
								pBg, pFg := vibrantLavender, vibrantViolet
								if appDark {
									pBg, pFg = withAlpha(vibrantViolet, .22), ui.Hex("#C4B5FD")
								}
								ui.Row(c).Padding(3, 10).Radius(999).Background(pBg).Children(func() {
									ui.Text(c, expr.Text).FontSize(11).Bold().TextColor(pFg).SingleLine()
								})
							} else {
								ui.Text(c, expr.Text).FontSize(fontCaption).TextColor(muted).Padding(1, space2).Background(well).Radius(space2)
							}
						}
					})
				} else if n := len(e.analysis.Annotations); n > 0 {
					if vibrantOn {
						ui.Row(c).Padding(3, 10).Radius(999).Background(ui.Hex("#ECFDF5")).Children(func() {
							ui.Text(c, fmt.Sprintf("%d 处结构标注", n)).FontSize(11).Bold().TextColor(ui.Hex("#047857")).SingleLine()
						})
					} else {
						caption(c, fmt.Sprintf("%d 处结构标注", n)).TextAlign(ui.Start)
					}
				}
			})
		}).Clicked() {
			a.openGrammarDetail(e)
		}
		ui.Row(c).Absolute().Right(space2).Top(space2).Children(func() {
			if iconAction(c, "grammar-book-delete-"+key, "删除语法分析 "+e.segment.ID, "trash").Clicked() {
				a.deleteGrammar(e.episode, e.segment)
			}
		})
	})
}

// openGrammarDetail shows one collected analysis on its own page. It never
// changes the episode, its sentence or the player, so whatever is playing goes
// on undisturbed.
func (a *app) openGrammarDetail(e grammarEntry) {
	a.grammar.detail = &e
}

func (a *app) grammarDetailPage(c *ui.Context, e grammarEntry) {
	m := a.detailMetrics(c)
	spec := detailPageSpec{
		key: "grammar-detail",
		header: func(c *ui.Context) {
			subpageHeaderRow(c, "grammar-detail-header-row", func() {
				if detailBack(c, "grammar-detail-back", "语法列表", "返回收藏").Clicked() {
					a.grammar.detail = nil
				}
				ui.Text(c, "语法分析").FontSize(fontHeading).Bold().LetterSpacing(trackingFor(fontHeading, "语法分析")).SingleLine()
			}, nil, func() {
				if vibrantOn {
					delBg, delBd, delFg := ui.Hex("#FFF1F2"), ui.Hex("#FECDD3"), ui.Hex("#E11D48")
					if appDark {
						delBg, delBd, delFg = withAlpha(ui.Hex("#E11D48"), .18), withAlpha(ui.Hex("#FB7185"), .38), ui.Hex("#FDA4AF")
					}
					del := ui.ButtonBase(c.Key("grammar-detail-delete")).Label("删除语法分析 "+e.segment.ID).Tooltip("删除语法分析").
						Size(36, 36).Radius(999).Background(delBg).Border(1, delBd).TextColor(delFg).Transition(colorTransition)
					pressFeedback(del, del.Pressed())
					if del.Children(func() { icon(c, "trash", 15) }).Clicked() {
						a.deleteGrammar(e.episode, e.segment)
					}
				} else if iconAction(c, "grammar-detail-delete", "删除语法分析 "+e.segment.ID, "trash").Clicked() {
					a.deleteGrammar(e.episode, e.segment)
				}
			})
		},
		card: func(c *ui.Context, width, height float32) {
			a.detailMediaCard(c, m, detailMediaCardSpec{
				key:         "grammar-detail-card",
				title:       e.episode.Title,
				source:      a.detailSource(e.episode),
				timeRange:   detailClockRange(e.segment.Start, e.segment.End),
				cover:       a.episodeThumb(e.episode),
				neutralIcon: "headphones",
				action:      func(c *ui.Context) { a.grammarSentenceButton(c, e) },
				waveKey:     "grammar-detail-wave",
				peaks:       a.mediaPeaks(e.episode, e.segment.Start, e.segment.End-e.segment.Start, 96),
			})
		},
		right: func(c *ui.Context, width float32) {
			grammarScroll(c, "grammar-detail-scroll", func() {
				a.grammarAnalysisBody(c, e.episode, e.segment, e.analysis, nil)
			})
		},
	}
	if !vibrantOn {
		a.detailPage(c, m, spec)
		return
	}
	width, _ := c.Size()
	WindowChrome(c.Key("grammar-header"), grammarChrome, func() { spec.header(c) })
	ui.Row(c.Key("grammar-body")).FillWidth().Grow(1).Gap(20).Children(func() {
		softCard(ui.Column(c).FillHeight().Grow(1).MinWidth(0).Radius(26).Padding(24).Gap(space3)).Children(func() {
			ui.Text(c, "句子成分分析").Bold().TextColor(accentText())
			spec.right(c, 0)
		})
		softCard(ui.Column(c).Width(min(width*.34, 458)).FillHeight().Padding(24).Gap(space3).Radius(26)).Children(func() {
			ui.Text(c, "本句语法结构").Bold().FontSize(fontHeading)
			grammarScroll(c, "sentence-structure", func() {
				counts := map[string]int{}
				var order []string
				for _, mark := range e.analysis.Annotations {
					label := mark.Label()
					if counts[label] == 0 {
						order = append(order, label)
					}
					counts[label]++
				}
				if len(order) == 0 {
					caption(c, "暂无成分标注")
				}
				for _, label := range order {
					ui.Row(c).FillWidth().Padding(14).Radius(14).Background(well).AlignItems(ui.Center).Children(func() {
						ui.Text(c, label).Bold().Grow(1)
						ui.Text(c, fmt.Sprintf("%d 处", counts[label])).Bold().TextColor(accentText())
					})
				}
			})
			ui.Text(c, e.episode.Title).Bold().MaxLines(2)
			caption(c, a.detailSource(e.episode)).SingleLine()
			caption(c, detailClockRange(e.segment.Start, e.segment.End))
			a.grammarSentenceButton(c, e)
		})
	})
}

func (a *app) grammarSentenceButton(c *ui.Context, e grammarEntry) {
	detailMediaButton(c, "grammar-play-source", "播放原句", "播放原句", "play", false, false, func() {
		a.playGrammarSource(e)
	})
}

// playGrammarSource opens the source caption in the study page and plays it
// once, leaving the rest of the episode as it was.
func (a *app) playGrammarSource(e grammarEntry) {
	n := a.itemIndex(e.episode.ID)
	if n >= 0 && a.items[n].Episode.TranscriptVersion == e.episode.TranscriptVersion {
		for i, s := range a.items[n].Episode.Segments {
			if s.ID != e.segment.ID {
				continue
			}
			if n != a.current || a.player == nil {
				a.selectEpisode(n)
				if a.current != n {
					return
				}
			}
			a.page, a.grammar.detail = pageStudy, nil
			a.setMode(study.Watch)
			a.clearRange()
			a.query, a.sidebarTab = "", tabSentences
			a.seek(i, true)
			a.stopAfterCaption = true
			if a.player == nil && a.converting == e.episode.ID {
				a.playWhenReady = true
			}
			return
		}
	}
	a.reportError("找不到这条分析对应的原字幕。")
}
