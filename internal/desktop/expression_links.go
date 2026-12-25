package desktop

import (
	"context"
	"fmt"
	"hash/fnv"
	"io"
	"slices"
	"strconv"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

type expressionLinks struct {
	text     string
	returnTo page
	matches  []study.ExpressionLink
	loading  bool
	list     ui.ListState
	used     map[string]bool
	blind    *study.ExpressionLink
	revealed bool
	// playID and playStarted mark the clip playing on this page so its
	// waveform can follow the real elapsed time of the sentence.
	playID      string
	playStarted time.Time
}

func expressionLinkID(link study.ExpressionLink) string {
	return "expression:" + link.EpisodeID + ":" + link.Version + ":" + link.Segment.ID
}

type linkCountQuery struct {
	key, text, origin string
}

// expressionEpisodesSnapshot clones episodes and their subtitle slices on the
// UI thread so background matching never races with in-place translation edits.
func (a *app) expressionEpisodesSnapshot() []study.Episode {
	episodes := make([]study.Episode, len(a.items))
	for i, item := range a.items {
		episodes[i] = item.Episode
		episodes[i].Segments = slices.Clone(item.Episode.Segments)
	}
	return episodes
}

// expressionLibrarySignature summarizes the episodes eligible for cross-material
// matching so cached counts refresh whenever media is added, removed or revised.
func expressionLibrarySignature(items []library.Item) string {
	h := fnv.New64a()
	for _, item := range items {
		ep := item.Episode
		if ep.MediaPath == "" {
			continue
		}
		_, _ = io.WriteString(h, ep.ID)
		_, _ = h.Write([]byte{0})
		_, _ = io.WriteString(h, ep.TranscriptVersion)
		_, _ = h.Write([]byte{0})
		_, _ = io.WriteString(h, strconv.Itoa(len(ep.Segments)))
		_, _ = h.Write([]byte{'\n'})
	}
	return strconv.FormatUint(h.Sum64(), 36)
}

// countExpressionLinksAsync counts cross-material matches off the UI thread and
// reports only entries with at least one match (n > 0).
func (a *app) countExpressionLinksAsync(queries []linkCountQuery, done func(counts map[string]int)) {
	if len(queries) == 0 || len(a.items) < 2 {
		done(map[string]int{})
		return
	}
	episodes := a.expressionEpisodesSnapshot()
	var counts map[string]int
	a.background(func() {
		counts = make(map[string]int, len(queries))
		for _, q := range queries {
			if n := len(study.ExpressionLinks(q.text, q.origin, episodes)); n > 0 {
				counts[q.key] = n
			}
		}
	}, func() {
		done(counts)
	})
}

func (a *app) openExpressionLinks(text, origin string) {
	a.stopWordAudio()
	state := &expressionLinks{text: text, returnTo: a.page, loading: true, used: map[string]bool{}}
	a.collection.links = state
	a.page, a.collectTab = pageCollection, collectExpressions
	a.pageSwapped = true
	episodes := a.expressionEpisodesSnapshot()
	var matches []study.ExpressionLink
	a.background(func() { matches = study.ExpressionLinks(text, origin, episodes) }, func() {
		if a.collection.links == state && a.page == pageCollection {
			state.matches, state.loading = matches, false
		}
	})
}

func (a *app) closeExpressionLinks(state *expressionLinks) {
	a.stopWordAudio()
	a.collection.links = nil
	a.page = state.returnTo
	a.pageSwapped = true
}

func (a *app) expressionLinkTarget(link study.ExpressionLink) (int, int, bool) {
	i := a.itemIndex(link.EpisodeID)
	if i < 0 || a.items[i].Episode.TranscriptVersion != link.Version {
		return 0, 0, false
	}
	for j, s := range a.items[i].Episode.Segments {
		if s.ID == link.Segment.ID && s.Text == link.Segment.Text && s.Start == link.Segment.Start && s.End == link.Segment.End {
			return i, j, true
		}
	}
	return 0, 0, false
}

func (a *app) playExpressionLink(link study.ExpressionLink) {
	i, _, ok := a.expressionLinkTarget(link)
	if !ok {
		a.reportError("原声出处已变更。")
		return
	}
	ep, seg := a.items[i].Episode, link.Segment
	id := expressionLinkID(link)
	state := a.collection.links
	if state != nil {
		state.playID, state.playStarted = "", time.Time{}
	}
	a.startAudio(id, true, true, func(ctx context.Context, started func()) error {
		return a.playEpisodeClip(ctx, ep, seg.Start, seg.End, "", nil, func() {
			if state != nil {
				a.post(func() {
					if a.collection.links == state {
						state.playID, state.playStarted = id, time.Now()
					}
				})
			}
			if started != nil {
				started()
			}
		})
	})
}

func (a *app) nextExpressionLink(state *expressionLinks) {
	previous := state.blind
	for _, different := range []bool{true, false} {
		for _, link := range state.matches {
			id := expressionLinkID(link)
			if state.used[id] || (different && previous != nil && link.EpisodeID == previous.EpisodeID) {
				continue
			}
			if _, _, ok := a.expressionLinkTarget(link); !ok {
				state.used[id] = true
				continue
			}
			state.used[id] = true
			state.blind, state.revealed = &link, false
			a.playExpressionLink(link)
			return
		}
	}
}

// A native virtual list is the local graph: an expression is the hub and
// each row connects it to a source sentence. No custom canvas is needed.
func (a *app) expressionLinksPage(c *ui.Context, state *expressionLinks) {
	if link := state.blind; link != nil {
		a.expressionBlindPage(c, state, *link)
		return
	}
	backButton(c, "links-back", "返回").AlignSelf(ui.Start).OnClick(func() { a.closeExpressionLinks(state) })
	pageHeader(c, state.text, "跨素材出处")
	if state.loading {
		note(c, "正在查找出处…")
		return
	}
	if len(state.matches) == 0 {
		emptyState(c, "link", "暂无其他出处", nil)
		return
	}
	if len(state.used) < len(state.matches) {
		button(c, "links-next", "换一段原声", "", primaryButton).AlignSelf(ui.Start).OnClick(func() { a.nextExpressionLink(state) })
	}
	list := ghostListState(&state.list)
	if list != nil {
		state.list.Key = func(i int) any { return expressionLinkID(state.matches[i]) }
	}
	ui.List(c.Key("expression-link-list-"+state.text), list, len(state.matches), func(i int) {
		a.expressionLinkRow(c, state.matches[i])
	}).Grow(1).FillWidth()
}

func (a *app) expressionLinkRow(c *ui.Context, link study.ExpressionLink) {
	i, j, ok := a.expressionLinkTarget(link)
	if !ok {
		return
	}
	ep := a.items[i].Episode
	seg := ep.Segments[j]
	listCard(c, expressionLinkID(link)).Gap(space2).Children(func() {
		caption(c, fmt.Sprintf("%s · %s", ep.Title, clock(seg.Start))).SingleLine()
		ui.Text(c, seg.Text).FillWidth().FontSize(fontBody)
		if seg.Translation != "" {
			note(c, seg.Translation)
		}
		ui.Row(c).Gap(space2).Children(func() {
			a.expressionLinkAudio(c, link, "播放原声 "+ep.Title+" "+clock(seg.Start))
			button(c, "links-open", "打开素材", "", secondaryButton).OnClick(func() {
				a.openExpressionLinkMaterial(link)
			})
		})
	})
}

func (a *app) expressionLinkAudio(c *ui.Context, link study.ExpressionLink, label string) {
	loading, playing := a.wordAudioState(expressionLinkID(link), true)
	if playing {
		label = "停止原声"
	}
	audioIconButton(c, "links-audio", label, heightControl, loading, playing, func() { a.playExpressionLink(link) })
}

// openExpressionLinkMaterial opens the episode and stops on the sentence the
// original clip came from, without starting playback.
func (a *app) openExpressionLinkMaterial(link study.ExpressionLink) {
	if _, index, ok := a.expressionLinkTarget(link); ok {
		a.stopWordAudio()
		a.openEpisode(link.EpisodeID)
		if item := a.item(); item != nil && item.Episode.ID == link.EpisodeID {
			a.seek(index, false)
		}
	}
}
