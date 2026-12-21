package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/study"

	"github.com/egoist/mygo/ui"
)

// slotWidth returns the width of the line for a word: it fits the word the
// sentence has there, and grows with what is typed if that is longer.
func slotWidth(target, typed string) float32 {
	n := max(len([]rune(target)), len([]rune(typed)), 2)
	return float32(n)*8 + 16
}

// dictationSlots is the answer of a dictation split into one box per word of
// the sentence. a.answer stays the draft; the boxes keep the empty ones, so a
// word typed after a gap does not slide into it.
type dictationSlots struct {
	segment string
	words   []string
	// focus is the box that takes the keyboard focus when it is next built, or
	// -1.
	focus int
	// typed is how many characters the boxes held, to tell typing from the
	// other changes of a draft.
	typed int
}

// joinWords is the answer the boxes spell: the words that were typed, in order.
func joinWords(words []string) string {
	typed := words[:0:0]
	for _, w := range words {
		if w != "" {
			typed = append(typed, w)
		}
	}
	return strings.Join(typed, " ")
}

// boxesFor returns the boxes of the sentence, one per word. They are rebuilt
// from the draft whenever it changed other than by typing in them: another
// sentence, a retry, a restored draft.
func (s *dictationSlots) boxesFor(answer, segmentID, text string) []string {
	fields := strings.Fields(answer)
	n := max(len(strings.Fields(text)), len(fields), 1)
	if s.segment != segmentID || joinWords(s.words) != strings.Join(fields, " ") {
		*s = dictationSlots{segment: segmentID, words: make([]string, n), focus: -1}
		copy(s.words, fields)
	}
	for len(s.words) < n {
		s.words = append(s.words, "")
	}
	return s.words
}

// slotBoxes is what a page needs to draw the boxes of one dictation: whose
// boxes they are, the sentence and draft they follow, and what to do as the
// learner types or presses Enter.
type slotBoxes struct {
	key, text, answer string
	state             *dictationSlots
	grade             *study.Grade // the grade of the answer on show, to mark each box by
	autoFocus         bool
	change            func(i int) // box i changed
	submit            func()      // Enter was pressed
}

// draw puts one box per word of the sentence. Space moves on to the next box,
// Enter submits. The dictation and the review of a sentence share it, so a
// sentence is written the same way everywhere.
func (b slotBoxes) draw(c *ui.Context) {
	words := b.state.boxesFor(b.answer, b.key, b.text)
	targets := strings.Fields(b.text)
	var states []study.WordState
	if b.grade != nil {
		states = slotStates(words, *b.grade)
	}
	widths := make([]float32, len(words))
	total := float32(len(words)-1) * space2
	for i, word := range words {
		target := ""
		if i < len(targets) {
			target = targets[i]
		}
		w := slotWidth(target, word)
		if vibrantOn {
			w = max(w+18, 64)
		}
		widths[i] = w
		total += widths[i]
	}
	// Centre a short answer as a unit; wrapped rows share the editor's left edge.
	row := ui.Row(c.Key("dictation-answer-" + b.key)).FillWidth().Wrap().Justify(ui.Start).GapX(space2).GapY(space2).AlignItems(ui.Start)
	if vibrantOn {
		trayBg := ui.Hex("#F8F6FF")
		if appDark {
			trayBg = withAlpha(ui.Hex("#FFFFFF"), .05)
		}
		row.Padding(10, 12).Radius(16).Background(trayBg).Border(1, vibrantBorder())
	} else {
		row.MaxWidth(total).AlignSelf(ui.Center)
	}
	row.Children(func() {
		for i, width := range widths {
			ui.Column(c.Key(fmt.Sprintf("dictation-slot-%d", i))).Width(width).Shrink(0).Children(func() {
				input := ui.TextInput(c.Key(fmt.Sprintf("dictation-word-%d", i)), &words[i]).Label(fmt.Sprintf("第 %d 个词", i+1)).
					FillWidth().FontSize(fontTitle).TextAlign(ui.Center).MaxLength(2500)
				if vibrantOn {
					bg := surface
					borderCol := vibrantBorder()
					borderW := float32(1.5)
					switch {
					case states != nil && words[i] != "" && states[i] == study.WordMissed:
						bg = ui.Hex("#FFF1F2")
						borderCol = ui.Hex("#E11D48")
						if appDark {
							bg = withAlpha(ui.Hex("#E11D48"), .18)
						}
					case states != nil && words[i] != "":
						bg = ui.Hex("#ECFDF5")
						borderCol = ui.Hex("#10B981")
						if appDark {
							bg = withAlpha(ui.Hex("#10B981"), .18)
						}
					case input.Focused():
						borderCol = accent
						borderW = 2
					}
					input.Height(36).Padding(0, 8).Radius(10).Background(bg).Border(borderW, borderCol).Bold()
				} else {
					input.Height(heightLarge).Padding(0, space1).Background(ui.Transparent).Border(0, ui.Transparent)
				}
				if states != nil && words[i] != "" {
					if states[i] == study.WordMissed {
						input.TextColor(bad)
					} else {
						input.TextColor(good)
					}
				}
				if b.state.focus == i {
					input.Focus()
					end := len(words[i])
					input.SetTextSelection(end, end)
					b.state.focus = -1
				} else if i == 0 && b.autoFocus {
					input.AutoFocus()
				}
				selStart, selEnd := input.TextSelection()
				input.OnChange(func() { b.change(i) }).OnSubmit(b.submit)
				input.HandleInput(func(ev ui.InputEvent) bool {
					if ev.Kind != ui.InputKeyDown || ev.Key != ui.KeyBackspace || ev.Mods != 0 {
						return false
					}
					if i == 0 || (words[i] != "" && (selStart != 0 || selEnd != 0)) {
						return false
					}
					prev := i - 1
					if words[i] == "" {
						if rs := []rune(words[prev]); len(rs) > 0 {
							words[prev] = string(rs[:len(rs)-1])
						}
					} else {
						// Caret at start of a non-empty word: merge with previous word.
						words[prev] += words[i]
						words[i] = ""
					}
					b.state.focus = prev
					b.change(prev)
					return true
				})
				if !vibrantOn {
					underline := withAlpha(muted, .55)
					switch {
					case states != nil && words[i] != "" && states[i] == study.WordMissed:
						underline = bad
					case states != nil && words[i] != "":
						underline = good
					case input.Focused():
						underline = accent
					}
					ui.Box(c.Key(fmt.Sprintf("dictation-line-%d", i))).FillWidth().Height(2).Radius(1).Background(underline).Transition(colorTransition)
				}
			})
		}
	})
}

// dictationBoxes draws the boxes of the open sentence's dictation.
func (a *app) dictationBoxes(c *ui.Context) {
	seg := a.segment()
	slotBoxes{
		key: seg.ID, text: seg.Text, answer: a.answer, state: &a.slots, grade: a.grade, autoFocus: a.page == pageStudy,
		change: a.wordTyped,
		submit: a.dictationEnter,
	}.draw(c)
}

// edit follows a change of box i: a space ends the word and what follows it,
// typed or pasted, goes on into the next boxes, and the keyboard follows. It
// returns the answer the boxes now spell, whether the change deserves a key
// sound, and whether it was only a space.
func (s *dictationSlots) edit(i int) (answer string, sound, space bool) {
	if i >= len(s.words) {
		return joinWords(s.words), false, false
	}
	if parts := strings.Fields(strings.ReplaceAll(s.words[i], "\t", " ")); strings.ContainsAny(s.words[i], " \t") {
		trailing := strings.HasSuffix(s.words[i], " ") || strings.HasSuffix(s.words[i], "\t")
		if len(parts) == 0 {
			parts = []string{""}
		}
		s.words[i] = parts[0]
		at := i
		for _, w := range parts[1:] {
			at++
			if at >= len(s.words) {
				s.words = append(s.words, "")
			}
			s.words[at] = w
		}
		if trailing || len(parts) > 1 {
			if trailing {
				at++
			}
			s.focus = min(at, len(s.words)-1)
		}
	}
	chars := 0
	for _, w := range s.words {
		chars += len([]rune(w))
	}
	sound, space = chars != s.typed || s.focus >= 0, chars == s.typed
	s.typed = chars
	return joinWords(s.words), sound, space
}

// wordTyped follows a change of box i of the dictation: the draft and the
// grade follow the boxes.
func (a *app) wordTyped(i int) {
	if i >= len(a.slots.words) {
		return
	}
	answer, sound, space := a.slots.edit(i)
	if sound {
		a.typingClick(space)
	}
	a.answer = answer
	a.grade, a.revealed = nil, false
	a.saveDraft()
}
