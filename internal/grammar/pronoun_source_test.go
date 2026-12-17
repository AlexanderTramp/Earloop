package grammar

import "testing"

func TestPronounSpanIgnoresSubstringInsideWord(t *testing.T) {
	const sentence = "She went with it."
	notes, err := Parse(sentence, `[{"text":"it","type":"object","antecedent":"She"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 {
		t.Fatalf("kept %+v", notes)
	}
	a := notes[0]
	if a.Start != 14 || a.End != 16 {
		t.Fatalf("span %d..%d, want 14..16", a.Start, a.End)
	}
	if a.Relation != RelationAntecedent || !a.HasTarget() {
		t.Fatalf("relation %+v", a)
	}
	if start, end, ok := a.TargetRange(); !ok || start != 0 || end != 3 {
		t.Fatalf("target %d..%d %v, want 0..3", start, end, ok)
	}
}

func TestPronounRepeatedWithoutOccurrenceDoesNotLink(t *testing.T) {
	const sentence = "it is what it is."
	notes, err := Parse(sentence, `[
		{"text":"it","type":"subject","antecedent":"what"},
		{"text":"it","type":"subject","antecedent":"what","occurrence":2}
	]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 2 {
		t.Fatalf("kept %+v", notes)
	}
	if notes[0].Relation != RelationNone || notes[0].HasTarget() {
		t.Fatalf("ambiguous occurrence drew a relation: %+v", notes[0])
	}
	if notes[1].Start != 11 || notes[1].Relation != RelationAntecedent {
		t.Fatalf("explicit occurrence should link: %+v", notes[1])
	}
}

func TestRepeatedAntecedentWithoutOccurrenceDoesNotLink(t *testing.T) {
	const sentence = "The dog chased the dog and it barked."
	notes, err := Parse(sentence, `[{"text":"it","type":"subject","antecedent":"dog"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0].Start != 27 || notes[0].Relation != RelationNone || notes[0].HasTarget() {
		t.Fatalf("ambiguous antecedent drew a relation: %+v", notes)
	}
}

func TestOrdinaryComponentStillUsesSubstringLocate(t *testing.T) {
	const sentence = "She went with it."
	notes, err := Parse(sentence, `[{"text":"with","type":"adverbial"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0].Start != 9 || notes[0].Relation != RelationNone {
		t.Fatalf("ordinary component changed: %+v", notes)
	}
}
