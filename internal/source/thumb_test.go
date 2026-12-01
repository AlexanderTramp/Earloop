package source

import (
	"strings"
	"testing"
)

func TestRSSItemPictureAndYouTubeThumbnail(t *testing.T) {
	rss := `<rss xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd" xmlns:media="http://search.yahoo.com/mrss/"><channel><title>Show</title>
<item><title>One</title><guid>1</guid><enclosure url="https://x/1.mp3" type="audio/mpeg"/><itunes:image href="https://x/one.jpg"/></item>
<item><title>Two</title><guid>2</guid><enclosure url="https://x/2.mp3" type="audio/mpeg"/><media:thumbnail url="https://x/two.jpg"/></item>
<item><title>Three</title><guid>3</guid><enclosure url="https://x/3.mp3" type="audio/mpeg"/></item></channel></rss>`
	feed, err := ParseFeed(strings.NewReader(rss))
	if err != nil {
		t.Fatal(err)
	}
	got := []string{feed.Items[0].Thumb, feed.Items[1].Thumb, feed.Items[2].Thumb}
	want := []string{"https://x/one.jpg", "https://x/two.jpg", ""}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d picture = %q, want %q", i, got[i], want[i])
		}
	}
	atom := `<feed xmlns:yt="http://www.youtube.com/xml/schemas/2015" xmlns:media="http://search.yahoo.com/mrss/"><title>Videos</title><author><name>Chan</name></author>
<entry><yt:videoId>abcdefghijk</yt:videoId><title>V</title><published>2026-01-01T00:00:00+00:00</published><media:group><media:thumbnail url="https://i.ytimg.com/vi/abcdefghijk/hqdefault.jpg"/></media:group></entry></feed>`
	feed, err = ParseFeed(strings.NewReader(atom))
	if err != nil || feed.Items[0].Thumb != "https://i.ytimg.com/vi/abcdefghijk/hqdefault.jpg" {
		t.Fatalf("%+v %v", feed.Items, err)
	}
}
