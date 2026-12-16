package desktop

import (
	"context"
	"fmt"

	"earloop/internal/assistant"
	"earloop/internal/library"
	"earloop/internal/providers"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// overviewState is what the 总结 tab keeps for the open episode, touched on the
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
	// quiz is the comprehension question shown, and quizPicks the option
	// chosen for each answered one. They last while the overview is open
	// and are not saved: the check is a reading of this episode, not a
	// learning record.
	quiz      int
	quizPicks map[int]int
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

// overviewSectionCount is how many sections the overview has: the six
// overviewKinds and the comprehension check after them.
const overviewSectionCount = 7

// overviewQuizSection is the index of the comprehension check in
// overviewState.open.
const overviewQuizSection = 6

// overviewOpenAtFirst is which sections are unfolded when an overview first
// appears: words, expressions and grammar, the three to study first.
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
			o.quiz, o.quizPicks = 0, nil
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

// overviewPane is the 总结 tab of the sentence panel: the model's summary of
// the episode and the lists of what is worth studying in it, each entry
// leading to its subtitle line; the entries the learner collected; or the way
// to have it made.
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
		emptyState(c, "spark", "还没有分析这一期。", func() {
			button(c, "overview-generate", "生成", "spark", primaryButton).OnClick(func() { a.requestOverview(true, false) })
		})
		return
	}
	ui.Column(c.Key("overview-missing")).FillWidth().Gap(space3).Padding(space2, space1).Children(func() {
		switch o.state {
		case noteLoading:
			ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c)
				note(c, "正在分析这一期…")
			})
		case noteFailed:
			note(c, "这一期的分析没有完成。").FillWidth()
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
	// typ is what makes a difficulty hard, one of assistant.DifficultyTypes,
	// or the part of speech of a word.
	typ string
	// pattern is the formula of a grammar point; empty otherwise.
	pattern string
	// source is the subtitle line the entry comes from, shown under the
	// explanation so that the entry is read in its context.
	source string
	// index is the subtitle line the entry comes from, or -1.
	index int
}

// difficultyLabels name the kinds of difficulty.
var difficultyLabels = map[string]string{"speech": "语速连读", "structure": "句子结构", "idiom": "习语", "background": "背景知识"}

// overviewKind is a section of the overview.
type overviewKind struct {
	key, name string
	// icon is drawn before each entry; empty for none.
	icon string
	// pickable is whether an entry can be collected.
	pickable bool
	// fold is whether an entry with an explanation is folded to one line.
	fold bool
}

// overviewKinds are the sections in the order they are shown: what is to be
// learned first, the content points and the summary after. The index of a
// kind is the index of its fold in overviewState.open.
var overviewKinds = [...]overviewKind{
	{"words", "单词", "", true, true},
	{"expressions", "表达", "", true, true},
	{"grammar", "语法", "g-tree", true, false},
	{"difficulties", "难点", "", true, false},
	{"points", "重点", "", false, true},
	{"summary", "概要", "", false, false},
}

// overviewCards are the entries of a section of the overview.
func (a *app) overviewCards(o *overviewState, kind string) []overviewCard {
	segments := a.item().Episode.Segments
	var cards []overviewCard
	var items []assistant.OverviewItem
	switch kind {
	case "words":
		items = o.data.Words
	case "expressions":
		items = o.data.Expressions
	case "grammar":
		items = o.data.Grammar
	case "difficulties":
		items = o.data.Difficulties
	case "points":
		items = o.data.Points
	}
	for _, item := range items {
		index := item.Line - 1
		if index < 0 || index >= len(segments) {
			index = -1
		}
		card := overviewCard{text: item.Text, note: item.Note, typ: item.Type, pattern: item.Pattern, index: index}
		if index >= 0 {
			card.source = segments[index].Text
		}
		cards = append(cards, card)
	}
	return cards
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
				ui.Column(c.Key("overview-panel-"+key)).FillWidth().Gap(space2).Padding(space1, 0, space3).Children(build)
			})
		}
		for i, kind := range overviewKinds {
			if kind.key == "summary" {
				if o.data.Summary == "" {
					continue
				}
				section(kind.key, kind.name, 0, &o.open[i], func() {
					ui.Text(c, o.data.Summary).FillWidth().FontSize(fontSmall).LineHeight(lineHeight).Padding(0, space1)
				})
				continue
			}
			cards := a.overviewCards(o, kind.key)
			if len(cards) == 0 {
				continue
			}
			section(kind.key, kind.name, len(cards), &o.open[i], func() {
				for j, card := range cards {
					a.overviewEntry(c, fmt.Sprintf("overview-%s-%d", kind.key, j), kind, card)
				}
			})
		}
		if len(o.data.Questions) > 0 {
			section("questions", "理解检查", len(o.data.Questions), &o.open[overviewQuizSection], func() {
				a.overviewQuiz(c, o)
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
	links := kind.key == "expressions" && !a.concealsPracticeAnswer()
	folded := kind.fold && (card.note != "" || links)
	ui.Box(c.Key(key)).FillWidth().Children(func() {
		switch {
		case folded:
			a.foldedEntry(c, key, kind, card, links)
		case card.index < 0:
			ui.Column(c).FillWidth().Gap(space1).Padding(space2, space3).Background(well).Radius(space2).Children(func() {
				cardBody(c, kind, card, "", cornerWidth(kind, false))
			})
		default:
			seg := segments[card.index]
			b := ui.ButtonBase(c.Key(key+"-go")).Label("定位句子 "+seg.ID+"："+card.text).FillWidth().Padding(space2, space3).Background(well).Radius(space2)
			if b.Hovered() {
				b.Background(pressed)
			}
			b.Children(func() {
				ui.Column(c).FillWidth().Gap(space1).AlignItems(ui.Start).Children(func() {
					cardBody(c, kind, card, clock(seg.Start), cornerWidth(kind, false))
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
	b := ui.ButtonBase(c.Key(key)).Label("定位句子 " + seg.ID + "：" + card.text).Width(jumpButtonWidth).Height(20).Radius(space2).Background(pressed).TextColor(muted)
	if b.Hovered() {
		b.Background(line).TextColor(ink)
	}
	b.Tooltip("定位到这一句")
	b.Children(func() {
		ui.Text(c, clock(seg.Start)).Font("monospace").FontSize(fontCaption).SingleLine()
	})
	if b.Clicked() {
		a.jump(card.index)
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
			ui.Text(c, card.text).Grow(1).FontSize(fontBody).LineHeight(lineHeight).Bold().TextAlign(ui.Start)
			if kind.key == "words" && card.typ != "" {
				labelChip(c, card.typ)
			}
			ui.Box(c).Width(cornerWidth(kind, card.index >= 0)).Height(pickButtonSize)
		})
		item.Panel(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Start).Gap(space2).
				Padding(space1, space3, space2, space3+foldedChevron+space2).Children(func() {
				if card.note != "" {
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

// overviewQuiz is the 理解检查 section: the questions of the overview, one
// at a time. Choosing an option checks it at once, as in the worksheet's
// 小测; the line that supports the right answer can be opened from the
// verdict. The picks live in overviewState only and count nowhere else.
func (a *app) overviewQuiz(c *ui.Context, o *overviewState) {
	questions := o.data.Questions
	index := min(max(o.quiz, 0), len(questions)-1)
	o.quiz = index
	question := questions[index]
	picked, answered := o.quizPicks[index]
	ui.Column(c.Key("overview-quiz")).FillWidth().Gap(space3).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			caption(c, fmt.Sprintf("第 %d / %d 题", index+1, len(questions))).Shrink(0)
			ui.Row(c).Grow(1).Gap(space1).Children(func() {
				for i := range questions {
					tone := line
					if _, done := o.quizPicks[i]; done || i == index {
						tone = accent
					}
					ui.Box(c).Grow(1).Height(4).Radius(2).Background(tone)
				}
			})
		})
		ui.Text(c, question.Text).FillWidth().FontSize(fontBody).Bold().LineHeight(lineHeight)
		for i, option := range question.Options {
			a.overviewQuizOption(c, o, index, i, option, question.Answer)
		}
		if !answered {
			return
		}
		verdictLine(c, "overview-quiz-verdict", picked == question.Answer,
			"答对了", "选错了，正确选项是 "+optionLetter(question.Answer))
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			if index > 0 {
				if button(c, "overview-quiz-prev", "上一题", "", secondaryButton).Clicked() {
					o.quiz--
				}
			}
			ui.Box(c).Grow(1)
			if question.Line >= 1 && question.Line <= len(a.item().Episode.Segments) {
				seg := a.item().Episode.Segments[question.Line-1]
				button(c, "overview-quiz-source", "看原句", "", secondaryButton).
					Label("定位句子 " + seg.ID + "：" + seg.Text).OnClick(func() { a.jump(question.Line - 1) })
			}
			switch {
			case index+1 < len(questions):
				if button(c, "overview-quiz-next", "下一题", "", secondaryButton).Clicked() {
					o.quiz++
				}
			case len(o.quizPicks) == len(questions):
				caption(c, fmt.Sprintf("答对 %d / %d", o.quizRight(), len(questions)))
				if button(c, "overview-quiz-again", "重新检查", "", secondaryButton).Clicked() {
					o.quiz, o.quizPicks = 0, nil
				}
			}
		})
	})
}

// quizRight is how many questions of the check were answered right.
func (o *overviewState) quizRight() int {
	right := 0
	for i, picked := range o.quizPicks {
		if i < len(o.data.Questions) && picked == o.data.Questions[i].Answer {
			right++
		}
	}
	return right
}

// overviewQuizOption is one option of the question shown: outlined, and
// once the question is answered the right one is marked with a check and a
// wrong pick with a cross, as in the worksheet's 小测.
func (a *app) overviewQuizOption(c *ui.Context, o *overviewState, q, i int, option string, answer int) {
	picked, answered := o.quizPicks[q]
	right, wrong := answered && i == answer, answered && picked == i && i != answer
	b := ui.ButtonBase(c.Key(fmt.Sprintf("overview-quiz-%d-%d", q, i))).Label(fmt.Sprintf("第 %d 题选项 %s %s", q+1, optionLetter(i), option)).
		FillWidth().MinHeight(heightLarge).Padding(space2, space3).Radius(radiusControl).Border(1, line).TextColor(ink)
	switch {
	case right:
		b.Border(2, good).Background(goodSoft)
	case wrong:
		b.Border(2, bad).Background(badSoft)
	case !answered && b.Hovered():
		b.Background(well)
	}
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Text(c, optionLetter(i)).FontSize(fontSmall).TextColor(muted).Width(space3)
			ui.Text(c, option).Grow(1).FontSize(fontSmall).LineHeight(lineHeight).TextAlign(ui.Start)
			switch {
			case right:
				ui.Icon(c, icons["check"]).Size(16, 16).TextColor(good)
			case wrong:
				ui.Icon(c, icons["close"]).Size(16, 16).TextColor(bad)
			}
		})
	})
	if b.Clicked() && !answered {
		if o.quizPicks == nil {
			o.quizPicks = map[int]int{}
		}
		o.quizPicks[q] = i
	}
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
	pick := library.Pick{EpisodeID: ep.ID, Kind: kind, Text: card.text, Note: card.note, Type: card.typ}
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

// labelChip is a short label on a card: the kind of a difficulty, the part
// of speech of a word, or the pattern of a grammar point.
func labelChip(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(fontCaption).Bold().SingleLine().Padding(1, space2).Background(pressed).Radius(space2)
}

// sourceQuote is the subtitle line an entry comes from, under a hairline,
// so that the entry is read in the sentence it was heard in.
func sourceQuote(c *ui.Context, source string) {
	ui.Column(c).FillWidth().Gap(space2).Children(func() {
		ui.Box(c).FillWidth().Height(1).Background(line)
		ui.Text(c, source).FillWidth().FontSize(fontSmall).LineHeight(lineHeight).TextColor(muted).TextAlign(ui.Start)
	})
}

// cardBody is the inside of the card of an entry. A word, expression or
// grammar point is its text in bold with what explains it under it; a
// difficulty is a quotation of the line, led by what makes it hard, with the
// reason under it. at is the time of the entry's subtitle line, when it has
// one; corner is the width left free at the end of the first line for the
// buttons beside the card, none when it is zero.
func cardBody(c *ui.Context, kind overviewKind, card overviewCard, at string, corner float32) {
	timeChip := func() {
		if at != "" {
			ui.Text(c, at).Font("monospace").FontSize(fontCaption).TextColor(muted).Padding(1, space2).Background(pressed).Radius(space2)
		}
		if corner > 0 {
			ui.Box(c).Width(corner).Height(pickButtonSize)
		}
	}
	if kind.key == "difficulties" {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			if label := difficultyLabels[card.typ]; label != "" {
				labelChip(c, label)
			}
			ui.Box(c).Grow(1)
			timeChip()
		})
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Stretch).Children(func() {
			ui.Box(c).Width(2).Background(muted).Radius(1)
			ui.Text(c, card.text).Grow(1).FontSize(fontBody).LineHeight(lineHeight).TextAlign(ui.Start)
		})
		if card.note != "" {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Start).Children(func() {
				ui.Icon(c, icons["g-hard"]).Size(14, 14).Margin(3, 0, 0, 0).TextColor(muted)
				ui.Text(c, card.note).Grow(1).FontSize(fontBody).LineHeight(lineHeight).TextColor(muted).TextAlign(ui.Start)
			})
		}
		return
	}
	ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Start).Children(func() {
		if kind.icon != "" {
			ui.Icon(c, icons[kind.icon]).Size(14, 14).Margin(3, 0, 0, 0)
		}
		ui.Text(c, card.text).Grow(1).FontSize(fontBody).LineHeight(lineHeight).Bold().TextAlign(ui.Start)
		if kind.key == "words" && card.typ != "" {
			labelChip(c, card.typ)
		}
		timeChip()
	})
	if kind.key == "grammar" && card.pattern != "" {
		ui.Row(c).FillWidth().Children(func() { labelChip(c, card.pattern) })
	}
	if card.note != "" {
		ui.Text(c, card.note).FillWidth().FontSize(fontBody).LineHeight(lineHeight).TextAlign(ui.Start)
	}
	if card.source != "" && card.source != card.text {
		sourceQuote(c, card.source)
	}
}
