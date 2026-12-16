package source

import (
	"context"
	"strings"
	"testing"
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

// rewrite sends every request to target, keeping the path and query.
