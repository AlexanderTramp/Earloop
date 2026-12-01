package source

import "testing"

func TestBBCVideoOfAnEpisodePage(t *testing.T) {
	v, ok := VideoOf("https://www.bbc.co.uk/learningenglish/english/features/real-easy-english/261120")
	if !ok || v.Origin != "BBC Learning English" || v.ID != "bbc-real-easy-english-261120" || v.IsYouTube() {
		t.Fatalf("video: %+v %v", v, ok)
	}
	if v.PageURL != "https://www.bbc.co.uk/learningenglish/english/features/real-easy-english/261120" {
		t.Fatalf("page: %s", v.PageURL)
	}
	for _, raw := range []string{
		"https://www.bbc.co.uk/learningenglish/english/features/real-easy-english", // the show, not an episode
		"https://www.bbc.co.uk/news/world",
		"https://example.com/learningenglish/english/features/a/b",
		"http://feeds.bbci.co.uk/learningenglish/english/features/real-easy-english/rss",
	} {
		if _, ok := VideoOf(raw); ok {
			t.Errorf("%s is not an episode page", raw)
		}
	}
}
