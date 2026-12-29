package source

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSearchCombinesPodcastsAndChannels(t *testing.T) {
	r, _ := site(t)
	got, err := r.Search(context.Background(), "daily english")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("results: %+v", got)
	}
	if got[0] != (SearchResult{Title: "Pod", Author: "Host", Cover: "https://art/1.jpg", Link: "https://feeds/pod", Kind: "播客"}) {
		t.Fatalf("podcast: %+v", got[0])
	}
	if got[1].Title != "Daily English" || got[1].Author != "@daily" || got[1].Cover != "https://yt3/x.jpg" || got[1].Kind != "YouTube" || !strings.HasSuffix(got[1].Link, "/channel/UCajKaiBJSwYcDFbfMICpSpA") {
		t.Fatalf("channel: %+v", got[1])
	}
}

func TestSearchSurvivesOneFailingCatalogue(t *testing.T) {
	r, s := site(t)
	r.YouTubeSite = s.URL + "/nowhere"
	got, err := r.Search(context.Background(), "x")
	if err != nil || len(got) != 1 || got[0].Kind != "播客" {
		t.Fatalf("%+v, %v", got, err)
	}
	r.AppleSearch = s.URL + "/nowhere"
	if _, err = r.Search(context.Background(), "x"); err == nil {
		t.Fatal("expected failure when both catalogues fail")
	}
	if _, err = r.Search(context.Background(), "  "); err == nil {
		t.Fatal("empty query must be rejected")
	}
}

func TestSearchSkipYouTubeAndGraceTimeout(t *testing.T) {
	r, _ := site(t)
	ytCalls := 0
	slowYT := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		ytCalls++
		select {
		case <-time.After(5 * time.Second):
		case <-req.Context().Done():
		}
	}))
	defer slowYT.Close()
	r.YouTubeSite = slowYT.URL

	got, err := r.SearchWithOptions(context.Background(), "daily", SearchOptions{SkipYouTube: true})
	if err != nil || len(got) != 1 || got[0].Kind != "播客" {
		t.Fatalf("SkipYouTube got %+v, err=%v", got, err)
	}
	if ytCalls != 0 {
		t.Fatalf("YouTube was called %d times with SkipYouTube", ytCalls)
	}

	oldGrace := youTubeGrace
	youTubeGrace = 80 * time.Millisecond
	t.Cleanup(func() { youTubeGrace = oldGrace })

	start := time.Now()
	got, err = r.Search(context.Background(), "daily")
	elapsed := time.Since(start)
	if err != nil || len(got) != 1 || got[0].Kind != "播客" {
		t.Fatalf("grace timeout got %+v, err=%v", got, err)
	}
	if elapsed > time.Second {
		t.Fatalf("Search waited %v instead of cancelling slow YouTube", elapsed)
	}
}

// rewrite sends every request to target, keeping the path and query.
