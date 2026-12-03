package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/grammar"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// grammarBook is the collection of saved analyses behind the sidebar's 语法
// page: every analysed sentence of every episode, newest episode first.
type grammarBook struct {
	entries []grammarEntry
	// loaded says entries were read since the page was last opened or an
	// analysis was saved or deleted.
	loaded bool
	list   ui.ListState
}

// grammarEntry is one saved analysis and the sentence it belongs to.
type grammarEntry struct {
	episode  study.Episode
	segment  study.Segment
	analysis grammar.Analysis
}

// openGrammarBook shows the collected analyses, reading them again so the
// page is current.
func (a *app) openGrammarBook() {
	if a.practiceActive() {
		a.exitFocus()
	}
	a.page = pageGrammar
	a.grammar.detail = nil
	a.grammar.book.loaded = false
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

// Browsing saved analyses does not change playback.
func (a *app) grammarPage(c *ui.Context) {
	if detail := a.grammar.detail; detail != nil {
		a.grammarDetailPage(c, *detail)
		return
	}
	entries := a.grammarCollection()
	pageHeader(c, "语法分析", "收集所有分析过的句子，点任意一条查看分析")
	if len(entries) == 0 {
		note(c, "在字幕句子的右上角点分析按钮，分析过的句子会收集在这里。")
		return
	}
	caption(c, fmt.Sprintf("%d 句已分析", len(entries)))
	cols := a.cardColumns(c, grammarCardMinWidth, 3)
	rows := cardRows(len(entries), cols)
	a.grammar.book.list.Key = func(i int) any {
		first := entries[rows[i][0]]
		return first.episode.ID + ":" + first.segment.ID
	}
	staggeredList(c, "grammar-book-list", &a.grammar.book.list, len(rows), 0, func(row int, entry listEntry) {
		first := entries[rows[row][0]]
		cardGrid(c, "grammar-cards-"+first.episode.ID+":"+first.segment.ID, cols).Children(func() {
			for column, e := range entries[rows[row][0]:rows[row][1]] {
				el := entry.apply(listCard(c, "grammar-book-"+e.episode.ID+":"+e.segment.ID), row, column, cols)
				a.grammarBookRow(c, el, e)
			}
		})
	}).Grow(1).FillWidth()
}

// grammarCardMinWidth keeps an analysed sentence on a line or two.
const grammarCardMinWidth float32 = 460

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
					ui.Text(c, clock(e.segment.Start)).Font("monospace").FontSize(fontCaption).TextColor(muted).Padding(1, space2).Background(pressed).Radius(space2)
					caption(c, e.episode.Title).Grow(1).SingleLine().TextAlign(ui.Start)
				})
				ui.Text(c, e.segment.Text).FillWidth().FontSize(fontBody).LineHeight(lineHeight).MaxLines(3).TextAlign(ui.Start)
				translation := strings.TrimSpace(e.segment.Translation)
				if translation == "" {
					translation = e.analysis.Translation
				}
				if translation != "" {
					note(c, translation).FillWidth().TextAlign(ui.Start)
				}
				if len(e.analysis.Expressions) > 0 {
					ui.Row(c).FillWidth().Gap(space1).Wrap().Children(func() {
						for _, expr := range e.analysis.Expressions {
							ui.Text(c, expr.Text).FontSize(fontCaption).TextColor(muted).Padding(1, space2).Background(well).Radius(space2)
						}
					})
				} else if n := len(e.analysis.Annotations); n > 0 {
					caption(c, fmt.Sprintf("%d 处结构标注", n)).TextAlign(ui.Start)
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

// grammarDetailWidth is the reading column of one collected analysis. The page
// keeps the header and the card in it instead of stretching them across the
// window.
const grammarDetailWidth float32 = 820

func (a *app) grammarDetailPage(c *ui.Context, e grammarEntry) {
	ui.Scroll(c.Key("grammar-detail-scroll")).Grow(1).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			ui.Column(c).Width(grammarDetailWidth).Padding(space1, 0, space5, 0).Children(func() {
				panel(c.Key("grammar-detail-card")).FillWidth().Children(func() {
					ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
						if iconAction(c, "grammar-detail-back", "语法列表", "back").Clicked() {
							a.grammar.detail = nil
						}
						icon(c, "g-tree", 14)
						ui.Text(c, "语法分析").FontSize(fontTitle).Bold()
						ui.Text(c, clock(e.segment.Start)).Font("monospace").FontSize(fontCaption).TextColor(muted).Padding(1, space2).Background(pressed).Radius(space2)
						ui.Box(c).Grow(1)
						a.grammarSentenceButton(c, e)
						if iconAction(c, "grammar-detail-delete", "删除语法分析 "+e.segment.ID, "trash").Clicked() {
							a.deleteGrammar(e.episode, e.segment)
						}
					})
					if a.grammar.detail == nil {
						return
					}
					caption(c, e.episode.Title).SingleLine()
					divider(c)
					a.grammarAnalysisBody(c, e.episode, e.segment, e.analysis, nil)
				})
			})
		})
	})
}

func (a *app) grammarSentenceButton(c *ui.Context, e grammarEntry) {
	if !button(c, "grammar-play-source", "播放原句", "play", secondaryButton).Height(28).Clicked() {
		return
	}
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
