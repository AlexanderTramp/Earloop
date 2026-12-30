package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	recommendCacheKey        = "recommend:catalog"
	recommendFetchedAtKey    = "recommend:fetched_at"
	recommendEmbeddedHashKey = "recommend:embedded_hash"

	recommendRefreshTTL = 6 * time.Hour
	recommendMaxBytes   = 2 << 20 // 2 MiB
	recommendTimeout    = 10 * time.Second
)

// recommendURLs are tried in order to fetch the latest recommendation catalog
// without shipping an app update. Cloudflare R2 and the Cloudflare Workers
// website custom domains come first for fast, reliable access in mainland
// China, followed by GitHub and public mirrors.
var recommendURLs = []string{
	"https://assets.alexgilfoyle.uk/recommend.json",
	"https://earloop.alexgilfoyle.uk/recommend.json",
	"https://raw.githubusercontent.com/AlexanderTramp/Earloop/main/internal/desktop/recommend.json",
	"https://gh-proxy.com/https://raw.githubusercontent.com/AlexanderTramp/Earloop/main/internal/desktop/recommend.json",
	"https://ghproxy.net/https://raw.githubusercontent.com/AlexanderTramp/Earloop/main/internal/desktop/recommend.json",
	"https://cdn.jsdelivr.net/gh/AlexanderTramp/Earloop@main/internal/desktop/recommend.json",
}

func embeddedRecommendHash() string {
	sum := sha256.Sum256(recommendJSON)
	return hex.EncodeToString(sum[:])
}

// parseRemoteRecommendations parses a remotely fetched recommendation list,
// skipping entries this build does not understand (such as future groups or
// CEFR levels) so extending the catalog never breaks older clients. It rejects
// non-JSON payloads and empty results so a bad file never wipes the list.
func parseRemoteRecommendations(data []byte) ([]recommendation, error) {
	var raw []recommendation
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("remote recommend.json: %w", err)
	}
	seen := make(map[string]bool, len(raw))
	list := make([]recommendation, 0, len(raw))
	for _, r := range raw {
		if !validRemoteRecommendation(r) || seen[r.Link] {
			continue
		}
		seen[r.Link] = true
		list = append(list, r)
	}
	if len(list) == 0 {
		return nil, errors.New("remote recommend.json: no valid entries")
	}
	return list, nil
}

func validRemoteRecommendation(r recommendation) bool {
	if r.Name == "" || !strings.HasPrefix(r.Link, "https://") {
		return false
	}
	if r.Region != "" && r.Region != regionChina && r.Region != regionGlobal {
		return false
	}
	if r.Cover != "" && !strings.HasPrefix(r.Cover, "https://") {
		return false
	}
	if r.Default && r.Region == "" {
		return false
	}
	if groupName(r.Group) == "" {
		return false
	}
	switch r.CEFR {
	case "A1", "A2", "B1", "B2", "C1", "C2":
	default:
		return false
	}
	return strings.TrimSpace(r.ListeningTip) != ""
}

// newRemoteRecommendFetcher downloads the recommendation catalog from the
// first reachable mirror within recommendTimeout and recommendMaxBytes.
func newRemoteRecommendFetcher(client *http.Client, urls []string) func(context.Context) ([]byte, error) {
	return func(ctx context.Context) ([]byte, error) {
		var lastErr error
		for _, u := range urls {
			body, err := fetchRecommendURL(ctx, client, u)
			if err == nil {
				return body, nil
			}
			lastErr = err
			if ctx.Err() != nil {
				break
			}
		}
		if lastErr == nil {
			lastErr = errors.New("no recommendation URLs configured")
		}
		return nil, lastErr
	}
}

func fetchRecommendURL(ctx context.Context, client *http.Client, endpoint string) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, recommendTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Earloop/"+appVersion())
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s returned HTTP %d", endpoint, resp.StatusCode)
	}
	limited := io.LimitReader(resp.Body, recommendMaxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if len(data) > recommendMaxBytes {
		return nil, fmt.Errorf("%s exceeded %d bytes", endpoint, recommendMaxBytes)
	}
	return data, nil
}

// loadCachedRecommendations restores the last valid remote catalog from the
// local store when it belongs to the same embedded catalog version. If the
// app was upgraded with a newer embedded recommend.json, the embedded copy
// stays active until the next background refresh completes.
func (a *app) loadCachedRecommendations() {
	if a.store == nil {
		return
	}
	hash, err := a.store.Get(recommendEmbeddedHashKey)
	if err != nil || hash != embeddedRecommendHash() {
		return
	}
	raw, err := a.store.Get(recommendCacheKey)
	if err != nil || raw == "" {
		return
	}
	list, err := parseRemoteRecommendations([]byte(raw))
	if err != nil {
		return
	}
	setRecommendationList(list)
	if ts, err := a.store.Get(recommendFetchedAtKey); err == nil && ts != "" {
		if unix, err := strconv.ParseInt(ts, 10, 64); err == nil {
			a.discover.mu.Lock()
			a.discover.fetchedAt = time.Unix(unix, 0)
			a.discover.mu.Unlock()
		}
	}
}

// refreshRecommendations checks for a newer remote catalog in the background.
// Failures are silent so offline users keep the cached or embedded list.
func (a *app) refreshRecommendations(force bool) {
	if a.recommendFetch == nil {
		return
	}
	now := time.Now()
	a.discover.mu.Lock()
	if a.discover.refreshing || (!force && !a.discover.fetchedAt.IsZero() && now.Sub(a.discover.fetchedAt) < recommendRefreshTTL) {
		a.discover.mu.Unlock()
		return
	}
	a.discover.refreshing = true
	a.discover.mu.Unlock()

	fetch := a.recommendFetch
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		raw, err := fetch(ctx)
		if err != nil {
			a.post(func() {
				a.discover.mu.Lock()
				a.discover.refreshing = false
				a.discover.mu.Unlock()
			})
			return
		}
		list, err := parseRemoteRecommendations(raw)
		if err != nil {
			a.post(func() {
				a.discover.mu.Lock()
				a.discover.refreshing = false
				a.discover.mu.Unlock()
			})
			return
		}
		a.post(func() {
			a.applyRemoteRecommendations(raw, list, time.Now())
		})
	}, func() {})
}

func (a *app) applyRemoteRecommendations(raw []byte, list []recommendation, now time.Time) {
	a.discover.mu.Lock()
	a.discover.refreshing = false
	a.discover.fetchedAt = now
	a.discover.mu.Unlock()

	if a.store != nil {
		_ = a.store.Set(recommendCacheKey, string(raw))
		_ = a.store.Set(recommendFetchedAtKey, strconv.FormatInt(now.Unix(), 10))
		_ = a.store.Set(recommendEmbeddedHashKey, embeddedRecommendHash())
	}
	setRecommendationList(list)
	if a.page == pageDiscover {
		a.loadRecommendations()
	}
}
