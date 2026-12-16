package source

import (
	"strings"
	"testing"
)

func TestParseAtomUsesChannelNameAndWatchLinks(t *testing.T) {
	feed, err := ParseFeed(strings.NewReader(channelFeedXML))
	if err != nil {
		t.Fatal(err)
	}
	if feed.Title != "Daily English" || feed.Author != "Daily English" || feed.Cover != "https://i.ytimg.com/vi/abcDEF12345/hqdefault.jpg" {
		t.Fatalf("bad show: %+v", feed)
	}
	item := feed.Items[0]
	if item.GUID != "yt:video:abcDEF12345" || item.AudioURL != "https://www.youtube.com/watch?v=abcDEF12345" || item.Description != "Learn one phrase." || item.Published.Year() != 2026 {
		t.Fatalf("bad item: %+v", item)
	}
}

func TestAtomReadsViewCounts(t *testing.T) {
	feed, err := ParseFeed(strings.NewReader(strings.Replace(channelFeedXML, `<media:description>`, `<media:community><media:statistics views="50138"/></media:community><media:description>`, 1)))
	if err != nil || feed.Items[0].Views != 50138 {
		t.Fatalf("views: %+v, %v", feed.Items, err)
	}
}
