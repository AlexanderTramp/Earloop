package desktop

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

const (
	fullDictation = iota
	fillByTyping
	fillByChoice
)

const (
	blindOff = iota
	blindHints
	blindHidden
)

// practiceSwap fades and lifts practice content as the chosen mode changes.
var practiceSwap = ui.ElementTransition{
	Duration: 160 * time.Millisecond,
	Enter:    &ui.Motion{Y: 6},
}

// practiceColors eases a segmented thumb's fill between choices.
var practiceColors = ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond}

type listeningPractice struct {
	AnswerMode  int
	FillReveal  bool
	Blind       int
	BlindReveal bool
	BlindLoop   bool
}

func (p *listeningPractice) hideRevealedAnswers() {
	p.BlindReveal = false
	p.FillReveal = false
}

func (a *app) practiceSentence(c *ui.Context) {
	a.englishLine(c, "practice", a.segment(), func(line ui.Element) {
		line.FillWidth().FontSize(fontHeading).LineHeight(1.6).Bold().TextAlign(ui.Center)
	})
}

func (a *app) fillActive() bool {
	return a.listening.AnswerMode != fullDictation && len(study.FillBlanks(a.segment().Text)) > 0
}

func (a *app) blindListeningActive() bool {
	item := a.item()
	return a.listening.Blind != blindOff && (a.page == pageStudy || a.practiceActive()) && item != nil && item.Session.Mode == study.Watch && isEnglish(item.Episode) && len(item.Episode.Segments) > 0
}

func (a *app) concealsPracticeAnswer() bool {
	return a.blindListeningActive() || a.item().Session.Mode == study.Dictation && a.fillActive()
}

func (a *app) listeningPrompt(c *ui.Context, showCaptions func()) {
	content := ui.Box(c.Key(fmt.Sprintf("listening-view-%d-%t", a.listening.Blind, a.listening.BlindReveal))).FillWidth().Gap(space3).Transition(practiceSwap)
	content.Children(func() {
		if !a.blindListeningActive() {
			showCaptions()
		} else if a.listening.BlindReveal {
			a.practiceSentence(c)
		} else if a.listening.Blind == blindHints {
			ui.Text(c, study.ListeningHints(a.segment().Text)).FillWidth().FontSize(fontHeading).TextAlign(ui.Center)
		} else {
			ui.Text(c, "字幕已隐藏").FillWidth().FontSize(fontTitle).TextAlign(ui.Center)
		}
	})
}

// blindActions are the per-sentence loop and reveal controls of blind
// listening; both pages place them in their control row, not beside the
// listening-mode selector.
func (a *app) blindLoopToggle(c *ui.Context) {
	ui.Toggle(c.Key("blind-loop"), &a.listening.BlindLoop, "循环本句").Label("循环本句").Height(heightLarge).Padding(0, space2).FontSize(fontTitle).Border(1, line).Radius(radiusControl)
}

func (a *app) blindRevealButton(c *ui.Context) {
	label := "查看原句"
	if a.listening.BlindReveal {
		label = "重新隐藏原句"
	}
	button(c, "blind-reveal", label, "eye", secondaryButton).Height(heightLarge).Padding(0, space2).FontSize(fontTitle).OnClick(func() {
		a.toggleBlindReveal()
	})
}

func (a *app) dictationPrompt(c *ui.Context) {
	if a.listening.AnswerMode != fullDictation && !a.fillActive() {
		note(c, "本句没有可填的词，可以听原声或练下一句。").FillWidth().TextAlign(ui.Center)
	}
	content := ui.Box(c.Key(fmt.Sprintf("dictation-view-%d", a.listening.AnswerMode))).FillWidth().Gap(space3).Transition(practiceSwap)
	content.Children(func() {
		if a.fillActive() {
			a.fillPrompt(c)
			return
		}
		note(c, "听原声，写下你听到的句子。").FillWidth().FontSize(fontTitle).TextAlign(ui.Center)
		a.dictationBoxes(c)
	})
}

func (a *app) dictationFeedback(c *ui.Context) {
	if a.fillActive() {
		return
	}
	if a.grade == nil && !a.revealed {
		return
	}
	feedback := ui.Column(c.Key("dictation-feedback")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		if a.grade != nil {
			ui.Text(c, fmt.Sprintf("文本匹配率 %d%%", a.grade.Accuracy)).FillWidth().FontSize(fontTitle).Bold().TextAlign(ui.Center)
			if diff := gradeDiff(*a.grade); diff != "" {
				note(c, diff).FillWidth().FontSize(fontTitle).TextAlign(ui.Center)
			}
		}
		if a.revealed {
			a.practiceSentence(c)
		}
	})
	if a.revealFeedback {
		if a.page == pageStudy {
			feedback.ScrollIntoView()
		}
		a.revealFeedback = false
	}
}

func (a *app) dictationPrimary(c *ui.Context) {
	if a.fillActive() {
		a.fillAction(c)
	} else if a.dictationHasNextAction() {
		button(c, "dictation-next", "通过了，听下一句", "next", primaryButton).MinWidth(96).FontSize(fontTitle).OnClick(func() { a.advanceSentence(true) })
	} else {
		button(c, "dictation-check", "检查答案", "check", primaryButton).MinWidth(96).FontSize(fontTitle).Disabled(strings.TrimSpace(a.answer) == "").OnClick(a.gradeAnswer)
	}
}

func (a *app) retryDictation() {
	a.answer, a.grade, a.revealed = "", nil, false
	a.saveDraft()
	a.seek(a.index(), true)
}

// dictationSecondary draws the secondary actions of a dictation. With icons
// set they are icon-only boxes, for the focus toolbar, where text buttons
// would crowd the right-hand group; the labels stay as tooltips and names.
func (a *app) dictationSecondary(c *ui.Context, icons bool) {
	if a.item().Session.Mode != study.Dictation {
		return
	}
	secondary := func(key, label, glyph string, run func()) {
		if icons {
			boxedIconAction(c, key, label, glyph).Size(heightLarge, heightLarge).OnClick(run)
			return
		}
		button(c, key, label, glyph, secondaryButton).Height(heightLarge).Padding(0, space2).FontSize(fontTitle).OnClick(run)
	}
	if a.fillActive() {
		attempt := a.fillAttempt(a.segment())
		label := "查看原句"
		if a.listening.FillReveal {
			label = "隐藏原句"
		}
		secondary("fill-reveal", label, "eye", func() { a.listening.FillReveal = !a.listening.FillReveal })
		if attempt.Submitted {
			secondary("fill-retry", "重做本句", "replay", func() {
				attempt.Answers, attempt.Submitted, a.listening.FillReveal = [2]string{}, false, false
				a.persistPractice()
			})
		}
		return
	}
	secondary("dictation-reveal", "查看原句", "eye", func() {
		a.revealStudyAnswer()
		a.revealFeedback = true
	})
	secondary("dictation-retry", "重新听写", "replay", a.retryDictation)
}

func (a *app) dictationHasNextAction() bool {
	if a.item().Session.Mode != study.Dictation {
		return false
	}
	if a.fillActive() {
		return a.fillAttempt(a.segment()).Submitted
	}
	return a.dictationPassed() && a.canAdvanceSentence()
}

// practiceMethod is the way of practising the open mode that the learner
// chooses among: how to listen in watch mode, how to dictate in dictation mode.
type practiceMethod struct {
	name     string
	options  []string
	selected *int
	changed  func()
}

// practiceMethod returns the choice the current mode offers, if it offers one.
func (a *app) practiceMethod() (practiceMethod, bool) {
	item := a.item()
	if item == nil {
		return practiceMethod{}, false
	}
	switch item.Session.Mode {
	case study.Watch:
		if !isEnglish(item.Episode) || a.segment().ID == "" {
			return practiceMethod{}, false
		}
		return practiceMethod{"聆听方式", []string{"带字幕听", "关键词盲听", "完全盲听"}, &a.listening.Blind, func() {
			a.listening.BlindReveal = false
			if a.listening.Blind != blindOff {
				a.clearRange()
			}
		}}, true
	case study.Dictation:
		return practiceMethod{"听写方式", []string{"整句听写", "听音填空", "听音选词"}, &a.listening.AnswerMode, func() {
			a.listening.FillReveal = false
		}}, true
	}
	return practiceMethod{}, false
}

// practiceMethodMenu is the one button that shows the chosen method and lists
// the others, in the control row of both practice pages. style and height are
// those of the other buttons of the row.
func (a *app) practiceMethodMenu(c *ui.Context, style buttonStyle, height float32) {
	method, ok := a.practiceMethod()
	if !ok {
		return
	}
	current := method.options[*method.selected]
	label := method.name + "：" + current
	b := button(c, "practice-method", current, "", style).Height(height).Label(label).Tooltip(label)
	if style == groupedButton {
		b.Padding(0, space2)
	} else {
		b.FontSize(fontTitle)
	}
	b.PopoverMenuButton(func(m *ui.Menu) {
		for i, option := range method.options {
			if m.Item(option).Radio(*method.selected == i).Chosen() {
				*method.selected = i
				method.changed()
			}
		}
	})
}

// segmentedChoice is the app's boxed segmented control: a hairline-outlined
// thumb on a well, whose fill eases between the choices.
func segmentedChoice(c *ui.Context, label string, selected *int, options []string, width, textSize float32) ui.Element {
	parts := ui.SegmentedBase(c, selected, len(options))
	parts.Track.Label(label).Padding(space1).Gap(space1).Radius(radiusControl + space1).Background(well).Children(func() {
		for i, option := range options {
			segment := parts.Segment(i).Label(option).Height(heightControl-space1).Radius(radiusControl).Border(1, ui.Color{}).TextColor(muted).Transition(practiceColors)
			if i == *selected {
				segment.Background(canvas).Border(1, line).TextColor(ink)
			} else if segment.Hovered() {
				segment.TextColor(ink)
			}
			segment.Children(func() { ui.Text(c, option).FontSize(textSize).Bold().SingleLine() })
		}
	})
	return parts.Track.FillEqually().Width(width).MaxWidthPercent(100)
}

func (a *app) fillAttempt(seg study.Segment) *study.FillAttempt {
	session := &a.item().Session
	attempts := &session.FillAttempts
	if a.listening.AnswerMode == fillByChoice {
		attempts = &session.WordAttempts
	}
	if attempt := (*attempts)[seg.ID]; attempt != nil && attempt.Prompt == seg.Text {
		return attempt
	}
	if *attempts == nil {
		*attempts = make(map[string]*study.FillAttempt)
	}
	attempt := &study.FillAttempt{Prompt: seg.Text}
	(*attempts)[seg.ID] = attempt
	return attempt
}

func (a *app) fillPrompt(c *ui.Context) {
	seg := a.segment()
	blanks := study.FillBlanks(seg.Text)
	attempt := a.fillAttempt(seg)
	choice := a.listening.AnswerMode == fillByChoice
	instruction := "听原声，填入缺少的词。"
	if choice {
		instruction = "听原声，从词库选词填空。"
	}
	note(c, instruction).FillWidth().FontSize(fontTitle).TextAlign(ui.Center)
	ui.Row(c.Key(fmt.Sprintf("fill-line-%d-%s", a.listening.AnswerMode, seg.ID))).FillWidth().Wrap().Justify(ui.Center).Gap(space1).AlignItems(ui.Center).Children(func() {
		end := 0
		for i, blank := range blanks {
			fillContext(c, seg.Text[end:blank[0]])
			label := fmt.Sprintf("第 %d 空", i+1)
			if attempt.Submitted {
				word := seg.Text[blank[0]:blank[1]]
				if study.FillMatches(word, attempt.Answers[i]) {
					ui.Text(c, "✓ "+word).FontSize(fontHeading).Bold()
				} else {
					ui.Text(c, fmt.Sprintf("✕ %s（你填了 %s）", word, attempt.Answers[i])).FontSize(fontHeading).MaxWidth(focusPromptMaxWidth)
				}
			} else if choice {
				value := attempt.Answers[i]
				if value == "" {
					value = "____"
				}
				button(c, fmt.Sprintf("word-slot-%d", i), value, "", secondaryButton).Height(heightLarge).FontSize(fontHeading).Label(label).Disabled(attempt.Answers[i] == "").OnClick(func() { attempt.Answers[i] = "" })
			} else {
				input := ui.TextInput(c.Key(fmt.Sprintf("fill-slot-%d", i)), &attempt.Answers[i]).Label(label).Width(132).Height(heightLarge).FontSize(fontHeading).MaxLength(80)
				if i == 0 {
					input.AutoFocus()
				}
				input.OnSubmit(func() { a.submitFill(attempt, len(blanks)) })
			}
			end = blank[1]
		}
		fillContext(c, seg.Text[end:])
	})
	if choice && !attempt.Submitted {
		a.wordBank(c, seg.Text, blanks, attempt)
	}
	if a.listening.FillReveal {
		a.practiceSentence(c)
	}
}

func fillContext(c *ui.Context, text string) {
	for _, word := range strings.Fields(text) {
		ui.Text(c, word).FontSize(fontHeading)
	}
}

func (a *app) wordBank(c *ui.Context, text string, blanks [][2]int, attempt *study.FillAttempt) {
	bank := study.FillChoices(text, blanks)
	remaining := make(map[string]int, len(bank))
	for _, word := range bank {
		remaining[word]++
	}
	for _, answer := range attempt.Answers[:len(blanks)] {
		if answer != "" {
			remaining[answer]--
		}
	}
	next := slices.Index(attempt.Answers[:len(blanks)], "")
	ui.Row(c.Key("word-bank")).FillWidth().Wrap().Justify(ui.Center).Gap(space2).Children(func() {
		for _, word := range slices.Sorted(maps.Keys(remaining)) {
			button(c, "word-choice-"+word, word, "", secondaryButton).Height(heightLarge).FontSize(fontHeading).Disabled(remaining[word] < 1 || next < 0).OnClick(func() {
				attempt.Answers[next] = word
			})
		}
	})
}

func fillReady(attempt *study.FillAttempt, count int) bool {
	for _, answer := range attempt.Answers[:count] {
		if strings.TrimSpace(answer) == "" {
			return false
		}
	}
	return true
}

func (a *app) submitFill(attempt *study.FillAttempt, count int) {
	if fillReady(attempt, count) {
		attempt.Submitted = true
		a.persistPractice()
		a.noteOutcome(a.segment().ID, study.OutcomeOfAccuracy(fillAccuracy(attempt.Prompt, attempt)))
	}
}

func (a *app) fillAction(c *ui.Context) {
	seg := a.segment()
	attempt := a.fillAttempt(seg)
	if attempt.Submitted {
		button(c, "fill-next", "听下一句", "next", primaryButton).FontSize(fontTitle).Disabled(!a.canAdvanceSentence()).OnClick(func() { a.advanceSentence(true) })
		return
	}
	count := len(study.FillBlanks(seg.Text))
	button(c, "fill-submit", "检查答案", "check", primaryButton).FontSize(fontTitle).Disabled(!fillReady(attempt, count)).OnClick(func() { a.submitFill(attempt, count) })
}

func (a *app) dictationPlayback(c *ui.Context) {
	label, name := "播放原句", "play"
	if a.player != nil && a.player.Playing() {
		label, name = "暂停", "pause"
	}
	button(c, "focus-dictation-play", label, name, secondaryButton).MinWidth(112).Height(heightLarge).FontSize(fontTitle).Justify(ui.Center).Disabled(!a.focusReady()).OnClick(a.togglePlay)
}
