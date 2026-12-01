package desktop

import (
	"context"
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
	if len(a.picked(libraryRows(a.items, ""))) != 0 {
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
	if got := a.picked(libraryRows(a.items, a.libraryQuery)); len(got) != 1 || got[0] != "own" {
		t.Fatalf("picked = %v", got)
	}
}

func TestRetiredSubscriptionsAreRemovedOnce(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	saved := retiredSubscriptions
	link := srv.URL + "/feed"
	retiredSubscriptions = []string{link}
	t.Cleanup(func() { retiredSubscriptions = saved })

	resolved, err := a.resolver.Resolve(context.Background(), link)
	if err != nil {
		t.Fatal(err)
	}
	show, items := newShow(resolved.URL, resolved.Feed)
	if _, err := a.store.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	a.page = pageHome
	a.enqueueImport(a.shows[0], items[0], "")
	if len(a.items) != 1 {
		t.Fatalf("the episode should be downloaded: %d", len(a.items))
	}
	file := a.items[0].Episode.MediaPath

	a.retireDefaults()
	if len(a.shows) != 0 || len(a.items) != 0 || exists(file) {
		t.Fatalf("shows %d, items %d, file kept %v", len(a.shows), len(a.items), exists(file))
	}
	if a.notice == "" {
		t.Fatal("the learner is told")
	}

	// Subscribing again by hand is the learner's choice; it stays.
	if _, err := a.store.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	a.retireDefaults()
	if len(a.shows) != 1 {
		t.Fatal("a retired show added again must stay")
	}
}
