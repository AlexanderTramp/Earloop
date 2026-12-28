package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"earloop/internal/assistant"
	"earloop/internal/providers"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

const maxSummaryPracticeHints = 5

type summaryPracticeState struct {
	answers   []string
	voice     voiceAnswer
	assessing map[int]bool
	assessErr map[int]string
	feedback  map[int]string
}

func (a *app) summaryGistOutlineCard(c *ui.Context, o *overviewState, ep study.Episode) {
	if o.data == nil {
		return
	}
	hasGist := o.data.Gist != nil && strings.TrimSpace(o.data.Gist.En) != ""
	hasOutline := len(o.data.Outline) > 0
	if !hasGist && !hasOutline {
		return
	}
	card := softCard(ui.Column(c.Key("summary-gist-outline")).FillWidth().Padding(18, 22).Radius(24).Gap(14))
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			title := "主旨"
			if hasOutline {
				title = "主旨与脉络"
			}
			ui.Text(c, title).FontSize(15).Bold().SingleLine().Grow(1)
			if hasOutline {
				label := fmt.Sprintf("展开脉络 · %d", len(o.data.Outline))
				if o.outlineOpen {
					label = "收起脉络"
				}
				b := ui.ButtonBase(c.Key("summary-outline-toggle")).Label(label).Height(28).Padding(0, 11).Gap(5).Radius(999).Shrink(0)
				bg, fg := well, muted
				if vibrantOn && !appDark {
					bg, fg = ui.Hex("#F4F1FC"), vibrantViolet
				} else if appDark {
					bg, fg = withAlpha(vibrantViolet, .20), ui.Hex("#C4B5FD")
				}
				b.Background(bg).TextColor(fg)
				if b.Hovered() {
					b.Background(pressed)
				}
				if b.Children(func() {
					ui.Text(c, label).FontSize(12).Bold().SingleLine()
					chev := ui.Icon(c, icons["chevron-down"]).Size(12, 12)
					if o.outlineOpen {
						chev.Rotate(180)
					}
				}).Clicked() {
					o.outlineOpen = !o.outlineOpen
				}
			}
		})
		if hasGist {
			ui.Column(c.Key("summary-gist")).FillWidth().Gap(5).Children(func() {
				ui.Text(c, o.data.Gist.En).FillWidth().FontSize(15).Bold().LineHeight(lineHeight)
				if o.data.Gist.Zh != "" {
					caption(c, o.data.Gist.Zh).FillWidth().FontSize(13).LineHeight(lineHeight)
				}
			})
		}
		if hasOutline && o.outlineOpen {
			if hasGist {
				divider(c)
			}
			ui.Column(c.Key("summary-outline")).FillWidth().Gap(10).Transition(practiceSwap).Children(func() {
				for i, item := range o.data.Outline {
					a.summaryOutlineRow(c, i, item, ep)
				}
			})
		}
	})
}

func (a *app) summaryOutlineRow(c *ui.Context, i int, item assistant.OverviewOutlineItem, ep study.Episode) {
	idx := -1
	if item.Line > 0 && item.Line <= len(ep.Segments) {
		idx = item.Line - 1
	}
	ui.Row(c.Key(fmt.Sprintf("summary-outline-%d", i))).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
		if idx >= 0 {
			ts := clock(ep.Segments[idx].Start)
			b := ui.ButtonBase(c.Key(fmt.Sprintf("summary-outline-jump-%d", i))).Label("跳转到 "+ts).Height(24).Padding(0, 9).Radius(999).Shrink(0)
			bg, fg := well, muted
			if vibrantOn && !appDark {
				bg, fg = ui.Hex("#F4F1FC"), vibrantViolet
			} else if appDark {
				bg, fg = withAlpha(vibrantViolet, .20), ui.Hex("#C4B5FD")
			}
			b.Background(bg).TextColor(fg)
			if b.Hovered() {
				b.Background(pressed)
			}
			if b.Children(func() {
				ui.Text(c, ts).Font("monospace").FontSize(11).Bold().SingleLine()
			}).Clicked() {
				a.summaryJumpToLine(idx)
			}
		} else {
			ui.Row(c).Height(24).MinWidth(24).Radius(999).Background(well).Justify(ui.Center).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Text(c, fmt.Sprint(i+1)).Font("monospace").FontSize(11).Bold().TextColor(muted).SingleLine()
			})
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, item.Topic).FillWidth().FontSize(14).Bold().LineHeight(lineHeight)
			if item.Point != "" {
				caption(c, item.Point).FillWidth().FontSize(12).LineHeight(lineHeight)
			}
		})
	})
}

func (a *app) summaryPracticeHints(o *overviewState) []string {
	if o.data == nil {
		return nil
	}
	missed := a.overviewMissedWords()
	seen := map[string]bool{}
	var hints []string
	add := func(text string) {
		text = strings.TrimSpace(text)
		key := strings.ToLower(text)
		if text == "" || seen[key] || len(hints) >= maxSummaryPracticeHints {
			return
		}
		seen[key] = true
		hints = append(hints, text)
	}
	// Missed words first, then learner picks, then key collocations/words.
	for _, kind := range overviewKinds {
		for _, card := range a.overviewCards(o, kind.key, missed) {
			if card.missed && kind.key != "long_sentences" && kind.key != "listening" {
				add(card.text)
			}
		}
	}
	for _, pick := range o.picks {
		if pick.Kind != "long_sentences" && pick.Kind != "listening" {
			add(pick.Text)
		}
	}
	for _, item := range o.data.Collocations {
		add(item.Text)
	}
	for _, item := range o.data.Informal {
		add(item.Text)
	}
	for _, item := range o.data.KeyWords {
		add(item.Text)
	}
	return hints
}

func summaryHintUsed(answer, hint string) bool {
	a := strings.ToLower(answer)
	h := strings.ToLower(strings.TrimSpace(hint))
	if h == "" || a == "" {
		return false
	}
	return strings.Contains(a, h)
}

func (a *app) ensureSummaryAnswers(o *overviewState) {
	if o.data == nil {
		return
	}
	n := len(o.data.Questions)
	if len(o.practice.answers) != n {
		next := make([]string, n)
		copy(next, o.practice.answers)
		o.practice.answers = next
	}
}

func (a *app) cancelSummaryVoice() {
	v := &a.overview.practice.voice
	if v.rec != nil {
		v.rec.Abort()
	}
	if v.cancel != nil {
		v.cancel()
	}
	if v.file != "" {
		os.Remove(v.file)
	}
	*v = voiceAnswer{}
}

func (a *app) summarySpeakingVoice(q int) voiceStage {
	if v := a.overview.practice.voice; v.stage != voiceIdle && v.question == q {
		return v.stage
	}
	return voiceIdle
}

func (a *app) summaryVoiceBusy() bool { return a.overview.practice.voice.stage != voiceIdle }

func (a *app) startSummaryVoice(q int) {
	o := &a.overview
	if a.summaryVoiceBusy() || o.data == nil || q >= len(o.data.Questions) {
		return
	}
	if a.player != nil {
		a.player.Pause()
	}
	a.stopAfterCaption = false
	a.stopWordAudio()
	ctx, cancel := context.WithCancel(context.Background())
	key := o.key
	o.practice.voice = voiceAnswer{stage: voiceStarting, question: q, episode: key, cancel: cancel}
	open := a.openRecorder
	if open == nil {
		open = startRecording
	}
	var rec recorder
	var path string
	var err error
	var release func() bool
	a.background(func() {
		file, openErr := os.CreateTemp("", "earloop-summary-*.wav")
		if openErr != nil {
			err = openErr
			return
		}
		path = file.Name()
		if err = file.Close(); err == nil {
			rec, err = open(ctx, path)
		}
		if err != nil {
			os.Remove(path)
			return
		}
		release = context.AfterFunc(ctx, func() {
			rec.Abort()
			os.Remove(path)
		})
	}, func() {
		if ctx.Err() != nil {
			return
		}
		if release != nil {
			release()
		}
		cancel()
		v := &a.overview.practice.voice
		if a.overview.key != key || err != nil {
			*v = voiceAnswer{}
			if err != nil {
				a.voiceFailed(fmt.Errorf("无法录音：%w", err))
			}
			return
		}
		v.cancel = nil
		v.rec, v.file, v.started, v.stage = rec, path, time.Now(), voiceRecording
	})
}

func (a *app) finishSummaryVoice() {
	v := &a.overview.practice.voice
	if v.stage != voiceRecording {
		return
	}
	rec, path, q, key := v.rec, v.file, v.question, v.episode
	v.rec, v.stage = nil, voiceRecognizing
	ctx, cancel := context.WithCancel(withPrefs(context.Background(), a.prefs))
	v.cancel = cancel
	recognize := a.recordingRecognition
	if recognize == nil {
		recognize = a.recognizeRecording
	}
	var heard string
	var err error
	a.background(func() {
		defer cancel()
		defer os.Remove(path)
		if err = rec.Stop(); err != nil {
			return
		}
		words, e := recognize(ctx, path)
		heard, err = heardText(words), e
	}, func() {
		o := &a.overview
		if o.key != key || o.practice.voice.file != path || o.practice.voice.stage != voiceRecognizing {
			return
		}
		o.practice.voice = voiceAnswer{}
		switch {
		case errors.Is(err, context.Canceled):
		case err != nil:
			a.voiceFailed(err)
		case strings.TrimSpace(heard) == "":
			a.reportError("没有识别到语音，请靠近麦克风再说一次。")
		default:
			a.ensureSummaryAnswers(o)
			if q < len(o.practice.answers) {
				text := strings.TrimSpace(o.practice.answers[q])
				if text != "" {
					text += " "
				}
				o.practice.answers[q] = text + strings.TrimSpace(heard)
				delete(o.practice.feedback, q)
			}
		}
	})
}

func (a *app) assessSummaryAnswer(q int, hints []string) {
	o := &a.overview
	if o.data == nil || q >= len(o.data.Questions) || o.practice.assessing[q] {
		return
	}
	a.ensureSummaryAnswers(o)
	answer := strings.TrimSpace(o.practice.answers[q])
	provider, model, err := a.prov.settings.Resolve(providers.TaskFeedback)
	if answer == "" || err != nil {
		return
	}
	if o.practice.assessing == nil {
		o.practice.assessing = map[int]bool{}
	}
	if o.practice.assessErr == nil {
		o.practice.assessErr = map[int]string{}
	}
	if o.practice.feedback == nil {
		o.practice.feedback = map[int]string{}
	}
	o.practice.assessing[q] = true
	delete(o.practice.assessErr, q)
	key := o.key
	request := assistant.Request{
		Kind:     "answer_feedback",
		Question: o.data.Questions[q].Prompt,
		Answer:   answer,
		Hints:    hints,
	}
	var result assistant.Result
	a.background(func() {
		result, err = a.generateTextWithDiag(diagAISourceFeedback, provider, model, request, assistant.TidyFeedback)
	}, func() {
		o := &a.overview
		if o.key != key {
			return
		}
		delete(o.practice.assessing, q)
		if q >= len(o.practice.answers) || strings.TrimSpace(o.practice.answers[q]) != answer {
			return
		}
		switch {
		case err != nil:
			o.practice.assessErr[q] = "点评失败：" + err.Error()
		case result.Text == "":
			o.practice.assessErr[q] = "模型的回复格式不对，请再试一次。"
		default:
			o.practice.feedback[q] = result.Text
		}
		if u := result.Usage; u.Prompt+u.Completion > 0 {
			a.recordUsage(provider, model, providers.TaskFeedback, u.Prompt, u.Completion)
		}
	})
}

func (a *app) summaryFeedbackOf(o *overviewState, q int) (assistant.Feedback, bool) {
	text := o.practice.feedback[q]
	if text == "" {
		return assistant.Feedback{}, false
	}
	f, err := assistant.ParseFeedback(text)
	return f, err == nil
}

func (a *app) summaryPracticePane(c *ui.Context, o *overviewState) {
	if o.data == nil || len(o.data.Questions) == 0 {
		return
	}
	a.ensureSummaryAnswers(o)
	hints := a.summaryPracticeHints(o)

	ui.Scroll(c.Key("summary-practice-scroll")).FillWidth().Grow(1).Children(func() {
		ui.Column(c.Key("summary-practice-body")).FillWidth().Padding(space2, vibrantPageInset(c), space5, vibrantPageInset(c)).Gap(space4).Children(func() {
			if len(hints) > 0 {
				var combined strings.Builder
				for _, ans := range o.practice.answers {
					combined.WriteString(ans)
					combined.WriteByte(' ')
				}
				allText := combined.String()
				softCard(ui.Row(c.Key("summary-practice-hints")).FillWidth().Padding(14, 20).Radius(20).Gap(10).AlignItems(ui.Center).Wrap()).Children(func() {
					ui.Text(c, "试着用上").FontSize(13).Bold().TextColor(muted).SingleLine()
					for i, h := range hints {
						used := summaryHintUsed(allText, h)
						bg, fg := well, ink
						if used {
							bg, fg = goodSoft, good
						} else if vibrantOn && !appDark {
							bg, fg = ui.Hex("#F4F1FC"), vibrantViolet
						} else if appDark {
							bg, fg = withAlpha(vibrantViolet, .20), ui.Hex("#C4B5FD")
						}
						ui.Row(c.Key(fmt.Sprintf("summary-hint-%d", i))).Height(28).Padding(0, 11).Gap(5).Radius(999).Background(bg).TextColor(fg).AlignItems(ui.Center).Shrink(0).Children(func() {
							if used {
								icon(c, "check", 12)
							}
							ui.Text(c, h).FontSize(12).Bold().SingleLine()
						})
					}
				})
			}

			for i, q := range o.data.Questions {
				a.summaryQuestionCard(c, o, i, q, hints)
			}

			if !a.assessAvailable() {
				softCard(ui.Row(c.Key("summary-practice-no-model")).FillWidth().Padding(14, 20).Radius(20).Gap(space3).AlignItems(ui.Center)).Children(func() {
					caption(c, "配置 AI 模型后可获得口语与表达点评").Grow(1)
					if button(c, "summary-practice-add-model", "去添加模型", "spark", secondaryButton).Clicked() {
						a.openSettings(settingsAI)
					}
				})
			}
		})
	})
}

func (a *app) summaryQuestionCard(c *ui.Context, o *overviewState, i int, q assistant.OverviewQuestion, hints []string) {
	label, badgeBg, badgeFg := "思考", ui.Hex("#EFF6FF"), ui.Hex("#0284C7")
	if q.Kind == "retell" {
		label, badgeBg, badgeFg = "复述", ui.Hex("#FFF1F2"), ui.Hex("#E11D48")
	}
	softCard(ui.Column(c.Key(fmt.Sprintf("summary-q-%d", i))).FillWidth().Padding(18, 22).Radius(24).Gap(12)).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			summaryTintBadge(c, label, badgeBg, badgeFg)
			ui.Text(c, q.Prompt).Grow(1).FontSize(15).Bold().LineHeight(lineHeight)
		})
		if q.Zh != "" {
			caption(c, q.Zh).FillWidth().FontSize(13).LineHeight(lineHeight)
		}
		ui.TextArea(c.Key(fmt.Sprintf("summary-q-input-%d", i)), &o.practice.answers[i]).FillWidth().MinHeight(84).
			Placeholder("用英文打字，或点「录音」说出来").Label(fmt.Sprintf("问题 %d 的回答", i+1)).FontSize(fontSmall).
			OnChange(func() { delete(o.practice.feedback, i) })
		ui.Row(c).FillWidth().Wrap().Gap(space2).AlignItems(ui.Center).Children(func() {
			if shadowSupported {
				a.summaryRecordButton(c, i)
			}
			assessLabel := "AI 点评"
			if _, done := a.summaryFeedbackOf(o, i); done {
				assessLabel = "重新点评"
			}
			empty := strings.TrimSpace(o.practice.answers[i]) == ""
			if button(c, fmt.Sprintf("summary-q-assess-%d", i), assessLabel, "spark", primaryButton).
				Label(fmt.Sprintf("点评问题 %d 的回答", i+1)).Disabled(empty || o.practice.assessing[i] || !a.assessAvailable() || a.summarySpeakingVoice(i) != voiceIdle).Clicked() {
				a.assessSummaryAnswer(i, hints)
			}
		})
		a.summaryQuestionFeedback(c, o, i)
	})
}

func (a *app) summaryRecordButton(c *ui.Context, i int) {
	key := fmt.Sprintf("summary-q-record-%d", i)
	switch a.summarySpeakingVoice(i) {
	case voiceStarting:
		button(c, key, "正在打开麦克风", "mic", secondaryButton).Disabled(true)
	case voiceRecording:
		elapsed := time.Since(a.overview.practice.voice.started).Truncate(time.Second)
		label := fmt.Sprintf("停止  %d:%02d", int(elapsed.Minutes()), int(elapsed.Seconds())%60)
		if button(c, key, label, "stop", secondaryButton).Label("停止录音").Clicked() {
			a.finishSummaryVoice()
		}
	case voiceRecognizing:
		button(c, key, "正在识别…", "mic", secondaryButton).Disabled(true)
	default:
		if button(c, key, "录音", "mic", secondaryButton).Label(fmt.Sprintf("为问题 %d 录音回答", i+1)).Disabled(a.summaryVoiceBusy()).Clicked() {
			a.startSummaryVoice(i)
		}
	}
}

func (a *app) summaryQuestionFeedback(c *ui.Context, o *overviewState, i int) {
	if o.practice.assessing[i] {
		ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c)
			note(c, "正在点评…")
		})
		return
	}
	if msg := o.practice.assessErr[i]; msg != "" {
		note(c, msg).FillWidth()
		return
	}
	f, ok := a.summaryFeedbackOf(o, i)
	if !ok {
		return
	}
	ui.Column(c.Key(fmt.Sprintf("summary-q-feedback-%d", i))).FillWidth().Gap(space2).Padding(space3).Background(well).Radius(radiusControl).Children(func() {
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
					id := fmt.Sprintf("summary-q-model-%d", i)
					loading, playing := a.wordAudioState(id, false)
					audioIconButton(c, id, "播放参考说法", heightControl, loading, playing, func() {
						a.speakWordOver(id, f.Model)
					}).Background(well)
				}
			})
		}
	})
}
