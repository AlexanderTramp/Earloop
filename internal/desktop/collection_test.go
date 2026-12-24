package desktop

import (
	"testing"
	"time"

	"earloop/internal/library"
	"github.com/egoist/mygo/ui"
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
	a.page = pageHome
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if tt.HasText("生词本") {
		t.Fatal("the sidebar has one entry for what is saved")
	}
	if err := tt.Click("生词宝库"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, name := range collectionNames {
		if !tt.HasText(name) {
			t.Fatalf("the page must offer %q", name)
		}
		if tt.HasText(name+"  1") || tt.HasText(name+"  0") {
			t.Fatalf("the category switch must not carry counts: %q", name)
		}
	}
	if !tt.HasText("另一个") {
		t.Fatal("missing word saved from the overview")
	}
	if err := tt.Click("语法"); err != nil {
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
	if !tt.HasText("还没有收藏的语法。") || tt.HasText("过去分词作定语") {
		t.Fatal("removed grammar point still listed")
	}
	if err := tt.Click("表达"); err != nil {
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
	if err := tt.Click("难点"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if (!tt.HasText("语速连读") && !tt.HasText("听力难点")) || !tt.HasText("语速快") || !tt.HasText("Spoken line.") {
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
	if !tt.HasText("还没有收藏的难点。") {
		t.Fatal("a removed entry must leave the category")
	}
	if left, _ := a.store.AllPicks("difficulties"); len(left) != 0 {
		t.Fatalf("the store kept %+v", left)
	}
	// The sidebar goes back to the category last looked at.
	a.page = pageHome
	tt.Frame()
	if err := tt.Click("生词宝库"); err != nil || a.collectTab != collectDifficulties {
		t.Fatalf("%v: the page must reopen on the same category, got %d", err, a.collectTab)
	}
}

func TestCollectionSwitchFitsBothWindowSizes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, _, _ := overviewTestApp(t)
		if err := a.store.SetPick(library.Pick{EpisodeID: "e", Kind: "difficulties", Text: "Spoken line", Note: "语速快，连读较多", Type: "speech", SegmentID: "a"}, true); err != nil {
			t.Fatal(err)
		}
		for _, word := range []string{"another", "example"} {
			if err := a.store.SetPick(library.Pick{EpisodeID: "e", Kind: "words", Text: word, Note: "单词", SegmentID: "b"}, true); err != nil {
				t.Fatal(err)
			}
		}
		a.openCollection(collectWords)
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		tt.Advance(time.Second)
		first, ok := tt.AccessByRole(ui.RoleButton, "取消收藏生词 another")
		second, ok2 := tt.AccessByRole(ui.RoleButton, "取消收藏生词 example")
		if !ok || !ok2 || (first.Bounds.X == second.Bounds.X && first.Bounds.Y == second.Bounds.Y) {
			t.Fatalf("%v: expected separate saved word cards, got %v and %v", size, first, second)
		}
		saveScreenshot(t, tt, "collection-words", size)
		a.openCollection(collectDifficulties)
		tt.Frame()
		tt.Advance(time.Second)
		saveScreenshot(t, tt, "collection", size)
		var firstTab, last ui.Rect
		for i, name := range collectionNames {
			if !tt.HasText(name) {
				t.Fatalf("%v: %q is not on the switch", size, name)
			}
			if tt.HasText(name+"  1") || tt.HasText(name+"  0") {
				t.Fatalf("%v: %q carries a count on the switch", size, name)
			}
			tab, ok := tt.AccessByRole(ui.RoleButton, name)
			if !ok {
				t.Fatalf("%v: tab %q is not a button", size, name)
			}
			if i == 0 {
				firstTab = tab.Bounds
			} else if delta := centerY(tab.Bounds) - centerY(firstTab); delta < -2 || delta > 2 {
				t.Fatalf("%v: category switch tabs are not on one line: first %v tab %v", size, firstTab, tab.Bounds)
			}
			last = tab.Bounds
		}
		if last.X+last.W > float32(size[0]) {
			t.Fatalf("%v: category switch overflows window: %v", size, last)
		}
	}
}

func TestCollectionGroupsListeningNotesIntoBroadCategories(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, _, _ := overviewTestApp(t)
		picks := []library.Pick{
			{EpisodeID: "e", Kind: "key_words", Text: "glow", Note: "发光", Type: "verb", SegmentID: "a"},
			{EpisodeID: "e", Kind: "hard_words", Text: "known", Note: "容易听漏", Type: "adjective", SegmentID: "a"},
			{EpisodeID: "e", Kind: "technical_words", Text: "latency", Note: "延迟", SegmentID: "b"},
			{EpisodeID: "e", Kind: "long_sentences", Text: "What matters is how it ends.", Note: "主语从句", Pattern: "What ... is how ...", SegmentID: "b"},
			{EpisodeID: "e", Kind: "collocations", Text: "take a toll on", Note: "造成损害", SegmentID: "b"},
			{EpisodeID: "e", Kind: "informal", Text: "kind of", Note: "有点儿", SegmentID: "a"},
			{EpisodeID: "e", Kind: "listening", Text: "would have", Type: "缩读", Note: "读成 would've", SegmentID: "a"},
		}
		for _, p := range picks {
			if err := a.store.SetPick(p, true); err != nil {
				t.Fatal(err)
			}
		}
		a.openCollection(collectWords)
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		tt.Advance(time.Second)
		for _, label := range []string{"重点词汇", "难点词汇", "专业词汇"} {
			if !tt.HasText(label) {
				t.Fatalf("%v: a saved word must still say it came from %q", size, label)
			}
		}
		saveScreenshot(t, tt, "collection-notes-words", size)
		if err := tt.Click("表达"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(time.Second)
		for _, label := range []string{"固定搭配/惯用表达", "口语/非正式表达", "take a toll on", "kind of"} {
			if !tt.HasText(label) {
				t.Fatalf("%v: the expression category is missing %q", size, label)
			}
		}
		saveScreenshot(t, tt, "collection-notes-expressions", size)
		if err := tt.Click("难点"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(time.Second)
		for _, label := range []string{"长难句", "听音难点", "What ... is how ...", "缩读", "读成 would've"} {
			if !tt.HasText(label) {
				t.Fatalf("%v: the difficulty category is missing %q", size, label)
			}
		}
		saveScreenshot(t, tt, "collection-notes-difficulties", size)
	}
}
