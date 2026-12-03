package dict

import "testing"

func load(t *testing.T) *Dict {
	t.Helper()
	d, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestLookupFoldsInflectionsIntoTheHeadword(t *testing.T) {
	d := load(t)
	for _, token := range []string{"emerging", "Emerged", "emerge", "emerge’s"} {
		e, ok := d.Lookup(token)
		if !ok || e.Lemma != "emerge" {
			t.Fatalf("Lookup(%q) = %+v, %v; want emerge", token, e, ok)
		}
	}
	e, _ := d.Lookup("emerge")
	if e.IPA == "" || len(Senses(e.Meaning)) == 0 {
		t.Fatalf("entry has no phonetic or meaning: %+v", e)
	}
	if _, ok := d.Lookup("qzxv"); ok {
		t.Fatal("a made-up word was found")
	}
}

func TestAFormGoesToTheMoreCommonHeadword(t *testing.T) {
	d := load(t)
	// ECDICT also lists "does" as the plural of the deer "doe".
	for token, want := range map[string]string{"does": "do", "Does": "do", "routed": "route", "programmed": "program"} {
		e, ok := d.Lookup(token)
		if !ok || e.Lemma != want {
			t.Fatalf("Lookup(%q) = %+v, %v; want %s", token, e, ok, want)
		}
	}
	for _, p := range Tokenize(d, "Does it work? She does.", CET4) {
		if p.Word && p.New {
			t.Fatalf("%q was marked as a new word", p.Text)
		}
	}
}

func TestLabelNamesTheEasiestList(t *testing.T) {
	d := load(t)
	if e, _ := d.Lookup("image"); e.Label() == "" {
		t.Fatalf("image has no list: %+v", e)
	}
	if (Entry{}).Label() != "" {
		t.Fatal("an entry on no list has a label")
	}
}

func TestIsNewDependsOnTheLevel(t *testing.T) {
	// On the 考研 list only, and rarer than the common-word cutoff.
	e := Entry{Tags: tagKaoyan, Rank: 9000}
	if !e.IsNew(CET4) || !e.IsNew(CET6) || e.IsNew(Kaoyan) {
		t.Fatalf("level handling is off for %+v", e)
	}
	if (Entry{Tags: tagGRE, Rank: 100}).IsNew(CET4) {
		t.Fatal("a very common word was marked new")
	}
	if !(Entry{Rank: 7000}).IsNew(CET4) || (Entry{Rank: 30000}).IsNew(CET4) {
		t.Fatal("untagged words follow the rank window")
	}
}

func TestSensesSetThePartOfSpeechApart(t *testing.T) {
	got := Senses("n. 影像, 肖像\nvt. 作...的像\n  \n没有词性")
	want := []Sense{{"n.", "影像, 肖像"}, {"vt.", "作...的像"}, {"", "没有词性"}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sense %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestTokenizeKeepsEveryCharacterAndMarksNewWords(t *testing.T) {
	d := load(t)
	text := `"Tell me," said Chang. It's emerging!`
	var joined string
	words := map[string]Part{}
	for _, p := range Tokenize(d, text, CET4) {
		joined += p.Text
		if p.Word {
			words[p.Text] = p
		}
	}
	if joined != text {
		t.Fatalf("parts rejoin to %q", joined)
	}
	if words["Chang"].New {
		t.Fatal("a name was marked new")
	}
	if words["emerging"].Lemma != "emerge" {
		t.Fatalf("emerging = %+v", words["emerging"])
	}
	if p := Tokenize(nil, "hello", CET4); len(p) != 1 || !p[0].Word || p[0].Lemma != "" {
		t.Fatalf("without a dictionary: %+v", p)
	}
}
