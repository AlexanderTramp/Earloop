package desktop

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"earloop/internal/assistant"
	"earloop/internal/dict"
	"earloop/internal/providers"
	"earloop/internal/study"
	"earloop/internal/wordbook"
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
	audio    *wordAudio
	book     *wordbook.Book
	dictAsk  bool
	target   *wordTarget
	anchor   ui.Handle // the clicked word in this frame's tree
	anchored bool
	notes    map[string]*wordNote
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
	if !lookup && karaoke < 0 {
		style(ui.Text(c, seg.Text))
		return
	}
	d, level := a.dictionary(), a.level()
	book := a.words()
	line := ui.RichText(c)
	style(line)
	line.Children(func() {
		gap := func(text string, previous int) {
			if text == "" {
				return
			}
			mark := ui.Text(c, text)
			if karaoke >= 0 && previous > karaoke {
				mark.TextColor(withAlpha(ink, karaokeUpcoming))
			}
		}
		spans := study.SpokenWordSpans(seg.Text)
		last := 0
		for index, span := range spans {
			start, end := span[0], span[1]
			gap(seg.Text[last:start], index-1)
			last = end
			key := fmt.Sprintf("word-%s-%s-%d", scope, seg.ID, start)
			word := ui.Text(c.Key(key), seg.Text[start:end])
			karaokeWord(word, index, karaoke)
			// Punctuation hugs the word before it, so a word it follows
			// keeps only a sliver of right-hand room: its capsule still
			// breathes, and the mark sits near the word instead of a
			// full padding's width away.
			if karaoke >= 0 && end < len(seg.Text) {
				if r, _ := utf8.DecodeRuneInString(seg.Text[end:]); !unicode.IsSpace(r) && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
					word.Padding(0, karaokePunctuationRoom, 0, karaokeWordPadding)
				}
			}
			if !lookup {
				continue
			}
			part := dict.WordPart(d, seg.Text[start:end], seg.Text[:start], level)
			if !part.Word {
				continue
			}
			word.Cursor(ui.CursorPointer)
			open := a.lookup.target != nil && a.lookup.target.key == key
			_, saved := book.Words[part.Lemma]
			_, known := book.Known[part.Lemma]
			// The word being read keeps its capsule: a saved or hovered word
			// takes the same rounded shape, but neither covers the reading.
			reading := index == karaoke
			switch {
			case open:
				word.Background(accent).TextColor(onAccent).Radius(radiusControl)
			case saved && !reading:
				word.Background(pressed).Radius(radiusControl)
			case part.New && a.prefs.MarkNew && !known:
				word.DottedUnderline().DecorationColor(ink)
			}
			if !open && !reading && word.Hovered() {
				word.Background(well).Radius(radiusControl)
			}
			if word.Clicked() {
				a.openWord(key, part.Text, seg)
				open = true
			}
			if open {
				word.Bind(&a.lookup.anchor)
				a.lookup.anchored = true
			}
		}
		gap(seg.Text[last:], len(spans)-1)
	})
}

// karaokeUpcoming is how much of the text colour a word still to come keeps.
// The muted colour was too close to the text colour to tell the two apart at a
// glance; this fades the word towards the page instead, in any palette.
const karaokeUpcoming float32 = .4

// karaokeWordPadding is the room reserved at both sides of every word of
// the sentence being read. It is there whether or not the word is the one
// being said, so the capsule never takes room when it appears and the line
// does not shift as it moves; the padding is also the capsule's own
// breathing room and the gap that keeps it clear of the words around it.
const karaokeWordPadding float32 = 5

// karaokePunctuationRoom is the smaller right-hand room of a word that
// punctuation follows: enough for its capsule to breathe, little enough
// that the mark still reads as part of the word.
const karaokePunctuationRoom float32 = 4

// karaokeWord colours a word by how far the sentence has been read: words
// already said keep the text colour, those still to come are faded, and the
// one being said sits in a rounded accent capsule with white text, so it
// reads at a glance on the canvas and on the current sentence's tint alike.
// The colour eases over a moment, so the voice seems to sweep across the
// line.
func karaokeWord(word ui.Element, index, current int) {
	if current < 0 {
		return
	}
	word.Transition(colorTransition).Padding(0, karaokeWordPadding)
	switch {
	case index == current:
		word.Background(accent).TextColor(onAccent).Radius(radiusControl)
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
	return study.SpokenWordIndex(seg.Text, seg.Start, seg.End, pos)
}

// karaokeStartSlack is how close to a sentence's start, in seconds, a paused
// player still counts as not having read anything of it.
const karaokeStartSlack = .05

// openWord shows the card of a clicked word. The video pauses, or the line
// would change under the card.
func (a *app) openWord(key, token string, seg study.Segment) {
	if a.player != nil {
		a.player.Pause()
	}
	a.lookup.target = &wordTarget{key: key, token: token, segment: seg}
	a.requestNote(token, seg)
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
	if !ok {
		return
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
		result, err = a.generateText(provider, model, request, tidyNote)
	}, func() {
		if err != nil || result.Text == "" {
			note.state = noteFailed
			return
		}
		note.state, note.text = noteReady, result.Text
		if u := result.Usage; u.Prompt+u.Completion > 0 {
			a.recordUsage(provider, model, providers.TaskExplain, u.Prompt, u.Completion)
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
		a.wordCardBody(c, target)
	})
	if !open {
		a.lookup.target = nil
	}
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
			note(c, "词典里没有这个词").Margin(space3, 0, 0, 0)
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
