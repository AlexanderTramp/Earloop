package source

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseFeedKeepsTheNewestEpisodesOfAHugeListing(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<rss version="2.0"><channel><title>Huge</title>`)
	for i := 0; i < maxFeedItems+50; i++ {
		fmt.Fprintf(&b, `<item><title>Ep %d</title><guid>g%d</guid><enclosure url="https://x.test/%d.mp3" type="audio/mpeg"/></item>`, i, i, i)
	}
	// The listing is cut off in the middle of an episode, as a download that
	// hit the size limit would be.
	b.WriteString(`<item><title>Cut`)
	feed, err := ParseFeed(strings.NewReader(b.String()))
	if err != nil || feed.Title != "Huge" || len(feed.Items) != maxFeedItems || feed.Items[0].Title != "Ep 0" {
		t.Fatalf("got %d items, err %v", len(feed.Items), err)
	}
}
