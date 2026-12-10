package desktop

import (
	"fmt"
	"strings"
	"unicode"

	"earloop/internal/grammar"
	"github.com/egoist/mygo/ui"
)

// The marked-up sentence follows the look of Read Frog's sentence analysis:
// a clause is tinted and opens with a small chip naming it; the subject has a
// line under it, the object a heavier one, the complement dots, the predicate
// a blue wave; the word a clause opens with is set apart; what makes a span
// hard is named after it in red. Colour is used here and only here: the
// analysis marks roles, and the colours are what tells them apart.
var (
	grammarGreen = ui.Hex("#177A53") // clauses and their chips
	grammarBlue  = ui.Hex("#315A97") // predicates
	grammarRed   = ui.Hex("#C43D27") // what is hard
	grammarFaded = ui.Hex("#8F8B84") // breaks, modifiers and the rest
	grammarSlate = ui.Hex("#6E6A62") // the lines under subject, object and complement

	// grammarTints are the fills of a clause, one for each level of nesting.
	grammarTints = []ui.Color{ui.RGBA(23, 122, 83, .08), ui.RGBA(23, 122, 83, .11), ui.RGBA(23, 122, 83, .13)}
	// grammarOpener is the fill of the word that opens a clause.
	grammarOpener = ui.RGBA(23, 122, 83, .2)
)

// connectorMaxRunes is the longest connector that is set apart like a word on
// its own; a longer one ("as soon as") is underlined.
const connectorMaxRunes = 18

// markContext is what the spans around a piece of the sentence say about it.
type markContext struct {
	clauses int    // how many clauses it is in
	role    string // the role whose line goes under it
	long    bool   // the role is a modifier of three words or more
	opener  bool   // it is a short connector
	tip     string // what the pointer says over it
}

// sentenceView draws a sentence and its annotations into a RichText.
type sentenceView struct {
	runes          []rune
	trunk, slashes bool
	spans          int
	words          int  // words since the last break
	last           rune // the last letter drawn
	breakWanted    int  // 1 for a slash, 2 for two, before the next word
	afterOpen      bool // the last thing drawn was the start of an annotation
	lastTag        string
}

// drawSentence puts the sentence, marked up, in a line of rich text.
func (a *app) drawSentence(c *ui.Context, sentence string, marks []grammar.Annotation) {
	v := &sentenceView{runes: []rune(sentence), trunk: a.grammar.trunkOnly, slashes: a.grammar.slashes, words: 2, last: '.'}
	line := ui.RichText(c.Key("grammar-sentence")).FillWidth().FontSize(fontHeading).LetterSpacing(trackingFor(fontHeading, sentence)).LineHeight(2).TextAlign(ui.Center)
	line.Children(func() { v.walk(c, 0, len(v.runes), grammar.Tree(marks), markContext{}) })
}

// walk draws the runes from..to, with the annotations kids inside them.
func (v *sentenceView) walk(c *ui.Context, from, to int, kids []*grammar.Node, ctx markContext) {
	pos := from
	for _, kid := range kids {
		v.text(c, string(v.runes[pos:kid.Start]), ctx)
		v.annotation(c, kid, ctx)
		pos = kid.End
	}
	v.text(c, string(v.runes[pos:to]), ctx)
}

// annotation draws one marked span.
func (v *sentenceView) annotation(c *ui.Context, n *grammar.Node, outer markContext) {
	ctx := outer
	ctx.tip = tooltipFor(n.Annotation)
	long := n.Modifier() && n.Words() >= 3
	switch {
	case n.Clause():
		v.wantBreak(2)
		v.chip(c, n.Annotation)
		if v.trunk {
			v.raw(c, " …", grammarFaded, false)
			v.wantBreak(2)
			return
		}
		ctx.clauses++
		ctx.role, ctx.long, ctx.opener = "", false, false
	case n.Modifier() && v.trunk:
		v.text(c, "…", markContext{})
		return
	default:
		if long {
			v.wantBreak(1)
		}
		if n.Type == "connector" && !v.afterOpen {
			v.wantBreak(1)
		}
		ctx.role, ctx.long = n.Type, long
		ctx.opener = n.Type == "connector" && len([]rune(n.Text)) <= connectorMaxRunes
	}
	v.afterOpen = true
	if n.Type == "appositive" && !n.Clause() {
		v.raw(c, "[", grammarFaded, false)
	}
	v.walk(c, n.Start, n.End, n.Kids, ctx)
	if n.Type == "appositive" && !n.Clause() {
		v.raw(c, "]", grammarFaded, false)
	}
	v.tag(c, n.Annotation)
	v.afterOpen = false
	switch {
	case n.Clause():
		v.wantBreak(2)
	case long:
		v.wantBreak(1)
	}
}

// chip is the small name that opens a clause.
func (v *sentenceView) chip(c *ui.Context, a grammar.Annotation) {
	v.flushBreak(c, "")
	label := " " + a.Label() + " "
	if a.Hard() {
		label += "★ "
	}
	ui.Text(v.key(c), label).FontSize(fontCaption).Bold().TextColor(grammarGreen).TextBackground(canvas).Tooltip(tooltipFor(a))
	v.afterOpen = true
}

// tag names, after a span, what makes it hard, or else the form it takes.
func (v *sentenceView) tag(c *ui.Context, a grammar.Annotation) {
	text, color := a.Difficulty(), grammarRed
	if text == "" && !a.Clause() {
		switch {
		case a.Type == "adverbial" && grammar.SenseLabel(a.Sense) != "":
			text, color = grammar.SenseLabel(a.Sense), grammarFaded
		case grammar.FormLabel(a.Form) != "":
			text, color = grammar.FormLabel(a.Form), grammarFaded
		}
	}
	if text == "" || text == v.lastTag {
		return
	}
	v.lastTag = text
	if a.Type == "predicate" && !a.Hard() {
		color = grammarBlue
	}
	if a.Hard() {
		text += "★"
	}
	v.raw(c, " "+text+" ", color, true)
}

// wantBreak asks for a slash, or two, before the next word.
func (v *sentenceView) wantBreak(level int) { v.breakWanted = max(v.breakWanted, level) }

// flushBreak draws the wanted slash before next, unless the last stretch had
// fewer than two words or ended in punctuation.
func (v *sentenceView) flushBreak(c *ui.Context, next string) {
	// A break never goes before punctuation: it waits for the next word.
	if r := []rune(strings.TrimSpace(next)); len(r) > 0 && unicode.IsPunct(r[0]) {
		return
	}
	level := v.breakWanted
	v.breakWanted = 0
	if !v.slashes || level == 0 || v.words < 2 || unicode.IsPunct(v.last) {
		return
	}
	v.words = 0
	ui.Text(v.key(c), " "+strings.Repeat("/", level)+" ").FontSize(fontBody).TextColor(grammarFaded)
}

// text draws a stretch of the sentence in the style its context gives it.
func (v *sentenceView) text(c *ui.Context, s string, ctx markContext) {
	if strings.TrimSpace(s) == "" {
		if s != "" {
			ui.Text(c, s)
		}
		return
	}
	v.flushBreak(c, s)
	t := ui.Text(v.key(c), s).UnderlineOffset(4).DecorationThickness(1.4)
	if ctx.clauses > 0 {
		t.TextBackground(grammarTints[min(ctx.clauses, len(grammarTints))-1])
	}
	switch {
	case ctx.opener:
		t.Bold().TextColor(grammarGreen).TextBackground(grammarOpener)
	case ctx.role == "connector":
		t.TextColor(grammarGreen).Underline().DecorationColor(grammarGreen)
	case ctx.role == "subject":
		t.Underline().DecorationColor(grammarSlate)
	case ctx.role == "object":
		t.Underline().DecorationColor(grammarSlate).DecorationThickness(2.6)
	case ctx.role == "complement":
		t.DottedUnderline().DecorationColor(grammarSlate)
	case ctx.role == "predicate":
		t.WavyUnderline().DecorationColor(grammarBlue).TextColor(grammarBlue)
	case ctx.long:
		t.DottedUnderline().DecorationColor(grammarFaded)
	}
	if ctx.tip != "" {
		t.Tooltip(ctx.tip)
	}
	v.words += len(strings.Fields(s))
	v.last = lastLetter(s, v.last)
	v.afterOpen = false
}

// raw draws a small mark that is no part of the sentence: a slash, a bracket,
// a tag.
func (v *sentenceView) raw(c *ui.Context, s string, color ui.Color, bold bool) {
	t := ui.Text(v.key(c), s).FontSize(fontCaption).TextColor(color)
	if bold {
		t.Bold()
	}
}

// key names the next span, which a tooltip needs.
func (v *sentenceView) key(c *ui.Context) *ui.Context {
	v.spans++
	return c.Key(fmt.Sprintf("grammar-span-%d", v.spans))
}

// lastLetter is the last character of s that is not a space, or last.
func lastLetter(s string, last rune) rune {
	for _, r := range strings.TrimRight(s, " ") {
		last = r
	}
	return last
}

// tooltipFor is what the pointer says over a marked span.
func tooltipFor(a grammar.Annotation) string {
	lines := []string{a.Label()}
	if a.Head != "" {
		lines[0] += " → " + a.Head
	}
	if d := a.Difficulty(); d != "" {
		lines = append(lines, "★ "+d)
	}
	if a.Restore != "" {
		lines = append(lines, "还原："+a.Restore)
	}
	if a.Note != "" {
		lines = append(lines, a.Note)
	}
	return strings.Join(lines, "\n")
}
