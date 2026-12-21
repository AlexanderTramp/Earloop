package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/study"

	"github.com/egoist/mygo/ui"
)

const (
	sentencePanelWidth float32 = 400
	// sentenceListMinHeight keeps the list usable under the practice panel.
	sentenceListMinHeight float32 = 220
)

// Tabs of the study right workbench. tabPractice holds dictation, shadowing
// and round completion; tabSentences, tabBookmarks and tabGrammar are the
// three views of the 字幕 tab.
const (
	tabSentences = iota
	tabBookmarks
	tabGrammar
	tabWorksheet
	tabOverview
	tabPractice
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
	practiceTab := isEnglish(a.item().Episode)
	if a.sidebarTab == tabPractice && !practiceTab {
		a.sidebarTab = tabSentences
	}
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
	// The panel is a light gray reading column running to the edges of the
	// page: the round and the fold button head it, then the tabs of the panel
	// with its menu, the search and the list.
	views := panelViews{
		all: len(segments), marked: marked, analysed: analysed,
		practice: practiceTab, analysis: isEnglish(a.item().Episode), overview: overviewTab, worksheet: worksheetTab,
	}
	panelCol := ui.Column(c).FillWidth().Grow(1).MinHeight(sentenceListMinHeight).Padding(0, space4, 0, space4).Gap(space3)
	if vibrantOn {
		panelCol.Padding(space3, space4, space4, space4).Radius(26).Background(surface).Border(1, vibrantBorder()).Shadow(0, 14, 36, 0, withAlpha(ui.Hex("#4C1D95"), .08))
	} else {
		panelCol.Background(sidebarBg)
	}
	panelCol.Children(func() {
		// On Windows the caption buttons occupy the trailing corner of the top
		// band, so the segmented tabs drop to the row below to avoid colliding.
		tabsInTop := c.TitleBar().Right == 0
		ui.Row(c.Key("panel-top-bar")).FillWidth().Height(topBarHeight).Shrink(0).Gap(space1).AlignItems(ui.Center).DragWindow().Children(func() {
			if tabsInTop && (!concealed || practiceTab) {
				a.panelTabs(c, views)
				ui.Box(c).Grow(1)
			}
			if !vibrantOn {
				ui.Row(c.Key("panel-tools")).Shrink(0).Gap(space1).AlignItems(ui.Center).Children(func() {
					a.roundMenu(c)
					a.foldToggle(c)
					if tabsInTop {
						a.studyMoreMenu(c)
					}
				})
			}
			if !tabsInTop {
				ui.Box(c).Grow(1)
			}
		})
		if !tabsInTop && (!concealed || practiceTab) {
			ui.Row(c.Key("panel-tabs-row")).FillWidth().Shrink(0).AlignItems(ui.Center).Children(func() {
				a.panelTabs(c, views)
				ui.Box(c).Grow(1)
				a.studyMoreMenu(c)
			})
		}
		a.roundProgress(c)
		if !concealed && a.inTranscript() {
			ui.Row(c.Key("panel-head-row")).FillWidth().Shrink(0).Height(heightControl).Gap(space2).AlignItems(ui.Center).Children(func() {
				if !(a.sidebarTab == tabGrammar && a.grammar.open) {
					q := ui.TextInput(c.Key("transcript-query"), &a.query).Grow(1).MinWidth(0).Height(heightControl).Background(surface).Placeholder("搜索字幕或译文").Label("字幕搜索").FontSize(fontSmall)
					if vibrantOn {
						qBg := vibrantLightWell
						if appDark {
							qBg = withAlpha(ui.Hex("#FFFFFF"), .07)
						}
						q.Radius(999).Background(qBg).Border(1, vibrantBorder()).Padding(0, 14)
					}
				} else {
					ui.Box(c).Grow(1)
				}
				if a.sidebarTab == tabSentences {
					at, of, _ := a.practicePosition()
					ui.Text(c, fmt.Sprintf("%d / %d", at, of)).FontSize(fontSmall).TextColor(muted).SingleLine().Shrink(0)
				}
				a.subtitleMenuEntry(c, views)
			})
		}
		if a.sidebarTab == tabPractice && practiceTab {
			a.practicePane(c)
			return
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
		// A correction chosen in the head above may have rewritten the transcript.
		segments = a.item().Episode.Segments
		indices := a.visibleSentences()
		if !concealed && a.query != "" && len(indices) > 0 {
			note(c, fmt.Sprintf("匹配 %d 句", len(indices)))
		}
		if len(indices) == 0 {
			switch {
			case a.query != "":
				emptyState(c, "search", "没有匹配的字幕。", nil)
			case a.sidebarTab == tabGrammar:
				emptyState(c, "g-tree", "还没有分析过的句子。", nil)
			case a.sidebarTab == tabBookmarks:
				emptyState(c, "bookmark", "暂无标记句子", nil)
			default:
				emptyState(c, "captions", "暂无字幕", nil)
			}
			a.generatedFooter(c)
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
		a.generatedFooter(c)
	})
}

// panelViews is what the panel can show besides the list of sentences, and
// how many sentences each filter of the list has.
type panelViews struct {
	all, marked, analysed int
	// practice, analysis, overview and worksheet say which workbench views are offered.
	practice, analysis, overview, worksheet bool
}

// panelTabs is the row of the workbench views: 练习, 字幕, and when the episode
// has them, 总结 and 课后题. They are real tabs of one tab list, so the arrows
// and Home/End move between them and assistive technology sees the chosen view.
func (a *app) panelTabs(c *ui.Context, v panelViews) {
	type viewTab struct {
		tab  int
		name string
	}
	var tabs []viewTab
	if v.practice {
		tabs = append(tabs, viewTab{tabPractice, "练习"})
	}
	tabs = append(tabs, viewTab{tabSentences, "字幕"})
	if v.overview {
		tabs = append(tabs, viewTab{tabOverview, "总结"})
	}
	if v.worksheet {
		name := "练习"
		if v.practice {
			name = "课后题"
		}
		tabs = append(tabs, viewTab{tabWorksheet, name})
	}
	selected := 0
	for i, t := range tabs {
		if t.tab == tabSentences && a.inTranscript() {
			selected = i
		} else if t.tab != tabSentences && a.sidebarTab == t.tab {
			selected = i
		}
	}
	shown := selected
	parts := ui.TabsBase(c.Key("panel-tabs"), &selected, len(tabs))
	trackBg := well
	trackRad := float32(10)
	tabRad := float32(7)
	if vibrantOn {
		trackRad = 999
		tabRad = 999
		if !appDark {
			trackBg = vibrantLightWell
		}
	}
	parts.List.Background(trackBg).Radius(trackRad).Padding(3).Gap(2).Height(32).Shrink(0).AlignItems(ui.Center).Children(func() {
		for i, t := range tabs {
			on := i == shown
			tab := parts.Tab(i).Height(26).Padding(0, space2+2).Radius(tabRad).TextColor(muted).Transition(colorTransition)
			if on {
				if vibrantOn {
					tab.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF"))
				} else {
					tab.Background(surface).TextColor(ink)
					if !appDark {
						tab.Shadow(0, 1, 2, 0, shadowOf(.06))
					}
				}
			} else if tab.Hovered() {
				tab.TextColor(ink)
			}
			tab.Children(func() {
				text := ui.Text(c, t.name).FontSize(fontBody).SingleLine()
				if on {
					text.Bold()
				}
			})
		}
	})
	if selected != shown {
		a.sidebarTab = tabs[selected].tab
		c.Invalidate()
	}
}

// subtitleMenuEntry is the menu at the end of the panel's head: the filters
// of the subtitle list (all sentences, the marked ones, the analysed ones),
// then the corrections of the transcript.
func (a *app) subtitleMenuEntry(c *ui.Context, v panelViews) {
	menu := ui.ButtonBase(c.Key("subtitle-fix")).Label("更多字幕操作").Tooltip("更多").Size(heightControl, heightControl).Radius(radiusControl).TextColor(muted)
	if menu.Hovered() {
		menu.Background(pressed).TextColor(ink)
	}
	menu.Children(func() { icon(c, "more", 16) })
	menu.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item(fmt.Sprintf("全部字幕  %d", v.all)).Radio(a.sidebarTab == tabSentences).Chosen() {
			a.sidebarTab = tabSentences
		}
		if m.Item(fmt.Sprintf("标记的句子  %d", v.marked)).Radio(a.sidebarTab == tabBookmarks).Chosen() {
			a.sidebarTab = tabBookmarks
		}
		if v.analysis {
			if m.Item(fmt.Sprintf("语法分析过的句子  %d", v.analysed)).Radio(a.sidebarTab == tabGrammar).Chosen() {
				a.sidebarTab = tabGrammar
			}
		}
		m.Separator()
		if m.Item("重新转写字幕").Chosen() {
			a.retr.open = true
		}
		if m.Item("纠正整集断句").Chosen() {
			a.resetSegmentation()
			a.subtitleFixOpen = true
		}
		if a.canRegroup() && m.Item("按整句重新分句").Chosen() {
			a.regroupSentences()
		}
		if a.segmentation.undo != nil && m.Item("撤销上次纠正").Chosen() {
			a.undoSegmentation()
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

// sentenceRow is a sentence of the list. Its tools (mark, analyse, and a menu
// of the rarer corrections) are beside the row's own button, not inside it, so
// that a click acts on the sentence without moving the playback there. They
// show on the sentence being practised, under the pointer or holding the
// keyboard focus, so the list reads as text; a mark that is set stays shown.
func (a *app) sentenceRow(c *ui.Context, i int) {
	item := a.item()
	seg := item.Episode.Segments[i]
	row := ui.Box(c.Key("sentence-" + seg.ID)).FillWidth()
	current := seg.ID == a.segment().ID
	menu := a.sentenceMoreOpen(item.Episode.ID, item.Episode.TranscriptVersion, seg.ID)
	tools := current || row.Hovered() || row.FocusWithin() || *menu
	row.Children(func() {
		a.sentenceEntry(c, i)
		saved := a.bookmarks[seg.ID]
		if !tools && !saved {
			return
		}
		ui.Row(c.Key("tools-" + seg.ID)).Absolute().Right(space2).Top(space2).Gap(space1).Children(func() {
			if a.sidebarTab == tabGrammar && a.analysed[seg.ID] != "" {
				if tools {
					a.grammarDeleteButton(c, seg)
				}
			} else {
				a.bookmarkButton(c, seg.ID)
			}
			if !tools {
				return
			}
			a.grammarButton(c, seg)
			if a.sidebarTab == tabSentences {
				a.sentenceMoreMenu(c, i, seg, menu)
			}
		})
	})
}

// sentenceMoreOpen returns the open state of a sentence's more menu so the
// row keeps its hover-revealed tools while the menu shows: the menu takes the
// pointer and the focus, which would otherwise hide the button its menu is for.
func (a *app) sentenceMoreOpen(episodeID, version, segmentID string) *bool {
	key := sentenceRequestKey(episodeID, version, segmentID)
	if a.sentenceMenus == nil {
		a.sentenceMenus = map[string]*bool{}
	}
	open := a.sentenceMenus[key]
	if open == nil {
		open = new(bool)
		a.sentenceMenus[key] = open
	}
	return open
}

// sentenceMoreMenu is the menu of the corrections a sentence rarely needs.
func (a *app) sentenceMoreMenu(c *ui.Context, i int, seg study.Segment, open *bool) {
	b := ui.ButtonBase(c.Key("more-"+seg.ID)).Label("更多句子操作 "+seg.ID).Tooltip("更多").Size(24, 24).Radius(radiusControl).TextColor(muted)
	if b.Hovered() {
		b.Background(pressed).TextColor(ink)
	}
	b.Children(func() { icon(c, "more", 14) })
	b.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item("编辑本句").Chosen() {
			a.openSentenceEdit(i)
		}
		if m.Item("修正这句的断句").Chosen() {
			a.openBoundaryFix(i)
		}
		item := a.item()
		if item != nil && len(item.Episode.Segments) > 1 {
			if m.Item("删除本句").Chosen() {
				a.deleteSentence(i)
			}
		}
		if item == nil || !a.listTextShown(i, seg.ID == a.segment().ID) {
			return
		}
		ep := item.Episode
		request := a.tr.sentences[sentenceRequestKey(ep.ID, ep.TranscriptVersion, seg.ID)]
		switch {
		case request != nil && request.retranslate && request.busy:
			m.Item("重译中").Disabled(true)
		case request != nil && request.retranslate && request.err != "":
			if m.Item("重试翻译本句").Chosen() {
				a.retrySentence(seg.ID)
			}
		case a.canRetranslateSentence(seg.ID):
			if a.translating(ep.ID) || a.tr.replace[ep.ID] > 0 {
				m.Item("重新翻译本句").Disabled(true)
			} else if m.Item("重新翻译本句").Chosen() {
				a.retranslateSentence(seg.ID)
			}
		}
		if a.sentenceRetranslation(seg.ID) != nil && m.Item("撤销本次重译").Chosen() {
			a.undoRetranslateSentence(seg.ID)
		}
	}, ui.PopoverMenuButtonOptions{Open: open})
}

// sentenceRetranslateStatus is the short state beside a sentence's time while
// its Chinese is being replaced or the replacement failed.
func (a *app) sentenceRetranslateStatus(seg study.Segment) string {
	item := a.item()
	if item == nil {
		return ""
	}
	request := a.tr.sentences[sentenceRequestKey(item.Episode.ID, item.Episode.TranscriptVersion, seg.ID)]
	if request == nil || !request.retranslate {
		return ""
	}
	if request.busy {
		return "重译中"
	}
	if request.err != "" {
		return "重译失败"
	}
	return ""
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

// rowMark is what the list says of a sentence the learner has been through
// in the round: the sentence was done on its own (a tick), or it was looked at
// or checked with help, so that its text is on show (an eye). Only what the
// round recorded counts; a sentence never reached has no mark.
type rowMark int

const (
	markNone rowMark = iota
	markDone
	markSeen
)

// sentenceMark reads the mark of the sentence the block i belongs to from the
// round being practised.
func (a *app) sentenceMark(i int) rowMark {
	r := a.item().Session.Round
	if r == nil {
		return markNone
	}
	seg := a.item().Episode.Segments[i]
	unit := a.roundUnit(seg.ID)
	if unit < 0 {
		return markNone
	}
	id := a.sentenceUnits()[unit].Segment.ID
	if _, in := a.inRound(id); !in {
		return markNone
	}
	switch {
	case r.Independent[id]:
		return markDone
	case r.Assisted[id] || r.Looked[id]:
		return markSeen
	case a.item().Session.Mode != study.Dictation && r.Heard[id]:
		return markDone
	}
	return markNone
}

// listTextShown says that a row of the list shows its text. Dictation and the
// blind listening keep the sentences they ask for hidden; a sentence the
// learner has already checked or looked at in the round is on show again, and
// so is the current one once its original is revealed.
func (a *app) listTextShown(i int, active bool) bool {
	item := a.item()
	if item == nil {
		return false
	}
	if a.concealsPracticeAnswer() {
		return false
	}
	if item.Session.Mode != study.Dictation {
		return true
	}
	if active {
		return a.revealed
	}
	return a.sentenceMark(i) != markNone
}

// hiddenLine is the stand-in for a sentence kept from view: a few quiet bars
// of varying length, which say that there is a sentence without saying
// anything of it. The bars come from the sentence's ID, not from its words.
func hiddenLine(c *ui.Context, id string, active bool) {
	var h uint32 = 2166136261
	for _, r := range id {
		h = (h ^ uint32(r)) * 16777619
	}
	fill := pressed
	if active {
		fill = withAlpha(accent, .35)
	}
	n := 3 + int(h%3)
	ui.Row(c.Key("hidden-"+id)).FillWidth().Gap(space2).Padding(space1, 0).Children(func() {
		for k := 0; k < n; k++ {
			h = h*1664525 + 1013904223
			ui.Box(c.Key(k)).Width(float32(24 + h>>24%36)).Height(space2).Shrink(1).Radius(space1).Background(fill)
		}
	})
}

// sentenceEntry is the row button of a sentence: its time and its lines.
func (a *app) sentenceEntry(c *ui.Context, i int) {
	s := a.segment()
	seg := a.item().Episode.Segments[i]
	active := seg.ID == s.ID
	inRange := a.inRange(i) || a.rng.state == rangeEnd && i == a.rng.start
	mark := a.sentenceMark(i)
	b := ui.ButtonBase(c.Key(seg.ID)).Label("定位句子 "+seg.ID).FillWidth().Padding(space2, space3).Margin(0, 0, space1, 0).Radius(radiusControl)
	if vibrantOn {
		b.Padding(14, 16).Margin(0, 0, space2, 0).Radius(16)
		if active {
			actBg := ui.Hex("#FFF6F9")
			if appDark {
				actBg = withAlpha(accent, .14)
			}
			b.Background(actBg).Border(2, accent).Shadow(0, 8, 20, 0, withAlpha(accent, .16))
		} else {
			cardBg := ui.Hex("#F9F8FD")
			if appDark {
				cardBg = withAlpha(ui.Hex("#FFFFFF"), .05)
			}
			if b.Hovered() || (inRange && a.sidebarTab == tabSentences) {
				cardBg = well
			}
			b.Background(cardBg).Border(1, vibrantBorder())
		}
	} else if active {
		fill := accentSoft
		if !branded {
			fill = surface
		}
		if rainbowOn {
			fill = tintOf(seg.ID)
		}
		if inRange {
			fill = well
		}
		b.Background(fill)
	} else if b.Hovered() {
		b.Background(pressed)
	} else if inRange && a.sidebarTab == tabSentences {
		b.Background(pressed)
	}
	b.Children(func() {
		ui.Column(c).FillWidth().Gap(space2).AlignItems(ui.Start).Children(func() {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				marked := active || a.inRange(i) || (a.rng.state == rangeEnd && i == a.rng.start)
				stamp := ui.Text(c, clock(seg.Start)).Font("monospace").FontSize(fontCaption).TextColor(muted)
				switch {
				case marked && (a.picking() || inRange):
					stamp.TextColor(onAccent).Padding(2, 9).Background(accent).Radius(999).Bold()
				case vibrantOn && active:
					stamp.FontSize(11).Bold().TextColor(accentText()).Padding(2, 9).Background(accentSoft).Radius(999)
				case vibrantOn:
					pillBg, pillFg := vibrantLavender, vibrantViolet
					if appDark {
						pillBg, pillFg = withAlpha(vibrantViolet, .22), ui.Hex("#C4B5FD")
					}
					stamp.FontSize(11).Bold().TextColor(pillFg).Padding(2, 9).Background(pillBg).Radius(999)
				case active:
					stamp.TextColor(accentText()).Bold()
				}
				if a.picking() && !marked {
					stamp.Border(1, ink).Padding(1, space2).Radius(space2)
				}
				if active && !inRange {
					ui.Icon(c, icons["waveform"]).Size(14, 14).TextColor(accentText())
				}
				if inRange && a.sidebarTab == tabSentences {
					ui.Text(c, "AB 段").FontSize(fontCaption).TextColor(muted)
				}
				if a.listTextShown(i, active) {
					if status := a.sentenceRetranslateStatus(seg); status != "" {
						ui.Text(c, status).FontSize(fontCaption).TextColor(muted).SingleLine()
					}
				}
				ui.Box(c).Grow(1)
				switch mark {
				case markDone:
					ui.Icon(c, icons["check-circle"]).Size(16, 16).TextColor(good)
				case markSeen:
					ui.Icon(c, icons["eye"]).Size(16, 16).TextColor(muted)
				}
				ui.Box(c).Width(24).Height(24)
			})
			if !a.listTextShown(i, active) {
				hiddenLine(c, seg.ID, active)
				return
			}
			if a.subtitleView == 0 || a.subtitleView == 1 {
				a.englishLine(c, "list", seg, func(line ui.Element) {
					if vibrantOn {
						line.FillWidth().FontSize(16).LineHeight(1.42).FontWeight(600).Balance().MaxLines(6).TextAlign(ui.Start)
						if active {
							line.Bold()
						}
						return
					}
					line.FillWidth().FontSize(fontReading).LineHeight(lineHeight).Balance().MaxLines(6).TextAlign(ui.Start)
					if active {
						line.FontWeight(500)
					}
				})
			}
			if (a.subtitleView == 0 || a.subtitleView == 2) && seg.Translation != "" {
				if vibrantOn {
					zhCol := ui.Hex("#5B5478")
					if appDark {
						zhCol = ui.Hex("#C4BEE6")
					}
					ui.Text(c, seg.Translation).FillWidth().FontSize(13).LineHeight(1.45).TextColor(zhCol).MaxLines(3).TextAlign(ui.Start)
				} else {
					ui.Text(c, seg.Translation).FillWidth().FontSize(fontSmall).LineHeight(lineHeight).TextColor(muted).MaxLines(3).TextAlign(ui.Start)
				}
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

// studyMoreMenu is the player page's more menu, holding less frequent controls
// such as AB range looping and small-goal round selection alongside diagnosis.
func (a *app) studyMoreMenu(c *ui.Context) {
	var b ui.Element
	if vibrantOn {
		bg, bd, lip, fg := ui.Hex("#FAF8FF"), ui.Hex("#E2DCFA"), ui.Hex("#E4DDF9"), ui.Hex("#7C3AED")
		if appDark {
			bg, bd, lip, fg = withAlpha(ui.Hex("#FFFFFF"), .09), withAlpha(ui.Hex("#FFFFFF"), .16), withAlpha(ui.Hex("#000000"), .35), ui.Hex("#C4B5FD")
		}
		b = ui.ButtonBase(c.Key("study-more")).Label("更多").Tooltip("更多").Size(36, 36).Radius(999).
			Background(bg).Border(1, bd).TextColor(fg).Shadow(0, 2, 0, 0, lip).Shrink(0).Transition(colorTransition)
		if b.Hovered() {
			b.Background(mix(bg, fg, .10))
		}
		pressFeedback(b, b.Pressed())
		b.Children(func() { ui.Icon(c, icons["more"]).Size(16, 16).TextColor(fg) })
	} else {
		b = iconAction(c, "study-more", "更多", "more")
	}
	b.PopoverMenuButton(func(m *ui.Menu) {
		if item := a.item(); item != nil && len(a.sentenceUnits()) > 0 && !a.practice.RoundEnd {
			if a.roundStatus() == "" {
				for _, size := range study.RoundSizes {
					if m.Item(fmt.Sprintf("练 %d 句", size)).Radio(a.roundSize() == size).Chosen() {
						a.startRound(size, true)
					}
				}
			} else if m.Item("结束本轮").Chosen() {
				a.endRound()
			}
			m.Separator()
		}
		if item := a.item(); item != nil && item.Session.Mode == study.Watch && !a.blindListeningActive() {
			label := a.rangeLabel()
			if combo, ok := a.comboFor(scRange); ok {
				label += " · " + comboText(combo)
			}
			if m.Item(label).Chosen() {
				a.toggleRange()
			}
			m.Separator()
		}
		if m.Item("问题诊断").Chosen() {
			a.openDiagnosis("play", "")
		}
	})
}
