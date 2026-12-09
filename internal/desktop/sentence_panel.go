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

// Tabs of the sentence panel. tabSentences, tabBookmarks and tabGrammar are
// the three views of the one 字幕 tab, chosen with its filter: every sentence,
// the marked ones, the analysed ones.
const (
	tabSentences = iota
	tabBookmarks
	tabGrammar
	tabWorksheet
	tabOverview
)

// inTranscript reports whether the panel shows the list of sentences, under
// any of its filters.
func (a *app) inTranscript() bool {
	return a.sidebarTab == tabSentences || a.sidebarTab == tabBookmarks || a.sidebarTab == tabGrammar
}

// sentencePanel follows the playing sentence and exposes the full episode.
func (a *app) sentencePanel(c *ui.Context) {
	if a.list == nil {
		a.list = &ui.ListState{}
	}
	segments := a.item().Episode.Segments
	concealed := a.concealsPracticeAnswer()
	// The practice tab shows vocabulary and answers: it goes away while an
	// answer is being kept from the learner, and the list is shown instead.
	worksheetTab := !concealed && a.worksheetOffered()
	if a.sidebarTab == tabWorksheet && !worksheetTab {
		a.sidebarTab = tabSentences
	}
	overviewTab := !concealed && isEnglish(a.item().Episode)
	if a.sidebarTab == tabOverview && !overviewTab {
		a.sidebarTab = tabSentences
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
		if !concealed {
			// The view the panel shows, with the correction at the end of
			// the row on the list of sentences, and under it the search.
			ui.Row(c.Key("panel-head")).FillWidth().Wrap().Gap(space2).AlignItems(ui.Center).Children(func() {
				a.panelViewMenu(c, panelViews{
					all: len(segments), marked: marked, analysed: analysed,
					analysis: isEnglish(a.item().Episode), overview: overviewTab, worksheet: worksheetTab,
				})
				if a.sidebarTab == tabSentences {
					ui.Box(c).Grow(1)
					a.subtitleFixEntry(c)
				}
			})
			if a.inTranscript() && !(a.sidebarTab == tabGrammar && a.grammar.open) {
				ui.TextInput(c.Key("transcript-query"), &a.query).FillWidth().Height(heightControl).Placeholder("搜索字幕或译文").Label("字幕搜索").FontSize(fontSmall)
			}
		}
		if !concealed && a.sidebarTab == tabGrammar && a.grammar.open {
			a.grammarPane(c)
			return
		}
		if a.sidebarTab == tabOverview {
			a.overviewPane(c)
			return
		}
		if a.sidebarTab == tabWorksheet {
			a.worksheetPane(c)
			return
		}
		if a.picking() {
			pickHint(c)
		}
		indices := a.visibleSentences()
		if !concealed && a.query != "" {
			note(c, fmt.Sprintf("匹配 %d 句", len(indices)))
		}
		if len(indices) == 0 {
			if a.sidebarTab == tabGrammar && a.query == "" {
				note(c, "还没有分析过的句子。")
			} else {
				note(c, "没有匹配的字幕。")
			}
			return
		}
		a.followCurrent(indices)
		ui.Box(c).Grow(1).FillWidth().Children(func() {
			a.list.Key = func(row int) any { return segments[indices[row]].ID }
			staggeredRows(c, "sentence-list", a.list, len(indices), uint64(a.sidebarTab), func(row int) {
				a.sentenceRow(c, indices[row])
			}).Fill()
			a.backToCurrent(c, indices)
		})
	})
}

// panelViews is what the panel can show besides the list of sentences, and
// how many sentences each filter of the list has.
type panelViews struct {
	all, marked, analysed int
	// analysis, overview and worksheet say whether the analysed sentences,
	// the 总结 view and the practice view are offered.
	analysis, overview, worksheet bool
}

// panelViewMenu is the one menu of the panel's head. It shows the chosen view
// and lists them all: the sentences, the marked ones, the analysed ones, the
// content summary and the practice.
func (a *app) panelViewMenu(c *ui.Context, v panelViews) {
	type entry struct {
		tab   int
		label string
	}
	list := []entry{{tabSentences, fmt.Sprintf("字幕  %d", v.all)}, {tabBookmarks, fmt.Sprintf("标记的句子  %d", v.marked)}}
	if v.analysis {
		list = append(list, entry{tabGrammar, fmt.Sprintf("语法分析过的句子  %d", v.analysed)})
	}
	var others []entry
	if v.overview {
		others = append(others, entry{tabOverview, "内容总结"})
	}
	if v.worksheet {
		others = append(others, entry{tabWorksheet, a.worksheetLabel()})
	}
	current, tip := "", "切换字幕、总结和练习"
	for _, e := range append(append([]entry{}, list...), others...) {
		if e.tab == a.sidebarTab {
			current = e.label
		}
	}
	if a.sidebarTab == tabSentences {
		// Where the learner is in the list stands in the button, which is
		// the one place the sentences are counted.
		at, of, _ := a.practicePosition()
		current = fmt.Sprintf("字幕  %d / %d", at, of)
		tip = a.practicePositionLabel()
	}
	b := selectButton(c, "panel-view", current).Height(heightControl).Label("面板视图").Tooltip(tip)
	b.PopoverMenuButton(func(m *ui.Menu) {
		for _, e := range list {
			if m.Item(e.label).Radio(a.sidebarTab == e.tab).Chosen() {
				a.sidebarTab = e.tab
			}
		}
		if len(others) > 0 {
			m.Separator()
		}
		for _, e := range others {
			if m.Item(e.label).Radio(a.sidebarTab == e.tab).Chosen() {
				a.sidebarTab = e.tab
			}
		}
	})
}

// visibleSentences applies the search within the selected tab.
func (a *app) visibleSentences() []int {
	q := strings.ToLower(a.query)
	if a.concealsPracticeAnswer() {
		q = ""
	}
	segments := a.item().Episode.Segments
	indices := []int{}
	for i := range segments {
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
	ui.ButtonBase(c.Key("current-cue")).Label("回到当前句").Absolute().Right(space2).Bottom(space2).Size(36, 36).Radius(18).Background(accent).TextColor(onAccent).Children(func() {
		ui.Icon(c, icons[icon]).Size(16, 16)
	}).OnClick(func() { a.list.ScrollIntoView(row) })
}

// sentenceRow is a sentence of the list, with the buttons that bookmark it,
// analyse it and correct its break (in that order) in its corner. They are beside the row's own button, not inside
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
			a.grammarButton(c, seg)
			if a.sidebarTab == tabSentences {
				if iconAction(c, "boundary-"+seg.ID, "修正这句的断句", "split").Size(24, 24).Clicked() {
					a.openBoundaryFix(i)
				}
			}
		})
	})
}

// grammarButton puts the analysis on a sentence: the one way to start it. It
// is on every sentence the model can analyse, dark on the sentence the panel
// shows.
func (a *app) grammarButton(c *ui.Context, seg study.Segment) {
	if !a.grammarPossible() || !analysable(seg) {
		return
	}
	on := a.grammar.open && a.sidebarTab == tabGrammar && a.grammar.target == seg.ID
	b := ui.ButtonBase(c.Key("grammar-"+seg.ID)).Label("分析句子 "+seg.ID).Size(24, 24).Radius(radiusControl).TextColor(muted)
	switch {
	case on:
		b.Background(accent).TextColor(onAccent)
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
	label, name := "标记句子 "+segmentID, "bookmark"
	if saved {
		label, name = "取消标记句子 "+segmentID, "bookmark-on"
	}
	b := ui.ButtonBase(c.Key("bookmark-"+segmentID)).Label(label).Size(24, 24).Radius(radiusControl).TextColor(muted)
	switch {
	case saved:
		b.Background(accent).TextColor(onAccent)
	case b.Hovered():
		b.Background(pressed).TextColor(ink)
	}
	b.Tooltip("标记或取消标记这一句")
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
	inRange := a.inRange(i) || a.rng.state == rangeEnd && i == a.rng.start
	b := ui.ButtonBase(c.Key(seg.ID)).Label("定位句子 "+seg.ID).FillWidth().Padding(space3).Margin(0, 0, space1, 0).Radius(radiusControl)
	if active {
		fill := well
		if !inRange {
			fill = tintOf(seg.ID)
		}
		b.Background(fill).Border(1, line)
	} else if b.Hovered() {
		b.Background(well)
	} else if inRange && a.sidebarTab == tabSentences {
		b.Background(well).Border(1, line)
	}
	b.Children(func() {
		if active {
			selectionEdge(c, true)
		}
		ui.Column(c).FillWidth().Gap(space2).AlignItems(ui.Start).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				chipBg, chipFg := pressed, muted
				if active || a.inRange(i) || (a.rng.state == rangeEnd && i == a.rng.start) {
					chipBg, chipFg = accent, onAccent
				}
				chip := ui.Text(c, clock(seg.Start)).Font("monospace").FontSize(fontCaption).TextColor(chipFg).Padding(1, space2).Background(chipBg).Radius(space2)
				if a.picking() && chipBg != accent {
					chip.Border(1, ink)
				}
				if inRange && a.sidebarTab == tabSentences {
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
