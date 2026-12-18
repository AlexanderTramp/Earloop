package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html"
	"net/url"
	"regexp"
	"strings"
)

var channelID = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)
var canonicalChannel = regexp.MustCompile(`rel="canonical" href="[^"]*/channel/(UC[A-Za-z0-9_-]{22})"`)

// resolveYouTubeCollection turns a channel, handle or playlist link into a
// subscribable feed. YouTube publishes an Atom feed of the latest videos for
// both, so no API key or yt-dlp run is needed to follow them.
func (r Resolver) resolveYouTubeCollection(ctx context.Context, u *url.URL) (Resolved, error) {
	if list := u.Query().Get("list"); list != "" {
		return r.youtubeFeed(ctx, "playlist_id="+url.QueryEscape(list))
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch {
	case len(parts) >= 2 && parts[0] == "channel" && channelID.MatchString(parts[1]):
		return r.channelFeed(ctx, parts[1])
	case strings.HasPrefix(parts[0], "@"):
		return r.resolveChannelPage(ctx, parts[0])
	case len(parts) >= 2 && (parts[0] == "c" || parts[0] == "user"):
		return r.resolveChannelPage(ctx, parts[0]+"/"+parts[1])
	}
	return Resolved{}, errors.New("无法识别这个 YouTube 链接，请粘贴视频、频道（@名称）或播放列表地址")
}

// resolveChannelPage reads a channel's id from its page, which every channel
// URL form (@handle, /c/name, /user/name) shares.
func (r Resolver) resolveChannelPage(ctx context.Context, path string) (Resolved, error) {
	data, err := r.fetchPage(ctx, r.YouTubeSite+"/"+path)
	if err != nil {
		return Resolved{}, err
	}
	m := canonicalChannel.FindSubmatch(data)
	if m == nil {
		return Resolved{}, errors.New("没有在页面中找到 YouTube 频道编号")
	}
	return r.channelFeed(ctx, string(m[1]))
}

// channelFeed prefers the channel's "Videos" playlist (UULF…), which leaves out
// Shorts and live streams, and falls back to the full channel feed.
func (r Resolver) channelFeed(ctx context.Context, id string) (Resolved, error) {
	resolved, err := r.youtubeFeed(ctx, "playlist_id=UULF"+id[2:])
	if err == nil || ctx.Err() != nil {
		return resolved, err
	}
	return r.youtubeFeed(ctx, "channel_id="+id)
}

// headYouTube reads a channel's or playlist's newest videos from its own feed.
// ok is false for a link whose channel number is only on its page (an @handle,
// /c or /user link), which the caller reads with Resolve instead.
func (r Resolver) headYouTube(ctx context.Context, u *url.URL) (feed Feed, ok bool, err error) {
	if list := u.Query().Get("list"); list != "" {
		feed, err := FetchFeedHead(ctx, r.HTTP, r.YouTubeSite+"/feeds/videos.xml?playlist_id="+url.QueryEscape(list))
		return feed, true, err
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[0] != "channel" || !channelID.MatchString(parts[1]) {
		return Feed{}, false, nil
	}
	id := parts[1]
	uploaded, err := FetchFeedHead(ctx, r.HTTP, r.YouTubeSite+"/feeds/videos.xml?playlist_id=UULF"+id[2:])
	if err == nil || ctx.Err() != nil {
		return uploaded, true, err
	}
	feed, err = FetchFeedHead(ctx, r.HTTP, r.YouTubeSite+"/feeds/videos.xml?channel_id="+id)
	return feed, true, err
}

// FetchFeed downloads a subscription's feed. A YouTube channel's Atom feed has
// no picture of the channel, so its avatar and the rest of its profile are read
// from the channel page; the avatar replaces the latest video's thumbnail that
// would otherwise stand in. A page that cannot be read costs nothing but those.
func (r Resolver) FetchFeed(ctx context.Context, feedURL string) (Feed, error) {
	if BilibiliFeedURL(feedURL) != "" {
		return r.ListBilibili(ctx, feedURL, 1)
	}
	if DouyinFeedURL(feedURL) != "" {
		return r.ListDouyin(ctx, feedURL)
	}
	feed, err := FetchFeed(ctx, r.HTTP, feedURL)
	if err != nil {
		return feed, err
	}
	if id := channelOfFeed(feedURL, r.YouTubeSite); id != "" {
		avatar, profile := r.channelPage(ctx, id)
		if avatar != "" {
			feed.Cover = avatar
		}
		feed.Profile = profile
	}
	return feed, nil
}

// FetchFeedUpdates re-reads what is new in a subscription's listing, stopping
// at the episodes the subscription already lists. A channel's page is not read:
// its profile and picture are kept as they are, which costs a re-read of the
// listing nothing.
func (r Resolver) FetchFeedUpdates(ctx context.Context, feedURL string, known func(guid string) bool) (Feed, error) {
	// Bilibili collections require the complete list to preserve membership and order.
	if BilibiliFeedURL(feedURL) != "" {
		return r.ListBilibili(ctx, feedURL, 1)
	}
	if DouyinFeedURL(feedURL) != "" {
		return r.ListDouyin(ctx, feedURL)
	}
	return FetchFeedUpdates(ctx, r.HTTP, feedURL, known)
}

// YouTubeChannelURL returns the channel page for an uploads feed, or "" for other feeds.
func YouTubeChannelURL(feedURL string) string {
	const site = "https://www.youtube.com"
	if id := channelOfFeed(feedURL, site); id != "" {
		return site + "/channel/" + id
	}
	return ""
}

// channelOfFeed names the channel a feed URL on the YouTube site follows, or "" for
// other feeds and for playlists that are not a channel's uploads.
func channelOfFeed(feedURL, site string) string {
	if !strings.HasPrefix(feedURL, site+"/feeds/videos.xml?") {
		return ""
	}
	u, err := url.Parse(feedURL)
	if err != nil {
		return ""
	}
	if id := u.Query().Get("channel_id"); channelID.MatchString(id) {
		return id
	}
	if list := u.Query().Get("playlist_id"); strings.HasPrefix(list, "UULF") && channelID.MatchString("UC"+list[4:]) {
		return "UC" + list[4:]
	}
	return ""
}

var pageImage = regexp.MustCompile(`<meta property="og:image" content="([^"]+)"`)

// channelPage reads a channel's avatar and profile from its page.
func (r Resolver) channelPage(ctx context.Context, id string) (avatar string, profile Profile) {
	page, err := r.fetchPage(ctx, r.YouTubeSite+"/channel/"+id+"?hl=zh-CN")
	if err != nil {
		return "", Profile{}
	}
	if m := pageImage.FindSubmatch(page); m != nil {
		// The page offers the picture at 900 px; a list never shows it
		// larger than a couple of hundred.
		avatar = strings.Replace(html.UnescapeString(string(m[1])), "=s900-", "=s240-", 1)
	}
	return avatar, channelProfile(page)
}

// channelProfile picks the banner, handle, description and size out of the
// data YouTube embeds in a channel page.
func channelProfile(page []byte) (profile Profile) {
	const marker = "ytInitialData = "
	start := bytes.Index(page, []byte(marker))
	if start < 0 {
		return profile
	}
	var data any
	if err := json.NewDecoder(bytes.NewReader(page[start+len(marker):])).Decode(&data); err != nil {
		return profile
	}
	for _, meta := range findAll(data, "channelMetadataRenderer") {
		profile.About = strings.TrimSpace(asString(meta["description"]))
	}
	for _, banner := range findAll(data, "imageBannerViewModel") {
		profile.Banner = widestBelow(banner, 2560)
	}
	for _, card := range findAll(data, "contentMetadataViewModel") {
		rows, _ := card["metadataRows"].([]any)
		if handle := rowParts(rows, 0); len(handle) == 1 && strings.HasPrefix(handle[0], "@") {
			profile.Handle = handle[0]
			profile.Stats = strings.Join(rowParts(rows, 1), " · ")
			break
		}
	}
	return profile
}

func asString(node any) string {
	s, _ := node.(string)
	return s
}

// rowParts lists the texts of one row of a metadata card.
func rowParts(rows []any, i int) []string {
	if i >= len(rows) {
		return nil
	}
	row, _ := rows[i].(map[string]any)
	parts, _ := row["metadataParts"].([]any)
	var texts []string
	for _, p := range parts {
		part, _ := p.(map[string]any)
		text, _ := part["text"].(map[string]any)
		if s := asString(text["content"]); s != "" {
			texts = append(texts, s)
		}
	}
	return texts
}

// widestBelow picks the largest picture of a banner that is at most limit
// pixels wide; the page lists the same banner at several sizes.
func widestBelow(banner map[string]any, limit float64) string {
	image, _ := banner["image"].(map[string]any)
	sources, _ := image["sources"].([]any)
	best, bestWidth := "", 0.0
	for _, s := range sources {
		source, _ := s.(map[string]any)
		width, _ := source["width"].(float64)
		if url := asString(source["url"]); url != "" && width <= limit && width >= bestWidth {
			best, bestWidth = url, width
		}
	}
	return best
}

func (r Resolver) youtubeFeed(ctx context.Context, query string) (Resolved, error) {
	feedURL := r.YouTubeSite + "/feeds/videos.xml?" + query
	feed, err := r.FetchFeed(ctx, feedURL)
	if err != nil {
		return Resolved{}, err
	}
	return Resolved{Kind: KindFeed, URL: feedURL, Feed: feed}, nil
}
