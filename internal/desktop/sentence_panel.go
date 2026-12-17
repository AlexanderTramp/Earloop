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
	// The panel is a light gray reading column running to the edges of the
	// page: the round and the fold button head it, then the view of the
	// subtitles with its menu, the search and the list.
	ui.Column(c).FillWidth().Grow(1).MinHeight(sentenceListMinHeight).Padding(0, space3, 0, space3).Gap(space3).Background(sidebarBg).Children(func() {
		a.studyPanelHead(c)
		if !concealed {
			// The view the panel shows, with the menu of corrections at the
			// end of the row on the list of sentences, and under it the search.
			ui.Row(c.Key("panel-head")).FillWidth().Shrink(0).Gap(space2).AlignItems(ui.Center).Children(func() {
				a.panelViewMenu(c, panelViews{
					all: len(segments), marked: marked, analysed: analysed,
					analysis: isEnglish(a.item().Episode), overview: overviewTab, worksheet: worksheetTab,
				})
				ui.Box(c).Grow(1)
				if a.sidebarTab == tabSentences {
					a.subtitleFixEntry(c)
				}
			})
			if a.inTranscript() && !(a.sidebarTab == tabGrammar && a.grammar.open) {
				ui.TextInput(c.Key("transcript-query"), &a.query).FillWidth().Height(heightControl).Background(surface).Placeholder("搜索字幕或译文").Label("字幕搜索").FontSize(fontSmall)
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
	// analysis, overview and worksheet say whether the analysed sentences,
	// the 总结 view and the practice view are offered.
	analysis, overview, worksheet bool
}

// panelViewMenu is the one menu of the panel's head. It shows the chosen view
// and lists them all: the sentences, the marked ones, the analysed ones, the
// content summary and the practice.
func (a *app) panelViewMenu(c *ui.Context, v panelViews) {
	type entry struct {
		tab         int
		name, count string
	}
	label := func(e entry) string { return strings.TrimSpace(e.name + "  " + e.count) }
	list := []entry{{tabSentences, "字幕", fmt.Sprint(v.all)}, {tabBookmarks, "标记的句子", fmt.Sprint(v.marked)}}
	if v.analysis {
		list = append(list, entry{tabGrammar, "语法分析过的句子", fmt.Sprint(v.analysed)})
	}
	var others []entry
	if v.overview {
		others = append(others, entry{tabOverview, "内容总结", ""})
	}
	if v.worksheet {
		others = append(others, entry{tabWorksheet, a.worksheetLabel(), ""})
	}
	head, detail, tip := "", "", "切换字幕、总结和练习"
	for _, e := range append(append([]entry{}, list...), others...) {
		if e.tab == a.sidebarTab {
			head, detail = e.name, e.count
		}
	}
	if a.sidebarTab == tabSentences {
		// Where the learner is in the list stands in the button, which is
		// the one place the sentences are counted.
		at, of, _ := a.practicePosition()
		detail = fmt.Sprintf("%d / %d", at, of)
		tip = a.practicePositionLabel()
	}
	b := titleMenuButton(c, "panel-view", head, detail).Label("面板视图").Tooltip(tip)
	b.PopoverMenuButton(func(m *ui.Menu) {
		for _, e := range list {
			if m.Item(label(e)).Radio(a.sidebarTab == e.tab).Chosen() {
				a.sidebarTab = e.tab
			}
		}
		if len(others) > 0 {
			m.Separator()
		}
		for _, e := range others {
			if m.Item(label(e)).Radio(a.sidebarTab == e.tab).Chosen() {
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
		if m.Item("修正这句的断句").Chosen() {
			a.openBoundaryFix(i)
		}
		item := a.item()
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
	if active {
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
					stamp.TextColor(onAccent).Padding(1, space2).Background(accent).Radius(space2)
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
					line.FillWidth().FontSize(fontReading).LineHeight(lineHeight).Balance().MaxLines(6).TextAlign(ui.Start)
					if active {
						line.FontWeight(500)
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

// studyMoreMenu is the player page's more menu, with the way into diagnosis.
func (a *app) studyMoreMenu(c *ui.Context) {
	b := iconAction(c, "study-more", "更多", "more")
	b.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item("问题诊断").Chosen() {
			a.openDiagnosis("play", "")
		}
	})
}
