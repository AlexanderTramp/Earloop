package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/assistant"
	"earloop/internal/grammar"
	"earloop/internal/providers"
	"earloop/internal/study"
	"earloop/internal/translate"
	"github.com/egoist/mygo/ui"
)

const (
	phraseCardCompactWidth  float32 = 300
	phraseCardExpandedWidth float32 = 340
)

// phraseCardState holds the floating explanation popover shown after dragging
// a multi-word phrase on the caption line.
type phraseCardState struct {
	open     bool
	expanded bool
	key      string // unique identity per opened selection to drop stale AI replies
	segID    string
	from     int
	to       int
	text     string
	segment  study.Segment
	anchor   ui.Handle
	anchored bool

	// Local/expression fallback fields.
	meaning   string
	context   string
	usage     string
	example   string
	exampleZH string

	// AI enrichment state.
	loading bool
	failed  bool
	errMsg  string
	asked   bool
	ai      *assistant.PhraseNote
}

func (a *app) phraseCardClear() {
	a.phrase.card = phraseCardState{}
}

func (a *app) openPhraseCard(seg study.Segment, from, to int) {
	if from > to {
		from, to = to, from
	}
	text := phraseLoopSpanText(seg, from, to)
	if strings.TrimSpace(text) == "" {
		a.phraseCardClear()
		return
	}
	card := phraseCardState{
		open:    true,
		key:     fmt.Sprintf("%s|%s|%d-%d", seg.ID, text, from, to),
		segID:   seg.ID,
		from:    from,
		to:      to,
		text:    text,
		segment: seg,
	}
	// Seed from an existing grammar expression on this sentence when it matches.
	if a.analysed != nil {
		if raw := a.analysed[seg.ID]; raw != "" {
			if parsed, err := grammar.ParseAnalysis(seg.Text, raw); err == nil {
				low := strings.ToLower(text)
				for _, e := range parsed.Expressions {
					if strings.ToLower(strings.TrimSpace(e.Text)) == low {
						card.meaning = strings.TrimSpace(e.Meaning)
						card.usage = strings.TrimSpace(e.Usage)
						card.example = strings.TrimSpace(e.Example)
						card.exampleZH = strings.TrimSpace(e.ExampleZH)
						break
					}
				}
			}
		}
	}
	// Seed from the offline dictionary when available.
	if card.meaning == "" {
		if d := a.dictionary(); d != nil {
			if entry, ok := d.Lookup(text); ok {
				card.meaning = strings.TrimSpace(entry.Meaning)
				if len(entry.Examples) > 0 {
					card.example = strings.TrimSpace(entry.Examples[0].En)
					card.exampleZH = strings.TrimSpace(entry.Examples[0].Zh)
				}
			}
		}
	}
	a.lookup.target = nil
	a.phrase.card = card
	if a.prefs.WordAI {
		a.requestPhraseNote()
	}
}

func (a *app) requestPhraseNote() {
	card := &a.phrase.card
	if !card.open || card.loading || card.asked || card.ai != nil {
		return
	}
	provider, model, err := a.prov.settings.Resolve(providers.TaskExplain)
	var offlineBundled translate.Bundled
	var offlinePath string
	useOffline := false
	if err != nil {
		offlineBundled, offlinePath, useOffline = a.offlineAssistantEngine()
		if !useOffline {
			return
		}
	}
	card.asked = true
	card.loading = true
	card.failed = false
	card.errMsg = ""
	key := card.key
	req := assistant.Request{
		Kind:    "phrase",
		Word:    card.text,
		Segment: study.Segment{Text: card.segment.Text},
	}
	var result assistant.Result
	var runErr error
	a.background(func() {
		if useOffline {
			result, runErr = a.generateOfflineTextWithDiag(diagAISourceLookup, offlineBundled, offlinePath, req, assistant.TidyPhraseNote)
			return
		}
		result, runErr = a.generateTextWithDiag(diagAISourceLookup, provider, model, req, assistant.TidyPhraseNote)
	}, func() {
		if a.phrase.card.key != key || !a.phrase.card.open {
			return
		}
		a.phrase.card.loading = false
		if !useOffline {
			if u := result.Usage; u.Prompt+u.Completion > 0 {
				a.recordUsage(provider, model, providers.TaskExplain, u.Prompt, u.Completion)
			}
		}
		if runErr != nil {
			a.phrase.card.failed = true
			a.phrase.card.errMsg = strings.TrimSpace(runErr.Error())
			return
		}
		if result.Text == "" {
			a.phrase.card.failed = true
			a.phrase.card.errMsg = "AI 返回内容无法识别"
			return
		}
		note, parseErr := assistant.ParsePhraseNote(result.Text)
		if parseErr != nil {
			a.phrase.card.failed = true
			a.phrase.card.errMsg = "AI 返回内容无法识别"
			return
		}
		a.phrase.card.errMsg = ""
		a.phrase.card.ai = &note
	})
}

func (a *app) resolvedPhraseDetails() (meaning, ctxText, usage, example, exampleZH string) {
	c := &a.phrase.card
	meaning, ctxText, usage, example, exampleZH = c.meaning, c.context, c.usage, c.example, c.exampleZH
	if c.ai != nil {
		if c.ai.Meaning != "" {
			meaning = c.ai.Meaning
		}
		if c.ai.Context != "" {
			ctxText = c.ai.Context
		}
		if c.ai.Usage != "" {
			usage = c.ai.Usage
		}
		if c.ai.Example != "" {
			example = c.ai.Example
			exampleZH = c.ai.ExampleZH
		}
	}
	return
}

func (a *app) phraseCard(c *ui.Context) {
	card := &a.phrase.card
	anchored := card.anchored
	card.anchored = false
	if !card.open || !anchored {
		return
	}
	open := true
	anchor := c.Resolve(card.anchor)
	ui.PopoverBase(c.Key("phrase-card"), anchor, &open, func(panel ui.Element) {
		w := phraseCardCompactWidth
		if card.expanded {
			w = phraseCardExpandedWidth
		}
		cardBg := surface
		if appDark {
			cardBg = canvas
		}
		panel.AttachTo(anchor, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, 10, 0).
			Width(w).Padding(14, 16).Background(cardBg).Border(1, line).Radius(16).Shadow(0, 8, 24, 0, shadowOf(.14))
		a.phraseCardBody(c)
	})
	if !open {
		card.open = false
	}
}

func (a *app) phraseCardBody(c *ui.Context) {
	card := &a.phrase.card
	meaning, ctxText, usage, example, exampleZH := a.resolvedPhraseDetails()
	item := a.item()
	var isSaved bool
	if item != nil && a.store != nil {
		isSaved = a.phraseLoopSaved(item.Episode.ID, card.text)
	}
	hasDetails := ctxText != "" || usage != "" || example != ""
	_, _, provErr := a.prov.settings.Resolve(providers.TaskExplain)
	_, _, hasOffline := a.offlineAssistantEngine()
	canFetch := (provErr == nil || hasOffline) && !card.asked

	ui.Column(c.Key("phrase-card-body")).FillWidth().Gap(10).Children(func() {
		// Header: phrase + close button
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, card.text).Grow(1).FontSize(16).Bold().TextColor(ink).LineHeight(lineHeight)
			closeBtn := ui.ButtonBase(c.Key("phrase-card-close")).Label("关闭词组卡片").Size(24, 24).Radius(12).TextColor(muted).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
			if closeBtn.Hovered() {
				closeBtn.Background(well).TextColor(ink)
			}
			closeBtn.Children(func() { icon(c, "close", 13) })
			if closeBtn.Clicked() {
				card.open = false
			}
		})

		// Short meaning line
		switch {
		case meaning != "":
			ui.Text(c, meaning).FillWidth().FontSize(fontBody).LineHeight(lineHeight).TextColor(ink)
		case card.loading:
			ui.Box(c.Key("phrase-meaning-skeleton")).FillWidth().Height(14).Background(well).Radius(6)
		case card.failed:
			msg := "AI 释义失败，请重试"
			if card.errMsg != "" {
				msg = card.errMsg
			}
			note(c, msg).FillWidth()
		case provErr != nil:
			note(c, "暂无释义 · 未配置 AI 模型").FillWidth()
		default:
			note(c, "暂无释义").FillWidth()
		}

		// Expanded details (语境 / 用法 / 双语例句)
		if card.expanded {
			divider(c)
			switch {
			case card.loading && !hasDetails:
				ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
					ui.Spinner(c).Size(12, 12)
					caption(c, "正在生成详解…")
				})
			case hasDetails:
				if ctxText != "" {
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
						caption(c, "语境").FontSize(12).Bold().Shrink(0).MinWidth(28)
						ui.Text(c, ctxText).Grow(1).FontSize(fontSmall).LineHeight(lineHeight).TextColor(ink)
					})
				}
				if usage != "" {
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
						caption(c, "用法").FontSize(12).Bold().Shrink(0).MinWidth(28)
						ui.Text(c, usage).Grow(1).FontSize(fontSmall).LineHeight(lineHeight).TextColor(ink)
					})
				}
				if example != "" {
					ui.Column(c.Key("phrase-card-example")).FillWidth().Gap(4).Padding(10, 12).Background(well).Radius(10).Children(func() {
						ui.Text(c, example).FillWidth().FontSize(fontSmall).Bold().LineHeight(lineHeight).TextColor(ink)
						if exampleZH != "" {
							caption(c, exampleZH).FillWidth().FontSize(12).LineHeight(lineHeight)
						}
					})
				}
			case card.failed:
				msg := "暂时没能生成详解，可点重试"
				if card.errMsg != "" {
					msg = card.errMsg
				}
				note(c, msg).FillWidth()
			default:
				note(c, "配置 AI 模型后可查看语境、用法和例句").FillWidth()
			}
		}

		// Action row
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			detailFg := ui.Hex("#1D63ED")
			if appDark {
				detailFg = ui.Hex("#60A5FA")
			}
			canRetry := provErr == nil && card.failed && !card.loading
			showDetail := !card.expanded && (hasDetails || card.loading || canFetch)
			if canRetry {
				rb := ui.ButtonBase(c.Key("phrase-card-retry")).Label("重试").Height(30).Padding(0, 12).Radius(8).
					Border(1, detailFg).TextColor(detailFg).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
				if rb.Hovered() {
					rb.Background(withAlpha(detailFg, .08))
				}
				rb.Children(func() { ui.Text(c, "重试").FontSize(12).Bold().SingleLine() })
				if rb.Clicked() {
					card.asked = false
					card.failed = false
					card.errMsg = ""
					a.requestPhraseNote()
				}
			} else if showDetail {
				label := "详细"
				if meaning == "" && !card.loading && canFetch {
					label = "AI 释义"
				}
				db := ui.ButtonBase(c.Key("phrase-card-detail")).Label(label).Height(30).Padding(0, 12).Radius(8).
					Border(1, detailFg).TextColor(detailFg).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
				if db.Hovered() {
					db.Background(withAlpha(detailFg, .08))
				}
				db.Children(func() { ui.Text(c, label).FontSize(12).Bold().SingleLine() })
				if db.Clicked() {
					card.expanded = true
					a.requestPhraseNote()
				}
			}
			if item != nil && a.store != nil {
				saveLabel, iconName := "收藏", "bookmark"
				bg, fg := well, ink
				if isSaved {
					saveLabel, iconName = "已收藏", "bookmark-on"
					bg, fg = accentSoft, accent
				}
				sb := ui.ButtonBase(c.Key("phrase-card-save")).Label(saveLabel).Height(30).Padding(0, 12).Gap(5).Radius(8).
					Background(bg).TextColor(fg).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
				if sb.Hovered() {
					sb.Background(pressed)
				}
				sb.Children(func() {
					icon(c, iconName, 13)
					ui.Text(c, saveLabel).FontSize(12).Bold().SingleLine()
				})
				if sb.Clicked() {
					a.togglePhraseExpression(card.segment, card.text, meaning)
				}
			}
			if a.player != nil && a.player.Ready() && a.media == mediaUsable && card.to >= card.from {
				looping := a.phraseLoopActiveFor(card.segID) && a.phrase.fromWord == card.from && a.phrase.toWord == card.to
				loopLabel := "循环听"
				loopBg, loopFg := well, ink
				if looping {
					loopLabel = "停止循环"
					loopBg, loopFg = phraseSelectionColors()
				}
				lb := ui.ButtonBase(c.Key("phrase-card-loop")).Label(loopLabel).Height(30).Padding(0, 12).Gap(5).Radius(8).
					Background(loopBg).TextColor(loopFg).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
				if lb.Hovered() {
					lb.Background(pressed)
				}
				lb.Children(func() {
					icon(c, "repeat-one", 13)
					ui.Text(c, loopLabel).FontSize(12).Bold().SingleLine()
				})
				if lb.Clicked() {
					if looping {
						a.phrase.active = false
						a.phrase.segmentID = ""
						a.phrase.slow = false
						a.applyEffectiveRate()
						if a.player != nil && a.player.Playing() {
							a.diagHookPlayPause()
							a.player.Pause()
						}
					} else {
						seg, from, to := card.segment, card.from, card.to
						a.startPhraseLoop(seg, from, to)
						// Restore the card so the user sees the active loop state and can stop or save right there.
						a.phrase.card.open = true
						a.phrase.card.segID = seg.ID
						a.phrase.card.from = from
						a.phrase.card.to = to
						a.phrase.card.text = phraseLoopSpanText(seg, from, to)
					}
				}
			}
			if card.expanded {
				ui.Box(c).Grow(1)
				cb := ui.ButtonBase(c.Key("phrase-card-collapse")).Label("收起").Height(28).Padding(0, 8).Radius(8).TextColor(muted).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
				if cb.Hovered() {
					cb.TextColor(ink).Background(well)
				}
				cb.Children(func() { ui.Text(c, "收起").FontSize(12).SingleLine() })
				if cb.Clicked() {
					card.expanded = false
				}
			}
		})
	})
}
