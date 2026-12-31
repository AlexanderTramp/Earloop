package desktop

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	outcomepkg "earloop/internal/outcome"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

const (
	fillByChoice = iota
	fillByTyping
	fullDictation
)

const (
	blindOff = iota
	blindHints
	blindHidden
)

// practiceSwap cross-fades and gently lifts practice content as the mode or
// reveal state changes, using MyGo's Smooth spring so switches feel fluid
// instead of snapping out the old view.
var practiceSwap = ui.ElementTransition{
	Animation: &ui.Smooth,
	Enter:     &ui.Motion{Y: 8, Scale: 0.99},
	Exit:      &ui.Motion{Y: -4},
}

// colorTransition eases a control's colours between states (a segmented
// thumb's fill, a button's hover and press fills, a navigation row's
// selection), so a state change blends instead of snapping.
var colorTransition = ui.ElementTransition{Colors: true, Duration: 160 * time.Millisecond}

type listeningPractice struct {
	ShadowMethod    int
	HideShadowGuide bool
	AnswerMode      int
	FillReveal      bool
	Blind           int
	BlindReveal     bool
	// fillFocused is the blanks the keyboard was last moved to the check
	// button for, so that it moves once.
	fillFocused string
}

func (p *listeningPractice) hideRevealedAnswers() {
	p.BlindReveal = false
	p.FillReveal = false
}

func (a *app) practiceSentence(c *ui.Context) {
	a.englishLine(c, "practice", a.segment(), func(line ui.Element) {
		line.FillWidth().FontSize(fontHeading).LetterSpacing(trackingFor(fontHeading, a.segment().Text)).LineHeight(1.6).FontWeight(500).TextAlign(ui.Center)
	})
}

func (a *app) fillActive() bool {
	return a.listening.AnswerMode != fullDictation && len(study.FillBlanks(a.segment().Text)) > 0
}

func (a *app) blindListeningActive() bool {
	item := a.item()
	return a.listening.Blind != blindOff && a.page == pageStudy && item != nil && item.Session.Mode == study.Watch && isEnglish(item.Episode) && len(item.Episode.Segments) > 0
}

func (a *app) concealsPracticeAnswer() bool {
	item := a.item()
	if item == nil {
		return false
	}
	return a.blindListeningActive() || item.Session.Mode == study.Dictation && a.fillActive()
}

func (a *app) listeningPrompt(c *ui.Context, showCaptions func()) {
	content := ui.Box(c.Key(fmt.Sprintf("listening-view-%d-%t", a.listening.Blind, a.listening.BlindReveal))).FillWidth().Gap(space3).Transition(practiceSwap)
	content.Children(func() {
		if !a.blindListeningActive() {
			showCaptions()
		} else if a.listening.BlindReveal {
			a.practiceSentence(c)
		} else if a.listening.Blind == blindHints {
			hints := study.ListeningHints(a.segment().Text)
			ui.Text(c, hints).FillWidth().FontSize(fontHeading).LetterSpacing(trackingFor(fontHeading, hints)).TextAlign(ui.Center)
		} else {
			ui.Text(c, "字幕已隐藏").FillWidth().FontSize(fontTitle).TextAlign(ui.Center)
		}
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

// dictationFeedback shows the badge, headline and original before the
// action row, with the words that were
// missed marked. The boxes above carry the learner's own words, marked in place.
func (a *app) dictationFeedback(c *ui.Context) {
	if a.fillActive() {
		a.fillFeedback(c)
		return
	}
	if a.grade == nil && !a.revealed {
		return
	}
	res := dictationResultOf(a.segment().Text, a.grade, a.gradeHelped || a.grade == nil)
	feedback := ui.Column(c.Key("dictation-feedback")).FillWidth().AlignItems(ui.Center).Children(func() {
		resultView(c, fmt.Sprintf("dictation-result-%d", a.resultSerial), res, &a.resultAt, true)
	})
	if a.revealFeedback {
		if a.page == pageStudy {
			feedback.ScrollIntoView()
		}
		a.revealFeedback = false
	}
}

// dictationPrimary is the one filled button of the dictation: checking the
// answer, then, once it is checked, going on after a right one and writing it
// again after a missed one.
func (a *app) dictationPrimary(c *ui.Context) {
	primary := func(key, label, glyph string) ui.Element {
		btn := button(c, key, label, glyph, primaryButton).MinWidth(96).FontSize(fontBody)
		if vibrantOn && a.workbenchPracticeActive() {
			btn.FillWidth().Height(46)
		}
		return btn
	}
	switch {
	case a.fillActive():
		a.fillAction(c)
	case a.dictationHasNextAction():
		primary("dictation-next", a.nextLabel("通过了，听下一句"), a.nextIcon()).AutoFocus().OnClick(a.dictationEnter)
	case a.grade != nil:
		primary("dictation-redo", "重新听写", "replay").AutoFocus().OnClick(a.dictationEnter)
	default:
		primary("dictation-check", "检查答案", "check").Disabled(strings.TrimSpace(a.answer) == "").OnClick(a.dictationEnter)
	}
}

// dictationEnter is what the primary button does, and so what Enter does in a
// box of the answer: check it, then go on or write it again.
func (a *app) dictationEnter() {
	switch {
	case a.dictationHasNextAction():
		a.advanceSentence(true)
	case a.grade != nil:
		a.retryDictation()
	case strings.TrimSpace(a.answer) != "":
		a.gradeAnswer()
	}
}

func (a *app) retryDictation() {
	a.answer, a.grade, a.revealed = "", nil, false
	a.saveDraft()
	a.seek(a.index(), true)
}

// dictationSecondary draws the secondary actions of a dictation.
func (a *app) dictationSecondary(c *ui.Context) {
	if a.item().Session.Mode != study.Dictation {
		return
	}
	secondary := func(key, label, glyph string, run func()) {
		button(c, key, label, glyph, secondaryButton).Height(heightLarge).Padding(0, space3).FontSize(fontBody).OnClick(run)
	}
	if a.fillActive() {
		attempt := a.fillAttempt(a.segment())
		label := "查看原句"
		if a.listening.FillReveal {
			label = "隐藏原句"
		}
		if !attempt.Submitted {
			secondary("fill-reveal", label, "eye", func() {
				a.listening.FillReveal = !a.listening.FillReveal
				if a.listening.FillReveal {
					a.noteRoundLooked(a.segment().ID)
				}
			})
		}
		if attempt.Submitted {
			secondary("fill-retry", "重做本句", "replay", func() {
				attempt.Answers, attempt.Submitted, a.listening.FillReveal = [2]string{}, false, false
				a.persistPractice()
			})
		}
		return
	}
	switch {
	case a.grade == nil:
		if !a.revealed {
			secondary("dictation-reveal", "查看原句", "eye", func() {
				a.revealStudyAnswer()
				a.revealFeedback = true
			})
		}
		secondary("dictation-retry", "重新听写", "replay", a.retryDictation)
	case a.dictationHasNextAction():
		secondary("dictation-retry", "重新听写", "replay", a.retryDictation)
	default:
		// A missed answer is written again with the primary button; the
		// sentence can also be left for the next.
		if a.canAdvanceSentence() {
			secondary("dictation-skip", a.nextLabel("下一句"), a.nextIcon(), func() { a.advanceSentence(true) })
		}
	}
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
				a.keepCursorInUnits()
			}
		}}, true
	case study.Shadow:
		return practiceMethod{"跟读方式", []string{"逐句跟读", "连续跟读"}, &a.listening.ShadowMethod, func() {
			a.resetShadow()
			a.playWhenReady = false
			if a.player != nil {
				a.player.Pause()
			}
		}}, true
	case study.Dictation:
		return practiceMethod{"听写方式", []string{"听音选词", "听音填空", "整句听写"}, &a.listening.AnswerMode, func() {
			a.listening.FillReveal = false
		}}, true
	}
	return practiceMethod{}, false
}

// practiceMethodMenu is the one button that shows the chosen method and lists
// the others, in the control row of the study page. style and height are
// those of the other buttons of the row.
func (a *app) practiceMethodMenu(c *ui.Context, style buttonStyle, height float32) {
	method, ok := a.practiceMethod()
	if !ok {
		return
	}
	current := method.options[*method.selected]
	label := method.name + "：" + current
	b := selectButtonIn(c, "practice-method", current, style).Height(height).Label(label).Tooltip(label)
	a.withShortcut(b, scMethod, "").PopoverMenuButton(func(m *ui.Menu) {
		for i, option := range method.options {
			if m.Item(option).Radio(*method.selected == i).Chosen() && *method.selected != i {
				*method.selected = i
				method.changed()
			}
		}
	}, ui.PopoverMenuButtonOptions{Open: a.menuOpen("practice-method")})
}

// segmentedChoice is the app's boxed segmented control: a hairline-outlined
// thumb on a well, whose fill eases between the choices.
func segmentedChoice(c *ui.Context, label string, selected *int, options []string, width, textSize float32) ui.Element {
	parts := ui.SegmentedBase(c, selected, len(options))
	trackRad := radiusControl + space1
	segRad := radiusControl
	trackBg := well
	if vibrantOn {
		trackRad = 999
		segRad = 999
		if !appDark {
			trackBg = vibrantLightWell
		} else {
			trackBg = withAlpha(ui.Hex("#FFFFFF"), .08)
		}
	}
	parts.Track.Label(label).Padding(space1).Gap(space1).Radius(trackRad).Background(trackBg).Children(func() {
		for i, option := range options {
			segment := parts.Segment(i).Label(option).Height(heightControl-space1).Radius(segRad).Border(1, ui.Color{}).TextColor(muted).Transition(colorTransition)
			if i == *selected {
				if vibrantOn {
					segment.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF"))
				} else {
					segment.Background(canvas).Shadow(0, 1, 2, 0, shadowOf(.10)).TextColor(ink)
				}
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

// fillPrompt is the listening practice with blanks: before it is checked, the
// sentence with its blanks, each numbered, the one to fill next marked, and for
// the choice of words the bank of words, those used marked; once it is checked,
// the result.
func (a *app) fillPrompt(c *ui.Context) {
	seg := a.segment()
	blanks := study.FillBlanks(seg.Text)
	attempt := a.fillAttempt(seg)
	choice := a.listening.AnswerMode == fillByChoice
	if attempt.Submitted {
		resultViewCentered(c, fmt.Sprintf("fill-result-%s-%d", seg.ID, a.resultSerial), fillResultOf(seg.Text, blanks, attempt.Answers, a.fillHelped(seg.ID)), &a.resultAt, true)
		return
	}
	instruction := "听原声，填入缺少的词。"
	if choice {
		instruction = "听原声，从词库选词填空。"
	}
	note(c, instruction).FillWidth().FontSize(fontBody).TextAlign(ui.Center)
	next := slices.Index(attempt.Answers[:len(blanks)], "")
	line := ui.Row(c.Key(fmt.Sprintf("fill-line-%d-%s", a.listening.AnswerMode, seg.ID))).FillWidth().Wrap().Justify(ui.Center).Gap(space1).AlignItems(ui.End)
	if vibrantOn {
		trayBg := ui.Hex("#F8F6FF")
		if appDark {
			trayBg = withAlpha(ui.Hex("#FFFFFF"), .05)
		}
		line.Padding(14, 14).Radius(16).Background(trayBg).Border(1, vibrantBorder())
	}
	line.Children(func() {
		end := 0
		for i, blank := range blanks {
			fillContext(c, seg.Text[end:blank[0]])
			a.fillSlot(c, attempt, i, len(blanks), next == i, choice)
			end = blank[1]
		}
		fillContext(c, seg.Text[end:])
	})
	if choice {
		a.fillStatus(c, attempt, len(blanks))
		a.wordBank(c, seg.Text, blanks, attempt)
	}
	if a.listening.FillReveal {
		a.practiceSentence(c)
	}
}

// fillSlot is blank i of the listening practice, with its number above it. The
// blank to fill next is marked with the accent; a blank that holds a word shows
// it, and in the choice of words it takes the word back when clicked.
func (a *app) fillSlot(c *ui.Context, attempt *study.FillAttempt, i, count int, current, choice bool) {
	label := fmt.Sprintf("第 %d 空", i+1)
	ui.Column(c.Key(fmt.Sprintf("fill-blank-%d", i))).Gap(2).AlignItems(ui.Center).Children(func() {
		tone := muted
		if current {
			tone = accentText()
		}
		caption(c, label).TextColor(tone)
		if !choice {
			fontSize, slotH := fontHeading, heightLarge
			if vibrantOn {
				fontSize, slotH = fontTitle+3, 34
			}
			input := ui.TextInput(c.Key(fmt.Sprintf("fill-slot-%d", i)), &attempt.Answers[i]).Label("填写" + label).Width(132).Height(slotH).FontSize(fontSize).MaxLength(80)
			if vibrantOn {
				borderCol, borderW := vibrantBorder(), float32(1.5)
				if current || input.Focused() {
					borderCol, borderW = accent, 2
				}
				input.Radius(10).Background(surface).Border(borderW, borderCol).TextAlign(ui.Center)
			}
			if i == 0 {
				input.AutoFocus()
			}
			input.OnSubmit(func() { a.submitFill(attempt, count) })
			return
		}
		value, filled := attempt.Answers[i], attempt.Answers[i] != ""
		if !filled {
			value = "____"
		}
		slotH, minW, padX, fontSize := heightLarge, float32(88), float32(space3), fontHeading
		if vibrantOn {
			slotH, minW, padX, fontSize = 34, 76, 10, fontTitle+3
		}
		slot := ui.ButtonBase(c.Key(fmt.Sprintf("word-slot-%d", i))).Label(label+"："+value).Height(slotH).MinWidth(minW).Padding(0, padX).Gap(space1 + 2).Disabled(!filled).Transition(colorTransition)
		if vibrantOn {
			slot.Radius(10)
			switch {
			case filled:
				bg, bd, lip := vibrantLavender, ui.Hex("#C4B5FD"), ui.Hex("#C4B5FD")
				if appDark {
					bg, bd, lip = withAlpha(vibrantViolet, .22), withAlpha(ui.Hex("#C4B5FD"), .40), withAlpha(ui.Hex("#000000"), .35)
				} else if !vibrantDefaultTheme {
					bg, bd, lip = accentSoft, withAlpha(accent, .45), withAlpha(accent, .35)
				}
				slot.Background(bg).Border(1.5, bd).TextColor(ink).Shadow(0, 2, 0, 0, lip).Tooltip("撤销" + label)
				pressFeedback(slot, slot.Pressed())
			case current:
				slot.Border(2, accent).Background(accentSoft).TextColor(accentFg)
			default:
				slot.Background(surface).Border(1.5, vibrantBorder()).TextColor(muted)
			}
		} else {
			slot.Radius(radiusControl).Background(well).TextColor(muted)
			switch {
			case filled:
				slot.Background(accentSoft).Border(1, withAlpha(accent, .45)).TextColor(ink).Tooltip("撤销" + label)
			case current:
				slot.Border(2, accent).Background(accentSoft)
			}
		}
		slot.Children(func() {
			ui.Text(c, value).FontSize(fontSize).SingleLine()
			if filled {
				iconFg := muted
				if vibrantOn {
					iconFg = vibrantSecondaryText()
				}
				ui.Icon(c, icons["close"]).Size(12, 12).TextColor(iconFg)
			}
		})
		if slot.Clicked() {
			attempt.Answers[i] = ""
		}
	})
}

// fillStatus is how many blanks are filled and the button that takes the last
// word back, under the sentence of the choice of words.
func (a *app) fillStatus(c *ui.Context, attempt *study.FillAttempt, count int) {
	filled := count - countEmpty(attempt.Answers[:count])
	ui.Row(c.Key("fill-status")).FillWidth().Justify(ui.Center).Gap(space2).AlignItems(ui.Center).Children(func() {
		note(c, fmt.Sprintf("已填 %d / %d 空", filled, count))
		if button(c, "fill-undo", "撤销", "undo", secondaryButton).Height(heightControl).Padding(0, space2).Disabled(filled == 0).Clicked() {
			for i := count - 1; i >= 0; i-- {
				if attempt.Answers[i] != "" {
					attempt.Answers[i] = ""
					break
				}
			}
		}
	})
}

// countEmpty is how many of the answers are still empty.
func countEmpty(answers []string) int {
	n := 0
	for _, answer := range answers {
		if strings.TrimSpace(answer) == "" {
			n++
		}
	}
	return n
}

// fillHelped says that the original of the sentence was shown, so that its
// answer is not one given on its own.
func (a *app) fillHelped(segmentID string) bool {
	return a.listening.FillReveal || a.lookedInRound(segmentID)
}

// lookedInRound says that the round has the original of the sentence as looked
// at, which stays so however the answer is edited afterwards.
func (a *app) lookedInRound(segmentID string) bool {
	r := a.item().Session.Round
	return r != nil && r.Looked[segmentID]
}

func fillContext(c *ui.Context, text string) {
	size, bottomMargin := fontHeading, space2
	if vibrantOn {
		size, bottomMargin = fontTitle+3, space1+2
	}
	for _, word := range strings.Fields(text) {
		ui.Text(c, word).FontSize(size).Margin(0, 0, bottomMargin, 0)
	}
}

// wordBank is the words to choose from. A word is taken by the blank to fill
// next; a word that has been used is dimmed and says which blank holds it.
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
	chipGap := float32(space2)
	if vibrantOn {
		chipGap = space1 + 2
	}
	ui.Row(c.Key("word-bank")).FillWidth().Wrap().Justify(ui.Center).Gap(chipGap).Children(func() {
		for _, word := range slices.Sorted(maps.Keys(remaining)) {
			used := remaining[word] < 1
			chipH, chipPad, chipFont := heightLarge, float32(space3), fontHeading
			if vibrantOn {
				chipH, chipPad, chipFont = heightControl, 12, fontTitle
			}
			b := ui.ButtonBase(c.Key("word-choice-"+word)).Label(word).Height(chipH).Padding(0, chipPad).Gap(space1 + 2).Disabled(used || next < 0).Transition(colorTransition)
			if vibrantOn {
				b.Radius(10)
				switch {
				case used:
					bg := vibrantLightWell
					if appDark {
						bg = withAlpha(ui.Hex("#FFFFFF"), .05)
					}
					b.Background(bg).Border(1, vibrantBorder()).TextColor(muted)
				default:
					bg, bd, lip := surface, ui.Hex("#DDD6FE"), ui.Hex("#DDD6FE")
					if appDark {
						bg, bd, lip = withAlpha(ui.Hex("#FFFFFF"), .10), withAlpha(ui.Hex("#FFFFFF"), .18), withAlpha(ui.Hex("#000000"), .35)
					} else if !vibrantDefaultTheme {
						bg, bd, lip = well, line, line
					}
					if b.Hovered() {
						if appDark {
							bg = withAlpha(ui.Hex("#FFFFFF"), .16)
						} else if !vibrantDefaultTheme {
							bg = pressed
						} else {
							bg, bd = ui.Hex("#F5F1FF"), ui.Hex("#C4B5FD")
						}
					}
					lipY := float32(2)
					if b.Pressed() {
						lipY = 0
					}
					b.Background(bg).Border(1, bd).TextColor(ink).Shadow(0, lipY, 0, 0, lip)
					pressFeedback(b, b.Pressed())
				}
			} else {
				b.Radius(radiusControl).Background(well).TextColor(ink)
				switch {
				case used:
					b.Background(pressed).TextColor(muted)
				case b.Hovered():
					b.Background(pressed)
				}
			}
			b.Children(func() {
				text := ui.Text(c, word).FontSize(chipFont).SingleLine()
				if vibrantOn && !used {
					text.FontWeight(500)
				}
				if used {
					if at := slices.Index(attempt.Answers[:len(blanks)], word); at >= 0 {
						caption(c, fmt.Sprintf("第 %d 空", at+1))
					}
				}
			})
			if b.Clicked() && next >= 0 {
				attempt.Answers[next] = word
			}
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

// submitFill checks the blanks. A checked attempt is not checked again, so a
// second click or Enter changes nothing and sounds nothing.
func (a *app) submitFill(attempt *study.FillAttempt, count int) {
	if attempt.Submitted || !fillReady(attempt, count) {
		return
	}
	attempt.Submitted = true
	accuracy := fillAccuracy(attempt.Prompt, attempt)
	independence := outcomepkg.IndependenceIndependent
	if a.fillHelped(a.segment().ID) {
		independence = outcomepkg.IndependenceAssisted
	}
	a.recordOutcomeUnit(outcomepkg.KindDictation, a.segment().ID, independence, accuracy == 100)
	a.noteRoundAnswer(a.segment().ID, accuracy == 100)
	a.persistPractice()
	a.noteOutcome(a.segment().ID, study.OutcomeOfAccuracy(accuracy))
	a.newResult()
	if accuracy == 100 {
		a.resultCue(soundCorrect)
	} else {
		a.resultCue(soundMissed)
	}
}

// fillFeedback is empty: the result of a checked fill takes the place of its
// blanks (fillPrompt).
func (a *app) fillFeedback(c *ui.Context) {}

// fillAction is the one filled button of the blanks: checking them once all
// are filled, then going on. When the last blank is filled the keyboard moves
// to the button, so that Enter checks.
func (a *app) fillAction(c *ui.Context) {
	seg := a.segment()
	attempt := a.fillAttempt(seg)
	if attempt.Submitted {
		button(c, "fill-next", a.nextLabel("听下一句"), a.nextIcon(), primaryButton).FontSize(fontBody).Disabled(!a.canAdvanceSentence()).AutoFocus().OnClick(func() { a.advanceSentence(true) })
		return
	}
	count := len(study.FillBlanks(seg.Text))
	ready := fillReady(attempt, count)
	b := button(c, "fill-submit", "检查答案", "check", primaryButton).FontSize(fontBody).Disabled(!ready).OnClick(func() { a.submitFill(attempt, count) })
	if marker := fmt.Sprint(seg.ID, attempt.Answers); ready && a.listening.fillFocused != marker && a.listening.AnswerMode == fillByChoice {
		a.listening.fillFocused = marker
		b.Focus()
	}
}
