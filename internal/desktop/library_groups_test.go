package desktop

import (
	"strings"
	"testing"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func libraryItems() []library.Item {
	var items []library.Item
	for _, e := range []struct{ id, title, source string }{
		{"1", "Local talk", ""},
		{"2", "Video one", "YouTube · Jay"},
		{"3", "Podcast one", "播客 · BBC"},
		{"4", "夜话 一", "小宇宙 · 夜话"},
		{"5", "Video two", "YouTube · Jay"},
		{"6", "Pasted audio", "Apple Podcasts"},
	} {
		items = append(items, library.Item{Episode: study.Episode{ID: e.id, Title: e.title, Source: e.source, Segments: []study.Segment{{ID: "s", Text: "x"}}}})
	}
	return items
}

func libraryMaterialRows(items []library.Item, query string) ([]materialItem, []materialRow) {
	materials := (&app{items: items}).materials()
	return materials, materialRows(materials, query, "", nil, nil, false)
}

func TestLibraryIsGroupedByKind(t *testing.T) {
	materials, rows := libraryMaterialRows(libraryItems(), "")
	var got []string
	for _, r := range rows {
		if r.heading != "" {
			got = append(got, r.heading)
		} else {
			got = append(got, materials[r.index].id)
		}
	}
	want := []string{"YouTube", "2", "5", "播客", "3", "小宇宙", "4", "本地文件", "1", "链接", "6"}
	if len(got) != len(want) {
		t.Fatalf("rows = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("rows = %v, want %v", got, want)
		}
	}
	if rows[0].count != 2 {
		t.Fatalf("heading count = %d", rows[0].count)
	}
}

func TestLibrarySearchKeepsOnlyGroupsWithMatches(t *testing.T) {
	_, rows := libraryMaterialRows(libraryItems(), "VIDEO")
	if len(rows) != 3 || rows[0].heading != "YouTube" {
		t.Fatalf("rows = %+v", rows)
	}
	if _, none := libraryMaterialRows(libraryItems(), "没有这个"); len(none) != 0 {
		t.Fatal("no match must list nothing")
	}
}

func TestLibraryPageShowsTheGroupHeadings(t *testing.T) {
	a := &app{current: -1, items: libraryItems(), page: pageLibrary, bookmarks: map[string]bool{}}
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	for _, text := range []string{"YouTube", "播客", "小宇宙", "本地文件", "Video one", "Local talk"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q", text)
		}
	}
}

func TestLibraryCardsFillRowsAndEachGroupStartsOnItsOwnRow(t *testing.T) {
	_, rows := libraryMaterialRows(libraryItems(), "")
	grid := materialGridRows(rows, 3)
	var shape []string
	for _, row := range grid {
		if row.heading.heading != "" {
			shape = append(shape, row.heading.heading)
			continue
		}
		shape = append(shape, string(rune('0'+len(row.cards))))
	}
	// YouTube has two episodes (one row of two), the other groups one each.
	want := []string{"YouTube", "2", "播客", "1", "小宇宙", "1", "本地文件", "1", "链接", "1"}
	if len(shape) != len(want) {
		t.Fatalf("shape %v, want %v", shape, want)
	}
	for i := range want {
		if shape[i] != want[i] {
			t.Fatalf("shape %v, want %v", shape, want)
		}
	}
	for _, row := range materialGridRows(rows, 1) {
		if len(row.cards) > 1 {
			t.Fatalf("one column must hold one card per row: %v", row.cards)
		}
	}
}

func TestCardRowsSplitEntriesIntoLines(t *testing.T) {
	got := cardRows(5, 2)
	want := [][2]int{{0, 2}, {2, 4}, {4, 5}}
	if len(got) != len(want) {
		t.Fatalf("rows %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("rows %v, want %v", got, want)
		}
	}
	if len(cardRows(0, 3)) != 0 || len(cardRows(3, 1)) != 3 {
		t.Fatal("no entries give no lines; one column gives a line each")
	}
}

// A word card is wide enough for a sentence on one line: at the minimum window
// the word book and the grammar book are one column, at the default two.
func TestWordAndGrammarBooksKeepCardsWideEnoughToRead(t *testing.T) {
	a := studyApp(t)
	a.page = pageCollection // the sidebar is unfolded on a browsing page
	for _, c := range []struct {
		width, cols int
	}{{1120, 1}, {1340, 2}} {
		tt := newTester(a, c.width, 800)
		tt.Frame()
		var got int
		ui.NewTester(func(ctx *ui.Context) {
			got = a.cardColumns(ctx, collectionCardMinWidth, 3)
		}, c.width, 800).Frame()
		if got != c.cols {
			t.Fatalf("%d wide: columns %v, want %d", c.width, got, c.cols)
		}
	}
}

func TestVideoDownloadHintFollowsRegion(t *testing.T) {
	if got := learningComponents("small.en", regionChina)[3].hint; strings.Contains(got, "YouTube") {
		t.Fatalf("domestic hint mentions YouTube: %q", got)
	}
	if got := learningComponents("small.en", regionGlobal)[3].hint; !strings.Contains(got, "YouTube") {
		t.Fatalf("global hint lacks YouTube: %q", got)
	}
}
