package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"earloop/internal/netx"
)

// Kind says what a pasted link turned out to be.
type Kind int

const (
	KindFeed Kind = iota + 1
	KindAudio
	KindYouTube
	KindBilibili
	KindDouyin
)

// Resolved is the outcome of Resolve. Feed is filled when Kind is KindFeed;
// VideoID when Kind is KindYouTube. Title and Origin are set
// for single episodes whose page names them, such as a 小宇宙 episode. Show is
// the page of the show such an episode belongs to, when the page names it, and
// Item is the episode as that show lists it.
type Resolved struct {
	Kind    Kind
	URL     string
	VideoID string
	Feed    Feed
	Title   string
	Origin  string
	Show    string
	Item    FeedItem
	Douyin  *DouyinPreview
}

// Video returns the canonical video for a resolved video link.
func (r Resolved) Video() Video {
	switch r.Kind {
	case KindBilibili:
		v, _ := BilibiliVideo(r.URL)
		return v
	case KindDouyin:
		v, _ := DouyinVideo(r.URL)
		return v
	}
	return YouTubeVideo(r.VideoID)
}

// Resolver turns pasted text into a content source.
type Resolver struct {
	HTTP      *http.Client
	BiliTool  func(context.Context) (string, error)
	BiliCache func(string) Feed
	// BiliCookie is the learner's own Bilibili cookie header, when signed in.
	BiliCookie func() string
	bili       *biliSession
	// DouyinCookie returns the signed-in Douyin Cookie header, when signed in.
	DouyinCookie func() string
	// DouyinCookieFile exports signed-in Douyin cookies for yt-dlp commands.
	DouyinCookieFile func(context.Context) (string, func(), error)
	// DouyinTool resolves the yt-dlp binary for Douyin metadata and listing.
	DouyinTool func(context.Context) (string, error)
	// DouyinFetchFeed reads a Douyin creator's profile and posts using the signed-in WebView session.
	DouyinFetchFeed func(ctx context.Context, feedURL string) (Feed, error)
	// DouyinFetchPreview reads a single Douyin video's preview using the signed-in WebView session.
	DouyinFetchPreview func(ctx context.Context, videoURL, knownCreatorURL string) (DouyinPreview, error)
	// The endpoints below default to the real services; tests replace them.
	AppleLookup string
	AppleSearch string
	YouTubeSite string
	DouyinSite  string
}

func NewResolver() Resolver {
	return Resolver{HTTP: netx.NewClient(), BiliCookie: nil, bili: &biliSession{}, AppleLookup: "https://itunes.apple.com/lookup", AppleSearch: "https://itunes.apple.com/search", YouTubeSite: "https://www.youtube.com"}
}

var appleID = regexp.MustCompile(`/id(\d+)`)
var youtubeID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

var mediaExts = map[string]bool{".mp3": true, ".m4a": true, ".aac": true, ".wav": true, ".mp4": true, ".m4v": true, ".mov": true}

func isMediaPath(raw string) bool { return mediaExts[urlExt(raw)] }

// Resolve classifies input as a YouTube video, channel or playlist,
// an Apple Podcasts page, a direct media link or an RSS feed. Feeds are fetched so a bad link fails here.
func (r Resolver) Resolve(ctx context.Context, input string) (Resolved, error) {
	if short := biliShort.FindString(input); short != "" {
		input = short
	} else if short := douyinShort.FindString(input); short != "" {
		input = short
	}
	u, err := linkURL(input)
	if err != nil {
		return Resolved{}, err
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	switch host {
	case "b23.tv", "bilibili.com", "m.bilibili.com", "space.bilibili.com":
		return r.resolveBili(ctx, u)
	case "v.douyin.com", "douyin.com", "m.douyin.com", "iesdouyin.com":
		return r.resolveDouyin(ctx, u)
	case "youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be", "youtube-nocookie.com":
		id := YouTubeID(u)
		if id == "" {
			return r.resolveYouTubeCollection(ctx, u)
		}
		return Resolved{Kind: KindYouTube, URL: youtubeWatch + id, VideoID: id}, nil
	case "podcasts.apple.com":
		return r.resolveApple(ctx, u)
	case "xiaoyuzhoufm.com":
		return r.resolveXiaoyuzhou(ctx, u)
	}
	if isMediaPath(input) {
		return Resolved{Kind: KindAudio, URL: input}, nil
	}
	return r.resolveFeedOrMedia(ctx, input)
}

// linkURL reads the http(s) address pasted text names: a bare domain gets its
// scheme, and anything else is refused. It reads the address only, never the
// page.
func linkURL(input string) (*url.URL, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil, errors.New("请先粘贴链接")
	}
	if !strings.Contains(input, "://") && strings.Contains(input, ".") && !strings.ContainsAny(input, " \t\n") {
		input = "https://" + input
	}
	u, err := url.Parse(input)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("请输入 http(s) 链接，例如播客 RSS 或 YouTube 视频地址")
	}
	return u, nil
}

// Head reads only the start of a show's feed: its picture and its newest
// episodes, for a page that says which episode came last. A feed is read to
// its first episodes instead of to its end, which for a show such as The
// Intelligence saves megabytes; and a channel's page, with its avatar, banner
// and description, is not read for a line of text.
func (r Resolver) Head(ctx context.Context, input string) (Feed, error) {
	u, err := linkURL(input)
	if err != nil {
		return Feed{}, err
	}
	switch strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") {
	case "youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be", "youtube-nocookie.com":
		if feed, ok, err := r.headYouTube(ctx, u); ok {
			return feed, err
		}
		return r.headOf(ctx, input)
	case "podcasts.apple.com", "xiaoyuzhoufm.com":
		// Their own page names the feed; there is nothing to read without it.
		return r.headOf(ctx, input)
	}
	if isMediaPath(input) {
		return Feed{}, fmt.Errorf("%s 是音频地址，不是节目源", input)
	}
	return FetchFeedHead(ctx, r.HTTP, input)
}

// headOf reads a show through Resolve, for a link whose page names its feed.
func (r Resolver) headOf(ctx context.Context, input string) (Feed, error) {
	resolved, err := r.Resolve(ctx, input)
	if err != nil {
		return Feed{}, err
	}
	if resolved.Kind != KindFeed {
		return Feed{}, fmt.Errorf("%s 不是节目源", input)
	}
	return resolved.Feed, nil
}

func (r Resolver) resolveXiaoyuzhou(ctx context.Context, u *url.URL) (Resolved, error) {
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || (parts[0] != "podcast" && parts[0] != "episode") {
		return Resolved{}, errors.New("请粘贴小宇宙的节目页或单集页链接")
	}
	page := "https://www.xiaoyuzhoufm.com/" + parts[0] + "/" + parts[1]
	if parts[0] == "podcast" {
		feed, err := FetchFeed(ctx, r.HTTP, page)
		if err != nil {
			return Resolved{}, err
		}
		return Resolved{Kind: KindFeed, URL: page, Feed: feed}, nil
	}
	data, err := r.fetchPage(ctx, page)
	if err != nil {
		return Resolved{}, err
	}
	info, err := parseXiaoyuzhouEpisode(data)
	if err != nil {
		return Resolved{}, err
	}
	title := info.Item.Title
	if info.Show != "" {
		title += " · " + info.Show
	}
	return Resolved{Kind: KindAudio, URL: info.Item.AudioURL, Title: title, Origin: "小宇宙", Show: info.ShowURL, Item: info.Item}, nil
}

// fetchPage downloads a small web page with a 30 second limit.
func (r Resolver) fetchPage(ctx context.Context, rawURL string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := get(ctx, r.HTTP, rawURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, maxPageBytes))
}

// YouTubeID extracts the video id from watch, youtu.be, shorts, embed and
// live links. It returns "" for channels and playlists.
func YouTubeID(u *url.URL) string {
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	var id string
	if host == "youtu.be" {
		id = strings.Trim(u.Path, "/")
	} else if u.Path == "/watch" {
		id = u.Query().Get("v")
	} else {
		for _, prefix := range []string{"/shorts/", "/embed/", "/live/", "/v/"} {
			if rest, ok := strings.CutPrefix(u.Path, prefix); ok {
				id = strings.Split(rest, "/")[0]
			}
		}
	}
	if youtubeID.MatchString(id) {
		return id
	}
	return ""
}

func (r Resolver) resolveApple(ctx context.Context, u *url.URL) (Resolved, error) {
	m := appleID.FindStringSubmatch(u.Path)
	if m == nil {
		return Resolved{}, errors.New("无法从 Apple Podcasts 链接识别节目编号")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := get(ctx, r.HTTP, r.AppleLookup+"?entity=podcast&id="+m[1])
	if err != nil {
		return Resolved{}, err
	}
	defer resp.Body.Close()
	var body struct {
		Results []struct {
			FeedURL string `json:"feedUrl"`
		} `json:"results"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil || len(body.Results) == 0 || body.Results[0].FeedURL == "" {
		return Resolved{}, errors.New("Apple Podcasts 没有公开该节目的 RSS 地址")
	}
	feed, err := FetchFeed(ctx, r.HTTP, body.Results[0].FeedURL)
	if err != nil {
		return Resolved{}, err
	}
	return Resolved{Kind: KindFeed, URL: body.Results[0].FeedURL, Feed: feed}, nil
}

func (r Resolver) resolveFeedOrMedia(ctx context.Context, input string) (Resolved, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := get(ctx, r.HTTP, input)
	if err != nil {
		return Resolved{}, err
	}
	defer resp.Body.Close()
	kind := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.HasPrefix(kind, "audio/") || strings.HasPrefix(kind, "video/") {
		return Resolved{Kind: KindAudio, URL: input}, nil
	}
	feed, err := ParseFeed(resp.Body)
	if err != nil {
		return Resolved{}, fmt.Errorf("无法解析此链接的订阅内容：%w", err)
	}
	return Resolved{Kind: KindFeed, URL: input, Feed: feed}, nil
}

// mediaName returns a readable file name for a media URL.
func mediaName(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "media"
	}
	name := path.Base(u.Path)
	if name == "." || name == "/" || name == "" {
		return "media"
	}
	return name
}
