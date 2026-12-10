package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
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
	// A stalled download must not be read beyond the most recent episodes.
	feed, err := ParseFeed(io.MultiReader(strings.NewReader(b.String()), iotest.ErrReader(errors.New("feed tail timed out"))))
	if err != nil || feed.Title != "Huge" || len(feed.Items) != maxFeedItems || feed.Items[0].Title != "Ep 0" {
		t.Fatalf("got %d items, err %v", len(feed.Items), err)
	}
}

// countReader counts the bytes a reader hands out.
type countReader struct {
	r io.Reader
	n int
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

// A page that only says which episode came last reads the start of a listing,
// never its end: the newest episodes are its first, and the rest of a big
// listing is megabytes of text nobody asked for.
func TestHeadReadsOnlyTheStartOfAHugeListing(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<rss version="2.0"><channel><title>Huge</title>`)
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&b, `<item><title>Ep %d</title><guid>g%d</guid><pubDate>Mon, 02 Jan 2006 15:04:05 +0000</pubDate><description>%s</description><enclosure url="https://x.test/%d.mp3" type="audio/mpeg"/></item>`,
			i, i, strings.Repeat("word ", 400), i)
	}
	// A stalled tail must not be reached at all.
	read := &countReader{r: io.MultiReader(strings.NewReader(b.String()), iotest.ErrReader(errors.New("feed tail timed out")))}
	feed, err := parseFeedHead(read)
	if err != nil || feed.Title != "Huge" || len(feed.Items) != maxHeadItems || feed.Items[0].Title != "Ep 0" {
		t.Fatalf("got %d items of %q, err %v", len(feed.Items), feed.Title, err)
	}
	if read.n > 200<<10 {
		t.Fatalf("read %d bytes, want the head of a %d byte listing at most", read.n, b.Len())
	}
}

// Head reads a feed over HTTP, and refuses a media address that is no listing.
func TestHeadReadsAFeedOverHTTP(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<rss version="2.0"><channel><title>Show</title><image><url>https://example.com/cover.jpg</url></image>`)
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&b, `<item><title>Ep %d</title><guid>g%d</guid><enclosure url="https://x.test/%d.mp3" type="audio/mpeg"/></item>`, i, i, i)
	}
	b.WriteString(`</channel></rss>`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, b.String())
	}))
	defer srv.Close()
	r := NewResolver()
	r.HTTP = srv.Client()
	feed, err := r.Head(context.Background(), srv.URL+"/feed.xml")
	if err != nil {
		t.Fatal(err)
	}
	if feed.Title != "Show" || feed.Cover != "https://example.com/cover.jpg" || len(feed.Items) != maxHeadItems {
		t.Fatalf("got %q, cover %q, %d items", feed.Title, feed.Cover, len(feed.Items))
	}
	if _, err := r.Head(context.Background(), srv.URL+"/episode.mp3"); err == nil {
		t.Fatal("an audio address was read as a listing")
	}
}

// A re-read of a subscription stops at the episode it already lists: a check
// for updates costs the episodes above it, not the listing behind them.
func TestUpdatesStopAtAnEpisodeThatIsStored(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<rss version="2.0"><channel><title>Show</title>`)
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&b, `<item><title>Ep %d</title><guid>g%d</guid><description>%s</description><enclosure url="https://x.test/%d.mp3" type="audio/mpeg"/></item>`,
			i, i, strings.Repeat("word ", 400), i)
	}
	b.WriteString(`</channel></rss>`)
	known := map[string]bool{"g3": true}
	read := &countReader{r: strings.NewReader(b.String())}
	feed, err := parseFeedUntil(read, func(guid string) bool { return known[guid] })
	if err != nil {
		t.Fatal(err)
	}
	// The stored episode comes back too, with whatever the listing now says
	// about it; the ones behind it do not.
	if len(feed.Items) != 4 || feed.Items[3].Title != "Ep 3" {
		t.Fatalf("%d items, newest %q", len(feed.Items), feed.Items[0].Title)
	}
	if read.n > len(b.String())/2 {
		t.Fatalf("read %d of %d bytes, want only the episodes above the stored one", read.n, b.Len())
	}
	// A subscription that lists nothing of it yet is read as usual.
	feed, err = parseFeedUntil(strings.NewReader(b.String()), func(string) bool { return false })
	if err != nil || len(feed.Items) != 30 {
		t.Fatalf("%d items, err %v", len(feed.Items), err)
	}
}
