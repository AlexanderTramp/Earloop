package desktop

import (
	"testing"
)

func TestLibraryPicksEpisodesAndDeletesThem(t *testing.T) {
	a, downloaded, own := deletionApp(t)
	a.page = pageLibrary
	tt := newTester(a, 1340, 900)
	if tt.HasText("全选") {
		t.Fatal("picking starts only when asked")
	}
	if err := tt.Click("选择"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("全选") || !tt.HasText("已选 0 集") || tt.HasText("删除所选") {
		t.Fatal("picking shows the select-all box and nothing to delete yet")
	}
	// A click on the row picks the episode instead of opening it.
	if err := tt.Click("Downloaded talk"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.pick.ids["mine"] || a.page != pageLibrary || !tt.HasText("已选 1 集") {
		t.Fatalf("picked %v on page %d", a.pick.ids, a.page)
	}
	// The select-all box picks every shown episode, and again, none.
	if err := tt.Click("全选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.pick.ids["mine"] || !a.pick.ids["own"] || !tt.HasText("已选 2 集") {
		t.Fatalf("picked %v", a.pick.ids)
	}
	if err := tt.Click("全选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	materials := a.materials()
	visible := materialVisibleIDs(materialRows(materials, a.libraryQuery, a.groupUI.filter, a.memberships, a.groups, a.groupUI.byGroup), materials)
	if len(a.pickedIDs(visible)) != 0 {
		t.Fatalf("picked %v", a.pick.ids)
	}
	// Deleting asks first, then deletes the picked ones only.
	if err := tt.Click("Downloaded talk"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("删除所选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.items) != 2 || !tt.HasText("确认删除 1 集") {
		t.Fatal("the first click only asks")
	}
	if err := tt.Click("确认删除 1 集"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.items) != 1 || a.items[0].Episode.ID != "own" || exists(downloaded) || !exists(own) {
		t.Fatalf("items = %d", len(a.items))
	}
	if a.pick.active || a.notice != "已删除 1 集。订阅里仍可重新下载。" {
		t.Fatalf("pick %+v notice %q", a.pick, a.notice)
	}
}

func TestLibraryPickIgnoresEpisodesTheSearchHides(t *testing.T) {
	a, _, _ := deletionApp(t)
	a.pick.begin()
	a.pick.set("mine", true)
	a.pick.set("own", true)
	a.libraryQuery = "my own"
	materials := a.materials()
	visible := materialVisibleIDs(materialRows(materials, a.libraryQuery, a.groupUI.filter, a.memberships, a.groups, a.groupUI.byGroup), materials)
	if got := a.pickedIDs(visible); len(got) != 1 || got[0] != "own" {
		t.Fatalf("picked = %v", got)
	}
}
