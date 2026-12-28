package desktop

import (
	"context"
	"errors"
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
	// filter is the active category group in the 精听 tab.
	filter int
	// summaryTab switches between 总结笔记 and 课后练习 on pageSummary.
	summaryTab int
	// summaryFilter selects the category pill on pageSummary.
	summaryFilter int
	// summaryFrom remembers where pageSummary was opened from.
	summaryFrom page
	// linkSig, linkGen and linkCounts cache cross-material match counts for
	// the current episode and library state.
	linkSig    string
	linkGen    int
	linkCounts map[string]int
	// practice holds drafts, voice capture and AI feedback for pageSummary's
	// universal 复述与思考 tab.
	practice summaryPracticeState
	// outlineOpen controls whether the episode outline rows under 主旨 are
	// expanded on pageSummary (defaults to collapsed).
	outlineOpen bool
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

// Filter groups for the 精听 tab (方案 B).
const (
	overviewFilterAll = iota
	overviewFilterWords
	overviewFilterExpressions
	overviewFilterSentences
)

var overviewFilterNames = [...]string{
	overviewFilterAll:         "全部",
	overviewFilterWords:       "词汇",
	overviewFilterExpressions: "表达",
	overviewFilterSentences:   "句子",
}

func overviewFilterFor(key string) int {
	switch key {
	case "key_words", "hard_words", "technical_words":
		return overviewFilterWords
	case "collocations", "informal":
		return overviewFilterExpressions
	case "long_sentences", "listening":
		return overviewFilterSentences
	default:
		return overviewFilterAll
	}
}

// overviewDefaultOpen opens the first non-empty section, plus any section
// containing a word the learner missed in dictation.
func (a *app) overviewDefaultOpen(o *overviewState) [overviewSectionCount]bool {
	var open [overviewSectionCount]bool
	missed := a.overviewMissedWords()
	openedFirst := false
	for i, kind := range overviewKinds {
		cards := a.overviewCards(o, kind.key, missed)
		if len(cards) == 0 {
			continue
		}
		if !openedFirst {
			open[i] = true
			openedFirst = true
			continue
		}
		for _, card := range cards {
			if card.missed {
				open[i] = true
				break
			}
		}
	}
	return open
}

// syncOverviewLinkCounts refreshes cross-material occurrence counts for the
// current episode's expressions in the background when the library changes.
func (a *app) syncOverviewLinkCounts(o *overviewState) {
	if o.data == nil {
		return
	}
	sig := expressionLibrarySignature(a.items)
	if o.linkSig == sig {
		return
	}
	o.linkSig = sig
	o.linkGen++
	gen, key := o.linkGen, o.key
	epID := a.item().Episode.ID
	seen := map[string]bool{}
	var queries []linkCountQuery
	for _, list := range [][]assistant.OverviewItem{o.data.Collocations, o.data.Informal} {
		for _, item := range list {
			if item.Text == "" || seen[item.Text] {
				continue
			}
			seen[item.Text] = true
			queries = append(queries, linkCountQuery{key: item.Text, text: item.Text, origin: epID})
		}
	}
	o.linkCounts = map[string]int{}
	a.countExpressionLinksAsync(queries, func(counts map[string]int) {
		if a.overview.key == key && a.overview.linkGen == gen && a.overview.linkSig == sig {
			a.overview.linkCounts = counts
		}
	})
}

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
		a.cancelSummaryVoice()
		from, tab := o.summaryFrom, o.summaryTab
		*o = overviewState{key: key, config: config, summaryFrom: from, summaryTab: tab}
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
	var opID string
	if generate {
		opID = a.diagHookStart("other", diagAISourceSummary)
		a.diagHookStep(opID, "生成中", "running", "", diagHookDepAI, "")
	}
	var parts []assistant.Overview
	var usage assistant.Usage
	var failed error
	a.background(func() {
		parts, usage, failed = a.overviewParts(provider, config, requests, generate, fresh)
	}, func() {
		if opID != "" {
			a.diagAIFinish(opID, failed)
		}
		o := &a.overview
		if usage.Prompt+usage.Completion > 0 {
			a.recordUsage(provider, model, providers.TaskOverview, usage.Prompt, usage.Completion)
		}
		if o.request != &requests[0] {
			if failed != nil && !errors.Is(failed, context.Canceled) {
				recordError(a.dataDir, "本期总结生成失败："+formatAIErrorForLog(failed))
			}
			return
		}
		o.request = nil
		if generate {
			o.state = 0
		}
		switch {
		case failed != nil && o.data != nil:
			a.reportAIError("重新生成失败：", failed)
		case failed != nil:
			recordError(a.dataDir, "本期总结生成失败："+formatAIErrorForLog(failed))
			o.state, o.err = noteFailed, failed.Error()
		case len(parts) == len(requests):
			merged := assistant.MergeOverviews(parts)
			firstLoad := o.data == nil
			o.data = &merged
			o.linkSig, o.linkCounts = "", nil
			o.linkGen++
			if firstLoad || fresh {
				if fresh {
					a.cancelSummaryVoice()
					o.practice = summaryPracticeState{}
				}
				o.open = a.overviewDefaultOpen(o)
			}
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
		a.syncOverviewLinkCounts(o)
		missed := a.overviewMissedWords()
		available, selected, groupNames := a.overviewFilterOptions(o, missed)
		if len(available) > 2 {
			ui.Row(c.Key("overview-filter-row")).FillWidth().Shrink(0).Padding(0, 0, space1).Children(func() {
				if clicked := segmented(c, "overview-filter", groupNames, selected); clicked >= 0 {
					next := available[clicked]
					if next != o.filter {
						o.filter = next
						if next != overviewFilterAll {
							for i, kind := range overviewKinds {
								if overviewFilterFor(kind.key) == next {
									o.open[i] = true
								}
							}
						}
					}
				}
			})
		}
		ui.Scroll(c.Key("overview-scroll")).FillWidth().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(0, 0, space2).Children(func() {
				a.overviewBody(c, o, missed)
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

func (a *app) overviewFilterOptions(o *overviewState, missed map[int]map[string]bool) ([]int, int, []string) {
	var has [4]bool
	for _, kind := range overviewKinds {
		if len(a.overviewCards(o, kind.key, missed)) > 0 {
			has[overviewFilterFor(kind.key)] = true
		}
	}
	available := []int{overviewFilterAll}
	names := []string{overviewFilterNames[overviewFilterAll]}
	for _, g := range []int{overviewFilterWords, overviewFilterExpressions, overviewFilterSentences} {
		if has[g] {
			available = append(available, g)
			names = append(names, overviewFilterNames[g])
		}
	}
	selected := slices.Index(available, o.filter)
	if selected < 0 {
		o.filter = overviewFilterAll
		selected = 0
	}
	return available, selected, names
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
			ui.Row(c).Children(func() {
				if button(c, "overview-retry", "重试", "", secondaryButton).Clicked() {
					a.requestOverview(true, false)
				}
			})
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
	// spans optionally highlight exact slices of text.
	spans []assistant.OverviewSpan
	// Structured takeaways for long sentences and listening difficulties.
	core, trap, meaning, heard string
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
	key, name, short string
	// pickable is whether an entry can be collected.
	pickable bool
	// fold is whether an entry with an explanation is folded to one line.
	fold bool
}

func (k overviewKind) heading() string {
	if k.short != "" {
		return k.short
	}
	return k.name
}

// overviewKinds are the sections in the order they are shown: what is to be
// learned first, then what is hard to hear and the sounds behind it. The
// index of a kind is the index of its fold in overviewState.open. name is kept
// for saved picks in 收藏; short keeps the 精听 section headers compact.
var overviewKinds = [...]overviewKind{
	{"key_words", "重点词汇", "重点词汇", true, true},
	{"hard_words", "难点词汇", "难点词汇", true, true},
	{"technical_words", "专业词汇", "专业词汇", true, true},
	{"long_sentences", "长难句", "长难句", true, true},
	{"collocations", "固定搭配/惯用表达", "固定搭配", true, true},
	{"informal", "口语/非正式表达", "口语表达", true, true},
	{"listening", "听音难点", "听音难点", true, true},
}

// legacyOverviewKinds are the sections entries collected by an older version
// of the overview belong to. They are still shown in 收藏.
var legacyOverviewKinds = [...]overviewKind{
	{"words", "单词", "单词", true, true},
	{"expressions", "表达", "表达", true, true},
	{"grammar", "语法", "语法", true, false},
	{"difficulties", "难点", "难点", true, false},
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
		card := overviewCard{
			text: item.Text, note: item.Note, typ: item.Type, pattern: item.Pattern,
			spans: item.Spans, core: item.Core, trap: item.Trap, meaning: item.Meaning, heard: item.Heard,
			index: index,
		}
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

// overviewBody is the sections of the overview in an accordion, each a quiet
// borderless list separated by inset hairlines. Empty sections and sections
// outside the selected filter group are skipped.
func (a *app) overviewBody(c *ui.Context, o *overviewState, missed map[int]map[string]bool) {
	acc := ui.AccordionBase(c.Key("overview-sections"))
	acc.Root.FillWidth().Gap(space2).Children(func() {
		section := func(key, name string, count int, open *bool, build func()) {
			item := acc.Item(open)
			item.Trigger.Label(name).FillWidth().Height(heightControl).Padding(0, space1).Radius(radiusControl).Gap(space2).AlignItems(ui.Center).TextColor(ink)
			if item.Trigger.Hovered() {
				item.Trigger.Background(well)
			}
			item.Trigger.Children(func() {
				ui.Icon(c, icons["chevron"]).Size(11, 11).TextColor(muted).Rotate(90 * item.Progress())
				ui.Text(c, name).FontSize(fontSmall).Bold().TextColor(muted).SingleLine()
				if count > 0 {
					caption(c, fmt.Sprint(count))
				}
			})
			item.Panel(func() {
				ui.Column(c.Key("overview-panel-"+key)).FillWidth().Padding(0, 0, space2).Children(build)
			})
		}
		for i, kind := range overviewKinds {
			if o.filter != overviewFilterAll && overviewFilterFor(kind.key) != o.filter {
				continue
			}
			cards := a.overviewCards(o, kind.key, missed)
			if len(cards) == 0 {
				continue
			}
			section(kind.key, kind.heading(), len(cards), &o.open[i], func() {
				for j, card := range cards {
					if j > 0 {
						overviewEntryDivider(c)
					}
					a.overviewEntry(c, fmt.Sprintf("overview-%s-%d", kind.key, j), kind, card)
				}
			})
		}
	})
}

// overviewEntryDivider is the quiet hairline between adjacent overview rows,
// indented to match the entry text past the chevron.
func overviewEntryDivider(c *ui.Context) {
	ui.Column(c).FillWidth().Padding(0, space2, 0, space2+foldedChevron+space2).Children(func() {
		ui.Box(c).FillWidth().Height(1).Background(line)
	})
}

// Sizes of an entry's corner controls. The timestamp button is quiet text at
// rest so it uses far less width than a boxed chip; the bookmark appears on
// hover, focus, when opened or when already saved.
const (
	jumpButtonWidth float32 = 42
	pickButtonSize  float32 = 24
	foldedEntryLine float32 = 34
	foldedChevron   float32 = 11
)

func (a *app) overviewEntryLinkCount(kind overviewKind, text string) int {
	if a.concealsPracticeAnswer() {
		return 0
	}
	if kind.key != "collocations" && kind.key != "informal" && kind.key != "expressions" {
		return 0
	}
	return a.overview.linkCounts[text]
}

// overviewEntry renders one row of a section as a borderless item that opens
// on click to reveal its explanation, audio pronunciation, source sentence and
// (only when matches exist) cross-material occurrences.
func (a *app) overviewEntry(c *ui.Context, key string, kind overviewKind, card overviewCard) {
	segments := a.item().Episode.Segments
	linkCount := a.overviewEntryLinkCount(kind, card.text)
	hasNote := card.note != ""
	hasSpeak := overviewSpeaks(kind) && a.canSpeak()
	hasPattern := isQuoteKind(kind.key) && card.pattern != ""
	hasSource := card.source != "" && card.source != card.text
	expandable := hasNote || hasSpeak || linkCount > 0 || hasPattern || (isQuoteKind(kind.key) && hasSource)
	saved := a.overview.picked(kind.key, card.text)
	open := a.overview.unfolded(kind.key + "|" + card.text)
	row := ui.Box(c.Key(key)).FillWidth().Radius(space2)
	showPick := kind.pickable && (saved || *open || row.Hovered() || row.FocusWithin())
	hasJump := card.index >= 0
	corner := overviewCornerWidth(showPick, hasJump)
	row.Children(func() {
		if expandable {
			a.foldedEntry(c, key, kind, card, linkCount, corner, open, row.Hovered())
		} else if !hasJump {
			ui.Row(c).FillWidth().MinHeight(foldedEntryLine).Padding(space1, space2).Gap(space2).AlignItems(ui.Center).Children(func() {
				overviewEntryInline(c, kind, card)
				if corner > 0 {
					ui.Box(c).Width(corner).Height(pickButtonSize).Shrink(0)
				}
			})
		} else {
			seg := segments[card.index]
			b := ui.ButtonBase(c.Key(key+"-go")).Label("播放原句 "+seg.ID+"："+card.text).FillWidth().MinHeight(foldedEntryLine).Padding(space1, space2).Radius(space2).Gap(space2).AlignItems(ui.Center).TextColor(ink)
			if b.Hovered() {
				b.Background(well)
			}
			b.Children(func() {
				ui.Box(c).Width(foldedChevron).Shrink(0)
				overviewEntryInline(c, kind, card)
				if corner > 0 {
					ui.Box(c).Width(corner).Height(pickButtonSize).Shrink(0)
				}
			}).OnClick(func() { a.jump(card.index) })
		}
		if showPick || (expandable && hasJump) {
			ui.Row(c).Absolute().Right(space2).Top((foldedEntryLine - pickButtonSize) / 2).Gap(space1).AlignItems(ui.Center).Children(func() {
				if showPick {
					a.pickButton(c, key+"-pick", kind, card)
				}
				if expandable && hasJump {
					a.jumpButton(c, key+"-go", segments[card.index], card)
				}
			})
		}
	})
}

func overviewCornerWidth(showPick, hasJump bool) float32 {
	width := float32(0)
	if hasJump {
		width += jumpButtonWidth
	}
	if showPick {
		if width > 0 {
			width += space1
		}
		width += pickButtonSize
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

// jumpButton is the quiet monospace timestamp at the right of an entry row;
// hovering gives it a light fill so it reads as clickable without adding box
// noise across every resting row.
func (a *app) jumpButton(c *ui.Context, key string, seg study.Segment, card overviewCard) {
	b := ui.ButtonBase(c.Key(key)).Label("播放原句 " + seg.ID + "：" + card.text).Width(jumpButtonWidth).Height(22).Radius(radiusControl).TextColor(muted)
	if b.Hovered() {
		b.Background(pressed).TextColor(ink)
	}
	b.Tooltip("播放原句")
	b.Children(func() {
		ui.Text(c, clock(seg.Start)).Font("monospace").FontSize(fontCaption).SingleLine()
	})
	if b.Clicked() {
		a.jump(card.index)
	}
}

func overviewEntryTitle(c *ui.Context, kind overviewKind, text string) {
	title := ui.Text(c, text).Grow(1).MinWidth(0).TextAlign(ui.Start)
	if isQuoteKind(kind.key) {
		title.FontSize(fontBody).FontWeight(500).SingleLine().Ellipsis("…")
	} else if kind.fold {
		title.FontSize(fontReading).FontWeight(500).SingleLine().Ellipsis("…")
	} else {
		title.FontSize(fontBody).Bold().LineHeight(lineHeight)
	}
}

// overviewEntryInline shows the compact single-line summary of an entry: its
// text, an optional semantic 听错过 badge, and plain muted metadata (part of
// speech or sound difficulty type) without a nested pill background.
func overviewEntryInline(c *ui.Context, kind overviewKind, card overviewCard) {
	ui.Row(c).Grow(1).MinWidth(0).Gap(space2).AlignItems(ui.Center).Children(func() {
		if isQuoteKind(kind.key) && card.typ != "" {
			ui.Text(c, card.typ).FontSize(fontCaption).TextColor(muted).SingleLine().Shrink(0)
		}
		overviewEntryTitle(c, kind, card.text)
		if card.missed {
			missedChip(c)
		}
		if isWordKind(kind.key) && card.typ != "" {
			ui.Text(c, card.typ).FontSize(fontCaption).TextColor(muted).SingleLine().Shrink(0)
		}
	})
}

// foldedEntry is a quiet single-line row that expands with a soft wash to keep
// its explanation, pronunciation, source context and cross-material link grouped.
func (a *app) foldedEntry(c *ui.Context, key string, kind overviewKind, card overviewCard, linkCount int, corner float32, open *bool, hovered bool) {
	acc := ui.AccordionBase(c.Key(key + "-fold"))
	if *open {
		acc.Root.FillWidth().Background(well).Radius(space2)
	} else if hovered {
		acc.Root.FillWidth().Background(well).Radius(space2)
	} else {
		acc.Root.FillWidth()
	}
	acc.Root.Children(func() {
		item := acc.Item(open)
		label := kind.heading() + " " + card.text
		item.Trigger.Label(label).FillWidth().MinHeight(foldedEntryLine).Padding(space1, space2).Radius(space2).Gap(space2).AlignItems(ui.Center).TextColor(ink)
		item.Trigger.Children(func() {
			ui.Icon(c, icons["chevron"]).Size(foldedChevron, foldedChevron).TextColor(muted).Rotate(90 * item.Progress()).Shrink(0)
			overviewEntryInline(c, kind, card)
			if corner > 0 {
				ui.Box(c).Width(corner).Height(pickButtonSize).Shrink(0)
			}
		})
		item.Panel(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Start).Gap(space2).
				Padding(space1, space3, space3, space2+foldedChevron+space2).Children(func() {
				if isQuoteKind(kind.key) {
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
				} else {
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
				}
				if card.source != "" && card.source != card.text {
					sourceQuote(c, card.source)
				}
				if linkCount > 0 {
					origin := a.item().Episode.ID
					button(c, key+"-links", fmt.Sprintf("另见 %d 处", linkCount), "", secondaryButton).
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
	name := kind.heading()
	label, iconName := "收藏"+name+" "+card.text, "bookmark"
	if saved {
		label, iconName = "取消收藏"+name+" "+card.text, "bookmark-on"
	}
	b := ui.ButtonBase(c.Key(key)).Label(label).Size(pickButtonSize, pickButtonSize).Radius(radiusControl).TextColor(muted)
	switch {
	case saved:
		b.Background(accent).TextColor(onAccent)
	case b.Hovered():
		b.Background(pressed).TextColor(ink)
	}
	b.Tooltip("收藏或取消收藏")
	b.Children(func() { icon(c, iconName, 14) })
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
