package desktop

import (
	"slices"
	"testing"

	"earloop/internal/library"
)

func TestSubscriptionsAreGroupedByKind(t *testing.T) {
	shows := []library.Show{
		{Title: "My own show", FeedURL: "https://example.com/a.xml"},
		{Title: "6 Minute English", FeedURL: "https://feeds.bbci.co.uk/learningenglish/english/features/6-minute-english/rss"},
		{Title: "Up First from NPR", FeedURL: "https://feeds.npr.org/510318/podcast.xml"},
		{Title: "English by Jay - Sprout", FeedURL: "https://www.youtube.com/feeds/videos.xml?channel_id=UCXtj403nEjWU073xESSMi9w"},
		{Title: "The Daily", FeedURL: "https://feeds.simplecast.com/54nAGcIl"},
		{Title: "Another of mine", FeedURL: "https://example.com/b.xml"},
	}
	groups := groupByKind(shows)
	var names []string
	for _, g := range groups {
		names = append(names, g.name)
	}
	if want := []string{"实时新闻", "实时播客", channelBBC, channelYouTube, otherKind}; !slices.Equal(names, want) {
		t.Fatalf("groups = %v, want %v", names, want)
	}
	if got := groups[2].shows; !slices.Equal(got, []int{1}) {
		t.Fatalf("learning shows = %v", got)
	}
	if got := groups[4].shows; !slices.Equal(got, []int{0, 5}) {
		t.Fatalf("a group keeps the subscriptions' own order: %v", got)
	}
	rows := showsRows(shows)
	if len(rows) != 11 || rows[0].show != -1 || rows[0].heading != "实时新闻" || rows[4].count != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	if got := groupByKind(nil); len(got) != 0 {
		t.Fatalf("no subscriptions, no groups: %+v", got)
	}
}

func TestMainlandSubscriptionOverview(t *testing.T) {
	a := &app{}
	a.prefs.Region = regionChina
	var shows []library.Show
	for _, r := range a.defaultShows() {
		shows = append(shows, library.Show{Title: r.Name, FeedURL: r.Link})
	}
	// An unrelated podcast can have the same title as a BBC mirror.
	shows = append(shows, library.Show{Title: "6 Minute English", FeedURL: "https://www.xiaoyuzhoufm.com/podcast/custom"})
	var headings []string
	for _, row := range showsRows(shows) {
		if row.show < 0 {
			headings = append(headings, row.heading)
		}
	}
	if want := []string{"实时新闻", "实时播客", channelBBC, "哔哩哔哩", channelXiaoyuzhou}; !slices.Equal(headings, want) {
		t.Fatalf("groups = %v, want %v", headings, want)
	}
}

// A YouTube channel is subscribed as its feed, not at the address the list
// gives, and a feed may name itself a little differently.
func TestRecommendationMatchesItsSubscription(t *testing.T) {
	r := recommendation{Name: "All Ears English", Link: "https://www.youtube.com/channel/UCajKaiBJSwYcDFbfMICpSpA"}
	if !isRecommendation(library.Show{Title: "All Ears English", FeedURL: "https://www.youtube.com/feeds/videos.xml?playlist_id=UULFajKaiBJSwYcDFbfMICpSpA"}, r) {
		t.Fatal("the channel's feed is the recommendation")
	}
	if isRecommendation(library.Show{Title: "All Ears English Podcast", FeedURL: "https://www.xiaoyuzhoufm.com/podcast/x"}, r) {
		t.Fatal("another channel's show of the same name is not")
	}
}
