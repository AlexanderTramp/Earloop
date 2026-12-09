package desktop

import (
	"context"
	"fmt"

	"earloop/internal/assistant"
	"earloop/internal/grammar"
	"earloop/internal/providers"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// grammarState is what the grammar analysis keeps between frames, touched on
// the UI thread only. The model analyses one sentence at a time, and only the
// one the pane shows.
type grammarState struct {
	// notes are the analyses by sentence text: the same line said twice is
	// analysed once.
	notes map[string]*grammarNote
	// busy is set while a request is out.
	busy bool
	// target is the ID of the sentence the analysis shows, picked by the
	// learner, of the episode named episode.
	target, episode string
	// open is whether the 语法 tab shows the analysis instead of the list of
	// analysed sentences.
	open bool
	// book is the collection on the sidebar's 语法 page, loaded on demand.
	book grammarBook
	// detail is the one analysis the 语法 page shows instead of the list.
	detail *grammarEntry
	// trunkOnly folds the clauses and modifiers away, leaving the core.
	trunkOnly bool
	// slashes draws a break between the chunks of the sentence.
	slashes bool
	// details lists every mark under the sentence.
	details bool
}

// grammarNote is the analysis of one sentence.
type grammarNote struct {
	state     noteState
	analysis  grammar.Analysis
	enriching bool
	// document is the model's answer, which is what is saved.
	document string
}

// loadGrammarNotes reads the analyses saved for the episode: the sentences
// with one are listed in the panel, and their marks are ready to be shown
// without asking the model again.
func (a *app) loadGrammarNotes(ep study.Episode) {
	a.analysed = map[string]string{}
	saved, err := a.store.GrammarNotes(ep)
	if err != nil {
		a.reportError(err.Error())
		return
	}
	if a.grammar.notes == nil {
		a.grammar.notes = map[string]*grammarNote{}
	}
	for _, s := range ep.Segments {
		document, ok := saved[s.ID]
		if !ok {
			continue
		}
		analysis, err := grammar.ParseAnalysis(s.Text, document)
		if err != nil {
			continue
		}
		a.analysed[s.ID] = document
		if n := a.grammar.notes[s.Text]; n == nil || n.state != noteReady || (n.analysis.Legacy && !analysis.Legacy) {
			a.grammar.notes[s.Text] = &grammarNote{state: noteReady, analysis: analysis, document: document}
		}
	}
}

// rememberGrammar saves the analysis when it changes, so
// that the sentence is listed in the panel and its analysis stays after the app
// is closed.
func (a *app) rememberGrammar(s study.Segment, n *grammarNote) {
	if n.document == "" || a.analysed[s.ID] == n.document {
		return
	}
	if err := a.store.SaveGrammarNote(a.item().Episode, s.ID, n.document); err != nil {
		a.reportError("语法分析未保存：" + err.Error())
		return
	}
	if a.analysed == nil {
		a.analysed = map[string]string{}
	}
	a.analysed[s.ID] = n.document
	a.grammar.book.loaded = false
}

// requestGrammar has the model analyse the sentence in the background, unless
// that was done already, a request is out, or no model is chosen. A failure
// is tried again only on the learner's click.
func (a *app) requestGrammar(s study.Segment, enrich bool) {
	provider, model, err := a.prov.settings.Resolve(providers.TaskGrammar)
	if err != nil || a.grammar.busy {
		return
	}
	note := a.grammar.notes[s.Text]
	if note != nil && !(enrich && note.analysis.Legacy) {
		return
	}
	if a.grammar.notes == nil {
		a.grammar.notes = map[string]*grammarNote{}
	}
	if note == nil {
		note = &grammarNote{state: noteLoading}
		a.grammar.notes[s.Text] = note
	}
	note.enriching = enrich
	a.grammar.busy = true
	request := assistant.Request{Kind: "sentence_analysis", Segment: study.Segment{Text: s.Text}}
	config := assistant.Config{BaseURL: provider.BaseURL, Model: model}
	var result assistant.Result
	var analysis grammar.Analysis
	var document string
	var failed error
	a.background(func() {
		cacheKey := assistant.CacheKey(config, request)
		if cached, err := a.store.AIResult(cacheKey); err == nil && cached != "" {
			if parsed, err := grammar.ParseAnalysis(s.Text, cached); err == nil && !parsed.Legacy {
				analysis, document = parsed, cached
				return
			}
		}
		client := assistant.Client{Config: config, Key: a.providerKey(provider.ID)}
		if result, failed = client.Generate(context.Background(), request, nil); failed != nil {
			return
		}
		analysis, failed = grammar.ParseAnalysis(s.Text, result.Text)
		if failed != nil {
			return
		}
		if analysis.Legacy {
			failed = fmt.Errorf("模型返回了旧版语法标注格式")
			return
		}
		document = result.Text
		_ = a.store.SaveAIResult(cacheKey, document)
	}, func() {
		a.grammar.busy = false
		note.enriching = false
		if u := result.Usage; u.Prompt+u.Completion > 0 {
			a.recordUsage(provider, model, providers.TaskGrammar, u.Prompt, u.Completion)
		}
		if failed != nil {
			if enrich {
				a.reportError("补充习惯用法失败：" + failed.Error())
			} else {
				note.state = noteFailed
			}
			return
		}
		note.state, note.analysis, note.document = noteReady, analysis, document
	})
}

// grammarSwitch is the button among the playback options that shows and hides
// the analysis. English episodes have it, outside dictation. Showing it puts it
// on the sentence that is playing.
func (a *app) grammarSwitch(c *ui.Context) {
	if !a.grammarPossible() {
		return
	}
	on := a.grammarSwitchOn()
	b := button(c, "grammar-switch", "语法", "g-tree", groupedButton).Height(28).Padding(0, space2).Label("语法分析").Tooltip("语法分析")
	if on {
		b.TextColor(ink).Background(well)
	}
	if b.Clicked() {
		if on {
			a.prefs.GrammarAI = false
			a.grammar.open = false
			a.savePreferences()
		} else {
			a.analyseSentence(a.item().Session.SegmentID)
		}
	}
}

// grammarSwitchOn reports whether the analysis is showing in this episode's
// grammar tab. The remembered GrammarAI preference alone does not light the
// switch: entering a page starts unselected until the pane is opened again.
func (a *app) grammarSwitchOn() bool {
	item := a.item()
	return item != nil && a.prefs.GrammarAI && a.grammar.open &&
		a.grammar.episode == item.Episode.ID && a.sidebarTab == tabGrammar
}

// grammarToggle is a switch of the pane: outlined, and filled while it is on.
func grammarToggle(c *ui.Context, key, label string, on *bool) {
	b := button(c, key, label, "", secondaryButton).Height(28)
	if *on {
		b.Background(well)
	}
	if b.Clicked() {
		*on = !*on
	}
}

// grammarKey shows, in the line each role gets in the sentence, the names of
// the roles the sentence has.
func grammarKey(c *ui.Context, marks []grammar.Annotation) {
	has := map[string]bool{}
	for _, m := range marks {
		if !m.Clause() {
			has[m.Type] = true
		}
	}
	ui.Row(c.Key("grammar-key")).Gap(space3).AlignItems(ui.Center).Children(func() {
		if has["subject"] {
			ui.Text(c, "主语").FontSize(fontBody).Bold().Underline().UnderlineOffset(4).DecorationThickness(1.4).DecorationColor(grammarSlate)
		}
		if has["predicate"] {
			ui.Text(c, "谓语").FontSize(fontBody).Bold().TextColor(grammarBlue).WavyUnderline().UnderlineOffset(4).DecorationColor(grammarBlue)
		}
		if has["object"] {
			ui.Text(c, "宾语").FontSize(fontBody).Bold().Underline().UnderlineOffset(4).DecorationThickness(2.6).DecorationColor(grammarSlate)
		}
		if has["complement"] {
			ui.Text(c, "补语").FontSize(fontBody).Bold().DottedUnderline().UnderlineOffset(4).DecorationColor(grammarSlate)
		}
	})
}

// grammarRow is one marked span: its name, the words, and under them what
// makes it hard, its plain word order and the model's note.
func (a *app) grammarRow(c *ui.Context, i int, m grammar.Annotation, flat bool) {
	indent := float32(m.Depth) * space3
	if flat {
		indent = 0
	}
	ui.Column(c.Key(fmt.Sprintf("grammar-mark-%d", i))).FillWidth().Gap(space1).Padding(0, 0, 0, indent).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Start).Children(func() {
			ui.Row(c).Gap(space1).AlignItems(ui.Center).Padding(2, space2).Background(well).Radius(radiusControl).Children(func() {
				icon(c, annotationIcon(m), 14)
				ui.Text(c, m.Label()).FontSize(fontCaption).Bold().SingleLine()
			})
			ui.Text(c, m.Text).Grow(1).FontSize(fontBody).LineHeight(lineHeight)
		})
		if m.Head != "" {
			caption(c, "指 "+m.Head).Padding(0, 0, 0, space2)
		}
		if d := m.Difficulty(); d != "" {
			grammarDetail(c, "g-hard", "难点 · "+d)
		}
		if m.Restore != "" {
			grammarDetail(c, "g-restore", m.Restore)
		}
		if m.Note != "" {
			caption(c, m.Note).Padding(0, 0, 0, space2)
		}
	})
}

// grammarDetail is a line under a marked span, led by its icon.
func grammarDetail(c *ui.Context, name, text string) {
	ui.Row(c).FillWidth().Gap(space1).AlignItems(ui.Center).Padding(0, 0, 0, space2).Children(func() {
		icon(c, name, 12)
		caption(c, text)
	})
}
