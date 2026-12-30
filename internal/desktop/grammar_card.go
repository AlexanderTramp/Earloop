package desktop

import (
	"fmt"
	"strconv"
	"strings"

	"earloop/internal/grammar"
	"earloop/internal/providers"
	"earloop/internal/study"
	"earloop/internal/transcribe"
	"github.com/egoist/mygo/ui"
)

// grammarPanelWidth is the side column's width while the 语法 tab is open: wide
// enough for a marked-up sentence and its notes without folding the video away.
const grammarPanelWidth float32 = 460

// grammarPossible reports whether the page can analyse sentences: the episode
// is English and not in dictation, where the sentence is the answer.
func (a *app) grammarPossible() bool {
	item := a.item()
	return !a.blindListeningActive() && item.Session.Mode != study.Dictation && isEnglish(item.Episode)
}

// analysable reports whether the model has anything to analyse in s.
func analysable(s study.Segment) bool { return s.Text != "" && !transcribe.HasHan(s.Text) }

// analyseSentence points the analysis at a sentence the learner picked and
// shows it in the 语法 tab. The analysis then stays on that sentence while the
// playback goes on, and the panel says so.
func (a *app) analyseSentence(id string) {
	a.grammar.episode = a.item().Episode.ID
	if a.grammar.target != id {
		a.clearGrammarInk()
	}
	a.grammar.target, a.grammar.open = id, true
	a.sidebarTab = tabGrammar
	if !a.prefs.GrammarAI {
		a.prefs.GrammarAI = true
		a.savePreferences()
	}
}

// deleteGrammar drops the saved analysis of a sentence from the store and, when
// it belongs to the open episode, from memory too. It closes the pane when it
// was showing that sentence and makes the sidebar's collection read again.
func (a *app) deleteGrammar(ep study.Episode, s study.Segment) {
	if err := a.store.DeleteGrammarNote(ep, s.ID); err != nil {
		a.reportError("语法分析未删除：" + err.Error())
		return
	}
	if item := a.item(); item != nil && item.Episode.ID == ep.ID {
		delete(a.analysed, s.ID)
		delete(a.grammar.notes, s.Text)
		if a.grammar.target == s.ID {
			a.grammar.target, a.grammar.open = "", false
			a.clearGrammarInk()
		}
	}
	if d := a.grammar.detail; d != nil && d.episode.ID == ep.ID && d.segment.ID == s.ID {
		a.grammar.detail = nil
	}
	a.grammar.book.loaded = false
	a.notice = "已删除这句的语法分析。"
}

// grammarTarget is the sentence the analysis shows: the one picked, or the
// playing one when none was, or the one picked belongs to another episode.
func (a *app) grammarTarget() study.Segment {
	item := a.item()
	previous := a.grammar.target
	if a.grammar.episode != item.Episode.ID {
		a.grammar.episode, a.grammar.target = item.Episode.ID, ""
		a.clearGrammarInk()
	}
	if a.grammar.target == "" {
		a.grammar.target = item.Session.SegmentID
	}
	if a.grammar.target != item.Session.SegmentID {
		for _, s := range item.Episode.Segments {
			if s.ID == a.grammar.target {
				if a.grammar.target != previous {
					a.clearGrammarInk()
				}
				return s
			}
		}
		a.grammar.target = item.Session.SegmentID
	}
	s := a.segment()
	if a.grammar.target != previous {
		a.clearGrammarInk()
	}
	return s
}

// grammarPane is the analysis of one sentence, filling the side column under
// the tabs: the marked sentence, its notes and the expressions the model found.
// It scrolls instead of being cut off, and says when it is pinned to a
// sentence other than the one playing.
func (a *app) grammarPane(c *ui.Context) {
	s := a.grammarTarget()
	ui.Column(c.Key("grammar-pane")).FillWidth().Grow(1).Gap(space2).Children(func() {
		a.grammarHeader(c, s)
		if !a.grammar.open {
			return
		}
		if cur := a.segment(); cur.ID != s.ID {
			a.grammarPinned(c, s, cur)
		}
		if analysable(s) {
			a.requestGrammar(s, false)
		}
		grammarScroll(c, "grammar-scroll", func() { a.grammarBody(c, s) })
	})
}

// grammarScroll keeps sentence wrapping, spacing and controls consistent
// between the playback panel and a saved analysis.
func grammarScroll(c *ui.Context, key string, body func()) {
	ui.Scroll(c.Key(key)).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().Padding(space1, space1, space2).Gap(space3).AlignItems(ui.Center).Children(body)
	})
}

// grammarHeader is the title bar of the analysis: the way back to the list of
// analysed sentences, which sentence it is on, and the way to switch it off.
func (a *app) grammarHeader(c *ui.Context, s study.Segment) {
	ui.Row(c).FillWidth().Gap(space1).AlignItems(ui.Center).Children(func() {
		if backButton(c, "grammar-back", "已分析的句子").Clicked() {
			a.grammar.open = false
		}
		icon(c, "g-tree", 14)
		ui.Text(c, "语法分析").FontSize(fontSmall).Bold()
		ui.Text(c, clock(s.Start)).Font("monospace").FontSize(fontCaption).TextColor(muted).Padding(1, space2).Background(pressed).Radius(space2)
		ui.Box(c).Grow(1)
		if a.analysed[s.ID] != "" {
			if iconAction(c, "grammar-delete", "删除这句的语法分析", "trash").Clicked() {
				a.deleteGrammar(a.item().Episode, s)
			}
		}
		if iconAction(c, "grammar-close", "关闭语法分析", "close").Clicked() {
			a.prefs.GrammarAI = false
			a.grammar.open = false
			a.savePreferences()
		}
	})
}

// grammarPinned says that the analysis stays on another sentence while the
// playback has moved on, and offers to move it to the sentence playing now.
func (a *app) grammarPinned(c *ui.Context, s, cur study.Segment) {
	ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Padding(space2, space3).Background(well).Radius(radiusControl).Children(func() {
		ui.Text(c, fmt.Sprintf("正在看 %s 这一句 · 播放已到 %s", clock(s.Start), clock(cur.Start))).Grow(1).FontSize(fontCaption).TextColor(muted).LineHeight(lineHeight)
		if button(c, "grammar-current", "看当前句", "", secondaryButton).Height(26).Clicked() {
			a.analyseSentence(cur.ID)
		}
	})
}

// grammarBody is the analysis' content: the sentence marked up, with the
// switches and the list of marks, or how far the analysis is.
func (a *app) grammarBody(c *ui.Context, s study.Segment) {
	if !analysable(s) {
		note(c, "这一句没有可分析的英文。")
		return
	}
	n := a.grammar.notes[s.Text]
	if n == nil || n.state != noteReady {
		_, _, err := a.prov.settings.Resolve(providers.TaskGrammar)
		_, _, hasOffline := a.offlineAssistantEngine()
		if err != nil && !hasOffline {
			ui.Row(c.Key("grammar-no-model")).FillWidth().Gap(space3).AlignItems(ui.Center).Wrap().Children(func() {
				note(c, "暂无可用模型")
				if button(c, "grammar-add-model", "去添加模型", "spark", secondaryButton).Clicked() {
					a.openSettings(settingsAI)
				}
			})
			return
		}
		a.grammarWaiting(c, s, n)
		return
	}
	a.rememberGrammar(s, n)
	var enrich func()
	if n.analysis.Legacy {
		_, _, err := a.prov.settings.Resolve(providers.TaskGrammar)
		_, _, hasOffline := a.offlineAssistantEngine()
		if err == nil || hasOffline {
			enrich = func() {
				label := "补充习惯用法"
				if n.enriching {
					label = "正在补充习惯用法…"
				}
				if button(c, "grammar-enrich", label, "", secondaryButton).Height(28).Disabled(a.grammar.busy).Clicked() {
					a.requestGrammar(s, true)
				}
			}
		}
	}
	a.grammarAnalysisBody(c, a.item().Episode, s, n.analysis, enrich)
}

// grammarAnalysisBody draws one analysis: the marked sentence, its translation,
// the switches, the expressions and the list of marks. enrich, when set, draws
// the button that asks the model for the expressions of an old analysis; the
// collection's detail page has no model request behind it, so it passes nil.
func (a *app) grammarAnalysisBody(c *ui.Context, ep study.Episode, s study.Segment, analysis grammar.Analysis, enrich func()) {
	marks := analysis.Annotations
	a.drawSentence(c, s.Text, marks)
	translation := strings.TrimSpace(s.Translation)
	if translation == "" {
		translation = analysis.Translation
	}
	if translation != "" {
		ui.Text(c, translation).FillWidth().FontSize(fontTitle).LineHeight(lineHeight).TextColor(muted).TextAlign(ui.Center)
	}
	a.grammarReviewAction(c, ep, s)
	if len(marks) > 0 {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Wrap().Children(func() {
			grammarToggle(c, "grammar-trunk", "只看主干", &a.grammar.trunkOnly)
			grammarToggle(c, "grammar-slashes", "断句", &a.grammar.slashes)
			grammarToggle(c, "grammar-details", "详情", &a.grammar.details)
			ui.Box(c).Grow(1)
			grammarKey(c, marks)
		})
	}
	if analysis.Legacy {
		if enrich != nil {
			enrich()
		}
	} else if len(marks) == 0 && len(analysis.Expressions) == 0 {
		ui.Row(c.Key("grammar-empty")).FillWidth().Gap(space2).AlignItems(ui.Start).Padding(space2, space3).Background(well).Radius(radiusControl).Children(func() {
			ui.Icon(c, icons["info"]).Size(12, 12).TextColor(muted)
			note(c, "没有找到需要拆解的结构，也没有需要单独讲解的习惯用法。").Grow(1)
		})
	} else {
		a.grammarExpressions(c, s, analysis.Expressions)
	}
	if vibrantOn && a.grammar.detail != nil && a.page == pageCollection && len(marks) > 0 {
		for i, mark := range marks {
			tone := grammarGreen
			switch mark.Type {
			case "subject":
				tone = grammarSubject
			case "predicate":
				tone = grammarPredicate
			}
			ui.Column(c.Key(i)).FillWidth().Radius(14).Padding(14).Gap(space1).Background(withAlpha(tone, .08)).Children(func() {
				if a.grammar.details {
					a.grammarRow(c, i, mark, true)
				} else {
					ui.Text(c, mark.Label()+" · "+mark.Text).Bold().LineHeight(lineHeight)
				}
			})
		}
	} else if a.grammar.details && len(marks) > 0 {
		ui.Column(c.Key("grammar-details")).FillWidth().Gap(space2).Children(func() {
			for i, m := range marks {
				a.grammarRow(c, i, m, false)
			}
		})
	}
}

// grammarReviewAction adds the analysed sentence to the sentence review, where
// it is dictated again after a day, or takes it out.
func (a *app) grammarReviewAction(c *ui.Context, ep study.Episode, s study.Segment) {
	key := study.ReviewKey{EpisodeID: ep.ID, Version: ep.TranscriptVersion, SegmentID: s.ID}
	ui.Row(c.Key("grammar-review")).FillWidth().Justify(ui.Center).Children(func() {
		if a.reviewing(key) {
			button(c, "grammar-review-remove", "移出复习", "", secondaryButton).Height(28).OnClick(func() { a.removeSentenceReview(key) })
			return
		}
		button(c, "grammar-review-add", "加入复习", "headphones", secondaryButton).Height(28).Tooltip("明天起听写这句，写对就毕业").OnClick(func() { a.addSentenceReview(ep, s) })
	})
}

func (a *app) grammarExpressions(c *ui.Context, s study.Segment, expressions []grammar.Expression) {
	if len(expressions) == 0 {
		return
	}
	ui.Column(c.Key("grammar-expressions")).FillWidth().Gap(space2).Children(func() {
		ui.Text(c, "习惯用法与词组").FontSize(fontSmall).Bold().TextColor(muted)
		for i, expr := range expressions {
			exprCard := ui.Column(c.Key("grammar-expression-"+strconv.Itoa(i))).FillWidth().Gap(space1).Padding(space2, space3).Background(well).Radius(space2)
			if vibrantOn {
				bg := ui.Hex("#F8F6FF")
				if appDark {
					bg = withAlpha(ui.Hex("#FFFFFF"), .06)
				}
				exprCard.Padding(14, 16).Gap(6).Background(bg).Radius(16).Border(1, vibrantBorder())
			}
			exprCard.Children(func() {
				ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
					sz := float32(fontBody)
					if vibrantOn {
						sz = 16
					}
					ui.Text(c, expr.Text).Grow(1).FontSize(sz).Bold()
					a.grammarSpeakButton(c, s, i, expr.Text)
				})
				ui.Text(c, expr.Meaning).FillWidth().FontSize(fontBody).LineHeight(lineHeight)
				if expr.Usage != "" {
					note(c, expr.Usage).FillWidth()
				}
				if expr.Example != "" {
					ui.Text(c, "例 "+expr.Example).FillWidth().FontSize(fontSmall).LineHeight(lineHeight)
					note(c, "   "+expr.ExampleZH).FillWidth()
				}
			})
		}
	})
}

// grammarSpeakButton speaks a phrase, or stops it, without pausing or seeking
// the episode. It shares the speech slot with the word book, so only one of
// the two speaks at a time.
func (a *app) grammarSpeakButton(c *ui.Context, s study.Segment, i int, text string) {
	if !a.canSpeak() {
		return
	}
	id := "grammar:" + s.ID + ":" + strconv.Itoa(i)
	loading, playing := a.wordAudioState(id, false)
	label := "播放词组 " + text
	if playing {
		label = "停止播放词组 " + text
	}
	audioIconButton(c, id, label, 24, loading, playing, func() { a.speakPhrase(id, text) })
}

// grammarWaiting shows the sentence plainly with what its analysis is waiting
// for, or that it failed and can be tried again.
func (a *app) grammarWaiting(c *ui.Context, s study.Segment, n *grammarNote) {
	ui.Text(c, s.Text).FillWidth().FontSize(fontTitle).LineHeight(lineHeight).Bold().TextAlign(ui.Center)
	switch {
	case n == nil:
		note(c, "稍等，另一句还在分析…")
	case n.state == noteLoading:
		note(c, "正在分析这句，播放不受影响…")
	case n.state == noteFailed:
		ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
			note(c, "分析失败了。")
			if button(c, "grammar-retry", "重试", "", secondaryButton).Height(28).Clicked() {
				delete(a.grammar.notes, s.Text)
			}
		})
	}
}
