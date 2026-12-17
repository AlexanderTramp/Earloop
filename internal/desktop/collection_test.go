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
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if tt.HasText("生词本") {
		t.Fatal("the sidebar has one entry for what is saved")
	}
	if err := tt.Click("收藏"); err != nil {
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
	if !tt.HasText("还没有收藏的难点。") {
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
		if !ok || !ok2 || first.Bounds.Y == second.Bounds.Y {
			t.Fatalf("%v: expected separate saved word rows, got %v and %v", size, first, second)
		}
		assertNear(t, "word actions share a right edge", first.Bounds.X, second.Bounds.X)
		saveScreenshot(t, tt, "collection-words", size)
		a.openCollection(collectDifficulties)
		tt.Frame()
		tt.Advance(time.Second)
		saveScreenshot(t, tt, "collection", size)
		title := textNode(t, tt, "收藏")
		var last ui.Rect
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
				if delta := centerY(tab.Bounds) - centerY(title); delta < -2 || delta > 2 {
					t.Fatalf("%v: category switch and title are not on one line: title %v tab %v", size, title, tab.Bounds)
				}
				if tab.Bounds.X < title.X+title.W {
					t.Fatalf("%v: category switch must sit right of the title: title %v tab %v", size, title, tab.Bounds)
				}
			}
			last = tab.Bounds
		}
		wantRight := title.X + min(listPageWidth, float32(size[0])-a.sidebarSpan()-2*space5) - space1
		if delta := last.X + last.W - wantRight; delta < -3 || delta > 3 {
			t.Fatalf("%v: category switch is not flush right: right %.1f want %.1f (%v)", size, last.X+last.W, wantRight, last)
		}
	}
}
