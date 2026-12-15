package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// BiliList is a link to a creator's collection or series, not a subscription.
// Items are the preview videos the creator's directory already lists.
type BiliList struct {
	Title, URL, Cover string
	Total             int
	Items             []FeedItem
}

type biliListMeta struct {
	Name, Title, Cover, Description string
	Season                          int64 `json:"season_id"`
	Series                          int64 `json:"series_id"`
	Total                           int
}

type biliArchive struct {
	BVID, Title, Pic, Desc string
	Pubdate, Duration      int64
	Stat                   struct{ View int64 }
}

func biliImage(s string) string {
	if strings.HasPrefix(s, "//") {
		return "https:" + s
	}
	return strings.Replace(s, "http://", "https://", 1)
}

func (a biliArchive) item() (FeedItem, bool) {
	v, ok := BilibiliVideo("https://www.bilibili.com/video/" + a.BVID)
	if !ok || a.Title == "" {
		return FeedItem{}, false
	}
	item := FeedItem{GUID: v.ID, AudioURL: v.PageURL, Title: a.Title, Thumb: biliImage(a.Pic), Description: a.Desc, Duration: float64(a.Duration), Views: a.Stat.View}
	if a.Pubdate > 0 {
		item.Published = time.Unix(a.Pubdate, 0)
	}
	return item, true
}

func (r Resolver) biliRequest(ctx context.Context, path, cookie string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.bilibili.com/x/"+path, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Referer", "https://space.bilibili.com/")
	req.Header.Set("User-Agent", biliAgent)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := r.HTTP.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPageBytes))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, data, nil
}

// biliData reads one API endpoint. Bilibili's anti-crawler answers 412 to a
// visitor without browser cookies; the first 412 asks for buvid3/buvid4 and
// tries again before giving up.
func (r Resolver) biliData(ctx context.Context, path string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	buvid := r.cachedBuvid()
	var status int
	var data []byte
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		cookie := r.biliCookies(r.biliLoginCookie(), buvid)
		status, data, err = r.biliRequest(ctx, path, cookie)
		if err != nil {
			return err
		}
		if status != http.StatusPreconditionFailed {
			break
		}
		if fresh := fetchBiliBuvid(ctx, r.HTTP); fresh != "" {
			buvid = fresh
			r.storeBuvid(fresh)
		}
		if attempt < 2 {
			wait := time.Duration(attempt+1) * 300 * time.Millisecond
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	if status != 200 {
		return errors.New("哔哩哔哩暂时无法提供列表")
	}
	var reply struct {
		Code int
		Data json.RawMessage
	}
	if json.Unmarshal(data, &reply) != nil || reply.Code != 0 || len(reply.Data) == 0 || string(reply.Data) == "null" {
		return errors.New("哔哩哔哩暂时无法提供列表")
	}
	return json.Unmarshal(reply.Data, out)
}

func (r Resolver) biliProfile(ctx context.Context, mid string) Feed {
	var data struct {
		Card  struct{ Name, Face, Sign string }
		Count int `json:"archive_count"`
	}
	if r.biliData(ctx, "web-interface/card?mid="+mid, &data) != nil || data.Card.Name == "" {
		return Feed{}
	}
	return Feed{Title: data.Card.Name, Author: data.Card.Name, Cover: biliImage(data.Card.Face), Profile: Profile{Handle: "UID " + mid, About: data.Card.Sign, Stats: fmt.Sprintf("%d 个投稿", data.Count)}}
}

type biliGroup struct {
	Meta     biliListMeta
	Archives []biliArchive
}

func (r Resolver) biliDirectory(ctx context.Context, mid string) ([]BiliList, []FeedItem) {
	lists := make([]BiliList, 0)
	var previews []FeedItem
	seen := map[string]bool{}
	for page := 1; ; page++ {
		var data struct {
			Lists *struct {
				Page    struct{ Total int }
				Seasons []biliGroup `json:"seasons_list"`
				Series  []biliGroup `json:"series_list"`
			} `json:"items_lists"`
		}
		path := fmt.Sprintf("polymer/web-space/seasons_series_list?mid=%s&page_num=%d&page_size=20", mid, page)
		if r.biliData(ctx, path, &data) != nil || data.Lists == nil {
			return nil, previews
		}
		before := len(lists)
		for _, g := range append(data.Lists.Seasons, data.Lists.Series...) {
			m := g.Meta
			id, kind := m.Season, "season"
			if m.Series > 0 {
				id, kind = m.Series, "series"
			}
			link := fmt.Sprintf("https://space.bilibili.com/%s/lists/%d?type=%s", mid, id, kind)
			if seen[link] || id <= 0 {
				continue
			}
			seen[link] = true
			title := strings.TrimSpace(m.Title)
			if title == "" {
				title = strings.TrimSpace(m.Name)
			}
			cover := m.Cover
			items := make([]FeedItem, 0, len(g.Archives))
			for _, a := range g.Archives {
				if item, ok := a.item(); ok {
					previews = append(previews, item)
					items = append(items, item)
					if cover == "" {
						cover = item.Thumb
					}
				}
			}
			lists = append(lists, BiliList{Title: title, URL: link, Cover: biliImage(cover), Total: m.Total, Items: items})
		}
		if len(lists) >= data.Lists.Page.Total {
			return lists, previews
		}
		if len(lists) == before {
			return nil, previews
		}
	}
}

// BiliDirectory reads a creator's complete collection and series directory.
func (r Resolver) BiliDirectory(ctx context.Context, raw string) ([]BiliList, error) {
	link := BilibiliFeedURL(raw)
	if !strings.HasSuffix(link, "/video") {
		return nil, errBiliLink
	}
	mid := strings.TrimSuffix(strings.TrimPrefix(link, "https://space.bilibili.com/"), "/video")
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	lists, _ := r.biliDirectory(ctx, mid)
	if lists == nil {
		return nil, errors.New("哔哩哔哩暂时无法提供列表")
	}
	return lists, nil
}

var errBiliIncomplete = errors.New("哔哩哔哩合集数据不完整")

// BiliCollection reads a complete snapshot in the publisher's order. Never
// replace a saved collection with a truncated response.
func (r Resolver) BiliCollection(ctx context.Context, raw string) (Feed, error) {
	u, err := url.Parse(BilibiliFeedURL(raw))
	if err != nil || !strings.Contains(u.Path, "/lists/") {
		return Feed{}, errBiliLink
	}
	mid, id, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/lists/")
	series := u.Query().Get("type") == "series"
	var f Feed
	var meta biliListMeta
	if series {
		var info struct{ Meta biliListMeta }
		if err := r.biliData(ctx, "series/series?series_id="+id, &info); err != nil {
			return Feed{}, err
		}
		meta = info.Meta
	}
	seen := map[string]bool{}
	for page := 1; ; page++ {
		var data struct {
			Page     struct{ Total int }
			Meta     biliListMeta
			Archives []biliArchive
		}
		path := fmt.Sprintf("polymer/web-space/seasons_archives_list?mid=%s&season_id=%s&page_num=%d&page_size=100", mid, id, page)
		if series {
			path = fmt.Sprintf("series/archives?mid=%s&series_id=%s&pn=%d&ps=30", mid, id, page)
		}
		if err := r.biliData(ctx, path, &data); err != nil {
			if page > 1 {
				return Feed{}, errBiliIncomplete
			}
			return Feed{}, err
		}
		if !series {
			meta = data.Meta
		}
		before := len(f.Items)
		for _, a := range data.Archives {
			item, ok := a.item()
			if !ok || seen[item.GUID] {
				return Feed{}, errBiliIncomplete
			}
			seen[item.GUID] = true
			f.Items = append(f.Items, item)
		}
		if len(f.Items) == before {
			return Feed{}, errBiliIncomplete
		}
		total := max(data.Page.Total, meta.Total)
		if total <= 0 || len(f.Items) > total {
			return Feed{}, errBiliIncomplete
		}
		if len(f.Items) == total {
			break
		}
	}
	f.Title = strings.TrimSpace(meta.Title)
	if f.Title == "" {
		f.Title = strings.TrimSpace(meta.Name)
	}
	f.Profile.About = meta.Description
	f.Cover = biliImage(meta.Cover)
	if f.Cover == "" {
		f.Cover = f.Items[0].Thumb
	}
	return f, nil
}

func (r Resolver) biliSpaceFeed(ctx context.Context, link string, from int) (Feed, error) {
	if from > 1 {
		return r.biliPlaylist(ctx, link, from)
	}
	mid := strings.TrimSuffix(strings.TrimPrefix(link, "https://space.bilibili.com/"), "/video")
	var profile Feed
	var lists []BiliList
	var preview []FeedItem
	done := make(chan struct{})
	go func() {
		defer close(done)
		profile = r.biliProfile(ctx, mid)
		lists, preview = r.biliDirectory(ctx, mid)
	}()
	uploads, err := r.biliPlaylist(ctx, link, from)
	<-done
	if ctx.Err() != nil {
		return Feed{}, ctx.Err()
	}
	if err != nil && profile.Title == "" && len(lists) == 0 && len(preview) == 0 {
		return Feed{}, err
	}
	if profile.Title != "" {
		uploads.Title, uploads.Author, uploads.Cover, uploads.Profile = profile.Title, profile.Author, profile.Cover, profile.Profile
	}
	if uploads.Title == "" {
		uploads.Title = "哔哩哔哩 · " + mid
	}
	uploads.BiliLists = lists
	// Directory previews can still be read when the uploads endpoint is busy.
	byID := map[string]FeedItem{}
	for _, item := range preview {
		byID[item.GUID] = item
	}
	if err != nil {
		uploads.Partial = true
		for _, item := range byID {
			uploads.Items = append(uploads.Items, item)
		}
		sort.Slice(uploads.Items, func(i, j int) bool { return uploads.Items[i].Published.After(uploads.Items[j].Published) })
	} else {
		for i, item := range uploads.Items {
			if full, ok := byID[item.GUID]; ok {
				uploads.Items[i] = full
			}
		}
	}
	return uploads, nil
}

// BiliDetails fills flat upload IDs without delaying the first view. When the
// upload listing failed, the creator's own lists provide a partial catalogue.
func (r Resolver) BiliDetails(ctx context.Context, lists []BiliList, missing []string, partial bool) []FeedItem {
	wanted := make(map[string]bool)
	for _, raw := range missing {
		if v, ok := BilibiliVideo(raw); ok {
			wanted[v.ID] = true
		}
	}
	found := map[string]bool{}
	var items []FeedItem
	// Bound the amount of speculative work even for very large channels.
	budget := 8
	for _, list := range lists {
		if ctx.Err() != nil || (!partial && len(wanted) == 0) {
			break
		}
		cost := max(1, (list.Total+99)/100)
		if strings.HasSuffix(list.URL, "?type=series") {
			cost = 1 + (list.Total+29)/30
		}
		if cost > budget {
			continue
		}
		budget -= cost
		feed, err := r.BiliCollection(ctx, list.URL)
		if err != nil {
			continue
		}
		for _, it := range feed.Items {
			if found[it.GUID] || (!partial && !wanted[it.GUID]) {
				continue
			}
			found[it.GUID] = true
			delete(wanted, it.GUID)
			items = append(items, it)
		}
	}
	for _, raw := range missing {
		v, ok := BilibiliVideo(raw)
		if !ok || !wanted[v.ID] {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		id := strings.Split(v.ID, "-")[1]
		info, err := r.biliInfo(ctx, "bvid="+id)
		if err != nil || info.BVID != id {
			continue
		}
		if it, ok := info.item(); ok {
			items = append(items, it)
		}
	}
	return items
}
