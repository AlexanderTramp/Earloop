package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
	"sync"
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

// Search looks for shows in Apple Podcasts and for YouTube channels at the
// same time. It fails only when both catalogues fail, so a blocked YouTube
// does not hide the podcast results.
func (r Resolver) Search(ctx context.Context, query string) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("请输入要搜索的节目名称")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var podcasts, channels []SearchResult
	var podcastErr, channelErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); podcasts, podcastErr = r.searchPodcasts(ctx, query) }()
	go func() { defer wg.Done(); channels, channelErr = r.searchChannels(ctx, query) }()
	wg.Wait()
	if podcastErr != nil && channelErr != nil {
		return nil, errors.New("搜索失败：" + podcastErr.Error())
	}
	return append(podcasts, channels...), nil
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
