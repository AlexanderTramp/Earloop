package desktop

import (
	"testing"
	"time"

	"earloop/internal/library"
)

func TestCollectionPageGathersWordsGrammarExpressionsAndDifficulties(t *testing.T) {
	a, _, _ := overviewTestApp(t)
	picks := []library.Pick{
		{EpisodeID: "e", Kind: "expressions", Text: "Another one", Note: "再来一个", SegmentID: "b"},
		{EpisodeID: "e", Kind: "difficulties", Text: "Spoken line", Note: "语速快", Type: "speech", SegmentID: "a"},
		{EpisodeID: "e", Kind: "words", Text: "another", Note: "另一个", SegmentID: "b"},
		{EpisodeID: "e", Kind: "grammar", Text: "Spoken line", Note: "过去分词作定语", SegmentID: "a"},
	}
	for _, p := range picks {
		if err := a.store.SetPick(p, true); err != nil {
			t.Fatal(err)
		}
	}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if tt.HasText("生词本") {
		t.Fatal("the sidebar has one entry for what is saved")
	}
	if err := tt.Click("收藏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, name := range []string{"生词  1", "语法  1", "表达  1", "难点  1"} {
		if !tt.HasText(name) {
			t.Fatalf("the page must offer %q", name)
		}
	}
	if !tt.HasText("另一个") {
		t.Fatal("missing word saved from the overview")
	}
	if err := tt.Click("语法  1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("过去分词作定语") {
		t.Fatal("missing grammar point saved from the overview")
	}
	if err := tt.Click("取消收藏语法 Spoken line"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("语法  0") || tt.HasText("过去分词作定语") {
		t.Fatal("removed grammar point still listed")
	}
	if err := tt.Click("表达  1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.collectTab != collectExpressions || !tt.HasText("Another one") || !tt.HasText("再来一个") || !tt.HasText("Another one.") {
		t.Fatal("the expression must show with the sentence it came from")
	}
	if tt.HasText("语速快") {
		t.Fatal("a category shows only its own entries")
	}
	tt.Advance(time.Second)
	saveScreenshot(t, tt, "collection-expressions", [2]int{1340, 900})
	if err := tt.Click("难点  1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("语速连读") || !tt.HasText("语速快") || !tt.HasText("Spoken line.") {
		t.Fatal("the difficulty must show its kind, reason and sentence")
	}
	tt.Advance(time.Second)
	saveScreenshot(t, tt, "collection-difficulties", [2]int{1340, 900})

	// Taking an entry back empties the category and the count follows.
	if err := tt.Click("取消收藏难点 Spoken line"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("难点  0") || !tt.HasText("还没有收藏的难点。") {
		t.Fatal("a removed entry must leave the category")
	}
	if left, _ := a.store.AllPicks("difficulties"); len(left) != 0 {
		t.Fatalf("the store kept %+v", left)
	}
	// The sidebar goes back to the category last looked at.
	a.page = pageHome
	tt.Frame()
	if err := tt.Click("收藏"); err != nil || a.collectTab != collectDifficulties {
		t.Fatalf("%v: the page must reopen on the same category, got %d", err, a.collectTab)
	}
}

func TestCollectionSwitchFitsBothWindowSizes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, _, _ := overviewTestApp(t)
		if err := a.store.SetPick(library.Pick{EpisodeID: "e", Kind: "difficulties", Text: "Spoken line", Note: "语速快，连读较多", Type: "speech", SegmentID: "a"}, true); err != nil {
			t.Fatal(err)
		}
		a.openCollection(collectDifficulties)
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		tt.Advance(time.Second)
		saveScreenshot(t, tt, "collection", size)
		for _, name := range collectionNames {
			if !tt.HasText(name) {
				t.Fatalf("%v: %q is not on the switch", size, name)
			}
		}
	}
}
