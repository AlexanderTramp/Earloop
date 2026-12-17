package desktop

import (
	"strings"
	"testing"
	"time"

	"earloop/internal/grammar"
	"github.com/egoist/mygo/ui"
)

const inkSentence = "The girl who lives next door bought a new car because she needed it."

const inkDocument = `{"translation":"住在隔壁的女孩买了一辆新车，因为她需要它。","annotations":[
	{"text":"The girl who lives next door","type":"subject"},
	{"text":"who","type":"connector"},
	{"text":"who lives next door","type":"attributive","form":"clause","head":"girl"},
	{"text":"lives","type":"predicate"},
	{"text":"next door","type":"adverbial"},
	{"text":"bought","type":"predicate"},
	{"text":"a new car","type":"object"},
	{"text":"because she needed it","type":"adverbial","form":"clause","sense":"cause","head":"bought"},
	{"text":"because","type":"connector"},
	{"text":"she","type":"subject","antecedent":"girl"},
	{"text":"needed","type":"predicate"},
	{"text":"it","type":"object","antecedent":"car"}
],"expressions":[]}`

func inkGrammarApp(t *testing.T) *app {
	t.Helper()
	a, _, _ := grammarTestApp(t)
	a.items[0].Episode.Segments[0].Text = inkSentence
	if err := a.store.SaveGrammarNote(a.item().Episode, "a", inkDocument); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveGrammarNote(a.item().Episode, "b", `{"translation":"","annotations":[],"expressions":[]}`); err != nil {
		t.Fatal(err)
	}
	a.loadGrammarNotes(a.item().Episode)
	a.prefs.GrammarAI = true
	a.analyseSentence("a")
	return a
}

func inkTestBox(t *testing.T, tt *ui.Tester, sentence string) ui.Rect {
	t.Helper()
	for _, info := range tt.AccessAll() {
		if info.Name == sentence && info.Bounds.W > 0 && info.Bounds.W < 520 && info.Bounds.H > 50 {
			return info.Bounds
		}
	}
	t.Fatalf("sentence box %q not found in accessibility tree", sentence)
	return ui.Rect{}
}

func inkDocFor(t *testing.T, a *app, tt *ui.Tester) (*sentenceDoc, ui.Rect) {
	t.Helper()
	box := inkTestBox(t, tt, inkSentence)
	n := a.grammar.notes[inkSentence]
	if n == nil {
		t.Fatal("analysis not loaded")
	}
	doc := buildSentenceDoc(inkSentence, n.analysis.Annotations, false, false, box.W-2*sentencePadX, box.W)
	return doc, box
}

func inkMark(t *testing.T, doc *sentenceDoc, text string) *sentenceMark {
	t.Helper()
	for i := range doc.marks {
		if doc.marks[i].annotation.Text == text {
			return &doc.marks[i]
		}
	}
	t.Fatalf("mark %q not found", text)
	return nil
}

// inkPoint finds a point inside the target mark but outside every smaller
// nested mark, as a learner hovers the clause rather than a word inside it.
func inkPoint(doc *sentenceDoc, target *sentenceMark, box ui.Rect) (float32, float32) {
	for _, r := range target.rects {
		rr := r.rect
		steps := max(int(rr.W), 1)
		for i := 0; i <= steps; i++ {
			x := rr.X + float32(i)
			y := rr.Y + rr.H/2
			hit := doc.hit(x, y)
			if hit != nil && hit.id == target.id {
				return box.X + x, box.Y + y
			}
		}
	}
	rr := target.rects[0].rect
	return box.X + rr.X + rr.W/2, box.Y + rr.Y + rr.H/2
}

func TestGrammarInkLinksClausesAndPronouns(t *testing.T) {
	a := inkGrammarApp(t)
	tt := newTester(a, 1340, 900)
	for range 4 {
		tt.Frame()
	}
	doc, box := inkDocFor(t, a, tt)
	links := []struct {
		text, target, hint string
	}{
		{"who lives next door", "girl", "who lives next door 修饰 girl（定语从句）"},
		{"because she needed it", "bought", "because she needed it 修饰 bought（原因状语）"},
		{"she", "girl", "she 指代 girl"},
		{"it", "car", "it 指代 car"},
	}
	for _, link := range links {
		m := inkMark(t, doc, link.text)
		if !m.interactive || len(m.targetRects) == 0 || m.targetText != link.target {
			t.Fatalf("%q: interactive=%v target=%q rects=%d", link.text, m.interactive, m.targetText, len(m.targetRects))
		}
	}

	// Hover draws the link and leaves when the pointer leaves.
	for _, link := range links {
		m := inkMark(t, doc, link.text)
		x, y := inkPoint(doc, m, box)
		tt.Move(x, y)
		tt.Frame()
		if !tt.FramePending() {
			t.Fatalf("hover %q must animate its stroke", link.text)
		}
		tt.Advance(sentenceArrowDuration + 80*time.Millisecond)
		if tt.FramePending() {
			t.Fatalf("hover %q animation did not settle", link.text)
		}
		if a.grammar.ink.hoverID != m.id || a.grammar.ink.activeID != m.id {
			t.Fatalf("hover %q: hover=%q active=%q", link.text, a.grammar.ink.hoverID, a.grammar.ink.activeID)
		}
		if tt.HasText(link.hint) {
			t.Fatalf("hover %q must not pin the hint", link.text)
		}
		tt.Move(4, 4)
		tt.Frame()
		if a.grammar.ink.activeID != "" || a.grammar.ink.hoverID != "" {
			t.Fatalf("leaving %q did not clear hover: %+v", link.text, a.grammar.ink)
		}
	}

	// Click pins the relation, shows its Chinese hint, and a second click
	// releases it.
	for _, link := range links {
		m := inkMark(t, doc, link.text)
		x, y := inkPoint(doc, m, box)
		tt.ClickAt(x, y)
		tt.Advance(sentenceArrowDuration + 80*time.Millisecond)
		if a.grammar.ink.pinID != m.id || a.grammar.ink.activeID != m.id {
			t.Fatalf("pin %q: %+v", link.text, a.grammar.ink)
		}
		if !tt.HasText(link.hint) {
			t.Fatalf("pinned %q missing hint %q", link.text, link.hint)
		}
		tt.ClickAt(x, y)
		tt.Frame()
		if a.grammar.ink.pinID != "" || tt.HasText(link.hint) {
			t.Fatalf("second click on %q did not release the pin", link.text)
		}
		tt.Move(4, 4)
		tt.Frame()
	}

	// Switching sentence clears the pinned relation.
	m := inkMark(t, doc, "who lives next door")
	x, y := inkPoint(doc, m, box)
	tt.ClickAt(x, y)
	tt.Frame()
	if a.grammar.ink.pinID == "" {
		t.Fatal("pin was not set")
	}
	a.analyseSentence("b")
	tt.Frame()
	if a.grammar.ink.pinID != "" || a.grammar.ink.activeID != "" {
		t.Fatalf("switching sentence kept ink state: %+v", a.grammar.ink)
	}
}

// TestGrammarInkHitPrefersInteractiveCentres checks that a word centre inside
// an interactive clause reaches the clause, while a pronoun keeps its own
// smaller link and ordinary words still carry their tooltip.
func TestGrammarInkHitPrefersInteractiveCentres(t *testing.T) {
	a := inkGrammarApp(t)
	tt := newTester(a, 1340, 900)
	for range 4 {
		tt.Frame()
	}
	doc, box := inkDocFor(t, a, tt)
	center := func(markText string) (float32, float32) {
		m := inkMark(t, doc, markText)
		r := m.rects[0].rect
		return box.X + r.X + r.W/2, box.Y + r.Y + r.H/2
	}
	for _, tc := range []struct{ word, want string }{
		{"lives", "who lives next door"},
		{"needed", "because she needed it"},
		{"she", "she"},
		{"it", "it"},
	} {
		x, y := center(tc.word)
		x -= box.X
		y -= box.Y
		hit := doc.hit(x, y)
		if hit == nil || hit.annotation.Text != tc.want {
			t.Fatalf("centre of %q hit %v, want %q", tc.word, hit, tc.want)
		}
	}
	// A regular word outside any interactive link still reports its tooltip
	// annotation on hover.
	x, y := center("a new car")
	x -= box.X
	y -= box.Y
	plain := doc.hit(x, y)
	if plain == nil || plain.interactive || plain.annotation.Text != "a new car" {
		t.Fatalf("regular word hit %+v, want non-interactive object", plain)
	}
	if tooltipFor(plain.annotation) == "" {
		t.Fatal("regular word lost its tooltip")
	}
	tt.Move(box.X+x, box.Y+y)
	tt.Frame()
	if a.grammar.ink.hoverID != plain.id || a.grammar.ink.activeID != "" {
		t.Fatalf("regular word hover: %+v", a.grammar.ink)
	}
}

func TestGrammarInkAmbiguousReferenceIsNotInteractive(t *testing.T) {
	a, _, _ := grammarTestApp(t)
	const sentence = "She saw the car and the car hit it."
	doc := `{"translation":"","annotations":[
		{"text":"She","type":"subject","antecedent":"car"},
		{"text":"it","type":"object","antecedent":"car"}
	],"expressions":[]}`
	a.items[0].Episode.Segments[0].Text = sentence
	if err := a.store.SaveGrammarNote(a.item().Episode, "a", doc); err != nil {
		t.Fatal(err)
	}
	a.loadGrammarNotes(a.item().Episode)
	a.prefs.GrammarAI = true
	a.analyseSentence("a")
	tt := newTester(a, 1340, 900)
	for range 4 {
		tt.Frame()
	}
	box := inkTestBox(t, tt, sentence)
	n := a.grammar.notes[sentence]
	d := buildSentenceDoc(sentence, n.analysis.Annotations, false, false, box.W-2*sentencePadX, box.W)
	for _, m := range d.marks {
		if m.interactive {
			t.Fatalf("ambiguous %q must not link", m.annotation.Text)
		}
	}
	for _, m := range d.marks {
		x, y := inkPoint(d, &m, box)
		tt.ClickAt(x, y)
		tt.Frame()
		if a.grammar.ink.pinID != "" || a.grammar.ink.activeID != "" {
			t.Fatalf("ambiguous %q became interactive", m.annotation.Text)
		}
	}
}

func TestGrammarInkHonoursReduceMotion(t *testing.T) {
	a := inkGrammarApp(t)
	tt := newTester(a, 1340, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for range 4 {
		tt.Frame()
	}
	doc, box := inkDocFor(t, a, tt)
	m := inkMark(t, doc, "she")
	x, y := inkPoint(doc, m, box)
	tt.Move(x, y)
	tt.Frame()
	if a.grammar.ink.activeID != m.id {
		t.Fatal("hover did not activate with reduced motion")
	}
	if tt.FramePending() {
		t.Fatal("reduced motion must not ask for animation frames")
	}
}

func TestGrammarInkTargetsSurviveSaveAndLoad(t *testing.T) {
	a := inkGrammarApp(t)
	saved, err := a.store.GrammarNotes(a.item().Episode)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(saved["a"], `"antecedent":"car"`) || !strings.Contains(saved["a"], `"head_occurrence"`) && !strings.Contains(saved["a"], `"head":"bought"`) {
		t.Fatalf("saved document lost relation data: %s", saved["a"])
	}
	a.grammar.notes = nil
	a.loadGrammarNotes(a.item().Episode)
	n := a.grammar.notes[inkSentence]
	if n == nil || n.state != noteReady {
		t.Fatal("saved analysis did not load")
	}
	for _, m := range n.analysis.Annotations {
		switch m.Text {
		case "who lives next door":
			if m.Relation != grammar.RelationHead || m.TargetText(inkSentence) != "girl" {
				t.Fatalf("reloaded clause target: %+v", m)
			}
		case "it":
			if m.Relation != grammar.RelationAntecedent || m.TargetText(inkSentence) != "car" {
				t.Fatalf("reloaded pronoun target: %+v", m)
			}
		}
	}
}

// TestGrammarInkScreenshots writes hover and pinned frames at both review
// sizes when EARLOOP_SCREENSHOT_DIR is set.
func TestGrammarInkScreenshots(t *testing.T) {
	if testing.Short() {
		t.Skip("screenshots are not part of short tests")
	}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := inkGrammarApp(t)
		tt := newTester(a, size[0], size[1])
		for range 4 {
			tt.Frame()
		}
		doc, box := inkDocFor(t, a, tt)
		hover := inkMark(t, doc, "who lives next door")
		hx, hy := inkPoint(doc, hover, box)
		tt.Move(hx, hy)
		tt.Advance(sentenceArrowDuration + 100*time.Millisecond)
		saveScreenshot(t, tt, "earloop-ink-hover", size)

		pin := inkMark(t, doc, "because she needed it")
		px, py := inkPoint(doc, pin, box)
		tt.ClickAt(px, py)
		tt.Advance(sentenceArrowDuration + 100*time.Millisecond)
		saveScreenshot(t, tt, "earloop-ink-pin", size)

		pronoun := inkMark(t, doc, "she")
		prx, pry := inkPoint(doc, pronoun, box)
		tt.ClickAt(prx, pry)
		tt.Advance(sentenceArrowDuration + 100*time.Millisecond)
		saveScreenshot(t, tt, "earloop-ink-pronoun", size)
	}
}
