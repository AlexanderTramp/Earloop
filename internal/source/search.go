package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
	"time"
)

// SearchResult is one show found by Search. Link is what Resolve accepts to
// subscribe to it.
type SearchResult struct {
	Title, Author, Cover, Link string
	// Kind is the catalogue the result came from: "播客" or "YouTube".
	Kind string
}

const maxSearchResults = 8

// youTubeGrace bounds how long Search waits for YouTube after Apple Podcasts
// has already returned results.
var youTubeGrace = 2500 * time.Millisecond

// SearchOptions configures optional catalogue selection for SearchWithOptions.
type SearchOptions struct {
	SkipYouTube bool
}

// Search looks for shows in Apple Podcasts and for YouTube channels at the
// same time. It fails only when both catalogues fail, so a blocked YouTube
// does not hide the podcast results.
func (r Resolver) Search(ctx context.Context, query string) ([]SearchResult, error) {
	return r.SearchWithOptions(ctx, query, SearchOptions{})
}

// SearchWithOptions looks for shows in Apple Podcasts and, unless SkipYouTube
// is set, YouTube channels at the same time. Once Apple Podcasts succeeds,
// YouTube gets at most youTubeGrace more time before being cancelled.
func (r Resolver) SearchWithOptions(ctx context.Context, query string, opts SearchOptions) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("请输入要搜索的节目名称")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if opts.SkipYouTube {
		podcasts, err := r.searchPodcasts(ctx, query)
		if err != nil {
			return nil, errors.New("搜索失败：" + err.Error())
		}
		return podcasts, nil
	}
	type searchOutcome struct {
		results []SearchResult
		err     error
	}
	podCh := make(chan searchOutcome, 1)
	ytCh := make(chan searchOutcome, 1)
	ytCtx, cancelYT := context.WithCancel(ctx)
	defer cancelYT()
	go func() {
		res, err := r.searchPodcasts(ctx, query)
		podCh <- searchOutcome{results: res, err: err}
	}()
	go func() {
		res, err := r.searchChannels(ytCtx, query)
		ytCh <- searchOutcome{results: res, err: err}
	}()

	var pod, yt searchOutcome
	var podDone, ytDone bool
	select {
	case pod = <-podCh:
		podDone = true
	case yt = <-ytCh:
		ytDone = true
	}
	if ytDone {
		pod = <-podCh
	} else if podDone {
		if pod.err != nil {
			yt = <-ytCh
		} else {
			timer := time.NewTimer(youTubeGrace)
			defer timer.Stop()
			select {
			case yt = <-ytCh:
			case <-timer.C:
				cancelYT()
				return pod.results, nil
			}
		}
	}
	if pod.err != nil && yt.err != nil {
		return nil, errors.New("搜索失败：" + pod.err.Error())
	}
	return append(pod.results, yt.results...), nil
}

func (r Resolver) searchPodcasts(ctx context.Context, query string) ([]SearchResult, error) {
	resp, err := get(ctx, r.HTTP, r.AppleSearch+"?media=podcast&entity=podcast&limit=10&term="+url.QueryEscape(query))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var body struct {
		Results []struct {
			Name    string `json:"collectionName"`
			Artist  string `json:"artistName"`
			FeedURL string `json:"feedUrl"`
			Cover   string `json:"artworkUrl100"`
		} `json:"results"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, maxPageBytes)).Decode(&body); err != nil {
		return nil, errors.New("无法读取 Apple Podcasts 的搜索结果")
	}
	var found []SearchResult
	for _, it := range body.Results {
		if it.FeedURL != "" && len(found) < maxSearchResults {
			found = append(found, SearchResult{Title: it.Name, Author: it.Artist, Cover: it.Cover, Link: it.FeedURL, Kind: "播客"})
		}
	}
	return found, nil
}

// searchChannels reads the channel cards out of the YouTube results page. The
// filter parameter limits the page to channels.
func (r Resolver) searchChannels(ctx context.Context, query string) ([]SearchResult, error) {
	page, err := r.fetchPage(ctx, r.YouTubeSite+"/results?sp=EgIQAg%253D%253D&search_query="+url.QueryEscape(query))
	if err != nil {
		return nil, err
	}
	const marker = "ytInitialData = "
	start := bytes.Index(page, []byte(marker))
	if start < 0 {
		return nil, errors.New("无法读取 YouTube 的搜索结果")
	}
	var data any
	if err = json.NewDecoder(bytes.NewReader(page[start+len(marker):])).Decode(&data); err != nil {
		return nil, errors.New("无法读取 YouTube 的搜索结果")
	}
	var found []SearchResult
	for _, card := range findAll(data, "channelRenderer") {
		id, _ := card["channelId"].(string)
		if !channelID.MatchString(id) || len(found) >= maxSearchResults {
			continue
		}
		found = append(found, SearchResult{
			Title: text(card["title"]), Author: text(card["subscriberCountText"]),
			Cover: thumbnail(card["thumbnail"]), Link: "https://www.youtube.com/channel/" + id, Kind: "YouTube",
		})
	}
	return found, nil
}

// findAll collects every object stored under key anywhere in a JSON tree.
func findAll(node any, key string) []map[string]any {
	var found []map[string]any
	switch v := node.(type) {
	case map[string]any:
		for k, child := range v {
			if card, ok := child.(map[string]any); ok && k == key {
				found = append(found, card)
			} else {
				found = append(found, findAll(child, key)...)
			}
		}
	case []any:
		for _, child := range v {
			found = append(found, findAll(child, key)...)
		}
	}
	return found
}

// text reads YouTube's {"simpleText": ...} wrapper.
func text(node any) string {
	if m, ok := node.(map[string]any); ok {
		s, _ := m["simpleText"].(string)
		return s
	}
	return ""
}

func thumbnail(node any) string {
	m, _ := node.(map[string]any)
	list, _ := m["thumbnails"].([]any)
	if len(list) == 0 {
		return ""
	}
	first, _ := list[0].(map[string]any)
	src, _ := first["url"].(string)
	if strings.HasPrefix(src, "//") {
		src = "https:" + src
	}
	return src
}
