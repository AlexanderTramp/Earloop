package desktop

import (
	"context"
	"fmt"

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
	picks  [collectCount][]library.Pick
	loaded bool
	list   [collectCount]ui.ListState
	links  *expressionLinks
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
	a.loadCollection()
	grammar := a.grammarCollection()
	counts := [collectCount]int{collectWords: len(a.words().Words), collectGrammar: len(grammar)}
	for tab, picks := range a.collection.picks {
		counts[tab] += len(picks)
	}
	pageHeader(c, "收藏", "")
	names := make([]string, collectCount)
	for i, name := range collectionNames {
		names[i] = fmt.Sprintf("%s  %d", name, counts[i])
	}
	ui.Row(c.Key("collection-tabs")).FillWidth().Children(func() {
		if clicked := segmented(c, "collection-switch", names, a.collectTab); clicked >= 0 && clicked != a.collectTab {
			a.openCollection(clicked)
		}
	})
	tab := a.collectTab
	if counts[tab] == 0 {
		emptyState(c, "bookmark", "还没有收藏的"+collectionNames[tab]+"。", nil)
		return
	}
	var words []wordbook.Word
	if tab == collectWords && len(a.words().Words) > 0 {
		a.wordBookHeading(c)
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
	cols := a.cardColumns(c, collectionCardMinWidth, 3)
	rows := cardRows(counts[tab], cols)
	list := &a.collection.list[tab]
	list.Key = func(i int) any { return key(rows[i][0]) }
	staggeredList(c, "collection-list-"+collectionPickKinds[tab], list, len(rows), 0, func(row int, entry listEntry) {
		start, end := rows[row][0], rows[row][1]
		cardGrid(c, "cards-"+key(start), cols).Children(func() {
			for i := start; i < end; i++ {
				el := entry.apply(listCard(c, key(i)), row, i-start, cols)
				switch {
				case i < len(picks):
					a.pickRow(c, el, tab, picks[i])
				case tab == collectWords:
					a.wordRow(c, el, words[i-len(picks)])
				default:
					a.grammarBookRow(c, el, grammar[i-len(picks)])
				}
			}
		})
	}).Grow(1).FillWidth()
}

const collectionCardMinWidth float32 = 460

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
		ui.Row(c).Absolute().Right(space4).Top(space4).Children(func() {
			if iconAction(c, "pick-remove-"+pickID(p), "取消收藏"+collectionNames[tab]+" "+p.Text, "trash").Size(24, 24).Clicked() {
				a.removePick(p)
			}
		})
	})
}

// pickSource is the sentence a collected entry came from, with its
// translation and the speaker that plays it over the page.
func (a *app) pickSource(c *ui.Context, p library.Pick, episode study.Episode, seg study.Segment) {
	ui.Column(c).FillWidth().Gap(2).Padding(space2, space3).Background(well).Radius(radiusControl).Children(func() {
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
