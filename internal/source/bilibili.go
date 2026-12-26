package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"earloop/internal/netx"
	"earloop/internal/subprocess"
)

const Bilibili = "哔哩哔哩"

var biliVideoPath = regexp.MustCompile("^/video/(BV[0-9A-Za-z]{10}|av[0-9]+)/?$")
var biliSpace = regexp.MustCompile("^/([0-9]+)(?:/(?:upload/)?video|/lists/([0-9]+)|/channel/(collectiondetail|seriesdetail))?/?$")
var biliShort = regexp.MustCompile("https?://b23[.]tv/[a-zA-Z0-9_-]+")
var digits = regexp.MustCompile("^[0-9]+$")
var errBiliLink = errors.New("请粘贴哔哩哔哩视频、UP 主空间、合集或系列链接")

func (v Video) IsBilibili() bool { return v.Origin == Bilibili }

func BilibiliVideo(raw string) (Video, bool) {
	u, e := url.Parse(raw)
	if e != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return Video{}, false
	}
	switch strings.ToLower(u.Hostname()) {
	case "www.bilibili.com", "m.bilibili.com", "bilibili.com":
	default:
		return Video{}, false
	}
	m := biliVideoPath.FindStringSubmatch(u.Path)
	if m == nil {
		return Video{}, false
	}
	p := 1
	if u.Query().Has("p") {
		p, e = strconv.Atoi(u.Query().Get("p"))
		if e != nil || p < 1 {
			return Video{}, false
		}
	}
	suffix := "?p=" + strconv.Itoa(p)
	return Video{Bilibili, fmt.Sprintf("bilibili-%s-p%d", m[1], p), "https://www.bilibili.com/video/" + m[1] + suffix}, true
}

func BilibiliFeedURL(raw string) string {
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() != "space.bilibili.com" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	m := biliSpace.FindStringSubmatch(u.Path)
	if m == nil {
		return ""
	}
	base := "https://space.bilibili.com/" + m[1]
	id, kind := m[2], u.Query().Get("type")
	if m[3] != "" {
		id = u.Query().Get("sid")
		kind = "season"
		if m[3] == "seriesdetail" {
			kind = "series"
		}
	} else if id == "" {
		return base + "/video"
	}
	if kind == "" {
		kind = "season"
	}
	if !digits.MatchString(id) || (kind != "season" && kind != "series") {
		return ""
	}
	return base + "/lists/" + id + "?type=" + kind
}

func IsBilibiliSpace(raw string) bool {
	return strings.HasSuffix(BilibiliFeedURL(raw), "/video")
}

func (r Resolver) resolveBili(ctx context.Context, u *url.URL) (Resolved, error) {
	if u.Hostname() == "b23.tv" {
		client := *r.HTTP
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		req, err := http.NewRequestWithContext(ctx, "GET", "https://b23.tv"+u.EscapedPath(), nil)
		if err != nil {
			return Resolved{}, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return Resolved{}, err
		}
		resp.Body.Close()
		u, err = resp.Location()
		if err != nil {
			return Resolved{}, errBiliLink
		}
	}
	if feed := BilibiliFeedURL(u.String()); feed != "" {
		f, err := r.FetchFeed(ctx, feed)
		return Resolved{Kind: KindFeed, URL: feed, Feed: f}, err
	}
	v, ok := BilibiliVideo(u.String())
	if !ok {
		return Resolved{}, errBiliLink
	}
	if id := biliVideoPath.FindStringSubmatch(u.Path)[1]; strings.HasPrefix(id, "av") {
		info, err := r.biliInfo(ctx, "aid="+id[2:])
		if err != nil {
			return Resolved{}, err
		}
		u.Path = "/video/" + info.BVID
		v, ok = BilibiliVideo(u.String())
		if !ok {
			return Resolved{}, errBiliLink
		}
	}
	return Resolved{Kind: KindBilibili, URL: v.PageURL, VideoID: v.ID, Origin: Bilibili}, nil
}

func (r Resolver) biliInfo(ctx context.Context, query string) (biliArchive, error) {
	var info biliArchive
	err := r.biliData(ctx, "web-interface/view?"+query, &info)
	if err == nil && info.BVID == "" {
		err = errors.New("无法读取哔哩哔哩视频信息")
	}
	return info, err
}

// ListBilibili reads metadata only. A collection is a complete ordered snapshot.
func (r Resolver) ListBilibili(ctx context.Context, raw string, from int) (Feed, error) {
	link := BilibiliFeedURL(raw)
	if link == "" {
		return Feed{}, errBiliLink
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if strings.HasSuffix(link, "/video") {
		return r.biliSpaceFeed(ctx, link, from)
	}
	if f, err := r.BiliCollection(ctx, link); err == nil || errors.Is(err, errBiliIncomplete) {
		return f, err
	}
	return r.biliPlaylist(ctx, link, from)
}

func (r Resolver) biliPlaylist(ctx context.Context, link string, from int) (Feed, error) {
	if r.BiliTool == nil {
		return Feed{}, errBiliLink
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	binary, err := r.BiliTool(ctx)
	if err != nil {
		return Feed{}, err
	}
	args := []string{"--ignore-config", "--flat-playlist", "--abort-on-error", "--dump-single-json"}
	uploads := strings.HasSuffix(link, "/video")
	if uploads {
		args = append(args, "--playlist-items", fmt.Sprintf("%d:%d", from, from+29))
	}
	cmd := subprocess.CommandContext(ctx, binary, append(args, "--", link)...)
	cmd.Env = netx.ProxyEnv(os.Environ())
	cancelDownloadProcessTree(cmd)
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return Feed{}, ctx.Err()
	}
	var list struct {
		Title, Uploader, Thumbnail string
		Entries                    []struct {
			URL, ID, Title, Thumbnail string
			Timestamp                 int64
			Duration                  float64
		}
	}
	if err != nil || json.Unmarshal(data, &list) != nil {
		return Feed{}, errors.New("无法读取哔哩哔哩投稿列表，请稍后重试")
	}
	f := Feed{Title: list.Title, Author: list.Uploader, Cover: list.Thumbnail}
	// Flat playlists include only IDs. Limit detail requests on long series.
	cached := make(map[string]FeedItem)
	if r.BiliCache != nil {
		old := r.BiliCache(link)
		if uploads && old.Author != "" {
			f.Author, f.Cover = old.Author, old.Cover
		}
		for _, it := range old.Items {
			cached[it.GUID] = it
		}
	}
	budget := 30
	if uploads {
		budget = 0
	}
	seen := map[string]bool{}
	for j, entry := range list.Entries {
		v, ok := BilibiliVideo(entry.URL)
		if !ok {
			v, ok = BilibiliVideo("https://www.bilibili.com/video/" + entry.ID)
		}
		if !ok && !uploads {
			return Feed{}, errors.New("哔哩哔哩合集数据不完整")
		}
		if !ok || seen[v.ID] {
			continue
		}
		seen[v.ID] = true
		item := FeedItem{GUID: v.ID, Title: entry.Title, Thumb: entry.Thumbnail, AudioURL: v.PageURL, Duration: entry.Duration}
		if uploads {
			item.Position = from + j
		}
		if entry.Timestamp > 0 {
			item.Published = time.Unix(entry.Timestamp, 0)
		}
		if item.Title == "" || item.Title == entry.ID {
			id := strings.Split(v.ID, "-")[1]
			item.Title = id
			if old, ok := cached[v.ID]; ok && old.Title != "" && old.Title != id {
				item = old
			} else if budget > 0 {
				budget--
				if info, e := r.biliInfo(ctx, "bvid="+id); e == nil {
					item.Title, item.Thumb, item.Description, item.Duration = info.Title, info.Pic, info.Desc, float64(info.Duration)
					item.Published = time.Unix(info.Pubdate, 0)
					item.Views = info.Stat.View
				}
			}
		}
		item.Thumb = strings.Replace(item.Thumb, "http://", "https://", 1)
		f.Items = append(f.Items, item)
		if ctx.Err() != nil {
			return Feed{}, ctx.Err()
		}
	}
	f.Cover = strings.Replace(f.Cover, "http://", "https://", 1)
	if uploads && f.Author != "" {
		f.Title = f.Author
	}
	if f.Title == "" {
		f.Title = "哔哩哔哩 · " + strings.TrimPrefix(link, "https://space.bilibili.com/")
	}
	if len(f.Items) == 0 && from == 1 {
		return Feed{}, errors.New("未读取到哔哩哔哩投稿")
	}
	return f, nil
}

// BiliUploadPositions reads the creator's upload listing without metadata so
// every saved item keeps its place even when its detail request fails.
func (r Resolver) BiliUploadPositions(ctx context.Context, link string, count int) map[string]int {
	positions := make(map[string]int)
	if !strings.HasSuffix(link, "/video") || count <= 0 {
		return positions
	}
	for from := 1; from <= count; from += 30 {
		feed, err := r.biliPlaylist(ctx, link, from)
		if err != nil || ctx.Err() != nil {
			break
		}
		for _, item := range feed.Items {
			if item.Position > 0 {
				positions[item.GUID] = item.Position
			}
		}
		if len(feed.Items) < 30 {
			break
		}
	}
	return positions
}
