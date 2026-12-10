package desktop

import (
	"fmt"
	"strings"
	"time"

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
				if w.sheet.Speak != nil {
					section(func() { a.worksheetSpeak(c) })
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
			picked, answered := w.progress.Quiz[q]
			if !answered {
				return
			}
			verdictLine(c, fmt.Sprintf("worksheet-quiz-verdict-%d", q), picked == choice.Answer,
				"答对了", "选错了，正确选项是 "+optionLetter(choice.Answer))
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
			switch {
			case answered && picked == match.Answers[q]:
				b.Border(2, good).Background(goodSoft)
			case answered:
				b.Border(2, bad).Background(badSoft)
			case b.Hovered():
				b.Background(well)
			}
			b.Children(func() {
				ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
					ui.Text(c, label).Grow(1).FontSize(fontSmall).LineHeight(lineHeight).TextColor(tone).TextAlign(ui.Start)
					if answered {
						if picked == match.Answers[q] {
							ui.Icon(c, icons["check"]).Size(16, 16).TextColor(good)
						} else {
							ui.Icon(c, icons["close"]).Size(16, 16).TextColor(bad)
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
			if answered {
				verdictLine(c, fmt.Sprintf("worksheet-match-verdict-%d", q), picked == match.Answers[q],
					"配对正确", "配错了，应为 "+match.Replies[match.Answers[q]])
			}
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
	verdictLine(c, fmt.Sprintf("worksheet-gap-verdict-%d", i), gap.Accepts(typed), "正确", "不对，正确答案是 "+gap.Answer)
}

// verdictLine is the verdict of an answered part of the worksheet: an icon, in
// green or red, and a word, so that it reads without the colour.
func verdictLine(c *ui.Context, key string, right bool, yes, no string) {
	name, tone, text := "check-circle", good, yes
	if !right {
		name, tone, text = "close", bad, no
	}
	ui.Row(c.Key(key)).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icons[name]).Size(16, 16).TextColor(tone)
		ui.Text(c, text).FontSize(fontSmall).TextColor(tone).Bold()
	})
}

// worksheetSpeak is the task of answering questions in one's own words: the
// reply is typed or spoken, and the model assesses it when one is set up.
func (a *app) worksheetSpeak(c *ui.Context) {
	w, speak := &a.worksheet, a.worksheet.sheet.Speak
	answered := 0
	for _, text := range w.say {
		if strings.TrimSpace(text) != "" {
			answered++
		}
	}
	worksheetHeading(c, "口头回答", answered, len(speak.Questions), "打字或说话都行")
	if speak.ExampleQuestion != "" {
		note(c, "例：  "+speak.ExampleQuestion+"  "+speak.ExampleAnswer).FillWidth()
	}
	if len(speak.Vocabulary) > 0 {
		a.worksheetSuggestedWords(c, speak.Vocabulary)
	}
	for i, question := range speak.Questions {
		a.worksheetReply(c, i, question)
	}
	if !a.assessAvailable() {
		ui.Row(c.Key("worksheet-say-no-model")).FillWidth().Gap(space3).AlignItems(ui.Center).Wrap().Children(func() {
			if button(c, "worksheet-say-add-model", "去添加模型", "spark", secondaryButton).Clicked() {
				a.openSettings(settingsAI)
			}
		})
	}
}

// worksheetSuggestedWords are the words the worksheet suggests using, each a
// button that puts it in the word book.
func (a *app) worksheetSuggestedWords(c *ui.Context, words []string) {
	ui.Row(c.Key("worksheet-say-words")).FillWidth().Wrap().Gap(space2).AlignItems(ui.Center).Children(func() {
		caption(c, "常用词")
		for i, word := range words {
			key := fmt.Sprintf("worksheet-say-word-%d", i)
			if a.words().HasWord(strings.ToLower(word)) {
				button(c, key, word, "check", secondaryButton).Height(28).Label("生词本里已有 " + word).Disabled(true)
			} else if button(c, key, word, "plus", secondaryButton).Height(28).Label("加入生词本 " + word).Clicked() {
				a.saveSuggestedWord(word)
			}
		}
	})
}

// worksheetReply is a question with its field, the buttons that speak into it
// and ask the model about it, and the assessment.
func (a *app) worksheetReply(c *ui.Context, i int, question string) {
	w := &a.worksheet
	ui.Column(c.Key(fmt.Sprintf("worksheet-say-%d", i))).FillWidth().Gap(space2).Children(func() {
		ui.Text(c, optionLetter(i)+"  "+question).FillWidth().FontSize(fontSmall).LineHeight(lineHeight)
		ui.TextArea(c.Key(fmt.Sprintf("worksheet-say-input-%d", i)), &w.say[i]).FillWidth().MinHeight(72).
			Placeholder("在这里打字，或点「录音」说出来").Label(fmt.Sprintf("问题 %s 的回答", optionLetter(i))).FontSize(fontSmall).
			OnChange(func() { a.keepAnswer(i) })
		ui.Row(c).FillWidth().Wrap().Gap(space2).AlignItems(ui.Center).Children(func() {
			if shadowSupported {
				a.worksheetRecordButton(c, i)
			}
			a.worksheetAssessButton(c, i)
		})
		a.worksheetFeedback(c, i)
	})
}

// worksheetRecordButton starts and ends the speaking of a reply. While one
// question is spoken to, the others cannot be.
func (a *app) worksheetRecordButton(c *ui.Context, i int) {
	key := fmt.Sprintf("worksheet-say-record-%d", i)
	switch a.speakingVoice(i) {
	case voiceStarting:
		button(c, key, "正在打开麦克风", "mic", secondaryButton).Disabled(true)
	case voiceRecording:
		elapsed := time.Since(a.worksheet.voice.started).Truncate(time.Second)
		label := fmt.Sprintf("停止  %d:%02d", int(elapsed.Minutes()), int(elapsed.Seconds())%60)
		if button(c, key, label, "stop", secondaryButton).Label("停止录音").Clicked() {
			a.finishVoiceAnswer()
		}
	case voiceRecognizing:
		button(c, key, "正在识别…", "mic", secondaryButton).Disabled(true)
	default:
		if button(c, key, "录音", "mic", secondaryButton).Label(fmt.Sprintf("为问题 %s 录音回答", optionLetter(i))).Disabled(a.voiceBusy()).Clicked() {
			a.startVoiceAnswer(i)
		}
	}
}

// worksheetAssessButton asks the model to assess a reply.
func (a *app) worksheetAssessButton(c *ui.Context, i int) {
	w := &a.worksheet
	label := "AI 点评"
	if _, done := a.feedbackOf(i); done {
		label = "重新点评"
	}
	empty := strings.TrimSpace(w.say[i]) == ""
	if button(c, fmt.Sprintf("worksheet-say-assess-%d", i), label, "spark", secondaryButton).
		Label(fmt.Sprintf("点评问题 %s 的回答", optionLetter(i))).Disabled(empty || w.assessing[i] || !a.assessAvailable() || a.speakingVoice(i) != voiceIdle).Clicked() {
		a.assessAnswer(i)
	}
}

// worksheetFeedback is what the model made of a reply: the score, a comment,
// the corrections and an example of a good answer.
func (a *app) worksheetFeedback(c *ui.Context, i int) {
	w := &a.worksheet
	if w.assessing[i] {
		ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c)
			note(c, "正在点评…")
		})
		return
	}
	if msg := w.assessErr[i]; msg != "" {
		note(c, msg).FillWidth()
		return
	}
	f, ok := a.feedbackOf(i)
	if !ok {
		return
	}
	ui.Column(c.Key(fmt.Sprintf("worksheet-say-feedback-%d", i))).FillWidth().Gap(space2).Padding(space3).Background(well).Radius(radiusControl).Children(func() {
		ui.Text(c, fmt.Sprintf("评分 %d / 5", f.Score)).FontSize(fontBody).Bold()
		ui.Text(c, f.Comment).FillWidth().FontSize(fontSmall).LineHeight(lineHeight)
		for _, fix := range f.Fixes {
			ui.Column(c).FillWidth().Gap(space1).Children(func() {
				ui.Text(c, fix.Original+"  →  "+fix.Better).FillWidth().FontSize(fontSmall).LineHeight(lineHeight).Bold()
				if fix.Reason != "" {
					note(c, fix.Reason).FillWidth()
				}
			})
		}
		if f.Model != "" {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Gap(space1).Children(func() {
					caption(c, "参考说法")
					ui.Text(c, f.Model).FillWidth().FontSize(fontSmall).LineHeight(lineHeight)
				})
				if a.canSpeak() {
					id := fmt.Sprintf("worksheet-say-model-%d", i)
					loading, playing := a.wordAudioState(id, false)
					audioIconButton(c, id, "播放参考说法", heightControl, loading, playing, func() {
						a.speakWordOver(id, f.Model)
					}).Border(1, line)
				}
			})
		}
	})
}
