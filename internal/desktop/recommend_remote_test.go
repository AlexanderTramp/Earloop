package desktop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseRemoteRecommendationsSkipsUnknownEntries(t *testing.T) {
	raw := `[
		{"name":"Valid Show","link":"https://example.com/feed.xml","region":"global","group":"podcast","cefr":"B2","listeningTip":"听重点","cover":"https://example.com/cover.jpg"},
		{"name":"Future Group","link":"https://example.com/future.xml","region":"global","group":"audiobook","cefr":"B1","listeningTip":"未来分组"},
		{"name":"Insecure Link","link":"http://example.com/bad.xml","region":"global","group":"news","cefr":"B1","listeningTip":"不安全链接"},
		{"name":"Insecure Cover","link":"https://example.com/badcover.xml","region":"global","group":"news","cefr":"B1","listeningTip":"不安全封面","cover":"http://example.com/c.jpg"},
		{"name":"Duplicate","link":"https://example.com/feed.xml","region":"global","group":"podcast","cefr":"B2","listeningTip":"重复"},
		{"name":"Future CEFR","link":"https://example.com/cefr.xml","region":"global","group":"learning","cefr":"C3","listeningTip":"未来等级"}
	]`
	list, err := parseRemoteRecommendations([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Name != "Valid Show" {
		t.Fatalf("got %+v, want only Valid Show", list)
	}
	if _, err := parseRemoteRecommendations([]byte(`not json`)); err == nil {
		t.Fatal("expected error for invalid json")
	}
	if _, err := parseRemoteRecommendations([]byte(`[{"name":"Bad","link":"http://bad","group":"news"}]`)); err == nil {
		t.Fatal("expected error when no valid entries remain")
	}
}

func TestRemoteRecommendFetcherFallsBackAcrossMirrors(t *testing.T) {
	var firstHits, secondHits atomic.Int32
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		firstHits.Add(1)
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer failSrv.Close()

	const payload = `[{"name":"Mirror Show","link":"https://example.com/m.xml","region":"global","group":"news","cefr":"B1","listeningTip":"听头条"}]`
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secondHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(payload))
	}))
	defer okSrv.Close()

	fetcher := newRemoteRecommendFetcher(okSrv.Client(), []string{failSrv.URL, okSrv.URL})
	got, err := fetcher(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != payload || firstHits.Load() != 1 || secondHits.Load() != 1 {
		t.Fatalf("unexpected result: body=%q first=%d second=%d", got, firstHits.Load(), secondHits.Load())
	}
}

func TestRemoteRecommendFetcherRejectsOversizedPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("a", recommendMaxBytes+1)))
	}))
	defer srv.Close()

	fetcher := newRemoteRecommendFetcher(srv.Client(), []string{srv.URL})
	if _, err := fetcher(context.Background()); err == nil {
		t.Fatal("expected oversized response to be rejected")
	}
}

func TestCachedAndRefreshedRecommendations(t *testing.T) {
	saved := recommendationList()
	t.Cleanup(func() { setRecommendationList(saved) })

	a, _ := newProviderApp(t)
	remoteJSON := `[{"name":"Remote Show","link":"https://example.com/remote.xml","region":"global","group":"learning","cefr":"B1","listeningTip":"听对话","cover":"https://example.com/remote.jpg"}]`

	// Seed a stale cache belonging to an older embedded catalog hash: ignored.
	_ = a.store.Set(recommendCacheKey, remoteJSON)
	_ = a.store.Set(recommendEmbeddedHashKey, "old-hash")
	a.loadCachedRecommendations()
	if len(recommendationList()) != len(saved) {
		t.Fatal("stale cache from older embedded version should be ignored")
	}

	// Matching embedded hash: cache restores immediately.
	_ = a.store.Set(recommendEmbeddedHashKey, embeddedRecommendHash())
	a.loadCachedRecommendations()
	if got := recommendationList(); len(got) != 1 || got[0].Name != "Remote Show" {
		t.Fatalf("cached list not loaded: %+v", got)
	}

	// Refresh updates memory and store and respects TTL.
	setRecommendationList(saved)
	var calls atomic.Int32
	newerJSON := `[{"name":"Fresh Show","link":"https://example.com/fresh.xml","region":"global","group":"podcast","cefr":"B2","listeningTip":"听故事","cover":"https://example.com/fresh.jpg"}]`
	a.discover.fetchedAt = time.Time{}
	a.recommendFetch = func(context.Context) ([]byte, error) {
		calls.Add(1)
		return []byte(newerJSON), nil
	}
	a.refreshRecommendations(false)
	deadline := time.Now().Add(3 * time.Second)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	// Give UI-thread post a moment to settle (tests run post synchronously inside a.background? wait cleanly).
	for time.Now().Before(deadline) {
		if got := recommendationList(); len(got) == 1 && got[0].Name == "Fresh Show" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := recommendationList(); len(got) != 1 || got[0].Name != "Fresh Show" {
		t.Fatalf("refreshed list not applied: %+v", got)
	}
	// Within TTL, a non-forced refresh should skip the network.
	a.refreshRecommendations(false)
	time.Sleep(30 * time.Millisecond)
	if calls.Load() != 1 {
		t.Fatalf("expected TTL to skip second fetch, got %d calls", calls.Load())
	}
	if stored, err := a.store.Get(recommendCacheKey); err != nil || stored != newerJSON {
		t.Fatalf("store did not persist refreshed catalog: %q err=%v", stored, err)
	}
}
