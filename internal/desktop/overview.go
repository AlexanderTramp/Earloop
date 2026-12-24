package desktop

import (
	"context"
	"fmt"
	"slices"

	"earloop/internal/assistant"
	"earloop/internal/library"
	"earloop/internal/providers"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// overviewState is what the 精听 tab keeps for the open episode, touched on the
// UI thread only.
type overviewState struct {
	// key names the episode and transcript version the state belongs to; a
	// corrected transcript is a new version and starts again.
	key    string
	config assistant.Config
	// Only the most recent cache read or generation may update the pane.
	request *assistant.Request
	// state is noteLoading while a request is out and noteFailed after one
	// failed; zero otherwise.
	state noteState
	// data is the overview shown, kept while a new one is generated.
	data *assistant.Overview
	// err is why the last request failed.
	err string
	// open is which sections of the overview are unfolded, in the order of
	// overviewSections.
	open [overviewSectionCount]bool
	// picks are the entries the learner collected from this episode's
	// overviews, by whichever model or transcript version they came from.
	picks []library.Pick
	// unfold is which folded entries are opened, by kind and text.
	unfold map[string]*bool
}

// unfolded is whether a folded entry is open, as a value the fold can set.
func (o *overviewState) unfolded(entry string) *bool {
	if o.unfold == nil {
		o.unfold = map[string]*bool{}
	}
	if o.unfold[entry] == nil {
		o.unfold[entry] = new(bool)
	}
	return o.unfold[entry]
}

// overviewSectionCount is how many sections the overview has.
const overviewSectionCount = 7

// overviewOpenAtFirst is which sections are unfolded when an overview first
// appears: the three word sections, the ones to study first.
var overviewOpenAtFirst = [overviewSectionCount]bool{true, true, true}

// overviewKey identifies the transcript an overview is made from.
func overviewKey(ep study.Episode) string { return ep.ID + "@" + ep.TranscriptVersion }

// syncOverview drops what belongs to another episode or transcript version,
// and returns the state of the open one.
func (a *app) syncOverview() *overviewState {
	o := &a.overview
	ep := a.item().Episode
	provider, model, _ := a.prov.settings.Resolve(providers.TaskOverview)
	config := assistant.Config{BaseURL: provider.BaseURL, Model: model}
	if key := overviewKey(ep); o.key != key || o.config != config {
		*o = overviewState{key: key, config: config}
		picks, err := a.store.Picks(ep.ID)
		if err != nil {
			a.reportError("收藏无法读取：" + err.Error())
		}
		o.picks = picks
		a.requestOverview(false, false)
	}
	return o
}

// requestOverview reads the overview of the episode from the cache, or, when
// generate is set, has the model write what is not cached; fresh skips the
// cache and writes a new one. A long episode is asked for in parts, each
// cached on its own. It does nothing while a request is out or when no model
// is chosen.
func (a *app) requestOverview(generate, fresh bool) {
	o := &a.overview
	provider, model, err := a.prov.settings.Resolve(providers.TaskOverview)
	if err != nil || o.state == noteLoading {
		return
	}
	ep := a.item().Episode
	lines := make([]string, len(ep.Segments))
	for i, s := range ep.Segments {
		lines[i] = s.Text
	}
	requests := assistant.OverviewRequests(ep.Title, lines)
	if len(requests) == 0 {
		return
	}
	if generate {
		o.state, o.err = noteLoading, ""
	}
	config := assistant.Config{BaseURL: provider.BaseURL, Model: model}
	for i := range requests {
		requests[i].TranscriptVersion = ep.TranscriptVersion
	}
	o.request = &requests[0]
	var parts []assistant.Overview
	var usage assistant.Usage
	var failed error
	a.background(func() {
		parts, usage, failed = a.overviewParts(provider, config, requests, generate, fresh)
	}, func() {
		o := &a.overview
		if usage.Prompt+usage.Completion > 0 {
			a.recordUsage(provider, model, providers.TaskOverview, usage.Prompt, usage.Completion)
		}
		if o.request != &requests[0] {
			return
		}
		o.request = nil
		if generate {
			o.state = 0
		}
		switch {
		case failed != nil && o.data != nil:
			a.reportError("重新生成失败：" + failed.Error())
		case failed != nil:
			o.state, o.err = noteFailed, failed.Error()
		case len(parts) == len(requests):
			merged := assistant.MergeOverviews(parts)
			if o.data == nil {
				o.open = overviewOpenAtFirst
			}
			o.data = &merged
		}
	})
}

// overviewParts collects the overview of every request, from the cache unless
// fresh, and from the model when generate is set. Without generate it stops
// at the first request that is not cached and returns what it has, which is
// then not the whole episode. Call from a worker.
func (a *app) overviewParts(provider providers.Provider, config assistant.Config, requests []assistant.Request, generate, fresh bool) ([]assistant.Overview, assistant.Usage, error) {
	var parts []assistant.Overview
	var usage assistant.Usage
	replacements := make(map[string]string)
	for _, request := range requests {
		first, last := request.Offset+1, request.Offset+len(request.Lines)
		cacheKey := assistant.CacheKey(config, request)
		if !fresh {
			if cached, err := a.store.AIResult(cacheKey); err == nil && cached != "" {
				if parsed, err := assistant.ParseOverview(cached, first, last); err == nil {
					parts = append(parts, parsed)
					continue
				}
			}
		}
		if !generate {
			return parts, usage, nil
		}
		client := assistant.Client{Config: config, Key: a.providerKey(provider.ID)}
		result, err := client.Generate(context.Background(), request, nil)
		usage.Prompt += result.Usage.Prompt
		usage.Completion += result.Usage.Completion
		if err != nil {
			return parts, usage, err
		}
		parsed, err := assistant.ParseOverview(result.Text, first, last)
		if err != nil {
			return parts, usage, fmt.Errorf("%w，请重试或更换模型", err)
		}
		// A first generation can resume after a failure. A refresh must
		// leave the previous complete overview intact until every part succeeds.
		if fresh {
			replacements[cacheKey] = parsed.Document()
		} else if err := a.store.SaveAIResult(cacheKey, parsed.Document()); err != nil {
			return parts, usage, err
		}
		parts = append(parts, parsed)
	}
	if fresh {
		return parts, usage, a.store.SaveAIResults(replacements)
	}
	return parts, usage, nil
}

// overviewPane is the 精听 tab of the sentence panel: the model's notes on the
// episode's words, sentences and sounds, each entry leading to its subtitle
// line; the entries the learner collected; or the way to have it made.
func (a *app) overviewPane(c *ui.Context) {
	o := a.syncOverview()
	ui.Column(c.Key("overview-pane")).FillWidth().Grow(1).Gap(space2).Children(func() {
		if o.data == nil {
			a.overviewMissing(c, o)
			return
		}
		ui.Scroll(c.Key("overview-scroll")).FillWidth().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(0, 0, space2).Children(func() {
				a.overviewBody(c, o)
			})
		})
		divider(c)
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			caption(c, "AI 生成").Grow(1)
			if a.answerButton(c, "overview-again", "重新生成", "", secondaryButton, "正在生成…", o.state == noteLoading).Clicked() {
				a.requestOverview(true, true)
			}
		})
	})
}

// overviewMissing is the tab while there is no overview: no model chosen yet,
// one being written, one that failed, or none asked for.
func (a *app) overviewMissing(c *ui.Context, o *overviewState) {
	if _, _, err := a.prov.settings.Resolve(providers.TaskOverview); err != nil {
		emptyState(c, "spark", "暂无可用模型", func() {
			button(c, "overview-add-model", "去添加模型", "spark", secondaryButton).OnClick(func() { a.openSettings(settingsAI) })
		})
		return
	}
	if o.state != noteLoading && o.state != noteFailed {
		emptyState(c, "spark", "还没有精听笔记。", func() {
			button(c, "overview-generate", "生成", "spark", primaryButton).OnClick(func() { a.requestOverview(true, false) })
		})
		return
	}
	ui.Column(c.Key("overview-missing")).FillWidth().Gap(space3).Padding(space2, space1).Children(func() {
		switch o.state {
		case noteLoading:
			ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c)
				note(c, "正在整理这一期…")
			})
		case noteFailed:
			note(c, "这一期没有整理完。").FillWidth()
			caption(c, o.err).FillWidth().LineHeight(lineHeight)
			if button(c, "overview-retry", "重试", "", secondaryButton).Clicked() {
				a.requestOverview(true, false)
			}
		}
	})
}

// overviewCard is one entry as a section shows it.
type overviewCard struct {
	text, note string
	// typ is the part of speech of a word or the kind of a sound difficulty.
	typ string
	// pattern is the main clause skeleton of a long sentence; empty otherwise.
	pattern string
	// source is the subtitle line the entry comes from, shown under the
	// explanation so that the entry is read in its context.
	source string
	// index is the subtitle line the entry comes from, or -1.
	index int
	// missed is whether a word of the entry was missed in the learner's
	// dictation, so the entry is marked 听错过 and shown first in its section.
	missed bool
	// label names the kind of a collected entry when it is shown in 收藏.
	label string
}

// difficultyLabels name the kinds of a collected entry saved by an older
// version of the overview.
var difficultyLabels = map[string]string{"speech": "语速连读", "structure": "句子结构", "idiom": "习语", "background": "背景知识"}

// overviewKind is a section of the overview.
type overviewKind struct {
	key, name string
	// pickable is whether an entry can be collected.
	pickable bool
	// fold is whether an entry with an explanation is folded to one line.
	fold bool
}

// overviewKinds are the sections in the order they are shown: what is to be
// learned first, then what is hard to hear and the sounds behind it. The
// index of a kind is the index of its fold in overviewState.open.
var overviewKinds = [...]overviewKind{
	{"key_words", "重点词汇", true, true},
	{"hard_words", "难点词汇", true, true},
	{"technical_words", "专业词汇", true, true},
	{"long_sentences", "长难句", true, false},
	{"collocations", "固定搭配/惯用表达", true, true},
	{"informal", "口语/非正式表达", true, true},
	{"listening", "听音难点", true, false},
}

// legacyOverviewKinds are the sections entries collected by an older version
// of the overview belong to. They are still shown in 收藏.
var legacyOverviewKinds = [...]overviewKind{
	{"words", "单词", true, true},
	{"expressions", "表达", true, true},
	{"grammar", "语法", true, false},
	{"difficulties", "难点", true, false},
}

// overviewKindFor finds the section an entry of 收藏 belongs to.
func overviewKindFor(key string) (overviewKind, bool) {
	for _, kind := range overviewKinds {
		if kind.key == key {
			return kind, true
		}
	}
	for _, kind := range legacyOverviewKinds {
		if kind.key == key {
			return kind, true
		}
	}
	return overviewKind{}, false
}

// isWordKind says whether the section lists single words, whose entries show
// a part-of-speech chip.
func isWordKind(key string) bool {
	return key == "key_words" || key == "hard_words" || key == "technical_words" || key == "words"
}

// isQuoteKind says whether the section quotes a sentence or a stretch of it.
func isQuoteKind(key string) bool {
	return key == "long_sentences" || key == "listening" || key == "difficulties"
}

// overviewSpeaks says whether an entry has a pronunciation of its own: a word
// or a phrase read by the voice, rather than the original sentence it came
// from.
func overviewSpeaks(kind overviewKind) bool {
	return isWordKind(kind.key) || kind.key == "collocations" || kind.key == "informal" || kind.key == "expressions"
}

// overviewSpeechNoun names what the speaker button of an entry reads.
func overviewSpeechNoun(kind overviewKind) string {
	switch {
	case isWordKind(kind.key):
		return "单词"
	case kind.key == "collocations":
		return "搭配"
	default:
		return "表达"
	}
}

// overviewCards are the entries of a section of the overview. An entry whose
// word the learner missed in dictation is marked and comes before the others.
func (a *app) overviewCards(o *overviewState, kind string, missed map[int]map[string]bool) []overviewCard {
	segments := a.item().Episode.Segments
	var cards []overviewCard
	var items []assistant.OverviewItem
	switch kind {
	case "key_words":
		items = o.data.KeyWords
	case "hard_words":
		items = o.data.HardWords
	case "technical_words":
		items = o.data.TechnicalWords
	case "long_sentences":
		items = o.data.LongSentences
	case "collocations":
		items = o.data.Collocations
	case "informal":
		items = o.data.Informal
	case "listening":
		items = o.data.Listening
	}
	for _, item := range items {
		index := item.Line - 1
		if index < 0 || index >= len(segments) {
			index = -1
		}
		card := overviewCard{text: item.Text, note: item.Note, typ: item.Type, pattern: item.Pattern, index: index}
		if index >= 0 {
			card.source = segments[index].Text
			for _, word := range study.Words(card.text) {
				if missed[index][word] {
					card.missed = true
					break
				}
			}
		}
		cards = append(cards, card)
	}
	slices.SortStableFunc(cards, func(left, right overviewCard) int {
		switch {
		case left.missed == right.missed:
			return 0
		case left.missed:
			return -1
		default:
			return 1
		}
	})
	return cards
}

// overviewMissedWords collects the words the learner missed in dictation for
// the open episode and transcript version, by subtitle line.
func (a *app) overviewMissedWords() map[int]map[string]bool {
	ep := a.item().Episode
	index := make(map[string]int, len(ep.Segments))
	for i, seg := range ep.Segments {
		index[seg.ID] = i
	}
	missed := map[int]map[string]bool{}
	for _, card := range a.review.cards {
		if card.EpisodeID != ep.ID || card.Version != ep.TranscriptVersion || card.Baseline == nil || card.Baseline.Limited {
			continue
		}
		i, ok := index[card.SegmentID]
		if !ok {
			continue
		}
		for _, change := range card.Baseline.Changes {
			if change.Kind != "missing" {
				continue
			}
			if missed[i] == nil {
				missed[i] = map[string]bool{}
			}
			missed[i][change.Text] = true
		}
	}
	return missed
}

// overviewBody is the sections of the overview in an accordion, each a list
// of cards that can be folded away; one without entries is not there. The
// accordion has no box of its own and the cards no indent, so that they are as
// wide as the tabs above them.
func (a *app) overviewBody(c *ui.Context, o *overviewState) {
	acc := ui.AccordionBase(c.Key("overview-sections"))
	acc.Root.FillWidth().Gap(space2).Children(func() {
		section := func(key, name string, count int, open *bool, build func()) {
			item := acc.Item(open)
			item.Trigger.Label(name).FillWidth().Height(heightControl).Padding(0, space1).Radius(radiusControl).Gap(space2).AlignItems(ui.Center).TextColor(ink)
			if item.Trigger.Hovered() {
				item.Trigger.Background(well)
			}
			item.Trigger.Children(func() {
				ui.Icon(c, icons["chevron"]).Size(12, 12).Rotate(90 * item.Progress())
				ui.Text(c, name).FontSize(fontBody).Bold().SingleLine()
				if count > 0 {
					caption(c, fmt.Sprint(count))
				}
			})
			item.Panel(func() {
				gap := space2
				if kind, ok := overviewKindFor(key); ok && kind.fold {
					gap = space1
				}
				ui.Column(c.Key("overview-panel-"+key)).FillWidth().Gap(gap).Padding(space1, 0, space3).Children(build)
			})
		}
		missed := a.overviewMissedWords()
		for i, kind := range overviewKinds {
			cards := a.overviewCards(o, kind.key, missed)
			if len(cards) == 0 {
				continue
			}
			section(kind.key, kind.name, len(cards), &o.open[i], func() {
				for j, card := range cards {
					a.overviewEntry(c, fmt.Sprintf("overview-%s-%d", kind.key, j), kind, card)
				}
			})
		}
	})
}

// Sizes of an entry's corner: the width of the button that leads to the
// subtitle line, and the height of a folded entry's one line, in which the
// buttons of the corner are centred.
const (
	jumpButtonWidth float32 = 48
	pickButtonSize  float32 = 24
	foldedEntryLine float32 = pickButtonSize + 2*space1
	foldedChevron   float32 = 12
)

// overviewEntry is one entry of a section, a card as in the analysis of a
// sentence. A word, expression or key point with an explanation is folded to
// its one line, which opens to the explanation; the button with the time of
// its subtitle line takes the playback there. Any other entry is a button
// that does so itself. The buttons in the corner are beside the card, not
// inside it, so that folding or collecting does not move the playback.
func (a *app) overviewEntry(c *ui.Context, key string, kind overviewKind, card overviewCard) {
	segments := a.item().Episode.Segments
	links := (kind.key == "collocations" || kind.key == "informal" || kind.key == "expressions") && !a.concealsPracticeAnswer()
	folded := kind.fold && (card.note != "" || links || overviewSpeaks(kind) && a.canSpeak())
	ui.Box(c.Key(key)).FillWidth().Children(func() {
		switch {
		case folded:
			a.foldedEntry(c, key, kind, card, links)
		case card.index < 0:
			ui.Column(c).FillWidth().Gap(space1).Padding(space2, space3).Background(well).Radius(space2).Children(func() {
				cardBody(c, kind, card, "", cornerWidth(kind, false), false)
			})
		default:
			seg := segments[card.index]
			b := ui.ButtonBase(c.Key(key+"-go")).Label("播放原句 "+seg.ID+"："+card.text).FillWidth().Padding(space2, space3).Background(well).Radius(space2)
			if b.Hovered() {
				b.Background(pressed)
			}
			b.Children(func() {
				ui.Column(c).FillWidth().Gap(space1).AlignItems(ui.Start).Children(func() {
					cardBody(c, kind, card, clock(seg.Start), cornerWidth(kind, false), true)
				})
			}).OnClick(func() { a.jump(card.index) })
		}
		top := space2
		if folded {
			top = space1
		}
		if folded && card.index >= 0 || kind.pickable {
			ui.Row(c).Absolute().Right(space3).Top(top).Gap(space2).AlignItems(ui.Center).Children(func() {
				if folded && card.index >= 0 {
					a.jumpButton(c, key+"-go", segments[card.index], card)
				}
				if kind.pickable {
					a.pickButton(c, key+"-pick", kind, card)
				}
			})
		}
	})
}

// cornerWidth is the width the corner buttons take at the end of an entry's
// first line, which its text leaves free. jump is whether the entry has the
// button with the time, which only a folded entry has.
func cornerWidth(kind overviewKind, jump bool) float32 {
	width := float32(0)
	if kind.pickable {
		width = pickButtonSize
	}
	if jump {
		if width > 0 {
			width += space2
		}
		width += jumpButtonWidth
	}
	return width
}

// jump takes the playback to a subtitle line, or picks it while a sentence is
// being picked for a range.
func (a *app) jump(index int) {
	if a.picking() {
		a.pickSentence(index)
		return
	}
	a.seek(index, true)
}

// jumpButton is the time of an entry's subtitle line, as a button that takes
// the playback there.
func (a *app) jumpButton(c *ui.Context, key string, seg study.Segment, card overviewCard) {
	b := ui.ButtonBase(c.Key(key)).Label("播放原句 " + seg.ID + "：" + card.text).Width(jumpButtonWidth).Height(20).Radius(space2).Background(pressed).TextColor(muted)
	if b.Hovered() {
		b.Background(line).TextColor(ink)
	}
	b.Tooltip("播放原句")
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(2).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, icons["play"]).Size(8, 8)
			ui.Text(c, clock(seg.Start)).Font("monospace").FontSize(fontCaption).SingleLine()
		})
	})
	if b.Clicked() {
		a.jump(card.index)
	}
}

func overviewEntryTitle(c *ui.Context, kind overviewKind, text string) {
	title := ui.Text(c, text).Grow(1).FontSize(fontBody).LineHeight(lineHeight).TextAlign(ui.Start)
	if kind.fold {
		title.FontSize(fontReading).FontWeight(500)
	} else {
		title.Bold()
	}
}

// foldedEntry is an entry that shows its text on one line and its
// explanation once opened, in a card that is as wide as the unfolded ones. The
// end of the line is left free for the buttons of the corner.
func (a *app) foldedEntry(c *ui.Context, key string, kind overviewKind, card overviewCard, links bool) {
	open := a.overview.unfolded(kind.key + "|" + card.text)
	acc := ui.AccordionBase(c.Key(key + "-fold"))
	acc.Root.FillWidth().Background(well).Radius(space2).Children(func() {
		item := acc.Item(open)
		item.Trigger.Label(kind.name+" "+card.text).FillWidth().MinHeight(foldedEntryLine).Padding(space1, space3).Radius(space2).Gap(space2).AlignItems(ui.Center).TextColor(ink)
		if item.Trigger.Hovered() {
			item.Trigger.Background(pressed)
		}
		item.Trigger.Children(func() {
			ui.Icon(c, icons["chevron"]).Size(foldedChevron, foldedChevron).TextColor(muted).Rotate(90 * item.Progress())
			overviewEntryTitle(c, kind, card.text)
			if card.missed {
				missedChip(c)
			}
			if isWordKind(kind.key) && card.typ != "" {
				labelChip(c, card.typ)
			}
			ui.Box(c).Width(cornerWidth(kind, card.index >= 0)).Height(pickButtonSize)
		})
		item.Panel(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Start).Gap(space2).
				Padding(space1, space3, space2, space3+foldedChevron+space2).Children(func() {
				switch {
				case overviewSpeaks(kind) && a.canSpeak():
					ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Start).Children(func() {
						a.overviewSpeakButton(c, key, kind, card)
						if card.note != "" {
							ui.Text(c, card.note).Grow(1).FontSize(fontBody).LineHeight(lineHeight).TextAlign(ui.Start)
						}
					})
				case card.note != "":
					ui.Text(c, card.note).FillWidth().FontSize(fontBody).LineHeight(lineHeight).TextAlign(ui.Start)
				}
				if card.source != "" && card.source != card.text {
					sourceQuote(c, card.source)
				}
				if links {
					origin := a.item().Episode.ID
					button(c, key+"-links", "跨素材出处", "", secondaryButton).
						Label("跨素材出处 " + card.text).OnClick(func() { a.openExpressionLinks(card.text, origin) })
				}
			})
		})
	})
}

// overviewSpeakButton reads a word or phrase on its own, over the episode:
// it never seeks or pauses the original audio. It shares the speech slot with
// the word book and the sentence analysis, so one voice is heard at a time.
func (a *app) overviewSpeakButton(c *ui.Context, key string, kind overviewKind, card overviewCard) {
	id := "overview:" + a.item().Episode.ID + ":" + kind.key + ":" + card.text
	loading, playing := a.wordAudioState(id, false)
	noun := overviewSpeechNoun(kind)
	label := "播放" + noun + " " + card.text
	if playing {
		label = "停止播放" + noun + " " + card.text
	}
	audioIconButton(c, key+"-say", label, pickButtonSize, loading, playing, func() {
		if isWordKind(kind.key) {
			a.speakWordOver(id, card.text)
		} else {
			a.speakPhrase(id, card.text)
		}
	})
}

// overviewPicked reports whether the entry is collected.
func (o *overviewState) picked(kind, text string) bool {
	for _, p := range o.picks {
		if p.Kind == kind && p.Text == text {
			return true
		}
	}
	return false
}

// pickButton collects an entry or takes it back: an outline while it is not
// collected, a filled bookmark on a dark square once it is.
func (a *app) pickButton(c *ui.Context, key string, kind overviewKind, card overviewCard) {
	saved := a.overview.picked(kind.key, card.text)
	label, name := "收藏"+kind.name+" "+card.text, "bookmark"
	if saved {
		label, name = "取消收藏"+kind.name+" "+card.text, "bookmark-on"
	}
	b := ui.ButtonBase(c.Key(key)).Label(label).Size(pickButtonSize, pickButtonSize).Radius(radiusControl).TextColor(muted)
	switch {
	case saved:
		b.Background(accent).TextColor(onAccent)
	case b.Hovered():
		b.Background(pressed).TextColor(ink)
	}
	b.Tooltip("收藏或取消收藏")
	b.Children(func() { icon(c, name, 14) })
	if b.Clicked() {
		a.togglePick(kind.key, card)
	}
}

// togglePick collects an entry of the overview, or takes it back, and reads
// the collection again.
func (a *app) togglePick(kind string, card overviewCard) {
	o := &a.overview
	ep := a.item().Episode
	pick := library.Pick{EpisodeID: ep.ID, Kind: kind, Text: card.text, Note: card.note, Type: card.typ, Pattern: card.pattern}
	if card.index >= 0 {
		source := ep.Segments[card.index]
		source.SourceCues = nil
		pick.SegmentID, pick.Source = source.ID, &source
	}
	if err := a.store.SetPick(pick, !o.picked(kind, card.text)); err != nil {
		a.reportError("收藏未保存：" + err.Error())
		return
	}
	picks, err := a.store.Picks(ep.ID)
	if err != nil {
		a.reportError("收藏无法读取：" + err.Error())
		return
	}
	o.picks = picks
}

// labelChip is a short label on a card: the kind of a sound difficulty, the
// part of speech of a word, or the structure of a long sentence.
func labelChip(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(fontCaption).Bold().SingleLine().Padding(1, space2).Background(pressed).Radius(space2)
}

// missedChip marks an entry whose word the learner missed in dictation. The
// word says the same thing as the colour, so the mark reads in grayscale.
func missedChip(c *ui.Context) {
	ui.Text(c, "听错过").FontSize(fontCaption).Bold().SingleLine().Padding(1, space2).Background(badSoft).Radius(space2).TextColor(bad)
}

// sourceQuote is the subtitle line an entry comes from, under a hairline,
// so that the entry is read in the sentence it was heard in.
func sourceQuote(c *ui.Context, source string) {
	ui.Column(c).FillWidth().Gap(space2).Children(func() {
		ui.Box(c).FillWidth().Height(1).Background(line)
		ui.Text(c, source).FillWidth().FontSize(fontSmall).LineHeight(lineHeight).TextColor(muted).TextAlign(ui.Start)
	})
}

// cardBody is the inside of the card of an entry. A word or expression is its
// text with what explains it under it; a long sentence, a sound difficulty or
// an entry saved from an older version is a quotation of the line, led by
// what makes it hard, with the reason under it. at is the time of the entry's
// subtitle line, when it has one; corner is the width left free at the end of
// the first line for the buttons beside the card, none when it is zero.
func cardBody(c *ui.Context, kind overviewKind, card overviewCard, at string, corner float32, audible bool) {
	timeChip := func() {
		if at != "" {
			if audible {
				ui.Row(c).Gap(2).AlignItems(ui.Center).Padding(1, space2).Background(pressed).Radius(space2).Children(func() {
					ui.Icon(c, icons["play"]).Size(7, 7).TextColor(muted)
					ui.Text(c, at).Font("monospace").FontSize(fontCaption).TextColor(muted).SingleLine()
				})
			} else {
				ui.Text(c, at).Font("monospace").FontSize(fontCaption).TextColor(muted).Padding(1, space2).Background(pressed).Radius(space2)
			}
		}
		if corner > 0 {
			ui.Box(c).Width(corner).Height(pickButtonSize)
		}
	}
	if isQuoteKind(kind.key) {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			if card.label != "" {
				labelChip(c, card.label)
			}
			if card.missed {
				missedChip(c)
			}
			switch kind.key {
			case "listening":
				if card.typ != "" {
					labelChip(c, card.typ)
				}
			case "difficulties":
				if label := difficultyLabels[card.typ]; label != "" {
					labelChip(c, label)
				}
			}
			ui.Box(c).Grow(1)
			timeChip()
		})
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Stretch).Children(func() {
			ui.Box(c).Width(2).Background(muted).Radius(1)
			ui.Text(c, card.text).Grow(1).FontSize(fontBody).LineHeight(lineHeight).TextAlign(ui.Start)
		})
		if kind.key == "long_sentences" && card.pattern != "" {
			ui.Row(c).FillWidth().Children(func() { labelChip(c, card.pattern) })
		}
		if card.note != "" {
			ui.Text(c, card.note).FillWidth().FontSize(fontBody).LineHeight(lineHeight).TextColor(muted).TextAlign(ui.Start)
		}
		if card.source != "" && card.source != card.text {
			sourceQuote(c, card.source)
		}
		return
	}
	ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Start).Children(func() {
		overviewEntryTitle(c, kind, card.text)
		if card.label != "" {
			labelChip(c, card.label)
		}
		if card.missed {
			missedChip(c)
		}
		if isWordKind(kind.key) && card.typ != "" {
			labelChip(c, card.typ)
		}
		timeChip()
	})
	if card.pattern != "" {
		ui.Row(c).FillWidth().Children(func() { labelChip(c, card.pattern) })
	}
	if card.note != "" {
		ui.Text(c, card.note).FillWidth().FontSize(fontBody).LineHeight(lineHeight).TextAlign(ui.Start)
	}
	if card.source != "" && card.source != card.text {
		sourceQuote(c, card.source)
	}
}
