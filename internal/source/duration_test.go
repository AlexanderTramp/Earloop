package source

import (
	"strings"
	"testing"
)

func TestParseClockReadsEveryWayALengthIsWritten(t *testing.T) {
	for text, want := range map[string]float64{"402": 402, "6:42": 402, "00:06:42": 402, "1:02:03": 3723, " 12:31 ": 751, "": 0, "soon": 0, "1:xx": 0} {
		if got := parseClock(text); got != want {
			t.Fatalf("%q: %v, want %v", text, got, want)
		}
	}
}

func TestRSSItemsCarryTheirLength(t *testing.T) {
	feed, err := ParseFeed(strings.NewReader(`<rss xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel><title>T</title>
<item><title>A</title><guid>a</guid><enclosure url="https://e/a.mp3" type="audio/mpeg"/><itunes:duration>00:12:31</itunes:duration></item>
<item><title>B</title><guid>b</guid><enclosure url="https://e/b.mp3" type="audio/mpeg"/></item></channel></rss>`))
	if err != nil || len(feed.Items) != 2 || feed.Items[0].Duration != 751 || feed.Items[1].Duration != 0 {
		t.Fatalf("%+v, %v", feed.Items, err)
	}
}
