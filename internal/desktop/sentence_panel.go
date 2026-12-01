package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

const (
	sentencePanelWidth float32 = 340
	// sentenceListMinHeight keeps the list usable under the practice panel.
	sentenceListMinHeight float32 = 220
)

// Tabs of the sentence panel.
const (
	tabSentences = iota
	tabBookmarks
	tabGrammar
)

// sentencePanel follows the playing sentence. Only the focus route scopes its
// optional transcript; the ordinary study page always exposes the full episode.
func (a *app) sentencePanel(c *ui.Context) {
	if a.list == nil {
		a.list = &ui.ListState{}
	}
	segments := a.item().Episode.Segments
	concealed := a.concealsPracticeAnswer()
	first, last, scoped := a.transcriptScope()
	transcriptLabel := fmt.Sprintf("字幕  %d", len(segments))
	practiceStart, practiceEnd, practicing := a.practiceBounds()
	practicing = practicing && a.practiceActive()
	if practicing {
		if scoped {
			transcriptLabel = fmt.Sprintf("本段字幕  %d", last-first+1)
		} else {
			transcriptLabel = fmt.Sprintf("整集字幕  %d", len(segments))
		}
	}
	marked, analysed := 0, 0
	for _, s := range segments {
		if a.bookmarks[s.ID] {
			marked++
		}
		if a.analysed[s.ID] != "" {
			analysed++
		}
	}
	ui.Column(c).FillWidth().Grow(1).MinHeight(sentenceListMinHeight).Padding(space3).Gap(space3).Background(surface).Border(1, line).Radius(radiusCard).Children(func() {
		ui.Row(c).FillWidth().Wrap().Gap(space2).Children(func() {
			a.panelTab(c, tabSentences, transcriptLabel)
			a.panelTab(c, tabBookmarks, fmt.Sprintf("收藏  %d", marked))
			if !concealed && isEnglish(a.item().Episode) {
				a.panelTab(c, tabGrammar, fmt.Sprintf("语法  %d", analysed))
			}
		})
		if !concealed && a.sidebarTab == tabGrammar && a.grammar.open {
			a.grammarPane(c)
			return
		}
		if practicing && a.sidebarTab == tabSentences {
			ui.Row(c).FillWidth().Wrap().Gap(space2).AlignItems(ui.Center).Children(func() {
				if a.practiceContext || a.index() < practiceStart || a.index() > practiceEnd {
					ui.Text(c, "正在听上下文").FontSize(fontSmall).TextColor(muted)
					return
				}
				label := "查看整集字幕"
				if !scoped {
					label = "只看本段"
				}
				action(c, "transcript-scope", label, "", false).OnClick(func() {
					a.practiceTranscriptAll = !a.practiceTranscriptAll
					a.forceFollow = true
				})
			})
		}
		if a.picking() {
			pickHint(c)
		}
		if !concealed && a.sidebarTab == tabSentences {
			a.subtitleFixEntry(c)
		}
		if !concealed {
			ui.TextInput(c.Key("transcript-query"), &a.query).FillWidth().Height(heightControl).Placeholder("搜索字幕或译文").Label("字幕搜索").FontSize(fontSmall)
		}
		indices := a.visibleSentences()
		if !concealed && a.query != "" {
			scope := ""
			if practicing && a.sidebarTab == tabSentences {
				scope = "整集"
				if scoped {
					scope = "本段"
				}
			}
			note(c, fmt.Sprintf("%s匹配 %d 句", scope, len(indices)))
		}
		if len(indices) == 0 {
			if a.sidebarTab == tabGrammar && a.query == "" {
				note(c, "还没有分析过的句子。点句子右上角的分析按钮，分析过的句子会保存在这里。")
			} else if scoped && a.sidebarTab == tabSentences {
				note(c, "本段没有匹配的字幕。可查看整集字幕继续搜索。")
			} else {
				note(c, "没有匹配的字幕。")
			}
			return
		}
		a.followCurrent(indices)
		ui.Box(c).Grow(1).FillWidth().Children(func() {
			a.list.Key = func(row int) any { return segments[indices[row]].ID }
			ui.List(c.Key("sentence-list"), a.list, len(indices), func(row int) {
				a.sentenceRow(c, indices[row])
			}).Fill()
			a.backToCurrent(c, indices)
		})
	})
}

func (a *app) panelTab(c *ui.Context, tab int, label string) {
	active := a.sidebarTab == tab
	_, _, practicing := a.practiceBounds()
	practicing = practicing && a.practiceActive()
	b := ui.ButtonBase(c.Key("sentence-tab-"+label)).Label(label).Height(heightControl).Padding(0, space3).Radius(radiusControl).TextColor(muted)
	if active {
		b.Background(well).TextColor(ink)
	} else if b.Hovered() {
		b.Background(well).TextColor(ink)
	}
	if b.Children(func() {
		ui.Text(c, label).FontSize(fontBody).Bold().SingleLine()
		if active && !practicing {
			rainbowEdge(c, false)
		}
	}).Clicked() {
		a.sidebarTab = tab
	}
}

// transcriptScope expands automatically while listening outside the range, but
// never changes either the saved range or the explicit whole-transcript choice.
func (a *app) transcriptScope() (first, last int, scoped bool) {
	first, last, ok := a.practiceBounds()
	if a.practiceActive() && ok && !a.practiceTranscriptAll && !a.practiceContext && a.index() >= first && a.index() <= last {
		return first, last, true
	}
	return 0, len(a.item().Episode.Segments) - 1, false
}

// visibleSentences applies the search within the selected tab's scope.
func (a *app) visibleSentences() []int {
	q := strings.ToLower(a.query)
	if a.concealsPracticeAnswer() {
		q = ""
	}
	segments := a.item().Episode.Segments
	first, last := 0, len(segments)-1
	if a.sidebarTab == tabSentences {
		first, last, _ = a.transcriptScope()
	}
	indices := []int{}
	for i := first; i <= last; i++ {
		s := segments[i]
		if a.sidebarTab == tabBookmarks && !a.bookmarks[s.ID] || a.sidebarTab == tabGrammar && a.analysed[s.ID] == "" {
			continue
		}
		if q == "" || strings.Contains(strings.ToLower(s.Text+" "+s.Translation), q) {
			indices = append(indices, i)
		}
	}
	return indices
}

// rowOf finds where segment index i sits in the shown list, or -1.
func rowOf(indices []int, i int) int {
	for row, idx := range indices {
		if idx == i {
			return row
		}
	}
	return -1
}

// followCurrent scrolls the list to the playing sentence, but only while the
// user is following along: scrolling away to browse is left alone.
func (a *app) followCurrent(indices []int) {
	segments := a.item().Episode.Segments
	id := segments[a.index()].ID
	if id == a.followed && !a.forceFollow {
		return
	}
	row := rowOf(indices, a.index())
	first, last := a.list.Visible()
	previous := -1
	for i, s := range segments {
		if s.ID == a.followed {
			previous = rowOf(indices, i)
		}
	}
	following := a.followed == "" || (previous >= first && previous <= last)
	if row >= 0 && (a.forceFollow || following) {
		a.list.ScrollIntoView(row)
	}
	a.followed = id
	a.forceFollow = false
}

// backToCurrent is the round button that appears once the playing sentence
// has scrolled out of view.
func (a *app) backToCurrent(c *ui.Context, indices []int) {
	row := rowOf(indices, a.index())
	first, last := a.list.Visible()
	if row < 0 || last < first || (row >= first && row <= last) {
		return
	}
	icon := "arrow"
	if row > last {
		icon = "arrow-down"
	}
	ui.ButtonBase(c.Key("current-cue")).Label("回到当前句").Absolute().Right(space2).Bottom(space2).Size(36, 36).Radius(18).Background(ink).TextColor(onInk).Children(func() {
		ui.Icon(c, icons[icon]).Size(16, 16)
	}).OnClick(func() { a.list.ScrollIntoView(row) })
}

// sentenceRow is a sentence of the list, with the buttons that bookmark it and
// analyse it in its corner. They are beside the row's own button, not inside
// it, so that a click acts on the sentence without moving the playback there.
func (a *app) sentenceRow(c *ui.Context, i int) {
	seg := a.item().Episode.Segments[i]
	ui.Box(c.Key("sentence-" + seg.ID)).FillWidth().Children(func() {
		a.sentenceEntry(c, i)
		ui.Row(c).Absolute().Right(space2).Top(space2).Gap(space1).Children(func() {
			if a.sidebarTab == tabGrammar && a.analysed[seg.ID] != "" {
				a.grammarDeleteButton(c, seg)
			} else {
				a.bookmarkButton(c, seg.ID)
			}
			if a.sidebarTab == tabSentences {
				if iconAction(c, "boundary-"+seg.ID, "修正这句的断句", "split").Size(24, 24).Clicked() {
					a.openBoundaryFix(i)
				}
			}
			a.grammarButton(c, seg)
		})
	})
}

// grammarButton puts the analysis on a sentence. It is there while the
// analysis is on, and in the list of analysed sentences, dark on the sentence
// the panel shows.
func (a *app) grammarButton(c *ui.Context, seg study.Segment) {
	// The list of analysed sentences has it even while the analysis is off: it
	// switches it on.
	if !(a.grammarAvailable() || a.sidebarTab == tabGrammar && a.grammarPossible()) || !analysable(seg) {
		return
	}
	on := a.grammar.open && a.sidebarTab == tabGrammar && a.grammar.target == seg.ID
	b := ui.ButtonBase(c.Key("grammar-"+seg.ID)).Label("分析句子 "+seg.ID).Size(24, 24).Radius(radiusControl).TextColor(muted)
	switch {
	case on:
		b.Background(ink).TextColor(onInk)
	case b.Hovered():
		b.Background(pressed).TextColor(ink)
	}
	b.Tooltip("分析这一句的语法")
	b.Children(func() { icon(c, "g-tree", 14) })
	if b.Clicked() {
		a.analyseSentence(seg.ID)
	}
}

// grammarDeleteButton drops the saved analysis of a sentence from the list of
// analysed sentences. The bookmark button keeps the row's corner otherwise.
func (a *app) grammarDeleteButton(c *ui.Context, seg study.Segment) {
	b := ui.ButtonBase(c.Key("grammar-delete-"+seg.ID)).Label("删除句子 "+seg.ID+" 的语法分析").Size(24, 24).Radius(radiusControl).TextColor(muted)
	if b.Hovered() {
		b.Background(pressed).TextColor(ink)
	}
	b.Tooltip("删除这句的语法分析")
	b.Children(func() { icon(c, "trash", 14) })
	if b.Clicked() {
		a.deleteGrammar(a.item().Episode, seg)
	}
}

// bookmarkButton saves a sentence or takes it back: an outline while it is not
// saved, a filled bookmark on a dark square once it is.
func (a *app) bookmarkButton(c *ui.Context, segmentID string) {
	saved := a.bookmarks[segmentID]
	label, name := "收藏句子 "+segmentID, "bookmark"
	if saved {
		label, name = "取消收藏句子 "+segmentID, "bookmark-on"
	}
	b := ui.ButtonBase(c.Key("bookmark-"+segmentID)).Label(label).Size(24, 24).Radius(radiusControl).TextColor(muted)
	switch {
	case saved:
		b.Background(ink).TextColor(onInk)
	case b.Hovered():
		b.Background(pressed).TextColor(ink)
	}
	b.Tooltip("收藏或取消收藏这一句")
	b.Children(func() { icon(c, name, 14) })
	if b.Clicked() {
		a.toggleBookmark(segmentID)
	}
}

// sentenceEntry is the row button of a sentence: its time and its lines.
func (a *app) sentenceEntry(c *ui.Context, i int) {
	s := a.segment()
	seg := a.item().Episode.Segments[i]
	active := seg.ID == s.ID
	start, end, practicing := a.practiceBounds()
	practicing = practicing && a.practiceActive()
	inPractice := practicing && i >= start && i <= end
	inRange := a.inRange(i) || a.rng.state == rangeEnd && i == a.rng.start
	b := ui.ButtonBase(c.Key(seg.ID)).Label("定位句子 "+seg.ID).FillWidth().Padding(space3).Margin(0, 0, space1, 0).Radius(radiusControl)
	if active {
		fill := well
		if !practicing && !inRange {
			fill = tintOf(seg.ID)
		}
		b.Background(fill).Border(1, line)
	} else if b.Hovered() {
		b.Background(well)
	} else if inRange && a.sidebarTab == tabSentences {
		b.Background(well).Border(1, line)
	} else if inPractice && a.sidebarTab == tabSentences {
		b.Background(well).Border(1, line)
	}
	b.Children(func() {
		if active && !practicing {
			rainbowEdge(c, true)
		}
		ui.Column(c).FillWidth().Gap(space2).AlignItems(ui.Start).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				chipBg, chipFg := pressed, muted
				if active || a.inRange(i) || (a.rng.state == rangeEnd && i == a.rng.start) {
					chipBg, chipFg = ink, onInk
				}
				chip := ui.Text(c, clock(seg.Start)).Font("monospace").FontSize(fontCaption).TextColor(chipFg).Padding(1, space2).Background(chipBg).Radius(space2)
				if a.picking() && chipBg != ink {
					chip.Border(1, ink)
				}
				if inPractice && a.sidebarTab == tabSentences {
					ui.Text(c, "本段").FontSize(fontCaption).TextColor(muted).Margin(0, 0, 0, space2)
				} else if inRange && a.sidebarTab == tabSentences {
					ui.Text(c, "AB 段").FontSize(fontCaption).TextColor(muted).Margin(0, 0, 0, space2)
				}
				ui.Box(c).Grow(1)
				ui.Box(c).Width(24).Height(24)
			})
			if a.concealsPracticeAnswer() || a.item().Session.Mode == study.Dictation && (!a.revealed || !active) {
				ui.Box(c).Width(120).Height(space2).Radius(space1).Background(pressed)
				return
			}
			if a.subtitleView == 0 || a.subtitleView == 1 {
				a.englishLine(c, "list", seg, func(line ui.Element) {
					line.FillWidth().FontSize(fontBody).LineHeight(lineHeight).MaxLines(4).TextAlign(ui.Start)
					if active {
						line.Bold()
					}
				})
			}
			if (a.subtitleView == 0 || a.subtitleView == 2) && seg.Translation != "" {
				ui.Text(c, seg.Translation).FillWidth().FontSize(fontSmall).LineHeight(lineHeight).TextColor(muted).MaxLines(3).TextAlign(ui.Start)
			}
		})
	}).OnClick(func() {
		if a.picking() {
			a.pickSentence(i)
			return
		}
		a.seek(i, true)
	})
}
