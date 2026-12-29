package desktop

import (
	"context"
	"fmt"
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

// collectionPickKinds are the 精听 sections whose entries each broad category
// of 收藏 keeps. A pick keeps the section it came from as its Kind, so the
// card can still say which kind it is.
var collectionPickKinds = [collectCount][]string{
	{"words", "key_words", "hard_words", "technical_words"},
	{"grammar"},
	{"expressions", "collocations", "informal"},
	{"difficulties", "long_sentences", "listening"},
}

// collectionListKeys give each category one stable list identity.
var collectionListKeys = [collectCount]string{"words", "grammar", "expressions", "difficulties"}

// collectionState is what the 收藏 page keeps, touched on the UI thread only.
type collectionState struct {
	// picks are the entries collected from every episode, by category, read
	// when the page is opened and after an entry is taken back.
	picks      [collectCount][]library.Pick
	loaded     bool
	list       [collectCount]ui.ListState
	links      *expressionLinks
	linkCounts map[string]int
	linkSig    string
	linkGen    int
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
	for tab, kinds := range collectionPickKinds {
		picks, err := a.store.AllPicks(kinds...)
		if err != nil {
			a.reportError("收藏无法读取：" + err.Error())
		}
		a.collection.picks[tab] = picks
	}
	a.refreshCollectionLinkCounts()
}

func (a *app) refreshCollectionLinkCounts() {
	exprs := a.collection.picks[collectExpressions]
	sig := expressionLibrarySignature(a.items)
	queries := make([]linkCountQuery, 0, len(exprs))
	for _, p := range exprs {
		queries = append(queries, linkCountQuery{key: pickID(p), text: p.Text, origin: p.EpisodeID})
	}
	a.collection.linkSig = sig
	a.collection.linkGen++
	gen := a.collection.linkGen
	a.collection.linkCounts = map[string]int{}
	a.countExpressionLinksAsync(queries, func(counts map[string]int) {
		if a.collection.linkGen == gen && a.collection.linkSig == sig {
			a.collection.linkCounts = counts
		}
	})
}

func (a *app) expressionLinksButton(c *ui.Context, p library.Pick) {
	if n := a.collection.linkCounts[pickID(p)]; n > 0 {
		button(c, "expression-links-"+pickID(p), fmt.Sprintf("另见 %d 处", n), "", secondaryButton).
			Label("跨素材出处 " + p.Text).OnClick(func() { a.openExpressionLinks(p.Text, p.EpisodeID) })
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
	if a.collection.loaded && a.collection.linkSig != expressionLibrarySignature(a.items) {
		a.refreshCollectionLinkCounts()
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

// vibrantCollectionLayout is the collection page: category pills with counts
// over the crisp white cards of the chosen category, across the full width.
func (a *app) vibrantCollectionLayout(c *ui.Context) {
	a.loadCollection()
	grammar := a.grammarCollection()
	counts := [collectCount]int{collectWords: len(a.words().Words), collectGrammar: len(grammar)}
	for tab, picks := range a.collection.picks {
		counts[tab] += len(picks)
	}
	ui.Column(c.Key("vibrant-collection-shell")).Grow(1).FillWidth().Gap(space4).Children(func() {
		ui.Column(c.Key("collection-left")).FillWidth().Grow(1).MinHeight(0).Gap(space4).Children(func() {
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
				if _, due := a.wordProgress(study.ReviewDay(time.Now())); len(due) > 0 {
					button(c, "collection-word-review", fmt.Sprintf("复习生词 · %d 个", len(due)), "book", secondaryButton).
						Height(34).Shrink(0).OnClick(func() { a.startWordReview(due) })
				}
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
			cols := 3
			if w, _ := c.Size(); w < 1180 {
				cols = 2
			}
			rows := cardRows(counts[tab], cols)
			list.Key = func(r int) any { return key(rows[r][0]) }
			staggeredList(c, "collection-list-"+collectionListKeys[tab], list, len(rows), 0, func(r int, entry listEntry) {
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
		ui.Box(c).Grow(1)
		if clicked := headerSegmented(c, "collection-switch", collectionNames[:], a.collectTab); clicked >= 0 && clicked != a.collectTab {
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
		staggeredList(c, "collection-list-"+collectionListKeys[tab], list, len(rows), 0, func(r int, entry listEntry) {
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
	staggeredList(c, "collection-list-"+collectionListKeys[tab], list, counts[tab], 0, func(i int, entry listEntry) {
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

// pickTypeLabel is the short detail a collected entry shows under its note:
// the part of speech of a word, the kind of a sound difficulty, or the name
// saved by an older version for what made the line hard.
func pickTypeLabel(kind, typ string) string {
	switch {
	case typ == "":
		return ""
	case isWordKind(kind) || kind == "listening":
		return typ
	case kind == "difficulties":
		return difficultyLabels[typ]
	}
	return ""
}

// pickRow is one collected entry: the card of the study page's overview, the
// button that takes it back in its corner, and the sentence it came from with
// the means to hear it.
func (a *app) pickRow(c *ui.Context, el ui.Element, tab int, p library.Pick) {
	kind := overviewKinds[0]
	if k, ok := overviewKindFor(p.Kind); ok {
		kind = k
	} else {
		kind.name = collectionNames[tab]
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
			pillBg, pillFg, pillLabel := vibrantLavender, vibrantViolet, kind.name
			switch tab {
			case collectWords:
				pillBg, pillFg = ui.Hex("#FFF1F2"), ui.Hex("#E11D48")
			case collectExpressions:
				pillBg, pillFg = ui.Hex("#ECFDF5"), ui.Hex("#047857")
			case collectGrammar:
				pillBg, pillFg = ui.Hex("#EFF6FF"), ui.Hex("#0284C7")
			case collectDifficulties:
				pillBg, pillFg = ui.Hex("#FFF7ED"), ui.Hex("#EA580C")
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
			if label := pickTypeLabel(kind.key, p.Type); label != "" {
				caption(c, label)
			}
			if p.Pattern != "" {
				caption(c, p.Pattern)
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
				a.expressionLinksButton(c, p)
			}
			return
		}
		cardBody(c, kind, overviewCard{text: p.Text, note: p.Note, typ: p.Type, pattern: p.Pattern, label: kind.name, index: -1}, at, pickButtonSize, false)
		if known {
			a.pickSource(c, p, episode, seg)
		}
		if episode.Title != "" {
			caption(c, episode.Title).SingleLine()
		}
		if tab == collectExpressions {
			a.expressionLinksButton(c, p)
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
	if item := a.item(); item != nil && item.Episode.ID == p.EpisodeID {
		if picks, err := a.store.Picks(p.EpisodeID); err == nil {
			a.phrase.picksEpID = p.EpisodeID
			a.phrase.picks = picks
			a.phrase.savedKey = ""
			if a.overview.key != "" {
				a.overview.picks = picks
			}
		} else {
			a.phrase.picksEpID = ""
			a.phrase.picks = nil
			a.phrase.savedKey = ""
		}
	}
}
