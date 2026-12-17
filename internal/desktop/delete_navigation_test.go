package desktop

import (
	"testing"

	"earloop/internal/library"
)

func TestLibraryConfirmDeletionKeepsPageAndPlayingEpisode(t *testing.T) {
	a, _, _ := deletionApp(t)
	for i := range a.items {
		if a.items[i].Episode.ID == "mine" {
			a.selectEpisode(i)
			break
		}
	}
	a.showID = "previously-visited-show"
	a.page = pageLibrary
	player := a.player
	tt := newTester(a, 1340, 900)
	if err := tt.Click("更多 My own file"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.page != pageLibrary || a.item() == nil || a.item().Episode.ID != "mine" || a.player != player {
		t.Fatalf("deletion navigated or changed playback: page=%v item=%+v", a.page, a.item())
	}
	if len(a.items) != 1 {
		t.Fatalf("deleted item is still present: %+v", a.items)
	}
}

func TestBatchDeletionKeepsLibraryWithPreviouslyVisitedShow(t *testing.T) {
	a, _, _ := deletionApp(t)
	a.page, a.showID = pageLibrary, "previously-visited-show"
	a.pick.begin()
	a.pick.doomed = []string{"mine", "own"}
	a.finishDeletion()
	if a.page != pageLibrary || len(a.items) != 0 || a.pick.active {
		t.Fatalf("batch deletion navigated or failed: page=%v items=%+v", a.page, a.items)
	}
}

func TestSubscriptionDeletionRefreshesWithoutResettingView(t *testing.T) {
	a, _, _ := deletionApp(t)
	show := library.Show{ID: "subscription", Title: "Podcast", FeedURL: "https://example.test/feed"}
	if _, err := a.store.SaveShow(show, []library.ShowItem{{GUID: "episode", Title: "Downloaded", AudioURL: "https://example.test/audio"}}); err != nil {
		t.Fatal(err)
	}
	if err := a.store.MarkImported(show.ID, "episode", "mine"); err != nil {
		t.Fatal(err)
	}
	a.openShow(show.ID)
	a.showFilter.year = 2020
	list := a.showList
	a.deleteMaterial("mine")
	if a.page != pageShows || a.showID != show.ID || a.showFilter.year != 2020 || a.showList != list {
		t.Fatal("refresh reset subscription navigation, scroll state or filters")
	}
	if len(a.showItems) != 1 || a.showItems[0].EpisodeID != "" {
		t.Fatalf("subscription import state not refreshed: %+v", a.showItems)
	}
}
