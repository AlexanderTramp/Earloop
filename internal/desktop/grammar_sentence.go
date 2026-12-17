package desktop

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"earloop/internal/grammar"
	"github.com/egoist/mygo/ui"
)

// The marked-up sentence uses ink-style marks native to the grammar pane:
// blue single line for the subject, red double line for the predicate, green
// highlighter for the object, purple brackets for an attributive clause and
// orange brackets for a cause adverbial clause. The other roles keep their
// quieter marks. Colour is used here and only here for the analysis roles.
var (
	grammarGreen = ui.Hex("#177A53") // clauses, chips and connectors
	grammarBlue  = ui.Hex("#315A97") // kept for the grammar legend and old themes
	grammarRed   = ui.Hex("#C43D27") // what is hard
	grammarFaded = ui.Hex("#8F8B84") // breaks, modifiers and punctuation
	grammarSlate = ui.Hex("#6E6A62") // complement dots

	grammarSubject      = ui.Hex("#2E5FA8")
	grammarPredicate    = ui.Hex("#C43D27")
	grammarObject       = ui.Hex("#1F8A4C")
	grammarObjectWash   = ui.RGBA(52, 168, 98, .24)
	grammarClausePurple = ui.Hex("#7A4DB3")
	grammarClauseOrange = ui.Hex("#C46A12")

	// grammarTints are the fills of a clause, one for each level of nesting.
	grammarTints = []ui.Color{ui.RGBA(23, 122, 83, .08), ui.RGBA(23, 122, 83, .11), ui.RGBA(23, 122, 83, .13)}
	// grammarOpener is the fill of the word that opens a clause.
	grammarOpener = ui.RGBA(23, 122, 83, .2)
)

const (
	connectorMaxRunes      = 18
	sentencePadX           = float32(24)
	sentencePadTop         = float32(10)
	sentencePadBottom      = float32(18)
	sentenceLineHeight     = float32(2.4)
	sentenceFallbackWidth  = float32(420)
	sentenceArrowDuration  = 520 * time.Millisecond
	sentenceArrowMainShare = float32(.80)
	bracketGap             = float32(8)
	bracketTick            = float32(6)
	bracketPadY            = float32(3.5)
	bracketBulge           = float32(1.6)
)

// roughStyle carries the hand-drawn parameters. Ink uses roughness 1.5,
// bowing 1 and two passes; the highlighter is much rougher at 3.
type roughStyle struct {
	roughness  float32
	bowing     float32
	iterations int
}

var (
	inkRoughStyle    = roughStyle{roughness: 1.5, bowing: 1, iterations: 2}
	markerRoughStyle = roughStyle{roughness: 3, bowing: 1, iterations: 2}
)

type roughPoint struct{ x, y float32 }

type roughCurve struct {
	p0, c1, c2, p3 roughPoint
}

// roughRandom is a stable splitmix64 stream: every redraw of a mark gets the
// same wobble, and the two passes get different values.
type roughRandom struct{ state uint64 }

func newRoughRandom(seed uint64) *roughRandom {
	if seed == 0 {
		seed = 0x9e3779b97f4a7c15
	}
	return &roughRandom{state: seed}
}

func (r *roughRandom) next() float64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z ^= z >> 31
	return float64(z>>11) / float64(1<<53)
}

func (r *roughRandom) signed() float32 { return float32(r.next()*2 - 1) }

func roughPassSeed(seed uint64, pass int) uint64 {
	return seed + uint64(pass+1)*0x9e3779b97f4a7c15
}

func roughSeed(key string, values ...float32) uint64 {
	h := uint64(1469598103934665603)
	mix := func(b byte) {
		h ^= uint64(b)
		h *= 1099511628211
	}
	for i := 0; i < len(key); i++ {
		mix(key[i])
	}
	for _, v := range values {
		bits := math.Float32bits(v)
		for i := 0; i < 4; i++ {
			mix(byte(bits >> (8 * i)))
		}
	}
	return h
}

// grammarInkState is the hovered and pinned relation of the sentence pane.
type grammarInkState struct {
	sentence, sig            string
	hoverID, pinID, activeID string
	start                    time.Time
}

func (s *grammarInkState) reset(sentence, sig string, now time.Time) {
	if s.sentence == sentence && s.sig == sig {
		return
	}
	*s = grammarInkState{sentence: sentence, sig: sig, start: now}
}

// markContext is what the spans around a piece of the sentence say about it.
type markContext struct {
	clauses       int      // how many clauses it is in
	role          string   // the role whose line goes under it
	long          bool     // the role is a modifier of three words or more
	opener        bool     // it is a short connector
	bracketClause bool     // inside an attributive or cause clause
	clauseColor   ui.Color // the ink colour of an enclosing bracketed clause
}

type inkMeta struct {
	role    string
	long    bool
	opener  bool
	clauses int
}

type inkRawMark struct {
	annotation grammar.Annotation
	start, end int // display rune range
}

type inkBuilder struct {
	runes          []rune
	spans          []ui.Span
	metas          []inkMeta
	runeDisp       []int // original rune -> display rune, -1 when hidden
	nRunes         int
	track          float32
	trunk, slashes bool
	words          int
	last           rune
	breakWanted    int
	afterOpen      bool
	lastTag        string
	marks          []inkRawMark
}

// clearGrammarInk drops the hovered and pinned relation when the pane moves to
// another sentence.
func (a *app) clearGrammarInk() { a.grammar.ink = grammarInkState{} }

// drawSentence puts the sentence, marked up with native ink strokes, in the
// grammar pane. It shows a Chinese relation hint under a pinned link.
func (a *app) drawSentence(c *ui.Context, sentence string, marks []grammar.Annotation) {
	sig := sentenceMarkSig(marks)
	now := c.Now()
	a.grammar.ink.reset(sentence, sig, now)

	ui.Column(c.Key("grammar-sentence-wrap")).FillWidth().AlignItems(ui.Center).Gap(space1).Children(func() {
		box := ui.Box(c.Key("grammar-sentence")).FillWidth()
		width := box.LayoutBounds().W
		if width <= 0 {
			width = sentenceFallbackWidth
		}
		content := max(width-2*sentencePadX, 120)
		doc := buildSentenceDoc(sentence, marks, a.grammar.trunkOnly, a.grammar.slashes, content, width)
		box.Height(doc.height).Label(sentence)

		hovered := box.Hovered()
		st := &a.grammar.ink
		if !hovered && st.hoverID != "" {
			st.hoverID = ""
		}
		if m := doc.find(st.hoverID); m == nil {
			st.hoverID = ""
		}
		if m := doc.find(st.pinID); m == nil {
			st.pinID = ""
		}
		activeID := ""
		if m := doc.find(st.pinID); m != nil && m.interactive {
			activeID = m.id
		} else if m := doc.find(st.hoverID); m != nil && m.interactive {
			activeID = m.id
		}
		if st.activeID != activeID {
			st.activeID, st.start = activeID, now
		}
		active := doc.find(st.activeID)
		if active != nil && !active.interactive {
			active = nil
		}
		pinned := doc.find(st.pinID)
		if pinned != nil && !pinned.interactive {
			pinned = nil
		}
		if hoveredMark := doc.find(st.hoverID); hoveredMark != nil {
			box.Tooltip(tooltipFor(hoveredMark.annotation))
		}
		reduce := c.Preferences().ReduceMotion
		start := st.start
		doc.setActive(active)
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			doc.paint(p, r, active, start, reduce)
		})
		box.HandleInput(doc.input(st))
		if pinned != nil {
			ui.Text(c.Key("grammar-relation"), relationHint(pinned.annotation, sentence)).FontSize(fontSmall).Bold().TextColor(ink).TextAlign(ui.Center)
		}
	})
}

func sentenceMarkSig(marks []grammar.Annotation) string {
	var b strings.Builder
	for _, m := range marks {
		fmt.Fprintf(&b, "%d:%d:%s:%s:%s:%s:%d:%d:%s:%d:%d:%d:%d:%d;",
			m.Start, m.End, m.Text, m.Type, m.Form, m.Sense, m.Depth,
			m.HeadOccurrence, m.Antecedent, m.AntecedentOccurrence,
			m.TargetStart, m.TargetEnd, int(m.Relation), m.Occurrence)
	}
	return b.String()
}

func (b *inkBuilder) add(text string, sp ui.Span, meta inkMeta) {
	if text == "" {
		return
	}
	if sp.Size == 0 {
		sp.Size = fontHeading
	}
	if sp.LetterSpacing == 0 {
		sp.LetterSpacing = b.track
	}
	sp.Text = text
	b.spans = append(b.spans, sp)
	count := utf8RuneCount(text)
	b.nRunes += count
	for range count {
		b.metas = append(b.metas, meta)
	}
}

func utf8RuneCount(s string) int {
	n := 0
	for range s {
		n++
	}
	return n
}

func (b *inkBuilder) original(from, to int, ctx markContext) {
	if from >= to {
		return
	}
	base := b.nRunes
	for i := from; i < to; i++ {
		if i < len(b.runeDisp) {
			b.runeDisp[i] = base + (i - from)
		}
	}
	s := string(b.runes[from:to])
	if strings.TrimSpace(s) == "" {
		b.add(s, ui.Span{Size: fontHeading}, inkMeta{})
		return
	}
	b.flushBreak(s)
	sp := ui.Span{Size: fontHeading}
	if ctx.clauses > 0 && !ctx.bracketClause {
		sp.Background = grammarTints[min(ctx.clauses, len(grammarTints))-1]
	}
	switch {
	case ctx.opener && ctx.bracketClause:
		sp.Weight, sp.Color = 700, ctx.clauseColor
	case ctx.opener:
		sp.Weight, sp.Color, sp.Background = 600, grammarGreen, grammarOpener
	case ctx.role == "connector":
		sp.Color, sp.Underline = grammarGreen, true
		sp.DecorationColor, sp.DecorationThickness, sp.UnderlineOffset = grammarGreen, 1.4, 4
	case ctx.role == "complement":
		sp.DottedUnderline, sp.DecorationColor, sp.DecorationThickness, sp.UnderlineOffset = true, grammarSlate, 1.4, 4
	case ctx.role == "subject", ctx.role == "predicate", ctx.role == "object":
		// Drawn as hand-inked strokes after the text layout.
	case ctx.long:
		sp.DottedUnderline, sp.DecorationColor, sp.DecorationThickness, sp.UnderlineOffset = true, grammarFaded, 1.2, 4
	}
	b.add(s, sp, inkMeta{role: ctx.role, long: ctx.long, opener: ctx.opener, clauses: ctx.clauses})
	b.words += len(strings.Fields(s))
	b.last = lastLetter(s, b.last)
	b.afterOpen = false
}

func (b *inkBuilder) raw(s string, sp ui.Span, meta inkMeta) {
	sp.Text = s
	b.add(s, sp, meta)
}

// walk draws the runes from..to, with the annotations kids inside them.
func (b *inkBuilder) walk(from, to int, kids []*grammar.Node, ctx markContext) {
	pos := from
	for _, kid := range kids {
		b.original(pos, kid.Start, ctx)
		b.annotation(kid, ctx)
		pos = kid.End
	}
	b.original(pos, to, ctx)
}

// annotation draws one marked span.
func (b *inkBuilder) annotation(n *grammar.Node, outer markContext) {
	ctx := outer
	long := n.Modifier() && n.Words() >= 3
	bracket := bracketedClause(n.Annotation)
	switch {
	case n.Clause():
		b.wantBreak(2)
		if bracket {
			b.flushBreak("")
		} else {
			b.chip(n.Annotation)
		}
		if b.trunk {
			b.raw(" …", ui.Span{Size: fontCaption, Color: grammarFaded}, inkMeta{})
			b.wantBreak(2)
			b.afterOpen = false
			return
		}
		ctx.clauses++
		ctx.role, ctx.long, ctx.opener = "", false, false
		ctx.bracketClause = bracket
		ctx.clauseColor = ui.Color{}
		if bracket {
			ctx.clauseColor = clauseInkColor(n.Annotation)
		}
	case n.Modifier() && b.trunk:
		b.add("…", ui.Span{Size: fontHeading}, inkMeta{})
		b.afterOpen = false
		return
	default:
		if long {
			b.wantBreak(1)
		}
		if n.Type == "connector" && !b.afterOpen {
			b.wantBreak(1)
		}
		ctx.role, ctx.long = n.Type, long
		ctx.opener = n.Type == "connector" && len([]rune(n.Text)) <= connectorMaxRunes
	}
	b.afterOpen = true
	if n.Type == "appositive" && !n.Clause() {
		b.raw("[", ui.Span{Size: fontCaption, Color: grammarFaded}, inkMeta{})
	}
	if bracket && !b.trunk && n.Start > 0 && unicode.IsSpace(b.runes[n.Start-1]) {
		b.raw("\u2002\u2009", ui.Span{Size: fontHeading}, inkMeta{})
	}
	start := b.nRunes
	b.walk(n.Start, n.End, n.Kids, ctx)
	end := b.nRunes
	if bracket && !b.trunk && n.End < len(b.runes) {
		switch next := b.runes[n.End]; {
		case unicode.IsSpace(next):
			b.raw("\u2002\u2009", ui.Span{Size: fontHeading}, inkMeta{})
		case unicode.IsPunct(next):
			b.raw("\u2002\u2009", ui.Span{Size: fontHeading}, inkMeta{})
		}
	}
	if n.Type == "appositive" && !n.Clause() {
		b.raw("]", ui.Span{Size: fontCaption, Color: grammarFaded}, inkMeta{})
	}
	if end > start {
		b.marks = append(b.marks, inkRawMark{annotation: n.Annotation, start: start, end: end})
	}
	b.tag(n.Annotation)
	b.afterOpen = false
	switch {
	case n.Clause():
		b.wantBreak(2)
	case long:
		b.wantBreak(1)
	}
}

// chip is the small name that opens a clause.
func (b *inkBuilder) chip(a grammar.Annotation) {
	b.flushBreak("")
	label := " " + a.Label() + " "
	if a.Hard() {
		label += "★ "
	}
	b.raw(label, ui.Span{Size: fontCaption, Weight: 600, Color: grammarGreen, Background: canvas}, inkMeta{})
	b.afterOpen = true
}

// tag names, after a span, what makes it hard, or else the form it takes.
func (b *inkBuilder) tag(a grammar.Annotation) {
	text, color := a.Difficulty(), grammarRed
	if text == "" && !a.Clause() {
		switch {
		case a.Type == "adverbial" && grammar.SenseLabel(a.Sense) != "":
			text, color = grammar.SenseLabel(a.Sense), grammarFaded
		case grammar.FormLabel(a.Form) != "":
			text, color = grammar.FormLabel(a.Form), grammarFaded
		}
	}
	if text == "" || text == b.lastTag {
		return
	}
	b.lastTag = text
	if a.Type == "predicate" && !a.Hard() {
		color = grammarBlue
	}
	if a.Hard() {
		text += "★"
	}
	b.raw(" "+text+" ", ui.Span{Size: fontCaption, Weight: 600, Color: color}, inkMeta{})
}

func (b *inkBuilder) wantBreak(level int) { b.breakWanted = max(b.breakWanted, level) }

func (b *inkBuilder) flushBreak(next string) {
	if r := []rune(strings.TrimSpace(next)); len(r) > 0 && unicode.IsPunct(r[0]) {
		return
	}
	level := b.breakWanted
	b.breakWanted = 0
	if !b.slashes || level == 0 || b.words < 2 || unicode.IsPunct(b.last) {
		return
	}
	b.words = 0
	b.raw(" "+strings.Repeat("/", level)+" ", ui.Span{Size: fontBody, Color: grammarFaded}, inkMeta{})
}

func lastLetter(s string, last rune) rune {
	for _, r := range strings.TrimRight(s, " ") {
		last = r
	}
	return last
}

// sentenceRect is a piece of a display range on one line, in box coordinates.
type sentenceRect struct {
	rect                ui.Rect
	line                int
	baseline            float32
	lineTop, lineBottom float32
	seed                uint64
}

type sentenceMark struct {
	id          string
	annotation  grammar.Annotation
	start, end  int // display rune range
	rects       []sentenceRect
	targetText  string
	interactive bool
	targetRects []sentenceRect
}

// sentenceDoc is the shaped sentence and its mark geometry for one frame.
type sentenceDoc struct {
	layout              *ui.TextLayout
	marks               []sentenceMark
	text                string
	dispRunes           []rune
	utf16               []int
	width, height       float32
	runes               []rune
	runeDisp            []int
	metas               []inkMeta
	objectRects         []sentenceRect
	subjectRects        []sentenceRect
	predicateRects      []sentenceRect
	lineLeft, lineRight float32
	active              *sentenceMark
}

func markID(a grammar.Annotation) string {
	return fmt.Sprintf("%d:%d:%s:%s", a.Start, a.End, a.Type, a.Form)
}

func buildSentenceDoc(sentence string, marks []grammar.Annotation, trunk, slashes bool, contentWidth, boxWidth float32) *sentenceDoc {
	runes := []rune(sentence)
	b := &inkBuilder{
		runes: runes, runeDisp: make([]int, len(runes)), track: trackingFor(fontHeading, sentence),
		trunk: trunk, slashes: slashes, words: 2, last: '.',
	}
	for i := range b.runeDisp {
		b.runeDisp[i] = -1
	}
	b.walk(0, len(runes), grammar.Tree(marks), markContext{})
	var sb strings.Builder
	for _, sp := range b.spans {
		sb.WriteString(sp.Text)
	}
	text := sb.String()
	dispRunes := []rune(text)
	u16 := make([]int, len(dispRunes)+1)
	for i, r := range dispRunes {
		u16[i+1] = u16[i] + utf16.RuneLen(r)
	}
	layout := ui.ShapeRichTextWith(b.spans, ui.Font{Size: fontHeading, LineHeight: sentenceLineHeight}, ui.TextShape{Width: contentWidth, Align: ui.Center})
	_, h := layout.Size()
	doc := &sentenceDoc{
		layout: layout, text: text, dispRunes: dispRunes, utf16: u16,
		width: boxWidth, height: sentencePadTop + h + sentencePadBottom,
		runes: runes, runeDisp: b.runeDisp, metas: b.metas,
	}
	lines := layout.Lines()
	if len(lines) == 0 {
		return doc
	}
	doc.lineLeft, doc.lineRight = math.MaxFloat32, -math.MaxFloat32
	for _, line := range lines {
		left := sentencePadX + line.Rect.X
		right := sentencePadX + line.Rect.X + line.Rect.W
		doc.lineLeft, doc.lineRight = min(doc.lineLeft, left), max(doc.lineRight, right)
	}
	lineAt := func(y float32) int {
		best, bestDist := 0, float32(math.MaxFloat32)
		for i, line := range lines {
			top, bottom := line.Rect.Y, line.Rect.Y+line.Rect.H
			if y >= top && y <= bottom {
				return i
			}
			d := min(abs32(y-top), abs32(y-bottom))
			if d < bestDist {
				best, bestDist = i, d
			}
		}
		return best
	}
	rectsFor := func(ds, de int) []sentenceRect {
		if ds < 0 || de <= ds || de > len(dispRunes) {
			return nil
		}
		sel := layout.SelectionRects(ui.TextInputRange{Start: u16[ds], End: u16[de]})
		out := make([]sentenceRect, 0, len(sel))
		for _, r := range sel {
			if r.W <= 0 {
				continue
			}
			li := lineAt(r.Y + r.H/2)
			line := lines[li]
			top := sentencePadTop + line.Baseline - line.Ascent
			height := line.Ascent + line.Descent
			out = append(out, sentenceRect{
				rect: ui.Rect{X: sentencePadX + r.X, Y: top, W: r.W, H: height}, line: li,
				baseline:   sentencePadTop + line.Baseline,
				lineTop:    sentencePadTop + line.Rect.Y,
				lineBottom: sentencePadTop + line.Rect.Y + line.Rect.H,
			})
		}
		return out
	}
	for _, rm := range b.marks {
		m := sentenceMark{id: markID(rm.annotation), annotation: rm.annotation, start: rm.start, end: rm.end}
		m.rects = rectsFor(rm.start, rm.end)
		if len(m.rects) == 0 {
			continue
		}
		if rm.annotation.HasTarget() {
			ts, te := rm.annotation.TargetStart, rm.annotation.TargetEnd
			ds, de, ok := mapOriginalRange(b.runeDisp, ts, te)
			if ok {
				m.targetRects = rectsFor(ds, de)
			}
			if ts >= 0 && te <= len(runes) && ts < te {
				m.targetText = string(runes[ts:te])
			}
		}
		if len(m.targetRects) > 0 {
			switch rm.annotation.Relation {
			case grammar.RelationAntecedent:
				m.interactive = !rm.annotation.Clause()
			case grammar.RelationHead:
				m.interactive = rm.annotation.Clause()
			}
		}
		doc.marks = append(doc.marks, m)
	}
	for i := range doc.marks {
		m := &doc.marks[i]
		for j := range m.rects {
			m.rects[j].seed = roughSeed("mark:"+m.id, float32(j))
		}
		for j := range m.targetRects {
			m.targetRects[j].seed = roughSeed("target:"+m.id, float32(j))
		}
	}
	doc.subjectRects = doc.rectsForRole("subject", rectsFor)
	doc.predicateRects = doc.rectsForRole("predicate", rectsFor)
	doc.objectRects = doc.rectsForRole("object", rectsFor)
	return doc
}

// rectsForRole collects the line pieces of every run of display runes whose
// effective role is role.
func (d *sentenceDoc) rectsForRole(role string, rectsFor func(int, int) []sentenceRect) []sentenceRect {
	var out []sentenceRect
	for i := 0; i < len(d.metas); {
		if d.metas[i].role != role {
			i++
			continue
		}
		start := i
		for i < len(d.metas) && d.metas[i].role == role {
			i++
		}
		parts := rectsFor(start, i)
		for j := range parts {
			parts[j].seed = roughSeed(role, float32(start), float32(i-start), float32(j))
		}
		out = append(out, parts...)
	}
	return out
}

func mapOriginalRange(runeDisp []int, start, end int) (int, int, bool) {
	if start < 0 || end > len(runeDisp) || start >= end {
		return 0, 0, false
	}
	ds, de := math.MaxInt, -1
	for i := start; i < end; i++ {
		d := runeDisp[i]
		if d < 0 {
			continue
		}
		ds, de = min(ds, d), max(de, d+1)
	}
	if de <= ds {
		return 0, 0, false
	}
	return ds, de, true
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func (d *sentenceDoc) find(id string) *sentenceMark {
	if id == "" {
		return nil
	}
	for i := range d.marks {
		if d.marks[i].id == id {
			return &d.marks[i]
		}
	}
	return nil
}

func (d *sentenceDoc) setActive(m *sentenceMark) { d.active = m }

func (d *sentenceDoc) hit(x, y float32) *sentenceMark {
	var bestInteractive, bestPlain *sentenceMark
	bestInteractiveLen, bestPlainLen := math.MaxInt, math.MaxInt
	for i := range d.marks {
		m := &d.marks[i]
		in := false
		for _, r := range m.rects {
			rr := r.rect
			if x >= rr.X-2 && x <= rr.X+rr.W+2 && y >= rr.Y-2 && y <= rr.Y+rr.H+2 {
				in = true
				break
			}
		}
		if !in {
			continue
		}
		length := m.annotation.End - m.annotation.Start
		if m.interactive {
			if bestInteractive == nil || length < bestInteractiveLen ||
				(length == bestInteractiveLen && m.annotation.Depth > bestInteractive.annotation.Depth) {
				bestInteractive, bestInteractiveLen = m, length
			}
			continue
		}
		if bestPlain == nil || length < bestPlainLen ||
			(length == bestPlainLen && m.annotation.Depth > bestPlain.annotation.Depth) {
			bestPlain, bestPlainLen = m, length
		}
	}
	if bestInteractive != nil {
		return bestInteractive
	}
	return bestPlain
}

// input handles hover and pinning over the marked sentence.
func (d *sentenceDoc) input(st *grammarInkState) func(ui.InputEvent) bool {
	return func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerMove:
			id := ""
			if m := d.hit(ev.X, ev.Y); m != nil {
				id = m.id
			}
			if st.hoverID == id {
				return false
			}
			st.hoverID = id
			return true
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			if m := d.hit(ev.X, ev.Y); m != nil {
				st.hoverID = m.id
			} else {
				st.hoverID = ""
			}
			// Take the press so its release comes here even when the hover
			// did not change.
			return true
		case ui.InputPointerUp:
			if ev.Canceled || ev.Button != 0 {
				return false
			}
			m := d.hit(ev.X, ev.Y)
			changed := false
			id := ""
			if m != nil {
				id = m.id
			}
			if st.hoverID != id {
				st.hoverID, changed = id, true
			}
			if m != nil && m.interactive {
				if st.pinID == m.id {
					st.pinID = ""
				} else {
					st.pinID = m.id
				}
				changed = true
			}
			return changed
		}
		return false
	}
}

func (d *sentenceDoc) paint(p *ui.Painter, r ui.Rect, active *sentenceMark, start time.Time, reduce bool) {
	var progress float32 = 1
	if !reduce && active != nil && !start.IsZero() {
		progress = float32(p.Now().Sub(start)) / float32(sentenceArrowDuration)
		progress = max(0, min(1, progress))
		if progress < 1 {
			p.AnimationFrame()
		}
	}
	if active != nil {
		color := inkArrowColor(active.annotation)
		for _, tr := range active.targetRects {
			rr := ui.Rect{
				X: r.X + tr.rect.X - 4.5,
				Y: r.Y + tr.rect.Y - 3.2,
				W: tr.rect.W + 9,
				H: tr.rect.H + 6.4,
			}
			seed := tr.seed
			if seed == 0 {
				seed = roughSeed("target:"+active.id, float32(tr.line))
			}
			drawRoughCircle(p, rr, color, seed, progress)
		}
	}
	for _, obj := range d.objectRects {
		rr := ui.Rect{X: r.X + obj.rect.X, Y: r.Y + obj.rect.Y, W: obj.rect.W, H: obj.rect.H}
		seed := obj.seed
		if seed == 0 {
			seed = roughSeed("object", float32(obj.line), float32(obj.rect.X))
		}
		drawHighlighter(p, rr, seed)
	}
	p.TextLayout(d.layout, r.X+sentencePadX, r.Y+sentencePadTop, ink)
	for _, s := range d.subjectRects {
		rr := s.rect
		x0, x1 := r.X+rr.X-1.5, r.X+rr.X+rr.W+1.5
		y := r.Y + s.baseline + 6.2
		seed := s.seed
		if seed == 0 {
			seed = roughSeed("subject", float32(s.line), float32(rr.X))
		}
		drawRoughLine(p, roughPoint{x0, y}, roughPoint{x1, y}, 1.85, grammarSubject, seed, inkRoughStyle)
	}
	for _, s := range d.predicateRects {
		rr := s.rect
		x0, x1 := r.X+rr.X-1.5, r.X+rr.X+rr.W+1.5
		seed := s.seed
		if seed == 0 {
			seed = roughSeed("predicate", float32(s.line), float32(rr.X))
		}
		drawRoughLine(p, roughPoint{x0, r.Y + s.baseline + 4.8}, roughPoint{x1, r.Y + s.baseline + 4.8}, 1.55, grammarPredicate, seed, inkRoughStyle)
		drawRoughLine(p, roughPoint{x0 + .8, r.Y + s.baseline + 8.8}, roughPoint{x1 - .6, r.Y + s.baseline + 8.8}, 1.3, grammarPredicate, roughPassSeed(seed, 7), inkRoughStyle)
	}
	for _, m := range d.marks {
		a := m.annotation
		if !bracketedClause(a) || len(m.rects) == 0 {
			continue
		}
		color := clauseInkColor(a)
		first, last := m.rects[0], m.rects[len(m.rects)-1]
		top := r.Y + first.rect.Y - bracketPadY
		bottom := r.Y + first.rect.Y + first.rect.H + bracketPadY
		leftX := r.X + first.rect.X - bracketGap
		rightX := r.X + last.rect.X + last.rect.W + bracketGap
		topRight := r.Y + last.rect.Y - bracketPadY
		bottomRight := r.Y + last.rect.Y + last.rect.H + bracketPadY
		drawBracket(p, roughPoint{leftX, top}, roughPoint{leftX, bottom}, 1, color, roughSeed("bracket-left:"+m.id, float32(first.line)))
		drawBracket(p, roughPoint{rightX, topRight}, roughPoint{rightX, bottomRight}, -1, color, roughSeed("bracket-right:"+m.id, float32(last.line)))
	}
	if active == nil {
		return
	}
	color := inkArrowColor(active.annotation)
	guide, _, _, dashed, ok := d.arrowGuide(active)
	if !ok {
		return
	}
	mainPaths, headPaths := d.arrowPaths(active, guide)
	mainProgress := min(1, progress/sentenceArrowMainShare)
	headProgress := max(0, min(1, (progress-sentenceArrowMainShare*.78)/(sentenceArrowMainShare*.22)))
	p.Transform(ui.Translation(r.X, r.Y), 0, 0, func() {
		for i, path := range mainPaths {
			if dashed {
				path.Dash(0, 5, 4)
			}
			width := float32(1.75)
			alpha := float32(1)
			if i > 0 {
				width, alpha = 1.4, .80
			}
			p.StrokePath(path.Trim(0, mainProgress), width, withAlpha(color, alpha))
		}
		if headProgress > 0 {
			for i, path := range headPaths {
				width := float32(1.55)
				alpha := float32(1)
				if i >= 2 {
					width, alpha = 1.25, .82
				}
				p.StrokePath(path.Trim(0, headProgress), width, withAlpha(color, alpha))
			}
		}
	})
}

func bracketedClause(a grammar.Annotation) bool {
	return a.Clause() && (a.Type == "attributive" || (a.Type == "adverbial" && a.Sense == "cause"))
}

func clauseInkColor(a grammar.Annotation) ui.Color {
	if a.Type == "attributive" {
		return grammarClausePurple
	}
	if a.Type == "adverbial" && a.Sense == "cause" {
		return grammarClauseOrange
	}
	return grammarGreen
}

func inkArrowColor(a grammar.Annotation) ui.Color {
	if a.Relation == grammar.RelationAntecedent {
		return grammarSubject
	}
	if bracketedClause(a) {
		return clauseInkColor(a)
	}
	return grammarGreen
}

func relationHint(a grammar.Annotation, sentence string) string {
	runes := []rune(sentence)
	target := ""
	if s, e, ok := a.TargetRange(); ok && s >= 0 && e <= len(runes) && s < e {
		target = string(runes[s:e])
	}
	if a.Relation == grammar.RelationAntecedent {
		return fmt.Sprintf("%s 指代 %s", a.Text, target)
	}
	if a.Clause() && a.Type == "adverbial" {
		if sense := grammar.SenseLabel(a.Sense); sense != "" {
			return fmt.Sprintf("%s 修饰 %s（%s状语）", a.Text, target, sense)
		}
	}
	if a.Clause() && a.Type == "attributive" {
		return fmt.Sprintf("%s 修饰 %s（%s）", a.Text, target, a.Label())
	}
	return fmt.Sprintf("%s 修饰 %s", a.Text, target)
}

// roughLineCurves returns one gently bowed, slightly uneven cubic per pass.
func roughLineCurves(from, to roughPoint, style roughStyle, seed uint64) []roughCurve {
	iterations := max(style.iterations, 1)
	out := make([]roughCurve, 0, iterations)
	dx, dy := to.x-from.x, to.y-from.y
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length < .01 {
		for pass := 0; pass < iterations; pass++ {
			out = append(out, roughCurve{p0: from, c1: from, c2: to, p3: to})
		}
		return out
	}
	tx, ty := dx/length, dy/length
	nx, ny := -ty, tx
	bowMax := style.bowing * style.roughness * min(2.0, .35+length/95)
	for pass := 0; pass < iterations; pass++ {
		rnd := newRoughRandom(roughPassSeed(seed, pass))
		startAlong := rnd.signed() * style.roughness * .62
		endAlong := rnd.signed() * style.roughness * .62
		startPerp := rnd.signed() * style.roughness * .32
		endPerp := rnd.signed() * style.roughness * .32
		p0 := roughPoint{
			from.x + tx*startAlong + nx*startPerp,
			from.y + ty*startAlong + ny*startPerp,
		}
		p3 := roughPoint{
			to.x + tx*endAlong + nx*endPerp,
			to.y + ty*endAlong + ny*endPerp,
		}
		bow := rnd.signed() * bowMax
		c1Perp := bow + rnd.signed()*bowMax*.16
		c2Perp := bow + rnd.signed()*bowMax*.16
		c1Along := length/3 + rnd.signed()*min(3, length*.04)
		c2Along := length*2/3 + rnd.signed()*min(3, length*.04)
		c1 := roughPoint{
			from.x + tx*c1Along + nx*c1Perp,
			from.y + ty*c1Along + ny*c1Perp,
		}
		c2 := roughPoint{
			from.x + tx*c2Along + nx*c2Perp,
			from.y + ty*c2Along + ny*c2Perp,
		}
		out = append(out, roughCurve{p0: p0, c1: c1, c2: c2, p3: p3})
	}
	return out
}

func roughPolylinePaths(points []roughPoint, style roughStyle, seed uint64) []*ui.Path {
	iterations := max(style.iterations, 1)
	out := make([]*ui.Path, 0, iterations)
	if len(points) < 2 {
		return out
	}
	for pass := 0; pass < iterations; pass++ {
		rnd := newRoughRandom(roughPassSeed(seed, pass))
		q := make([]roughPoint, len(points))
		for i, pt := range points {
			amp := style.roughness * .34
			if i == 0 || i == len(points)-1 {
				amp = style.roughness * .48
			}
			q[i] = roughPoint{x: pt.x + rnd.signed()*amp, y: pt.y + rnd.signed()*amp}
		}
		path := &ui.Path{}
		path.MoveTo(q[0].x, q[0].y)
		for i := 0; i < len(q)-1; i++ {
			a, b := q[i], q[i+1]
			c := roughCurve{p0: a, p3: b}
			dx, dy := b.x-a.x, b.y-a.y
			length := float32(math.Hypot(float64(dx), float64(dy)))
			if length < .01 {
				continue
			}
			nx, ny := -dy/length, dx/length
			bow := style.bowing * style.roughness * min(1.2, .18+length/130) * rnd.signed()
			c.c1 = roughPoint{a.x + dx/3 + nx*(bow+rnd.signed()*style.roughness*.12), a.y + dy/3 + ny*(bow+rnd.signed()*style.roughness*.12)}
			c.c2 = roughPoint{a.x + dx*2/3 + nx*(bow+rnd.signed()*style.roughness*.12), a.y + dy*2/3 + ny*(bow+rnd.signed()*style.roughness*.12)}
			path.CubeTo(c.c1.x, c.c1.y, c.c2.x, c.c2.y, c.p3.x, c.p3.y)
		}
		out = append(out, path)
	}
	return out
}

func pathFromCurves(curves []roughCurve) *ui.Path {
	path := &ui.Path{}
	if len(curves) == 0 {
		return path
	}
	path.MoveTo(curves[0].p0.x, curves[0].p0.y)
	for _, c := range curves {
		path.CubeTo(c.c1.x, c.c1.y, c.c2.x, c.c2.y, c.p3.x, c.p3.y)
	}
	return path
}

func drawRoughLine(p *ui.Painter, from, to roughPoint, width float32, color ui.Color, seed uint64, style roughStyle) {
	for i, curve := range roughLineCurves(from, to, style, seed) {
		w, alpha := width, float32(1)
		if i > 0 {
			w, alpha = width*.80, .78
		}
		p.StrokePath(pathFromCurves([]roughCurve{curve}), w, withAlpha(color, alpha*float32(color.A)/255))
	}
}

// highlighterShape is one broad marker sweep: two parallel slanted ends and
// uneven top and bottom edges built through a few hand-placed points.
type highlighterShape struct {
	top, bottom []roughPoint
}

func highlighterSweeps(r ui.Rect, seed uint64) []highlighterShape {
	out := make([]highlighterShape, 0, 2)
	const n = 7
	for pass := 0; pass < 2; pass++ {
		rnd := newRoughRandom(roughPassSeed(seed, pass+19))
		left := r.X - 2.6 + rnd.signed()*.8
		right := r.X + r.W + 2.6 + rnd.signed()*.8
		if pass == 1 {
			left -= .8
			right += .6
		}
		topBase := r.Y - 2.2 + rnd.signed()*.7
		bottomBase := r.Y + r.H + 1.9 + rnd.signed()*.7
		if pass == 1 {
			topBase -= .7
			bottomBase += .5
		}
		slant := markerRoughStyle.roughness * (2.35 + .30*rnd.signed())
		if pass == 1 {
			slant = -markerRoughStyle.roughness * (.95 + .25*rnd.signed())
		}
		phaseTop, phaseBottom := rnd.next()*2*math.Pi, rnd.next()*2*math.Pi
		tiltTop, tiltBottom := rnd.signed()*1.3, rnd.signed()*1.3
		rim := markerRoughStyle.roughness * .55
		top := make([]roughPoint, n)
		bottom := make([]roughPoint, n)
		for i := 0; i < n; i++ {
			t := float32(i) / float32(n-1)
			base := left + (right-left)*t
			top[i] = roughPoint{
				x: base + slant/2 + rnd.signed()*.55,
				y: topBase + float32(math.Sin(float64(t)*2*math.Pi*1.3+phaseTop))*rim + rnd.signed()*rim*.55 + (t-.5)*tiltTop,
			}
			bottom[i] = roughPoint{
				x: base - slant/2 + rnd.signed()*.55,
				y: bottomBase + float32(math.Cos(float64(t)*2*math.Pi*1.15+phaseBottom))*rim + rnd.signed()*rim*.55 + (t-.5)*tiltBottom,
			}
		}
		out = append(out, highlighterShape{top: top, bottom: bottom})
	}
	return out
}

func (s highlighterShape) path() *ui.Path {
	path := &ui.Path{}
	if len(s.top) < 2 || len(s.bottom) < 2 {
		return path
	}
	path.MoveTo(s.top[0].x, s.top[0].y)
	for _, c := range catmullRomCubics(s.top) {
		path.CubeTo(c.c1.x, c.c1.y, c.c2.x, c.c2.y, c.p3.x, c.p3.y)
	}
	last := len(s.bottom) - 1
	path.LineTo(s.bottom[last].x, s.bottom[last].y)
	rev := make([]roughPoint, len(s.bottom))
	for i := range s.bottom {
		rev[i] = s.bottom[len(s.bottom)-1-i]
	}
	for _, c := range catmullRomCubics(rev) {
		path.CubeTo(c.c1.x, c.c1.y, c.c2.x, c.c2.y, c.p3.x, c.p3.y)
	}
	path.LineTo(s.top[0].x, s.top[0].y)
	path.Close()
	return path
}

// drawHighlighter paints two broad, slanted, slightly uneven transparent sweeps
// whose overlap gives the familiar marker wash without covering the text.
func drawHighlighter(p *ui.Painter, r ui.Rect, seed uint64) {
	sweeps := highlighterSweeps(r, seed)
	target := float32(grammarObjectWash.A) / 255
	alpha := 1 - float32(math.Sqrt(float64(max(0, 1-target))))
	for _, sweep := range sweeps {
		p.FillPath(sweep.path(), withAlpha(grammarObject, alpha))
	}
}

func bracketPoints(x, top, bottom float32, dir float32) []roughPoint {
	x0, x1 := top, bottom
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	mid := (x0 + x1) / 2
	return []roughPoint{
		{x + dir*bracketTick, x0},
		{x, x0},
		{x - dir*bracketBulge, mid},
		{x, x1},
		{x + dir*bracketTick, x1},
	}
}

func drawBracket(p *ui.Painter, topLeft, bottomLeft roughPoint, dir float32, color ui.Color, seed uint64) {
	x := topLeft.x
	pts := bracketPoints(x, topLeft.y, bottomLeft.y, dir)
	for i, path := range roughPolylinePaths(pts, inkRoughStyle, seed) {
		w, alpha := float32(1.7), float32(1)
		if i > 0 {
			w, alpha = 1.35, .78
		}
		p.StrokePath(path, w, withAlpha(color, alpha))
	}
}

func roughEllipseCurves(r ui.Rect, seed uint64, pass int) []roughCurve {
	rnd := newRoughRandom(roughPassSeed(seed, pass+31))
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	rx, ry := r.W/2, r.H/2
	start := -math.Pi/2 + float64(rnd.signed())*.22
	sweep := 2 * math.Pi * (1.015 + .025*math.Abs(float64(rnd.signed())))
	phase := rnd.next() * 2 * math.Pi
	const n = 20
	pts := make([]roughPoint, 0, n+1)
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		angle := start + sweep*t
		wobble := 1 + .032*math.Sin(angle*2+phase) + .018*math.Cos(angle*3+phase*1.7)
		pts = append(pts, roughPoint{
			cx + rx*float32(math.Cos(angle)*wobble) + rnd.signed()*inkRoughStyle.roughness*.14,
			cy + ry*float32(math.Sin(angle)*wobble) + rnd.signed()*inkRoughStyle.roughness*.14,
		})
	}
	return catmullRomCubics(pts)
}

func drawRoughCircle(p *ui.Painter, r ui.Rect, color ui.Color, seed uint64, progress float32) {
	for pass := 0; pass < 2; pass++ {
		end := max(0, min(1, (progress-float32(pass)*.14)/(1-float32(pass)*.14)))
		if end <= 0 {
			continue
		}
		path := pathFromCurves(roughEllipseCurves(r, seed, pass))
		width, alpha := float32(1.65), float32(.82)
		if pass > 0 {
			width, alpha = 1.25, .62
		}
		p.StrokePath(path.Trim(0, end), width, withAlpha(color, alpha))
	}
}

func catmullRomCubics(points []roughPoint) []roughCurve {
	if len(points) < 2 {
		return nil
	}
	out := make([]roughCurve, 0, len(points)-1)
	for i := 0; i < len(points)-1; i++ {
		p0 := points[max(i-1, 0)]
		p1 := points[i]
		p2 := points[i+1]
		p3 := points[min(i+2, len(points)-1)]
		c1 := roughPoint{p1.x + (p2.x-p0.x)/6, p1.y + (p2.y-p0.y)/6}
		c2 := roughPoint{p2.x - (p3.x-p1.x)/6, p2.y - (p3.y-p1.y)/6}
		out = append(out, roughCurve{p0: p1, c1: c1, c2: c2, p3: p2})
	}
	return out
}

// arrowGuide returns the smooth centerline of one link, its tip and the
// direction of the final approach. Same-line links arc above or below the
// glyphs; cross-line links leave into the leading, sweep around the outside
// gutter with rounded corners and return into the target from above.
func (d *sentenceDoc) arrowGuide(m *sentenceMark) (guide []roughCurve, tip, dir roughPoint, dashed, ok bool) {
	dashed = m.annotation.Relation == grammar.RelationAntecedent
	_, ok1 := pickRect(m.rects, m.targetRects)
	_, ok2 := pickRect(m.targetRects, m.rects)
	if !ok1 || !ok2 {
		return nil, roughPoint{}, roughPoint{}, dashed, false
	}
	var sr, tr sentenceRect
	shared := false
	for _, s := range m.rects {
		for _, t := range m.targetRects {
			if s.line == t.line {
				sr, tr, shared = s, t, true
				break
			}
		}
		if shared {
			break
		}
	}
	if shared {
		srcX, tgtX := sr.rect.X+sr.rect.W/2, tr.rect.X+tr.rect.W/2
		spaceAbove := min(sr.rect.Y, tr.rect.Y) - sr.lineTop
		spaceBelow := sr.lineBottom - max(sr.rect.Y+sr.rect.H, tr.rect.Y+tr.rect.H)
		useAbove := spaceAbove >= spaceBelow
		if !useAbove && spaceBelow < 5 {
			useAbove = true
		}
		if useAbove && spaceAbove < 5 && spaceBelow >= 5 {
			useAbove = false
		}
		var baseY, ctrlY float32
		if useAbove {
			baseY = min(sr.rect.Y, tr.rect.Y) - 2
			ctrlY = max(sr.lineTop+1.5, baseY-9)
		} else {
			baseY = max(sr.rect.Y+sr.rect.H, tr.rect.Y+tr.rect.H) + 2
			ctrlY = min(sr.lineBottom-1.5, baseY+9)
		}
		curve := roughCurve{
			p0: roughPoint{srcX, baseY},
			c1: roughPoint{srcX + (tgtX-srcX)/3, baseY + (ctrlY-baseY)*2/3},
			c2: roughPoint{tgtX - (tgtX-srcX)/3, baseY + (ctrlY-baseY)*2/3},
			p3: roughPoint{tgtX, baseY},
		}
		return []roughCurve{curve}, curve.p3, roughPoint{curve.p3.x - curve.c2.x, curve.p3.y - curve.c2.y}, dashed, true
	}
	src, _ := pickRect(m.rects, m.targetRects)
	tgt, _ := pickRect(m.targetRects, m.rects)
	gutter := d.width - sentencePadX*.42
	if (src.rect.X+tgt.rect.X)/2 < d.width/2 {
		gutter = sentencePadX * .42
	}
	corridor := func(s sentenceRect) float32 {
		y := s.lineTop + 2
		if limit := s.rect.Y - 5; y > limit {
			y = limit
		}
		return max(2, y)
	}
	srcCorridor, tgtCorridor := corridor(src), corridor(tgt)
	sx, tx := src.rect.X+src.rect.W/2, tgt.rect.X+tgt.rect.W/2
	sy, ty := src.rect.Y-2, tgt.rect.Y-2
	span := abs32(tgtCorridor - srcCorridor)
	if span < .8 {
		span = .8
	}
	vdir := float32(1)
	if tgtCorridor < srcCorridor {
		vdir = -1
	}
	toGutter := float32(1)
	if gutter < sx {
		toGutter = -1
	}
	toTarget := float32(1)
	if tx < gutter {
		toTarget = -1
	}
	hs := abs32(sx - gutter)
	ht := abs32(tx - gutter)
	rSrc := min(float32(13), min(span*.42, hs*.45))
	rTgt := min(float32(13), min(span*.42, ht*.45))
	if rSrc < 1 {
		rSrc = 1
	}
	if rTgt < 1 {
		rTgt = 1
	}
	const k = float32(.5522847498)
	c1x, c1y := gutter, srcCorridor
	arcStart := roughPoint{c1x - toGutter*rSrc, c1y}
	arcEnd := roughPoint{c1x, c1y + vdir*rSrc}
	c2x, c2y := gutter, tgtCorridor
	arcStart2 := roughPoint{c2x, c2y - vdir*rTgt}
	arcEnd2 := roughPoint{c2x + toTarget*rTgt, c2y}
	dA := max(rSrc*.55, abs32(arcStart.x-sx)*.35)
	dC := max(rTgt*.55, abs32(tx-arcEnd2.x)*.35)
	guide = append(guide,
		roughCurve{
			p0: roughPoint{sx, sy},
			c1: roughPoint{sx, srcCorridor},
			c2: roughPoint{arcStart.x - toGutter*dA, srcCorridor},
			p3: arcStart,
		},
		roughCurve{
			p0: arcStart,
			c1: roughPoint{arcStart.x + toGutter*rSrc*k, arcStart.y},
			c2: roughPoint{arcEnd.x, arcEnd.y - vdir*rSrc*k},
			p3: arcEnd,
		},
	)
	if distRough(arcEnd, arcStart2) > .5 {
		guide = append(guide, lineCubic(arcEnd, arcStart2))
	}
	guide = append(guide,
		roughCurve{
			p0: arcStart2,
			c1: roughPoint{arcStart2.x, arcStart2.y + vdir*rTgt*k},
			c2: roughPoint{arcEnd2.x - toTarget*rTgt*k, arcEnd2.y},
			p3: arcEnd2,
		},
		roughCurve{
			p0: arcEnd2,
			c1: roughPoint{arcEnd2.x + toTarget*dC, arcEnd2.y},
			c2: roughPoint{tx, tgtCorridor},
			p3: roughPoint{tx, ty},
		},
	)
	last := guide[len(guide)-1]
	tip = last.p3
	dir = roughPoint{last.p3.x - last.c2.x, last.p3.y - last.c2.y}
	if abs32(dir.x) < .001 && abs32(dir.y) < .001 {
		dir = roughPoint{0, 1}
	}
	return guide, tip, dir, dashed, true
}

// smoothPolylineCubics rounds the corners of a route into smooth cubic arcs
// and keeps straight runs between them.
func smoothPolylineCubics(points []roughPoint, radius float32) []roughCurve {
	pts := make([]roughPoint, 0, len(points))
	for _, p := range points {
		if len(pts) > 0 {
			last := pts[len(pts)-1]
			if abs32(p.x-last.x) < .01 && abs32(p.y-last.y) < .01 {
				continue
			}
		}
		pts = append(pts, p)
	}
	if len(pts) < 2 {
		return nil
	}
	if len(pts) == 2 {
		return []roughCurve{lineCubic(pts[0], pts[1])}
	}
	type corner struct {
		active        bool
		inDir, outDir roughPoint
		r             float32
	}
	corners := make([]corner, len(pts))
	for i := 1; i < len(pts)-1; i++ {
		prev, cur, next := pts[i-1], pts[i], pts[i+1]
		inX, inY := cur.x-prev.x, cur.y-prev.y
		outX, outY := next.x-cur.x, next.y-cur.y
		inLen := float32(math.Hypot(float64(inX), float64(inY)))
		outLen := float32(math.Hypot(float64(outX), float64(outY)))
		if inLen < .01 || outLen < .01 {
			continue
		}
		inDir := roughPoint{inX / inLen, inY / inLen}
		outDir := roughPoint{outX / outLen, outY / outLen}
		if inDir.x*outDir.x+inDir.y*outDir.y > .999 {
			continue
		}
		r := min(radius, min(inLen, outLen)*.85)
		if r < .5 {
			continue
		}
		corners[i] = corner{active: true, inDir: inDir, outDir: outDir, r: r}
	}
	for i := 1; i < len(pts)-2; i++ {
		if !corners[i].active || !corners[i+1].active {
			continue
		}
		segLen := distRough(pts[i], pts[i+1])
		sum := corners[i].r + corners[i+1].r
		if sum > segLen*.9 && sum > 0 {
			scale := segLen * .9 / sum
			corners[i].r *= scale
			corners[i+1].r *= scale
		}
	}
	const k = float32(.5522847498)
	out := make([]roughCurve, 0, len(pts)*2)
	cur := pts[0]
	for i := 1; i < len(pts)-1; i++ {
		cg := corners[i]
		if !cg.active || cg.r < .2 {
			continue
		}
		cs := roughPoint{pts[i].x - cg.inDir.x*cg.r, pts[i].y - cg.inDir.y*cg.r}
		ce := roughPoint{pts[i].x + cg.outDir.x*cg.r, pts[i].y + cg.outDir.y*cg.r}
		if distRough(cur, cs) > .5 {
			out = append(out, lineCubic(cur, cs))
		}
		c1 := roughPoint{cs.x + cg.inDir.x*cg.r*k, cs.y + cg.inDir.y*cg.r*k}
		c2 := roughPoint{ce.x - cg.outDir.x*cg.r*k, ce.y - cg.outDir.y*cg.r*k}
		out = append(out, roughCurve{p0: cs, c1: c1, c2: c2, p3: ce})
		cur = ce
	}
	if distRough(cur, pts[len(pts)-1]) > .5 {
		out = append(out, lineCubic(cur, pts[len(pts)-1]))
	}
	return out
}

func lineCubic(a, b roughPoint) roughCurve {
	dx, dy := b.x-a.x, b.y-a.y
	return roughCurve{
		p0: a,
		c1: roughPoint{a.x + dx/3, a.y + dy/3},
		c2: roughPoint{a.x + dx*2/3, a.y + dy*2/3},
		p3: b,
	}
}

func distRough(a, b roughPoint) float32 {
	return float32(math.Hypot(float64(b.x-a.x), float64(b.y-a.y)))
}

func roughGuidePaths(guide []roughCurve, style roughStyle, seed uint64) []*ui.Path {
	iterations := max(style.iterations, 1)
	out := make([]*ui.Path, 0, iterations)
	if len(guide) == 0 {
		return out
	}
	for pass := 0; pass < iterations; pass++ {
		rnd := newRoughRandom(roughPassSeed(seed, pass))
		amp := style.roughness * .36
		jit := func(pt roughPoint, a float32) roughPoint {
			return roughPoint{pt.x + rnd.signed()*a, pt.y + rnd.signed()*a}
		}
		path := &ui.Path{}
		start := jit(guide[0].p0, amp)
		path.MoveTo(start.x, start.y)
		for _, c := range guide {
			c1 := jit(c.c1, amp)
			c2 := jit(c.c2, amp)
			p3 := jit(c.p3, amp*.75)
			path.CubeTo(c1.x, c1.y, c2.x, c2.y, p3.x, p3.y)
		}
		out = append(out, path)
	}
	return out
}

func (d *sentenceDoc) arrowPaths(m *sentenceMark, guide []roughCurve) (mainPaths, headPaths []*ui.Path) {
	seed := roughSeed("arrow:"+m.id, float32(m.start), float32(m.end))
	mainPaths = roughGuidePaths(guide, inkRoughStyle, seed)
	_, tip, dir, _, ok := d.arrowGuide(m)
	if !ok {
		return mainPaths, nil
	}
	length := float32(math.Hypot(float64(dir.x), float64(dir.y)))
	if length < .001 {
		return mainPaths, nil
	}
	ux, uy := dir.x/length, dir.y/length
	backX, backY := -ux, -uy
	spreadL, spreadR := float32(.56), float32(.50)
	sizeL, sizeR := float32(7.4), float32(6.5)
	rot := func(angle float32) roughPoint {
		cos, sin := float32(math.Cos(float64(angle))), float32(math.Sin(float64(angle)))
		return roughPoint{backX*cos - backY*sin, backX*sin + backY*cos}
	}
	b1, b2 := rot(spreadL), rot(-spreadR)
	end1 := roughPoint{tip.x + b1.x*sizeL, tip.y + b1.y*sizeL}
	end2 := roughPoint{tip.x + b2.x*sizeR, tip.y + b2.y*sizeR}
	headStyle := roughStyle{roughness: 1.15, bowing: 1, iterations: 1}
	for pass := 0; pass < 2; pass++ {
		for barb, end := range []roughPoint{end1, end2} {
			curves := roughLineCurves(tip, end, headStyle, roughPassSeed(seed, pass+53+barb*7))
			curve := curves[0]
			curve.p0 = tip
			headPaths = append(headPaths, pathFromCurves([]roughCurve{curve}))
		}
	}
	return mainPaths, headPaths
}

func pickRect(a, b []sentenceRect) (sentenceRect, bool) {
	if len(a) == 0 {
		return sentenceRect{}, false
	}
	// The piece nearest the other range's centre is the natural anchor.
	var bx float32
	if len(b) > 0 {
		for _, r := range b {
			bx += r.rect.X + r.rect.W/2
		}
		bx /= float32(len(b))
	}
	best := a[0]
	bestD := abs32(best.rect.X + best.rect.W/2 - bx)
	for _, r := range a[1:] {
		d := abs32(r.rect.X + r.rect.W/2 - bx)
		if d < bestD {
			best, bestD = r, d
		}
	}
	return best, true
}

// tooltipFor is what the pointer says over a marked span.
func tooltipFor(a grammar.Annotation) string {
	lines := []string{a.Label()}
	if a.Head != "" {
		lines[0] += " → " + a.Head
	}
	if a.Antecedent != "" {
		lines = append(lines, "指代："+a.Antecedent)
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
