package desktop

import (
	"fmt"
	"strings"
	"time"

	"earloop/internal/assistant"
	"earloop/internal/dict"
	"earloop/internal/grammar"
	"earloop/internal/providers"
	"earloop/internal/study"
	"earloop/internal/translate"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Click-to-look-up: with it on, every word of an English subtitle is a
// button. A click opens a word card under the word: the dictionary's
// phonetic and meanings, what the word means in this sentence (asked of the
// model), and a way to save the word or say it is known.

const (
	wordBookKey   = "wordbook"
	wordCardWidth = 320
	noteMaxRunes  = 120
)

// wordTarget is the word whose card is open.
type wordTarget struct {
	key     string // key of the clicked element, which anchors the card
	token   string // as written in the sentence
	segment study.Segment
	expr    *grammar.Expression // nil for a single-word lookup
}

// noteState is how far the model's note on a word in a sentence has come.
type noteState int

const (
	noteLoading noteState = iota + 1
	noteReady
	noteFailed
)

type wordNote struct {
	state noteState
	text  string
}

// lookupState is everything the feature keeps between frames, touched on the
// UI thread only.
type lookupState struct {
	audio      *wordAudio
	book       *wordbook.Book
	dictAsk    bool
	dictExtAsk bool
	target     *wordTarget
	anchor     ui.Handle // the clicked word in this frame's tree
	anchored   bool
	notes      map[string]*wordNote
}

func (a *app) lookupOn() bool { return a.prefs.Lookup }

func (a *app) level() dict.Level {
	for _, l := range dict.Levels {
		if string(l.ID) == a.prefs.Level {
			return l.ID
		}
	}
	return dict.CET4
}

// dictionary is the loaded dictionary, which it starts loading on first
// use: until then it is nil and words only look clickable.
func (a *app) dictionary() *dict.Dict {
	if d := dict.Ready(); d != nil {
		a.loadDictionaryExtension()
		return d
	}
	if !a.lookup.dictAsk {
		a.lookup.dictAsk = true
		a.background(func() { _, _ = dict.Load() }, func() {})
	}
	return dict.Ready()
}

// words is the word book, read from the database on first use.
func (a *app) words() *wordbook.Book {
	if a.lookup.book == nil {
		saved, err := a.store.Get(wordBookKey)
		if err == nil {
			a.lookup.book, err = wordbook.Decode(saved)
		}
		if err != nil {
			a.reportError("生词本读取失败：" + err.Error())
		}
		if a.lookup.book == nil {
			a.lookup.book = wordbook.New()
		}
	}
	return a.lookup.book
}

func (a *app) saveWords() {
	encoded, err := a.words().Encode()
	if err == nil {
		err = a.store.Set(wordBookKey, encoded)
	}
	if err != nil {
		a.reportError("生词本未保存：" + err.Error())
	}
}

// englishLine draws one subtitle line. With lookup on, its words are
// buttons; scope tells apart the places one sentence is shown at once. style
// gives the line its size, weight and alignment.
func (a *app) englishLine(c *ui.Context, scope string, seg study.Segment, style func(ui.Element)) {
	karaoke := a.karaokeWordIndex(seg)
	lookup := a.lookupOn()
	captionDrag := scope == "caption" && a.player != nil && a.media == mediaUsable && seg.ID != ""
	if !lookup && karaoke < 0 && !captionDrag {
		style(ui.Text(c, seg.Text))
		return
	}
	d, level := a.dictionary(), a.level()
	book := a.words()
	spans := study.SpokenWordSpans(seg.Text)
	var marks map[int]subtitleHighlight
	if lookup {
		marks = a.subtitleMarks(seg, spans)
	}
	line := ui.RichText(c)
	style(line)
	var handles *phraseHandles
	needHandles := captionDrag || karaoke >= 0
	var boxRect ui.Rect
	if needHandles {
		handles = ui.Local(line, "phrase-handles", func() phraseHandles { return phraseHandles{} })
		if len(handles.words) < len(spans) {
			handles.words = make([]ui.Handle, len(spans))
		}
		boxRect = handles.box.Bounds(c)
		line.Bind(&handles.box)
	}
	if captionDrag {
		rects := make([]ui.Rect, len(spans))
		for i := range spans {
			r := handles.words[i].Bounds(c)
			if r.W > 0 && r.H > 0 {
				rects[i] = ui.Rect{X: r.X - boxRect.X, Y: r.Y - boxRect.Y, W: r.W, H: r.H}
			}
		}
		segCopy := seg
		spansCopy := spans
		marksCopy := marks
		lookupOn := lookup
		line.HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputPointerDown:
				if ev.Button != 0 {
					return false
				}
				idx := hitWordRects(rects, ev.X, ev.Y, false)
				if idx < 0 {
					return false
				}
				a.phrase.dragging = true
				a.phrase.dragSegID = segCopy.ID
				a.phrase.dragAnchor = idx
				a.phrase.dragCurrent = idx
				a.phrase.dragMods = ev.Mods
				return true
			case ui.InputPointerMove:
				if !a.phrase.dragging || a.phrase.dragSegID != segCopy.ID {
					return false
				}
				if idx := hitWordRects(rects, ev.X, ev.Y, true); idx >= 0 && idx != a.phrase.dragCurrent {
					a.phrase.dragCurrent = idx
					mygo.Haptics.Selection()
					return true
				}
				return true
			case ui.InputPointerUp:
				if !a.phrase.dragging || a.phrase.dragSegID != segCopy.ID {
					return false
				}
				anchor := a.phrase.dragAnchor
				mods := a.phrase.dragMods | ev.Mods
				a.phrase.dragging = false
				a.phrase.dragSegID = ""
				a.phrase.dragMods = 0
				if ev.Canceled || ev.Button != 0 {
					return true
				}
				endIdx := hitWordRects(rects, ev.X, ev.Y, true)
				if endIdx >= 0 && endIdx != anchor {
					a.openPhraseCard(segCopy, anchor, endIdx)
					return true
				}
				if mods&ui.Alt != 0 {
					a.seekToWord(segCopy, anchor)
					return true
				}
				if lookupOn && anchor >= 0 && anchor < len(spansCopy) {
					sp := spansCopy[anchor]
					part := dict.WordPart(d, segCopy.Text[sp[0]:sp[1]], segCopy.Text[:sp[0]], level)
					mark := marksCopy[anchor]
					if part.Word || mark.expr != nil {
						key := fmt.Sprintf("word-%s-%s-%d", scope, segCopy.ID, sp[0])
						a.openWord(key, part.Text, segCopy, mark.expr)
					}
				}
				return true
			}
			return false
		})
	}
	phraseBg, phraseFg := phraseSelectionBandColors()
	_ = phraseBg
	draggingHere := captionDrag && a.phrase.dragging && a.phrase.dragSegID == seg.ID
	cardAnchorIdx := -1
	if a.phrase.card.open && a.phrase.card.segID == seg.ID {
		cardAnchorIdx = a.phrase.card.from
	}
	var band []ui.Rect
	if captionDrag {
		selLo, selHi := -1, -1
		if draggingHere && a.phrase.dragCurrent != a.phrase.dragAnchor {
			selLo = min(a.phrase.dragAnchor, a.phrase.dragCurrent)
			selHi = max(a.phrase.dragAnchor, a.phrase.dragCurrent)
		} else if a.phrase.card.open && a.phrase.card.segID == seg.ID {
			selLo, selHi = a.phrase.card.from, a.phrase.card.to
		} else if a.phraseLoopActiveFor(seg.ID) {
			selLo, selHi = a.phrase.fromWord, a.phrase.toWord
		}
		if selLo >= 0 && selHi >= selLo && selHi < len(spans) {
			for i := selLo; i <= selHi; i++ {
				r := handles.words[i].Bounds(c)
				if r.W <= 0 || r.H <= 0 {
					continue
				}
				lr := ui.Rect{X: r.X - boxRect.X, Y: r.Y - boxRect.Y, W: r.W, H: r.H}
				if len(band) > 0 {
					last := &band[len(band)-1]
					dy := (last.Y + last.H/2) - (lr.Y + lr.H/2)
					if dy < 0 {
						dy = -dy
					}
					// Merge words on the same wrapped line into one seamless band.
					if dy < last.H*0.5 {
						right := max(last.X+last.W, lr.X+lr.W)
						top := min(last.Y, lr.Y)
						bottom := max(last.Y+last.H, lr.Y+lr.H)
						last.X = min(last.X, lr.X)
						last.Y = top
						last.W = right - last.X
						last.H = bottom - top
						continue
					}
				}
				band = append(band, lr)
			}
		}
	}
	var karaokePill ui.Rect
	karaokeHasPill := false
	karaokePillFallback := false
	if karaoke >= 0 && karaoke < len(spans) && !(captionDrag && a.phraseWordSelected(seg.ID, karaoke)) {
		r := handles.words[karaoke].Bounds(c)
		if r.W > 0 && r.H > 0 {
			sp := spans[karaoke]
			prevGap := seg.Text[:sp[0]]
			if karaoke > 0 {
				prevGap = seg.Text[spans[karaoke-1][1]:sp[0]]
			}
			nextGap := seg.Text[sp[1]:]
			if karaoke+1 < len(spans) {
				nextGap = seg.Text[sp[1]:spans[karaoke+1][0]]
			}
			padL := karaokePadLeft(prevGap, karaoke == 0)
			padR := karaokePadRight(nextGap, karaoke+1 == len(spans))
			karaokePill = ui.Rect{X: r.X - boxRect.X - padL, Y: r.Y - boxRect.Y, W: r.W + padL + padR, H: r.H}
			karaokeHasPill = true
		} else {
			// First frame before word bounds are committed: paint inline so the
			// active word is never invisible on its opening frame.
			karaokePillFallback = true
		}
	}
	if len(band) > 0 || karaokeHasPill {
		bg := phraseBg
		pillFill := accent
		line.Draw(func(p *ui.Painter, bounds ui.Rect) {
			for _, r := range band {
				p.Fill(ui.Rect{X: bounds.X + r.X, Y: bounds.Y + r.Y, W: r.W, H: r.H}, bg, radiusControl)
			}
			if karaokeHasPill {
				p.Fill(ui.Rect{X: bounds.X + karaokePill.X, Y: bounds.Y + karaokePill.Y, W: karaokePill.W, H: karaokePill.H}, pillFill, radiusControl)
			}
		})
	}
	type exprHoverState struct{ text string }
	allowHoverTip := lookup && a.lookup.target == nil && !a.phrase.card.open && !a.phrase.dragging
	var hoveredExprState *exprHoverState
	var activeHoverExpr string
	if allowHoverTip {
		hoveredExprState = ui.Local(line, "hover-expr", func() exprHoverState { return exprHoverState{} })
		activeHoverExpr = hoveredExprState.text
	}
	nextHoverExpr := ""
	line.Children(func() {
		gap := func(text string, previous int, nextKey string) {
			if text == "" {
				return
			}
			mark := ui.Text(c, text)
			if next := marks[previous+1]; next.kind == expressionContinuation && strings.TrimSpace(text) == "" {
				if previous != karaoke && previous+1 != karaoke {
					highlightSubtitle(mark, expressionContinuation)
					if allowHoverTip && next.expr != nil && activeHoverExpr != "" && strings.EqualFold(next.expr.Text, activeHoverExpr) {
						mark.Background(withAlpha(expressionMark.fg, .22)).Radius(0)
					}
				}
				// A click between words belongs to the phrase, not the
				// sentence row underneath. Anchor to the following word.
				if mark.Cursor(ui.CursorPointer).Clicked() {
					span := spans[previous+1]
					a.openWord(nextKey, seg.Text[span[0]:span[1]], seg, next.expr)
				}
				if allowHoverTip && next.expr != nil {
					if mark.Hovered() {
						nextHoverExpr = next.expr.Text
					}
					highlightHoverTip(c, mark, next.expr, d, "")
				}
			}
			if karaoke >= 0 && previous > karaoke {
				mark.TextColor(withAlpha(ink, karaokeUpcoming))
			}
		}
		last := 0
		for index, span := range spans {
			start, end := span[0], span[1]
			key := fmt.Sprintf("word-%s-%s-%d", scope, seg.ID, start)
			gap(seg.Text[last:start], index-1, key)
			last = end
			word := ui.Text(c.Key(key), seg.Text[start:end])
			reading := index == karaoke
			phraseSel := a.phraseWordSelected(seg.ID, index)
			if captionDrag && phraseSel {
				// Keep selected phrase geometry fixed inside the solid blue band:
				// do not inject karaoke capsule padding or a clashing pink fill.
				if karaoke >= 0 && !reading && index > karaoke {
					word.TextColor(withAlpha(phraseFg, 0.78))
				} else {
					word.TextColor(phraseFg)
				}
			} else {
				karaokeWord(word, index, karaoke, karaokePillFallback)
			}
			if !lookup {
				if needHandles {
					word.Bind(&handles.words[index])
				}
				if captionDrag {
					if index == cardAnchorIdx {
						a.phrase.card.anchor = handles.words[index]
						a.phrase.card.anchored = true
					}
					word.Cursor(ui.CursorPointer)
					word.Label(seg.Text[start:end])
				}
				continue
			}
			part := dict.WordPart(d, seg.Text[start:end], seg.Text[:start], level)
			mark := marks[index]
			target := a.lookup.target
			open := target != nil && target.key == key && target.segment.Text == seg.Text &&
				(target.expr == nil || mark.expr != nil && *target.expr == *mark.expr)
			_, saved := book.Words[part.Lemma]
			_, known := book.Known[part.Lemma]
			kind := mark.kind
			if kind == 0 || kind == keyWord {
				switch {
				case saved:
					kind = keyWord
				case known || !a.prefs.MarkNew:
					kind = 0
				case part.New:
					kind = keyWord
				}
			}
			if open && target.expr == nil {
				word.Background(accent).TextColor(onAccent).Radius(radiusControl)
			} else if captionDrag && phraseSel {
				word.TextColor(phraseFg)
				if karaoke >= 0 && !reading && index > karaoke {
					word.TextColor(withAlpha(phraseFg, 0.78))
				}
			} else if !reading && kind != 0 {
				highlightSubtitle(word, kind)
			}
			if !part.Word && mark.expr == nil && !captionDrag {
				if needHandles && !open {
					word.Bind(&handles.words[index])
				}
				continue
			}
			word.Cursor(ui.CursorPointer)
			if captionDrag {
				word.Label(seg.Text[start:end])
			}
			if !open && !reading && !phraseSel && word.Hovered() {
				if mark.expr != nil {
					nextHoverExpr = mark.expr.Text
					word.Background(withAlpha(expressionMark.fg, .22)).Radius(0)
				} else {
					word.Background(well).Radius(radiusControl)
				}
			} else if allowHoverTip && !open && !reading && !phraseSel && mark.expr != nil && activeHoverExpr != "" && strings.EqualFold(mark.expr.Text, activeHoverExpr) {
				word.Background(withAlpha(expressionMark.fg, .22)).Radius(0)
			}
			if allowHoverTip && !open && !reading && !phraseSel && (kind != 0 || mark.expr != nil) {
				highlightHoverTip(c, word, mark.expr, d, part.Text)
			}
			if !captionDrag && word.Clicked() {
				if part.Word || mark.expr != nil {
					a.openWord(key, part.Text, seg, mark.expr)
					open = true
				}
			}
			if open {
				word.Bind(&a.lookup.anchor)
				a.lookup.anchored = true
			} else if needHandles {
				word.Bind(&handles.words[index])
				if captionDrag && index == cardAnchorIdx {
					a.phrase.card.anchor = handles.words[index]
					a.phrase.card.anchored = true
				}
			}
		}
		gap(seg.Text[last:], len(spans)-1, "")
	})
	if hoveredExprState != nil {
		hoveredExprState.text = nextHoverExpr
	}
}

// highlightHoverTip shows a compact, non-blocking preview above a highlighted
// word or multi-word expression when the pointer rests on it, without pausing
// playback or calling AI.
func highlightHoverTip(c *ui.Context, anchor ui.Element, expr *grammar.Expression, d *dict.Dict, token string) {
	ui.TooltipBase(c, anchor, func(tip ui.Element) {
		bg := canvas
		if appDark {
			bg = surface
		}
		tip.AttachTo(anchor, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, 6, 0).
			MaxWidth(280).Padding(8, 12).Radius(radiusCard).
			Background(bg).Border(1, line).Shadow(0, 6, 18, 0, shadowOf(.12))
		tip.Children(func() {
			ui.Column(c).Gap(3).Children(func() {
				if expr != nil {
					meaning := strings.TrimSpace(expr.Meaning)
					if meaning == "" && d != nil {
						if entry, ok := d.Lookup(expr.Text); ok {
							meaning = strings.TrimSpace(entry.Meaning)
						}
					}
					ui.Text(c, expr.Text).FontSize(fontSmall).Bold().TextColor(expressionMark.fg).MaxLines(2)
					if meaning != "" {
						ui.Text(c, meaning).FontSize(12).TextColor(ink).LineHeight(lineHeight).MaxLines(3)
					} else {
						caption(c, "暂无释义")
					}
					return
				}
				var entry dict.Entry
				var found bool
				if d != nil {
					entry, found = d.Lookup(token)
				}
				head := token
				if found && entry.Lemma != "" {
					head = entry.Lemma
				}
				ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
					ui.Text(c, head).FontSize(fontSmall).Bold().TextColor(ink).SingleLine()
					if found && entry.IPA != "" {
						caption(c, entry.IPA).FontSize(11).SingleLine()
					}
					if found && entry.CEFR != "" {
						ui.Text(c, entry.CEFR).FontSize(10).Bold().TextColor(muted).
							Padding(1, 5).Radius(4).Background(well).SingleLine()
					}
				})
				if found && strings.TrimSpace(entry.Meaning) != "" {
					ui.Text(c, entry.Meaning).FontSize(12).TextColor(ink).LineHeight(lineHeight).MaxLines(3)
				} else {
					caption(c, "暂无释义")
				}
			})
		})
	})
}

// karaokeUpcoming is how much of the text colour a word still to come keeps.
// The muted colour was too close to the text colour to tell the two apart at a
// glance; this fades the word towards the page instead, in any palette.
const karaokeUpcoming float32 = .4

// karaokeCapsuleOutset is how far the active word's rounded pill extends
// visually into an adjacent space without changing layout width or wrapping.
const karaokeCapsuleOutset float32 = 1.5

func karaokePadLeft(prevGap string, first bool) float32 {
	if first || strings.HasSuffix(prevGap, " ") || strings.HasSuffix(prevGap, "\t") {
		return karaokeCapsuleOutset
	}
	return 0
}

func karaokePadRight(nextGap string, last bool) float32 {
	if last || strings.HasPrefix(nextGap, " ") || strings.HasPrefix(nextGap, "\t") {
		return karaokeCapsuleOutset
	}
	return 0
}

// karaokeWord colours a word by how far the sentence has been read: words
// already said keep the text colour, those still to come are faded, and the
// one being said sits in a rounded accent capsule with white text. The capsule
// itself is painted by line.Draw with zero layout padding so moving the
// highlight never shifts words or changes the line count.
func karaokeWord(word ui.Element, index, current int, inlineFallback bool) {
	if current < 0 {
		return
	}
	word.Transition(colorTransition)
	switch {
	case index == current:
		word.TextColor(onAccent)
		if inlineFallback {
			word.Background(accent).Radius(radiusControl)
		}
	case index < current:
		word.TextColor(ink)
	default:
		word.TextColor(withAlpha(ink, karaokeUpcoming))
	}
}

// karaokeWordIndex is the word of the current sentence being read, or -1 when
// seg is not the current sentence or none of it has been read yet. Every place
// that shows the sentence follows the voice: the caption, the practice prompt and
// the sentence list. A paused sentence keeps how far it was read.
func (a *app) karaokeWordIndex(seg study.Segment) int {
	cur := a.segment()
	if seg.ID != cur.ID || a.player == nil || !a.player.Ready() {
		return -1
	}
	pos := a.player.Position().Seconds()
	if !a.player.Playing() && pos <= seg.Start+karaokeStartSlack {
		return -1
	}
	idx := study.SpokenWordIndexForSegment(seg, pos)
	if idx >= 0 && a.phraseLoopActiveFor(seg.ID) {
		idx = max(a.phrase.fromWord, min(a.phrase.toWord, idx))
	}
	return idx
}

// karaokeStartSlack is how close to a sentence's start, in seconds, a paused
// player still counts as not having read anything of it.
const karaokeStartSlack = .05

// openWord shows the card of a clicked word. The video pauses, or the line
// would change under the card.
func (a *app) openWord(key, token string, seg study.Segment, expr *grammar.Expression) {
	if a.player != nil {
		a.player.Pause()
	}
	a.lookup.target = &wordTarget{key: key, token: token, segment: seg, expr: expr}
	if expr == nil {
		a.requestNote(token, seg)
	}
}

func noteKey(lemma string, seg study.Segment) string { return lemma + "\x00" + seg.Text }

// lemmaOf is the headword of a token, or the token in lowercase when the
// dictionary does not know it.
func (a *app) lemmaOf(token string) string {
	if d := a.dictionary(); d != nil {
		if lemma, ok := d.Lemma(token); ok {
			return lemma
		}
	}
	return strings.ToLower(token)
}

// noteModel is the model that explains words, or false when none is chosen
// or the learner turned the note off.
func (a *app) noteModel() (providers.Provider, string, bool) {
	if !a.prefs.WordAI {
		return providers.Provider{}, "", false
	}
	provider, model, err := a.prov.settings.Resolve(providers.TaskExplain)
	return provider, model, err == nil
}

// requestNote has the model say what the word means in the sentence, unless
// that was done already (a failure is tried again) or there is no model.
func (a *app) requestNote(token string, seg study.Segment) {
	provider, model, ok := a.noteModel()
	var offlineBundled translate.Bundled
	var offlinePath string
	useOffline := false
	if !ok {
		if !a.prefs.WordAI {
			return
		}
		offlineBundled, offlinePath, useOffline = a.offlineAssistantEngine()
		if !useOffline {
			return
		}
	}
	key := noteKey(a.lemmaOf(token), seg)
	if a.lookup.notes == nil {
		a.lookup.notes = map[string]*wordNote{}
	}
	if n := a.lookup.notes[key]; n != nil && n.state != noteFailed {
		return
	}
	note := &wordNote{state: noteLoading}
	a.lookup.notes[key] = note
	request := assistant.Request{Kind: "word", Word: token, Segment: study.Segment{Text: seg.Text}}
	var result assistant.Result
	var err error
	a.background(func() {
		if useOffline {
			result, err = a.generateOfflineTextWithDiag(diagAISourceLookup, offlineBundled, offlinePath, request, tidyNote)
			return
		}
		result, err = a.generateTextWithDiag(diagAISourceLookup, provider, model, request, tidyNote)
	}, func() {
		if err != nil || result.Text == "" {
			note.state = noteFailed
			return
		}
		note.state, note.text = noteReady, result.Text
		if !useOffline {
			if u := result.Usage; u.Prompt+u.Completion > 0 {
				a.recordUsage(provider, model, providers.TaskExplain, u.Prompt, u.Completion)
			}
		}
		if lemma := a.lemmaOf(token); a.words().HasWord(lemma) {
			a.words().SetContext(lemma, note.text)
			a.saveWords()
		}
	})
}

// tidyNote trims a model's answer to one short line without quotes.
func tidyNote(text string) string {
	text = strings.Trim(strings.TrimSpace(text), `"“”`)
	if r := []rune(text); len(r) > noteMaxRunes {
		text = string(r[:noteMaxRunes])
	}
	return text
}

// wordCard draws the open card, anchored to the clicked word. It closes when
// the word is no longer on screen (another sentence plays, the list
// scrolled, another page) or on a click elsewhere or Escape.
func (a *app) wordCard(c *ui.Context) {
	target, anchored := a.lookup.target, a.lookup.anchored
	a.lookup.anchored = false
	if target == nil {
		return
	}
	if !anchored {
		a.lookup.target = nil
		return
	}
	open := true
	ui.PopoverBase(c.Key("word-card"), c.Resolve(a.lookup.anchor), &open, func(panel ui.Element) {
		panel.Width(wordCardWidth).Padding(space4).Margin(space2, 0, 0, 0).Background(canvas).Border(1, line).Radius(radiusCard).Shadow(0, 8, 24, 0, shadowOf(.12))
		if target.expr != nil {
			a.expressionCardBody(c, target)
		} else {
			a.wordCardBody(c, target)
		}
	})
	if !open {
		a.lookup.target = nil
	}
}

func (a *app) expressionCardBody(c *ui.Context, target *wordTarget) {
	expr := *target.expr
	if expr.Meaning == "" {
		if d := a.dictionary(); d != nil {
			entry, _ := d.Lookup(expr.Text)
			expr.Meaning = entry.Meaning
		}
	}
	ui.Column(c.Key("expression-card")).FillWidth().Gap(space3).Children(func() {
		ui.Scroll(c.Key("expression-details")).FillWidth().MaxHeight(280).Children(func() {
			ui.Column(c).FillWidth().Gap(space2).Children(func() {
				ui.Text(c, expr.Text).FillWidth().FontSize(fontHeading).Bold().TextColor(expressionMark.fg)
				if expr.Meaning == "" {
					note(c, "暂无释义")
				} else {
					ui.Text(c, expr.Meaning).FillWidth().FontSize(fontBody).LineHeight(lineHeight)
				}
				if expr.Usage != "" {
					note(c, expr.Usage).FillWidth()
				}
				if expr.Example != "" {
					divider(c)
					ui.Text(c, expr.Example).FillWidth().FontSize(fontBody).LineHeight(lineHeight)
					if expr.ExampleZH != "" {
						note(c, expr.ExampleZH).FillWidth()
					}
				}
			})
		})
		if dict.WordPart(nil, target.token, "", a.level()).Word {
			button(c, "lookup-single-word", "查单词 "+target.token, "", secondaryButton).OnClick(func() {
				a.openWord(target.key, target.token, target.segment, nil)
			})
		}
	})
}

func (a *app) wordCardBody(c *ui.Context, target *wordTarget) {
	var entry dict.Entry
	var found bool
	if d := a.dictionary(); d != nil {
		entry, found = d.Lookup(target.token)
	}
	lemma := target.token
	if found {
		lemma = entry.Lemma
	}
	id := strings.ToLower(lemma)
	book := a.words()
	saved, isSaved := book.Words[id]
	_, known := book.Known[id]

	ui.Column(c).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, lemma).FontSize(fontHeading).LetterSpacing(trackingFor(fontHeading, lemma)).Bold().SingleLine()
			ui.Box(c).Grow(1)
			if a.canSpeak() {
				loading, playing := a.wordAudioState(id, false)
				label := "读单词"
				if playing {
					label = "停止朗读"
				}
				audioIconButton(c, "word-say", label, heightControl, loading, playing, func() {
					a.speakWord(id, lemma)
				}).Margin(0, -space2, 0, 0)
			}
		})
		if entry.IPA != "" || entry.CEFR != "" {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Margin(2, 0, 0, 0).Children(func() {
				if entry.IPA != "" {
					ui.Text(c, "/"+entry.IPA+"/").FontSize(fontSmall).TextColor(muted).SingleLine()
				}
				if entry.CEFR != "" {
					cefrBadge(c, entry.CEFR)
				}
			})
		}
		if found {
			senseList(c, entry.Meaning)
			exampleList(c, entry.Examples)
		} else {
			ui.Column(c.Key("word-missing")).FillWidth().Gap(space2).Margin(space3, 0, 0, 0).Children(func() {
				note(c, "词典里没有这个词")
				if a.dictPack.running {
					note(c, "扩展词库下载中…")
				} else if _, installed := a.extDictPath(); installed {
					if !dict.ExtensionReady() {
						note(c, "正在载入扩展词库…")
					}
				} else if button(c, "word-download-ext-dict", "下载扩展词库", "download", secondaryButton).Clicked() {
					a.lookup.target = nil
					a.settingsReveal = "ext-dict"
					a.openSettings(settingsLearn)
				}
			})
		}
		a.sentenceNote(c, id, target, saved.Context)
		a.cardActions(c, id, entry, target, isSaved, known)
	})
}

// cefrBadge is a word's CEFR level, a quiet tag beside its phonetic: text on
// the neutral well, so that it reads the same in every theme.
func cefrBadge(c *ui.Context, level string) {
	ui.Box(c.Key("cefr")).Padding(1, space1+1).Background(well).Radius(space1).Label("CEFR " + level).Children(func() {
		ui.Text(c, level).FontSize(fontCaption).Bold().TextColor(muted).SingleLine()
	})
}

// senseList draws a meaning's lines, the part of speech and the register or
// domain label set apart.
func senseList(c *ui.Context, meaning string) {
	ui.Column(c).FillWidth().Gap(2).Margin(space3, 0, 0, 0).Children(func() {
		for _, s := range dict.Senses(meaning) {
			var spans []ui.Span
			if s.Pos != "" {
				spans = append(spans, ui.Span{Text: s.Pos + "  ", Italic: true, Color: muted, Size: fontSmall})
			}
			if s.Label != "" {
				spans = append(spans, ui.Span{Text: s.Label + "  ", Color: muted, Size: fontSmall})
			}
			spans = append(spans, ui.Span{Text: s.Text})
			ui.RichText(c, spans...).FillWidth().FontSize(fontBody).LineHeight(lineHeight)
		}
	})
}

// exampleList draws the dictionary's bilingual examples under the senses: the
// English sentence, and its Chinese quieter below it.
func exampleList(c *ui.Context, examples []dict.Example) {
	if len(examples) == 0 {
		return
	}
	ui.Column(c.Key("word-examples")).FillWidth().Gap(space2).Margin(space3, 0, 0, 0).Children(func() {
		divider(c)
		for i, ex := range examples {
			ui.Column(c.Key(fmt.Sprintf("word-example-%d", i))).FillWidth().Gap(2).Children(func() {
				ui.Text(c, ex.En).FillWidth().FontSize(fontSmall).LineHeight(lineHeight)
				ui.Text(c, ex.Zh).FillWidth().FontSize(fontSmall).LineHeight(lineHeight).TextColor(muted)
			})
		}
	})
}

// sentenceNote is the box "在这句里": the model's reading of the word in its
// sentence, a placeholder while it comes, or a note that it did not.
func (a *app) sentenceNote(c *ui.Context, id string, target *wordTarget, savedContext string) {
	var body func()
	switch n := a.lookup.notes[noteKey(id, target.segment)]; {
	case savedContext != "":
		body = func() { ui.Text(c, savedContext).FillWidth().FontSize(fontSmall).LineHeight(lineHeight) }
	case !a.prefs.WordAI || n == nil:
		return
	case n.state == noteReady:
		body = func() { ui.Text(c, n.text).FillWidth().FontSize(fontSmall).LineHeight(lineHeight) }
	case n.state == noteFailed:
		body = func() { note(c, "暂时没能解释，稍后再试") }
	default:
		body = func() {
			ui.Box(c.Key("word-note-skeleton")).FillWidth().Height(12).Margin(space1, 0, 0, 0).Background(well).Radius(space1)
		}
	}
	ui.Column(c).FillWidth().Gap(2).Padding(space3, space3).Margin(space3, 0, 0, 0).Background(surface).Radius(radiusControl).Children(func() {
		ui.Text(c, "在这句里").FontSize(fontCaption).Bold().TextColor(muted)
		body()
	})
}

// cardActions are the card's footer: say the word is known, or save it.
func (a *app) cardActions(c *ui.Context, id string, entry dict.Entry, target *wordTarget, isSaved, known bool) {
	ui.Row(c).FillWidth().Gap(space2).Justify(ui.End).AlignItems(ui.Center).Margin(space3+space1/2, 0, 0, 0).Children(func() {
		if isSaved {
			if button(c, "word-in-book", "已在生词本", "check", secondaryButton).Clicked() {
				a.lookup.target = nil
				a.openCollection(collectWords)
			}
			return
		}
		if known {
			if button(c, "word-unknow", "已认识", "check", secondaryButton).Clicked() {
				a.words().Unknow(id)
				a.saveWords()
			}
		} else if button(c, "word-know", "认识", "", secondaryButton).Clicked() {
			a.words().Know(id, time.Now())
			a.saveWords()
			a.lookup.target = nil
		}
		if button(c, "word-save", "加入生词本", "plus", primaryButton).Height(heightControl).Clicked() {
			a.saveWord(id, entry, target)
		}
	})
}

// saveWord adds the word with the sentence it was met in.
func (a *app) saveWord(id string, entry dict.Entry, target *wordTarget) {
	w := wordbook.Word{
		ID: id, Word: target.token, IPA: entry.IPA, Meaning: entry.Meaning, Tag: entry.Label(),
		Sentence: target.segment.Text, SentenceZh: target.segment.Translation,
		Start: target.segment.Start, End: target.segment.End,
	}
	if n := a.lookup.notes[noteKey(id, target.segment)]; n != nil && n.state == noteReady {
		w.Context = n.text
	}
	if item := a.item(); item != nil {
		w.EpisodeID, w.EpisodeTitle = item.Episode.ID, item.Episode.Title
	}
	a.words().Save(w, time.Now())
	a.saveWords()
}
