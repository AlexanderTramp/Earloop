package source

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func mirrorResolver(t *testing.T, results string) Resolver {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, results) })
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return Resolver{HTTP: s.Client(), AppleSearch: s.URL + "/search"}
}

func TestPodcastMirrorNeedsTheSameName(t *testing.T) {
	r := mirrorResolver(t, `{"results":[
		{"collectionName":"机核游戏频道 精选","artistName":"别人","feedUrl":"https://example.com/other.xml"},
		{"collectionName":"机核游戏频道","artistName":"某某","feedUrl":"https://example.com/namesake.xml"},
		{"collectionName":"机核 游戏频道","artistName":"机核网 www.gcores.com","feedUrl":"https://example.com/gcores.xml"}]}`)
	got, err := r.PodcastMirror(context.Background(), "机核游戏频道", "机核网")
	if err != nil || got != "https://example.com/gcores.xml" {
		t.Fatalf("the same author must win over a namesake: %q, %v", got, err)
	}
	if got, err = r.PodcastMirror(context.Background(), "机核游戏频道", ""); err != nil || got != "https://example.com/namesake.xml" {
		t.Fatalf("without an author the first namesake is taken: %q, %v", got, err)
	}
	if _, err = r.PodcastMirror(context.Background(), "完全不同", "机核网"); err == nil {
		t.Fatal("a show with no namesake must not be guessed")
	}
}

func TestFoldTitle(t *testing.T) {
	if FoldTitle("EP.12：Hello, 世界！") != FoldTitle("ep12 hello 世界") {
		t.Fatal("punctuation, spacing and case must not matter")
	}
}
