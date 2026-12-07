package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/worksheet"
	"github.com/egoist/mygo/ui"
)

// worksheetPictureBox is the side of the picture of a gap.
const worksheetPictureBox float32 = 88

// worksheetPane is the practice tab of the sentence panel: the exercises of
// the episode's BBC worksheet, or why they are not there. Each section is one
// task of the worksheet, separated by a rule, with its heading on one row.
func (a *app) worksheetPane(c *ui.Context) {
	w := &a.worksheet
	ui.Column(c.Key("worksheet-pane")).FillWidth().Grow(1).Gap(space2).Children(func() {
		if w.sheet == nil {
			a.worksheetMissing(c)
			return
		}
		ui.Scroll(c.Key("worksheet-scroll")).FillWidth().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(space1, space1, space2).Gap(space3).Children(func() {
				first := true
				section := func(build func()) {
					if !first {
						divider(c)
					}
					first = false
					ui.Column(c).FillWidth().Gap(space3).Children(build)
				}
				if w.sheet.Gist != nil {
					section(func() { a.worksheetGist(c, w.sheet.Gist) })
				}
				if len(w.sheet.Terms) > 0 {
					section(func() { a.worksheetTerms(c) })
				}
				if len(w.sheet.Quiz) > 0 {
					section(func() { a.worksheetQuiz(c) })
				}
				if w.sheet.Match != nil {
					section(func() { a.worksheetMatch(c) })
				}
				if len(w.sheet.Gaps) > 0 {
					section(func() { a.worksheetGaps(c) })
				}
			})
		})
		a.worksheetFooter(c)
	})
}

// worksheetMissing is the tab while there are no exercises: the fetch is on
// its way, or it failed and the original file is still there to download.
func (a *app) worksheetMissing(c *ui.Context) {
	w := &a.worksheet
	ui.Column(c.Key("worksheet-missing")).FillWidth().Gap(space3).Padding(space2, space1).Children(func() {
		if w.loading {
			ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c)
				note(c, "正在读取这一期的练习…")
			})
			return
		}
		note(c, "这一期的练习暂时无法显示。").FillWidth()
		if w.err != "" {
			caption(c, w.err).FillWidth().LineHeight(lineHeight)
		}
		ui.Row(c).FillWidth().Wrap().Gap(space2).Children(func() {
			if button(c, "worksheet-retry", "重试", "", secondaryButton).Clicked() {
				a.fetchWorksheet()
			}
			a.worksheetOriginal(c)
		})
	})
}

// worksheetOriginal is the button for the worksheet file itself, or for the
// episode's page when the file is not known.
func (a *app) worksheetOriginal(c *ui.Context) {
	target, label, name := a.worksheet.pdfURL, "下载原 PDF", "download"
	if target == "" {
		if item := a.item(); item != nil {
			target, label, name = item.Episode.SourceURL, "在 BBC 查看", ""
		}
	}
	if target == "" {
		return
	}
	if button(c, "worksheet-original", label, name, secondaryButton).Clicked() {
		c.OpenURLThen(target, func(err error) {
			if err != nil {
				a.reportError("无法打开浏览器，请手动访问：" + target)
			}
		})
	}
}

// worksheetFooter is how far the learner is, and the way to start again and
// to the original file.
func (a *app) worksheetFooter(c *ui.Context) {
	w := &a.worksheet
	done, total := w.sheet.Done(w.progress), w.sheet.Total()
	divider(c)
	ui.Row(c).FillWidth().Wrap().Gap(space2).AlignItems(ui.Center).Children(func() {
		note(c, fmt.Sprintf("已完成 %d / %d · 答对 %d", done, total, w.sheet.Right(w.progress))).Grow(1)
		if done > 0 && button(c, "worksheet-reset", "重做", "", secondaryButton).Clicked() {
			a.resetWorksheet()
		}
		a.worksheetOriginal(c)
	})
}

// worksheetHeading is the heading row of a task: its name, how many of its
// parts are done and, when it has one, what to do.
func worksheetHeading(c *ui.Context, name string, done, total int, hint string) {
	ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		ui.Text(c, name).FontSize(fontBody).Bold().SingleLine()
		if total > 0 {
			caption(c, fmt.Sprintf("%d / %d", done, total))
		}
		if hint != "" {
			note(c, hint).Grow(1).SingleLine()
		}
	})
}

// worksheetGist is the question the episode opens with, and the way to listen
// to the opening. The programme answers it in the audio, so nothing is marked.
func (a *app) worksheetGist(c *ui.Context, gist *worksheet.Gist) {
	ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "听主旨").FontSize(fontBody).Bold().SingleLine()
		ui.Box(c).Grow(1)
		if button(c, "worksheet-listen-start", "从头听", "play", secondaryButton).Disabled(a.player == nil).Clicked() {
			a.listenFromStart()
		}
	})
	ui.Text(c, gist.Question).FillWidth().FontSize(fontSmall).LineHeight(lineHeight)
	ui.Column(c).FillWidth().Gap(space1).Children(func() {
		for i, option := range gist.Options {
			note(c, optionLetter(i)+"  "+option).FillWidth()
		}
	})
}

func optionLetter(i int) string { return string(rune('a' + i)) }

// worksheetTerms is the vocabulary: each term can be said aloud, saved, and
// has its meaning hidden until it is asked for.
func (a *app) worksheetTerms(c *ui.Context) {
	w := &a.worksheet
	seen := 0
	for i := range w.sheet.Terms {
		if w.progress.Seen[i] {
			seen++
		}
	}
	worksheetHeading(c, "词汇", seen, len(w.sheet.Terms), "")
	for i, term := range w.sheet.Terms {
		ui.Column(c.Key(fmt.Sprintf("worksheet-term-%d", i))).FillWidth().Gap(space2).Children(func() {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, term.Phrase).Grow(1).FontSize(fontBody).Bold()
				if a.canSpeak() {
					id := term.ID()
					loading, playing := a.wordAudioState(id, false)
					label := "播放 " + term.Phrase
					if playing {
						label = "停止播放 " + term.Phrase
					}
					audioIconButton(c, fmt.Sprintf("worksheet-term-audio-%d", i), label, heightControl, loading, playing, func() {
						a.speakWordOver(id, id)
					}).Border(1, line)
				}
				if a.termSaved(term) {
					button(c, fmt.Sprintf("worksheet-term-saved-%d", i), "已加入", "check", secondaryButton).Label("生词本里已有 " + term.Phrase).Disabled(true)
				} else if button(c, fmt.Sprintf("worksheet-term-save-%d", i), "加入生词本", "plus", secondaryButton).Label("加入生词本 " + term.Phrase).Clicked() {
					a.saveTerm(i)
				}
			})
			if w.progress.Seen[i] {
				ui.Text(c, term.Meaning).FillWidth().FontSize(fontSmall).LineHeight(lineHeight).Padding(space2, space3).Background(well).Radius(radiusControl)
			} else if button(c, fmt.Sprintf("worksheet-term-show-%d", i), "点击显示释义", "", secondaryButton).Label("显示释义 " + term.Phrase).FillWidth().TextColor(muted).Clicked() {
				w.progress.See(i)
				a.saveWorksheetProgress()
			}
		})
	}
}

// worksheetQuiz is the multiple-choice questions. An answer is final: the
// right option is marked, and where the right option is a term of the
// vocabulary said in the episode, the sentence can be played.
func (a *app) worksheetQuiz(c *ui.Context) {
	w := &a.worksheet
	worksheetHeading(c, "小测", len(w.progress.Quiz), len(w.sheet.Quiz), "")
	for q, choice := range w.sheet.Quiz {
		ui.Column(c.Key(fmt.Sprintf("worksheet-quiz-%d", q))).FillWidth().Gap(space2).Children(func() {
			ui.Text(c, fmt.Sprintf("%d  %s", q+1, choice.Prompt)).FillWidth().FontSize(fontSmall).LineHeight(lineHeight)
			for i, option := range choice.Options {
				a.worksheetOption(c, q, i, option, choice.Answer)
			}
			if _, answered := w.progress.Quiz[q]; !answered {
				return
			}
			term, linked := choice.LinkedTerm()
			if !linked {
				return
			}
			if sentence := a.termSentence(term); sentence >= 0 {
				ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
					if button(c, fmt.Sprintf("worksheet-quiz-hear-%d", q), "听原句", "", secondaryButton).Disabled(a.player == nil).Clicked() {
						a.playTermSentence(sentence)
					}
				})
			}
		})
	}
}

// worksheetOption is an option of a question: outlined, and once the question
// is answered the right one is marked with a heavier outline and a check, and
// a wrong pick with a cross.
func (a *app) worksheetOption(c *ui.Context, q, i int, option string, answer int) {
	w := &a.worksheet
	picked, answered := w.progress.Quiz[q]
	right, wrong := answered && i == answer, answered && picked == i && i != answer
	b := ui.ButtonBase(c.Key(fmt.Sprintf("worksheet-quiz-%d-%d", q, i))).Label(fmt.Sprintf("第 %d 题选项 %s %s", q+1, optionLetter(i), option)).
		FillWidth().MinHeight(heightLarge).Padding(space2, space3).Radius(radiusControl).Border(1, line).TextColor(ink)
	switch {
	case right:
		b.Border(2, ink)
	case wrong:
		b.Background(well)
	case !answered && b.Hovered():
		b.Background(well)
	}
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Text(c, optionLetter(i)).FontSize(fontSmall).TextColor(muted).Width(space3)
			ui.Text(c, option).Grow(1).FontSize(fontSmall).LineHeight(lineHeight).TextAlign(ui.Start)
			switch {
			case right:
				icon(c, "check", 14)
			case wrong:
				icon(c, "close", 14)
			}
		})
	})
	if b.Clicked() && !answered {
		w.progress.PickQuiz(q, i)
		a.saveWorksheetProgress()
	}
}

// worksheetMatch is the matching task: each question has a menu of the replies.
func (a *app) worksheetMatch(c *ui.Context) {
	w, match := &a.worksheet, a.worksheet.sheet.Match
	worksheetHeading(c, "配对", len(w.progress.Match), len(match.Questions), "把问题和回答配起来")
	for q, question := range match.Questions {
		ui.Column(c.Key(fmt.Sprintf("worksheet-match-%d", q))).FillWidth().Gap(space2).Children(func() {
			ui.Text(c, optionLetter(q)+"  "+question).FillWidth().FontSize(fontSmall).LineHeight(lineHeight)
			picked, answered := w.progress.Match[q]
			label, tone := "选择回答", muted
			if answered {
				label, tone = match.Replies[picked], ink
			}
			b := ui.ButtonBase(c.Key(fmt.Sprintf("worksheet-match-pick-%d", q))).Label(fmt.Sprintf("问题 %s 的回答：%s", optionLetter(q), label)).
				FillWidth().MinHeight(heightControl).Padding(space1, space3).Radius(radiusControl).Border(1, line).TextColor(ink)
			if b.Hovered() {
				b.Background(well)
			}
			b.Children(func() {
				ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
					ui.Text(c, label).Grow(1).FontSize(fontSmall).LineHeight(lineHeight).TextColor(tone).TextAlign(ui.Start)
					if answered {
						if picked == match.Answers[q] {
							icon(c, "check", 14)
						} else {
							icon(c, "close", 14)
						}
					}
					icon(c, "arrow-down", 14)
				})
			})
			b.PopoverMenuButton(func(m *ui.Menu) {
				for i, reply := range match.Replies {
					if m.Item(reply).Radio(answered && picked == i).Chosen() {
						w.progress.PickReply(q, i)
						a.saveWorksheetProgress()
					}
				}
			})
		})
	}
}

// worksheetGaps is the picture task: a sentence with a word left out, the
// picture that shows it and a field for the word.
func (a *app) worksheetGaps(c *ui.Context) {
	w := &a.worksheet
	worksheetHeading(c, "补字母", len(w.progress.Gaps), len(w.sheet.Gaps), "")
	for i, gap := range w.sheet.Gaps {
		ui.Row(c.Key(fmt.Sprintf("worksheet-gap-%d", i))).FillWidth().Gap(space3).AlignItems(ui.Start).Children(func() {
			frame := ui.Box(c).Size(worksheetPictureBox, worksheetPictureBox).Radius(radiusControl).Background(well).Border(1, line).Clip().Center()
			frame.Children(func() {
				if bmp := w.pictures[i]; bmp != nil {
					ui.Image(c, bmp).Fill().Fit(ui.Contain)
				}
			})
			ui.Column(c).Grow(1).Gap(space2).Children(func() {
				// The blank is kept whole: a line must not break inside it.
				sentence := strings.TrimSpace(gap.Before + " " + strings.ReplaceAll(gap.Hint, " ", "\u00a0") + " " + gap.After)
				ui.Text(c, sentence).FillWidth().FontSize(fontSmall).LineHeight(lineHeight)
				a.worksheetGapInput(c, i, gap)
			})
		})
	}
}

// worksheetGapInput is the field for the word of a gap, the button that hands
// it in and what became of the last answer.
func (a *app) worksheetGapInput(c *ui.Context, i int, gap worksheet.Gap) {
	w := &a.worksheet
	handIn := func() {
		if strings.TrimSpace(w.typed[i]) != "" {
			w.progress.HandIn(i, w.typed[i])
			a.saveWorksheetProgress()
		}
	}
	ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c.Key(fmt.Sprintf("worksheet-gap-input-%d", i)), &w.typed[i]).Grow(1).Height(heightControl).
			Placeholder("输入单词").Label(fmt.Sprintf("第 %d 张图的单词", i+1)).FontSize(fontSmall).OnSubmit(handIn)
		if button(c, fmt.Sprintf("worksheet-gap-check-%d", i), "检查", "", secondaryButton).Disabled(strings.TrimSpace(w.typed[i]) == "").Clicked() {
			handIn()
		}
	})
	typed, answered := w.progress.Gaps[i]
	if !answered {
		return
	}
	ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		if gap.Accepts(typed) {
			icon(c, "check", 14)
			note(c, "正确")
		} else {
			icon(c, "close", 14)
			note(c, "不对，正确答案是 "+gap.Answer)
		}
	})
}
