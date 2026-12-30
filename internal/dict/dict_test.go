package dict

import (
	"encoding/json"
	"testing"
)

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

func TestLookupExactDoesNotFoldInflections(t *testing.T) {
	d := load(t)
	if e, ok := d.LookupExact("is"); ok && e.Lemma == "be" {
		t.Fatalf("LookupExact(\"is\") folded to lemma be: %+v", e)
	}
	if e, ok := d.LookupExact("emerge"); !ok || e.Lemma != "emerge" {
		t.Fatalf("LookupExact(\"emerge\") = %+v, %v", e, ok)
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

func TestSensesSetThePartOfSpeechAndTheLabelApart(t *testing.T) {
	got := Senses("n. 影像, 肖像\nvt. 作...的像\n  \n没有词性\nadj. [口语] 年长的, 大的\n[计] 存储器回收程序\nn. （常用复数）烈酒")
	want := []Sense{
		{"n.", "", "影像, 肖像"}, {"vt.", "", "作...的像"}, {"", "", "没有词性"},
		{"adj.", "口语", "年长的, 大的"}, {"", "计", "存储器回收程序"}, {"n.", "", "（常用复数）烈酒"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sense %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestASenseReadsBackAsItsLine(t *testing.T) {
	for _, line := range []string{"n. 影像, 肖像", "adj. [口语] 年长的, 大的", "[计] 存储器回收程序", "没有词性"} {
		if got := Senses(line)[0].String(); got != line {
			t.Fatalf("%q reads back as %q", line, got)
		}
	}
}

func TestEntriesCarryTheLevelAndTheExamples(t *testing.T) {
	d := load(t)
	for _, word := range []string{"image", "emerge", "happy", "contract"} {
		e, ok := d.Lookup(word)
		if !ok {
			t.Fatalf("%s is missing", word)
		}
		if e.CEFR == "" || len(e.Examples) == 0 || len(e.Examples) > 2 {
			t.Fatalf("%s: level %q, examples %+v", word, e.CEFR, e.Examples)
		}
		for _, ex := range e.Examples {
			if ex.En == "" || ex.Zh == "" {
				t.Fatalf("%s has a half example: %+v", word, ex)
			}
		}
	}
	e, _ := d.Lookup("contract")
	if senses := Senses(e.Meaning); len(senses) < 3 || senses[0].Pos != "n." {
		t.Fatalf("contract's senses should be several, the commonest first: %+v", senses)
	}
}

func TestAHeadwordOnlyECDICTHasKeepsItsMeaningWithoutLevelOrExamples(t *testing.T) {
	d := load(t)
	e, ok := d.Lookup("aging")
	if !ok || e.Meaning == "" || e.CEFR != "" || len(e.Examples) != 0 {
		t.Fatalf("aging = %+v, %v", e, ok)
	}
}

func TestLearnerDataCoversMostHeadwordsWithoutChangingTheMarking(t *testing.T) {
	d := load(t)
	withLevel, withExamples := 0, 0
	for _, w := range d.words {
		if w.CEFR != "" {
			withLevel++
		}
		if len(w.Examples) > 0 {
			withExamples++
		}
	}
	if n := len(d.words); withLevel*100 < n*90 || withExamples*100 < n*30 {
		t.Fatalf("%d headwords: %d with a level, %d with examples", n, withLevel, withExamples)
	}
	// The exam lists and the rank still come from ECDICT: these are on the
	// lists they were on before open-learner-dict joined.
	for _, word := range []string{"image", "emerge"} {
		if e, _ := d.Lookup(word); e.Label() == "" || e.Rank == 0 {
			t.Fatalf("%s lost its list or its rank: %+v", word, e)
		}
	}
}

func TestOlderDataWithFourFieldsStillLoads(t *testing.T) {
	var w rawWord
	if err := json.Unmarshal([]byte(`["ei","n. 字母",3,5]`), &w); err != nil || w.Meaning != "n. 字母" || w.Rank != 5 || w.CEFR != "" || w.Examples != nil {
		t.Fatalf("%+v, %v", w, err)
	}
	if err := json.Unmarshal([]byte(`["ə","det. 一",3,5,"A1",[["I saw a cat.","我看见一只猫。"]]]`), &w); err != nil || w.CEFR != "A1" || len(w.Examples) != 1 || w.Examples[0].Zh != "我看见一只猫。" {
		t.Fatalf("%+v, %v", w, err)
	}
}
