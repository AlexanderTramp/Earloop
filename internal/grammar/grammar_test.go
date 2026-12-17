package grammar

import "testing"

const sentence = "The book that I bought, which was cheap, is good."

func TestParseChecksQuotesAndNesting(t *testing.T) {
	answer := "```json\n" + `[
 {"text":"The book that I bought, which was cheap,","type":"subject"},
 {"text":"that I bought","type":"attributive","form":"clause","head":"book"},
 {"text":"I","type":"subject"},
 {"text":"is","type":"predicate"},
 {"text":"good","type":"complement"},
 {"text":"not in the sentence","type":"object"},
 {"text":"is","type":"nonsense"},
 {"text":"cheap, is","type":"predicate"}
]` + "\n```"
	notes, err := Parse(sentence, answer)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, n := range notes {
		got = append(got, n.Text)
	}
	want := []string{"The book that I bought, which was cheap,", "that I bought", "I", "is", "good"}
	if len(got) != len(want) {
		t.Fatalf("kept %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("kept %q", got)
		}
	}
	if notes[0].Depth != 0 || notes[1].Depth != 1 || notes[2].Depth != 2 || notes[3].Depth != 0 {
		t.Fatalf("depths %v %v %v %v", notes[0].Depth, notes[1].Depth, notes[2].Depth, notes[3].Depth)
	}
	if notes[1].Label() != "定语从句" || notes[3].Label() != "谓语" {
		t.Fatalf("labels %q %q", notes[1].Label(), notes[3].Label())
	}
}

func TestParseFindsTheOccurrenceAskedFor(t *testing.T) {
	notes, err := Parse("It is what it is.", `[{"text":"is","type":"predicate","occurrence":2}]`)
	if err != nil || len(notes) != 1 || notes[0].Start != 14 {
		t.Fatalf("%+v %v", notes, err)
	}
}

func TestParseRejectsAnswersWithNothingUsable(t *testing.T) {
	for _, answer := range []string{"没有", `[{"text":"nope","type":"subject"}]`, `[]`} {
		if _, err := Parse(sentence, answer); err == nil {
			t.Fatalf("%q must fail", answer)
		}
	}
}

func TestTreeNestsByContainment(t *testing.T) {
	notes, err := Parse(sentence, `[{"text":"The book that I bought, which was cheap,","type":"subject"},{"text":"that I bought","type":"attributive","form":"clause"},{"text":"I","type":"subject"},{"text":"which was cheap","type":"attributive","form":"clause"},{"text":"is","type":"predicate"}]`)
	if err != nil {
		t.Fatal(err)
	}
	roots := Tree(notes)
	if len(roots) != 2 || roots[0].Text != "The book that I bought, which was cheap," || roots[1].Text != "is" {
		t.Fatalf("roots %+v", roots)
	}
	kids := roots[0].Kids
	if len(kids) != 2 || kids[0].Text != "that I bought" || kids[1].Text != "which was cheap" || len(kids[0].Kids) != 1 || kids[0].Kids[0].Text != "I" {
		t.Fatalf("kids %+v", kids)
	}
}

func TestModifierHardAndWords(t *testing.T) {
	a := Annotation{Text: "by reading books", Type: "adverbial", Form: "gerund", Obstacle: "ellipsis"}
	if !a.Modifier() || !a.Hard() || a.Words() != 3 {
		t.Fatalf("%+v", a)
	}
	if (Annotation{Type: "adverbial", Form: "clause"}).Modifier() {
		t.Fatal("a clause is not a modifier")
	}
}
func TestParseAnalysisSelectsGroundedExpressions(t *testing.T) {
	const sentence = "Hold on, hold on, we can figure it out, make do, and move on."
	const document = "```json\n" + `{
		"translation":"等等，我们可以弄明白、凑合一下，然后继续。",
		"annotations":[],
		"expressions":[
			{"text":"work it out","meaning":"解决"},
			{"text":"Hold on","meaning":"等一下","example":"Hold on a second.","example_zh":"稍等一下。"},
			{"text":"hold on","meaning":"等一下"},
			{"text":"figure it out","meaning":"弄明白","example":"We'll figure it out."},
			{"text":"make do","meaning":"凑合一下"},
			{"text":"move on","meaning":"继续"}
		]
	}` + "\n```"
	analysis, err := ParseAnalysis(sentence, document)
	if err != nil {
		t.Fatal(err)
	}
	got := analysis.Expressions
	if analysis.Legacy || len(analysis.Annotations) != 0 || len(got) != 3 || got[0].Text != "Hold on" || got[1].Text != "figure it out" || got[2].Text != "make do" {
		t.Fatalf("analysis: %+v", analysis)
	}
	if got[0].ExampleZH != "稍等一下。" || got[1].Example != "" {
		t.Fatalf("examples: %+v", got)
	}
}

// TestParseAnalysisDropsClausesAndNamesFromExpressions: a model that pads the
// list with a whole clause or a proper-name object must not get them shown as
// idioms; the empty list is a valid answer.
func TestParseAnalysisDropsClausesAndNamesFromExpressions(t *testing.T) {
	const sentence = "And the first blue thing that I have found is the blue sign saying Jingling Road Pier."
	const document = `{
		"translation":"而我找到的第一件蓝色的东西，就是写着 Jingling Road Pier 的蓝色标牌。",
		"annotations":[],
		"expressions":[
			{"text":"the first blue thing that I have found","meaning":"我找到的第一件蓝色的东西"},
			{"text":"saying Jingling Road Pier","meaning":"写着 Jingling Road Pier"},
			{"text":"found","meaning":"找到"}
		]
	}`
	analysis, err := ParseAnalysis(sentence, document)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Expressions) != 0 || analysis.Translation == "" {
		t.Fatalf("expressions: %+v", analysis.Expressions)
	}
}

// TestParseAnalysisKeepsShortExpressions: the shape guard allows a short
// expression that contains the pronoun I.
func TestParseAnalysisKeepsShortExpressions(t *testing.T) {
	const sentence = "If I were you, I would take it."
	const document = `{
		"translation":"如果我是你，我会接受。",
		"annotations":[],
		"expressions":[{"text":"If I were you","meaning":"如果我是你"}]
	}`
	analysis, err := ParseAnalysis(sentence, document)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Expressions) != 1 || analysis.Expressions[0].Text != "If I were you" {
		t.Fatalf("expressions: %+v", analysis.Expressions)
	}
}

func TestParseResolvesClauseHeadAndPronounAntecedent(t *testing.T) {
	const line = "The girl who lives next door bought a new car because she needed it."
	doc := `{"translation":"住在隔壁的女孩买了一辆新车，因为她需要它。","annotations":[
		{"text":"The girl who lives next door","type":"subject"},
		{"text":"who lives next door","type":"attributive","form":"clause","head":"girl"},
		{"text":"bought","type":"predicate"},
		{"text":"a new car","type":"object"},
		{"text":"because she needed it","type":"adverbial","form":"clause","sense":"cause","head":"bought"},
		{"text":"she","type":"subject","antecedent":"girl"},
		{"text":"it","type":"object","antecedent":"car"}
	],"expressions":[]}`
	analysis, err := ParseAnalysis(line, doc)
	if err != nil {
		t.Fatal(err)
	}
	byText := map[string]Annotation{}
	for _, a := range analysis.Annotations {
		byText[a.Text] = a
	}
	checks := []struct {
		text, target string
		rel          Relation
	}{
		{"who lives next door", "girl", RelationHead},
		{"because she needed it", "bought", RelationHead},
		{"she", "girl", RelationAntecedent},
		{"it", "car", RelationAntecedent},
	}
	for _, c := range checks {
		a := byText[c.text]
		if a.Relation != c.rel || !a.HasTarget() {
			t.Fatalf("%q relation %v target %v", c.text, a.Relation, a.HasTarget())
		}
		runes := []rune(line)
		if got := string(runes[a.TargetStart:a.TargetEnd]); got != c.target {
			t.Fatalf("%q target %q, want %q", c.text, got, c.target)
		}
	}
	if !byText["who lives next door"].HasTarget() || byText["who lives next door"].TargetText(line) != "girl" {
		t.Fatal("clause target missing")
	}
}

func TestParseDoesNotGuessAmbiguousTargets(t *testing.T) {
	const line = "She saw the car and the car hit it."
	doc := `{"translation":"","annotations":[
		{"text":"She","type":"subject","antecedent":"car"},
		{"text":"it","type":"object","antecedent":"car"}
	],"expressions":[]}`
	analysis, err := ParseAnalysis(line, doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range analysis.Annotations {
		if a.HasTarget() || a.Relation != RelationNone {
			t.Fatalf("%q guessed an ambiguous target: %+v", a.Text, a)
		}
	}
	// With the occurrence given, the target is reliable.
	doc2 := `{"translation":"","annotations":[
		{"text":"it","type":"object","antecedent":"car","antecedent_occurrence":2}
	],"expressions":[]}`
	analysis, err = ParseAnalysis(line, doc2)
	if err != nil || len(analysis.Annotations) != 1 || !analysis.Annotations[0].HasTarget() {
		t.Fatalf("occurrence target: %+v %v", analysis, err)
	}
	a := analysis.Annotations[0]
	if got := string([]rune(line)[a.TargetStart:a.TargetEnd]); got != "car" {
		t.Fatalf("target %q at %d", got, a.TargetStart)
	}
}

func TestParseKeepsOldHeadResultsWhenUnambiguous(t *testing.T) {
	const line = "The book that I bought was cheap."
	old := `{"translation":"我买的那本书很便宜。","annotations":[
		{"text":"that I bought","type":"attributive","form":"clause","head":"book"}
	],"expressions":[]}`
	analysis, err := ParseAnalysis(line, old)
	if err != nil || len(analysis.Annotations) != 1 {
		t.Fatalf("old analysis: %+v %v", analysis, err)
	}
	a := analysis.Annotations[0]
	if a.Relation != RelationHead || !a.HasTarget() || a.TargetText(line) != "book" {
		t.Fatalf("old head not resolved: %+v", a)
	}
	legacy, err := Parse(line, `[{"text":"that I bought","type":"attributive","form":"clause","head":"book"}]`)
	if err != nil || len(legacy) != 1 || !legacy[0].HasTarget() {
		t.Fatalf("legacy array: %+v %v", legacy, err)
	}
}
