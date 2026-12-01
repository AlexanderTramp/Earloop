package desktop

import (
	"testing"

	"earloop/internal/library"
)

func TestSubscriptionsAreGroupedByChannel(t *testing.T) {
	shows := []library.Show{
		{Title: "RSS one", FeedURL: "https://example.com/a.xml"},
		{Title: "Channel", FeedURL: "https://www.youtube.com/feeds/videos.xml?channel_id=x"},
		{Title: "Xyz", FeedURL: "https://www.xiaoyuzhoufm.com/podcast/abc"},
		{Title: "RSS two", FeedURL: "https://example.com/b.xml"},
	}
	groups := groupByChannel(shows)
	if len(groups) != 3 || groups[0].name != channelYouTube || groups[1].name != channelPodcast || len(groups[1].shows) != 2 || groups[2].name != channelXiaoyuzhou {
		t.Fatalf("groups = %+v", groups)
	}
	if groups[1].shows[0] != 0 || groups[1].shows[1] != 3 {
		t.Fatalf("a channel keeps the subscriptions' own order: %+v", groups[1])
	}
	rows := showsRows(shows)
	if len(rows) != 7 || rows[0].show != -1 || rows[0].heading != channelYouTube || rows[2].count != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	if got := groupByChannel(nil); len(got) != 0 {
		t.Fatalf("no subscriptions, no groups: %+v", got)
	}
}
