package desktop

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// expressionBlindPage is the 30/96 original-audio listen view: the clip's card
// on the left, its subtitle (or neutral placeholders while hidden) on the
// right, one waveform, and the next action fixed under the reading column.
func (a *app) expressionBlindPage(c *ui.Context, state *expressionLinks, link study.ExpressionLink) {
	m := a.detailMetrics(c)
	id := expressionLinkID(link)
	loading, playing := a.wordAudioState(id, true)
	progress, _ := a.expressionPlayProgress(state, link)
	if playing {
		c.After(detailPlayTick)
	}
	i, j, ok := a.expressionLinkTarget(link)
	episode := study.Episode{}
	var seg study.Segment
	if ok {
		episode = a.items[i].Episode
		seg = episode.Segments[j]
	} else {
		seg = link.Segment
	}
	title, source, cover := episode.Title, a.detailSource(episode), a.episodeThumb(episode)
	if !ok {
		title, source, cover = "原声片段", "", ""
	} else if !state.revealed && detailLeaks(title, seg.Text) {
		// A title that gives the sentence away is replaced by the safe source
		// name, with the same neutral artwork a missing cover uses.
		title, source, cover = source, "", ""
		if title == "" || detailLeaks(title, seg.Text) {
			title = "原声片段"
		}
	}
	if title == "" {
		title = source
	}
	timeRange := detailClockRange(seg.Start, seg.End)

	status := make([]struct{ done, current bool }, len(state.matches))
	used := 0
	for n, match := range state.matches {
		mid := expressionLinkID(match)
		_, _, valid := a.expressionLinkTarget(match)
		current := mid == id
		done := false
		if valid && (state.used[mid] || current) {
			used++
			if !current {
				done = true
			}
		}
		status[n] = struct{ done, current bool }{done, current}
	}
	total := len(state.matches)

	a.detailPage(c, m, detailPageSpec{
		key: "links-detail",
		header: func(c *ui.Context) {
			subpageHeaderRow(c, "links-detail-header-row", func() {
				if detailBack(c, "links-show", "返回出处", "返回出处").Clicked() {
					a.stopWordAudio()
					state.blind = nil
				}
				ui.Text(c, "原声复听").FontSize(fontHeading).Bold().LetterSpacing(trackingFor(fontHeading, "原声复听")).SingleLine()
			}, func() {
				detailProgress(c, "links-progress", fmt.Sprintf("%d / %d", used, total), total, func(n int) (bool, bool, bool) {
					s := status[n]
					return s.done, s.current, state.revealed
				})
			}, nil)
		},
		card: func(c *ui.Context, width, height float32) {
			a.detailMediaCard(c, m, detailMediaCardSpec{
				key:         "links-detail-card",
				title:       title,
				source:      source,
				timeRange:   timeRange,
				cover:       cover,
				neutralIcon: "headphones",

				action: func(c *ui.Context) {
					label, text, glyph := "播放原声", "播放原声", "play"
					switch {
					case loading:
						label, text, glyph = "正在准备播放原声", "正在准备…", ""
					case playing:
						label, text, glyph = "停止原声", "停止原声", "stop"
					}
					detailMediaButton(c, "links-audio", label, text, glyph, loading, playing, func() {
						a.playExpressionLink(link)
					})
				},
			})
		},
		right: func(c *ui.Context, width float32) {
			ui.Scroll(c.Key("links-detail-scroll")).Grow(1).FillWidth().Children(func() {
				ui.Column(c.Key("links-detail-content")).FillWidth().Padding(m.rightTop, 0, 0, 0).Children(func() {
					if state.revealed {
						detailSectionLabel(c, "links-detail-label", "captions", "原声字幕")
						ui.Column(c.Key("links-detail-text")).FillWidth().Margin(m.labelGap, 0, 0, 0).Children(func() {
							ui.Text(c.Key("links-detail-sentence"), seg.Text).FillWidth().
								FontSize(m.sentenceFont).Bold().LineHeight(1.32).
								LetterSpacing(trackingFor(m.sentenceFont, seg.Text))
							if strings.TrimSpace(seg.Translation) != "" {
								ui.Text(c.Key("links-detail-translation"), seg.Translation).FillWidth().
									FontSize(15).LineHeight(lineHeight).TextColor(muted).Margin(space2, 0, 0, 0)
							}
						})
					} else {
						detailSectionLabel(c, "links-detail-label", "captions", "字幕已隐藏")
						ui.Column(c.Key("links-detail-skeleton")).FillWidth().Gap(detailSkeletonGap).
							Margin(m.labelGap, 0, 0, 0).Children(func() {
							for n, fraction := range detailSkeletonWidths {
								ui.Box(c.Key("links-skeleton-" + strconv.Itoa(n))).Width(width * fraction).
									Height(detailSkeletonHeight).Radius(detailSkeletonHeight / 2).Background(line)
							}
						})
					}
				})
			})
			detailWaveform(c, "links-detail-wave", progress, false, a.mediaPeaks(episode, seg.Start, seg.End-seg.Start, 128)).FillWidth().Height(m.waveHeight)
			ui.Row(c.Key("links-detail-times")).FillWidth().Justify(ui.SpaceBetween).
				Margin(m.timeGap, 0, 0, 0).Children(func() {
				caption(c, clock(seg.Start))
				caption(c, clock(seg.End))
			})
			ui.Row(c.Key("links-detail-actions")).FillWidth().Gap(space3).AlignItems(ui.Center).
				Margin(m.actionGap, 0, m.rightBottom, 0).Children(func() {
				if !state.revealed {
					button(c, "links-reveal", "查看字幕", "eye", primaryButton).
						Height(heightLarge).FontSize(fontBody).OnClick(func() { state.revealed = true })
					return
				}
				if len(state.used) < len(state.matches) {
					button(c, "links-next", "换一段原声", "next", primaryButton).
						Height(heightLarge).FontSize(fontBody).OnClick(func() { a.nextExpressionLink(state) })
				}
				button(c, "links-open", "打开素材", "", secondaryButton).
					Height(heightLarge).FontSize(fontBody).OnClick(func() { a.openExpressionLinkMaterial(link) })
			})
		},
	})
}

func detailSectionLabel(c *ui.Context, key, iconName, text string) {
	ui.Row(c.Key(key)).AlignItems(ui.Center).Gap(space2).Children(func() {
		ui.Icon(c, icons[iconName]).Size(14, 14).TextColor(muted)
		ui.Text(c, text).FontSize(fontSmall).FontWeight(500).TextColor(muted).SingleLine()
	})
}

// expressionPlayProgress returns how much of the clip has actually played,
// from the moment its audio started, and whether it is still playing.
func (a *app) expressionPlayProgress(state *expressionLinks, link study.ExpressionLink) (float32, bool) {
	id := expressionLinkID(link)
	_, playing := a.wordAudioState(id, true)
	if !playing || state == nil || state.playID != id || state.playStarted.IsZero() {
		return 0, playing
	}
	duration := link.Segment.End - link.Segment.Start
	if duration <= 0 {
		return 0, playing
	}
	fraction := float32(time.Since(state.playStarted).Seconds() / duration)
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	return fraction, playing
}

// detailLeaks reports whether a title gives away the sentence being listened
// to: most of the sentence's words appear in it, or it contains the sentence
// itself.
func detailLeaks(title, sentence string) bool {
	title = strings.TrimSpace(title)
	if title == "" || strings.TrimSpace(sentence) == "" {
		return false
	}
	lowerTitle := strings.ToLower(title)
	lowerSentence := strings.ToLower(strings.TrimSpace(sentence))
	if strings.Contains(lowerTitle, lowerSentence) {
		return true
	}
	words := study.Words(sentence)
	if len(words) < 3 {
		return false
	}
	titleWords := study.Words(title)
	hits := 0
	for _, w := range words {
		if slices.Contains(titleWords, w) {
			hits++
		}
	}
	return float32(hits)/float32(len(words)) >= .7
}
