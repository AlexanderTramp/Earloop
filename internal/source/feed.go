// Package source resolves the places content can come from: podcast RSS
// feeds, OPML subscription lists, direct media links, YouTube videos and
// local files. It knows nothing about the UI or the library database.
package source

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"earloop/internal/study"
)

const (
	maxFeedBytes = 20 << 20
	maxPageBytes = 8 << 20
)

// Feed is a podcast show with the episodes the publisher currently lists.
type Feed struct {
	BiliLists            []BiliList
	Partial              bool
	Title, Author, Cover string
	// Profile is what a YouTube channel's page says about it; empty for
	// other feeds.
	Profile Profile
	Items   []FeedItem
}

// Profile is a channel's public face.
type Profile struct {
	Banner string // wide picture across the top of the channel page
	Handle string // "@name"
	About  string
	// Stats is the channel's own wording of its size, such as
	// "41.9万位订阅者 · 44 个视频", in the language the page was served in.
	Stats string
}

// FeedItem is one listed episode. TranscriptURL is set only when the
// publisher offers an SRT or WebVTT transcript.
type FeedItem struct {
	GUID, Title, Description string
	AudioURL, TranscriptURL  string
	// Thumb is the episode's own picture, empty when the feed has none.
	Thumb     string
	Published time.Time
	Views     int64 // how often the video was watched, when the feed says so
	// Duration is the length in seconds, 0 when the listing does not say.
	Duration float64
	// Position is the item's place in a creator's upload listing (1 is newest).
	Position int
}

type rssImage struct {
	URL  string `xml:"url"`
	Href string `xml:"href,attr"`
}

type rssLink struct {
	URL  string `xml:"url,attr"`
	Type string `xml:"type,attr"`
}

// rssItem is one <item> of an RSS feed.
type rssItem struct {
	Title       string     `xml:"title"`
	GUID        string     `xml:"guid"`
	Link        string     `xml:"link"`
	Description string     `xml:"description"`
	Summary     string     `xml:"summary"`
	PubDate     string     `xml:"pubDate"`
	Images      []rssImage `xml:"image"`
	Thumbnails  []rssLink  `xml:"thumbnail"`
	Enclosures  []rssLink  `xml:"enclosure"`
	Transcripts []rssLink  `xml:"transcript"`
	Duration    string     `xml:"duration"`
}

// rssField is a channel child read as text, with the attributes a cover
// picture may carry.
type rssField struct {
	Text string `xml:",chardata"`
	URL  string `xml:"url"`
	Href string `xml:"href,attr"`
}

// maxFeedItems bounds how many episodes are read from a listing. Publishers
// list the newest first, and some (CD Voice has two thousand) are larger than
// is worth downloading.
const maxFeedItems = 300

const (
	// maxHeadItems bounds how many episodes a head read takes. A listing that
	// is not newest-first is the only reason to look past the first.
	maxHeadItems = 20
	// headBytes bounds how much of a listing a head read downloads, so that one
	// unusually long episode cannot make it read a whole feed.
	headBytes = 1 << 20
)

// readRSS reads an RSS document as it arrives, taking at most limit episodes
// and stopping after the first one take refuses; take is nil to read them all.
// The rest of a huge listing is never parsed, nor downloaded.
func readRSS(r io.Reader, limit int, take func(FeedItem) bool) (Feed, error) {
	decoder := xml.NewDecoder(r)
	decoder.Strict = false
	var (
		feed      Feed
		link      string
		inChannel bool
	)
	done := func(err error) (Feed, error) {
		// A listing cut short still has its first episodes.
		if inChannel && len(feed.Items) > 0 {
			return feed, nil
		}
		return Feed{}, fmt.Errorf("读取 RSS 节目源失败：%w", err)
	}
	for {
		tok, err := decoder.Token()
		if err != nil {
			return done(err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if !inChannel {
			inChannel = start.Name.Local == "channel"
			continue
		}
		if start.Name.Local == "item" {
			var raw rssItem
			if err := decoder.DecodeElement(&raw, &start); err != nil {
				return done(err)
			}
			item, ok := rssFeedItem(raw, link)
			if !ok {
				continue
			}
			feed.Items = append(feed.Items, item)
			if take != nil && !take(item) {
				return feed, nil
			}
			if len(feed.Items) >= limit {
				return feed, nil
			}
			continue
		}
		var field rssField
		if err := decoder.DecodeElement(&field, &start); err != nil {
			return done(err)
		}
		text := strings.TrimSpace(field.Text)
		switch start.Name.Local {
		case "title":
			if feed.Title == "" {
				feed.Title = text
			}
		case "link":
			if link == "" {
				link = text
			}
		case "author":
			if feed.Author == "" {
				feed.Author = text
			}
		case "image":
			if feed.Cover == "" {
				feed.Cover = strings.TrimSpace(field.Href + field.URL)
			}
		}
	}
}

// rssFeedItem turns one <item> into an episode; ok is false for an entry that
// names no audio, such as the show's own page.
func rssFeedItem(it rssItem, channelLink string) (FeedItem, bool) {
	audio := ""
	for _, enc := range it.Enclosures {
		if isMediaLink(enc) {
			audio = strings.TrimSpace(enc.URL)
			break
		}
	}
	if audio == "" {
		// Some publishers, BBC Learning English among them, list only the
		// episode's page; Download finds the audio on it.
		audio = pageLink(it.Link)
		if sameLink(audio, channelLink) {
			// An entry for the show's own page, not an episode.
			audio = ""
		}
	}
	if audio == "" {
		return FeedItem{}, false
	}
	item := FeedItem{GUID: strings.TrimSpace(it.GUID), Title: strings.TrimSpace(it.Title), AudioURL: audio, Published: parseDate(it.PubDate)}
	if item.Published.IsZero() {
		item.Published = dateInPage(it.Link)
	}
	if item.GUID == "" {
		item.GUID = audio
	}
	if item.Title == "" {
		item.Title = item.GUID
	}
	item.Duration = parseClock(it.Duration)
	item.Description = plainText(it.Description + it.Summary)
	item.Thumb = itemPicture(it.Images, it.Thumbnails)
	for _, tr := range it.Transcripts {
		if isSubtitleLink(tr) {
			item.TranscriptURL = strings.TrimSpace(tr.URL)
			break
		}
	}
	return item, true
}

var htmlTags = regexp.MustCompile(`<[^>]*>`)
var spaces = regexp.MustCompile(`\s+`)

// ParseFeed reads a show listing in any supported format: an RSS 2.0 podcast
// feed, a YouTube Atom feed, or a 小宇宙 podcast page.
func ParseFeed(r io.Reader) (Feed, error) {
	return parseFeed(io.LimitReader(r, maxFeedBytes), maxFeedItems)
}

// parseFeedHead reads only the start of a listing: the show, its picture and
// its first episodes.
func parseFeedHead(r io.Reader) (Feed, error) {
	return parseFeed(io.LimitReader(r, headBytes), maxHeadItems)
}

// parseFeedUntil reads a listing up to the episodes it already lists, for a
// re-read that only wants what is new.
func parseFeedUntil(r io.Reader, known func(guid string) bool) (Feed, error) {
	buffered := bufio.NewReader(io.LimitReader(r, maxFeedBytes))
	prefix, peekErr := buffered.Peek(buffered.Size())
	if isRSS(prefix) {
		return rssFeed(buffered, maxFeedItems, func(item FeedItem) bool { return !known(item.GUID) })
	}
	if peekErr != nil && !errors.Is(peekErr, io.EOF) {
		return Feed{}, peekErr
	}
	// An Atom feed or a 小宇宙 page is read whole: its entries are not cut off
	// as safely, and neither is large.
	return parseFeed(buffered, maxFeedItems)
}

// parseFeed reads a listing, taking at most itemLimit of its episodes.
func parseFeed(r io.Reader, itemLimit int) (Feed, error) {
	buffered := bufio.NewReader(r)
	prefix, peekErr := buffered.Peek(buffered.Size())
	if isRSS(prefix) {
		return parseRSSLimit(buffered, itemLimit)
	}
	if peekErr != nil && !errors.Is(peekErr, io.EOF) {
		return Feed{}, peekErr
	}
	data, err := io.ReadAll(buffered)
	if err != nil {
		return Feed{}, err
	}
	switch {
	case bytes.Contains(data, []byte(xiaoyuzhouMarker)):
		return parseXiaoyuzhouPodcast(data)
	case isAtom(data):
		return parseAtom(data)
	}
	return parseRSSLimit(bytes.NewReader(data), itemLimit)
}

// isRSS identifies a normal RSS document without consuming its body.
func isRSS(prefix []byte) bool {
	decoder := xml.NewDecoder(bytes.NewReader(prefix))
	for {
		token, err := decoder.Token()
		if err != nil {
			return false
		}
		if root, ok := token.(xml.StartElement); ok {
			return root.Name.Local == "rss"
		}
	}
}

// parseRSSLimit reads an RSS 2.0 feed, taking at most itemLimit of its
// episodes. Namespaced elements such as itunes:author and podcast:transcript
// are matched by local name.
func parseRSSLimit(r io.Reader, itemLimit int) (Feed, error) {
	return rssFeed(r, itemLimit, nil)
}

// rssFeed reads one RSS document and refuses one that names nothing.
func rssFeed(r io.Reader, itemLimit int, take func(FeedItem) bool) (Feed, error) {
	feed, err := readRSS(r, itemLimit, take)
	if err != nil {
		return Feed{}, err
	}
	if feed.Title == "" && len(feed.Items) == 0 {
		return Feed{}, errors.New("不是有效的 RSS 节目源")
	}
	return feed, nil
}

// itemPicture picks an episode's picture: itunes:image, else media:thumbnail.
func itemPicture(images []rssImage, thumbnails []rssLink) string {
	for _, img := range images {
		if u := strings.TrimSpace(img.Href + img.URL); u != "" {
			return u
		}
	}
	for _, t := range thumbnails {
		if u := strings.TrimSpace(t.URL); u != "" {
			return u
		}
	}
	return ""
}

// sameLink reports whether two page addresses are the same, ignoring a
// trailing slash and the scheme's case.
func sameLink(a, b string) bool {
	return a != "" && strings.EqualFold(strings.TrimRight(strings.TrimSpace(a), "/"), strings.TrimRight(strings.TrimSpace(b), "/"))
}

// pageLink returns raw when it is an http(s) link, else "".
func pageLink(raw string) string {
	raw = strings.TrimSpace(raw)
	if u, err := url.Parse(raw); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return raw
}

func isMediaLink(l rssLink) bool {
	kind := strings.ToLower(l.Type)
	if strings.HasPrefix(kind, "audio/") || strings.HasPrefix(kind, "video/") {
		return strings.TrimSpace(l.URL) != ""
	}
	return strings.TrimSpace(l.URL) != "" && isMediaPath(l.URL)
}

func isSubtitleLink(l rssLink) bool {
	kind := strings.ToLower(l.Type)
	if strings.Contains(kind, "subrip") || strings.Contains(kind, "srt") || strings.Contains(kind, "vtt") {
		return true
	}
	ext := urlExt(l.URL)
	return ext == ".srt" || ext == ".vtt"
}

func plainText(s string) string {
	s = html.UnescapeString(htmlTags.ReplaceAllString(html.UnescapeString(s), " "))
	s = strings.TrimSpace(spaces.ReplaceAllString(s, " "))
	if r := []rune(s); len(r) > 400 {
		s = string(r[:400]) + "…"
	}
	return s
}

func parseDate(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC1123Z, time.RFC1123, "Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

var pageDate = regexp.MustCompile(`/(?:ep-)?(\d{6})/?$`)

// dateInPage reads the date out of an episode page address that ends in it as
// YYMMDD, as BBC Learning English's do (".../real-easy-english/261120" is
// 20 November 2026), for a feed that dates none of its items. It returns the
// zero time for any other address.
func dateInPage(link string) time.Time {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return time.Time{}
	}
	m := pageDate.FindStringSubmatch(u.Path)
	if m == nil {
		return time.Time{}
	}
	t, err := time.Parse("060102", m[1])
	if err != nil {
		return time.Time{}
	}
	return t
}

func urlExt(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(path.Ext(u.Path))
}

// FeedID is the stable identity of a subscription: the normalised feed URL.
func FeedID(feedURL string) string { return study.Digest([]byte(normalizeURL(feedURL))) }

func normalizeURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return raw
	}
	u.Fragment = ""
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	return u.String()
}

func get(ctx context.Context, client *http.Client, rawURL string) (*http.Response, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("不是有效的 http(s) 链接：%s", rawURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Earloop/0.1 (+podcast reader)")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		resp.Body.Close()
		return nil, fmt.Errorf("服务器返回 %s：%s", resp.Status, rawURL)
	}
	return resp, nil
}

// FetchFeed downloads and parses a feed with a 30 second limit.
func FetchFeed(ctx context.Context, client *http.Client, feedURL string) (Feed, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := get(ctx, client, feedURL)
	if err != nil {
		return Feed{}, err
	}
	defer resp.Body.Close()
	return ParseFeed(resp.Body)
}

// FetchFeedHead downloads only the start of a feed: the show and its first
// episodes. A page that says which episode came last does not need the rest,
// and a listing of two thousand episodes makes FetchFeed read megabytes.
func FetchFeedHead(ctx context.Context, client *http.Client, feedURL string) (Feed, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := get(ctx, client, feedURL)
	if err != nil {
		return Feed{}, err
	}
	defer resp.Body.Close()
	return parseFeedHead(resp.Body)
}

// FetchFeedUpdates downloads a listing only up to the episodes that are stored
// already: publishers list the newest first, so checking a subscription for
// updates costs the new episodes and not the listing behind them. known says
// whether an episode GUID is stored; a response that matches none is read in
// full, as is a listing in another format (a channel's Atom feed).
func FetchFeedUpdates(ctx context.Context, client *http.Client, feedURL string, known func(guid string) bool) (Feed, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := get(ctx, client, feedURL)
	if err != nil {
		return Feed{}, err
	}
	defer resp.Body.Close()
	return parseFeedUntil(resp.Body, known)
}

// parseClock reads a length as itunes:duration writes it: seconds ("402"),
// minutes and seconds ("6:42") or hours too ("1:02:03"). It is 0 when the text
// is none of these.
func parseClock(text string) float64 {
	var total float64
	for _, part := range strings.Split(strings.TrimSpace(text), ":") {
		n, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || n < 0 {
			return 0
		}
		total = total*60 + n
	}
	return total
}
