package desktop

import (
	"reflect"
	"testing"

	"earloop/internal/study"
)

func TestEpisodeTermsExtractsAlignedNamesAndFixedTermsOnly(t *testing.T) {
	ep := study.Episode{ID: "ep-a", Segments: []study.Segment{
		{Text: "Alice", Translation: "爱丽丝"},
		{Text: "Welcome to New York.", Translation: "欢迎来到纽约。"},
		{Text: "Artificial Intelligence", Translation: "人工智能（Artificial Intelligence）"},
		{Text: "GDP grew last year.", Translation: "去年 GDP 有所增长。"},
		{Text: "The bank may cut rates.", Translation: "银行可能降息。"},
		{Text: "Alice", Translation: "爱丽丝"},
	}}
	got := episodeTerms(ep)
	want := []string{"Alice=爱丽丝", "Artificial Intelligence=人工智能", "GDP=国内生产总值"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("episodeTerms = %#v, want %#v", got, want)
	}
}

func TestEpisodeTermsRejectsPolysemousAndWholeSentencePairs(t *testing.T) {
	ep := study.Episode{ID: "ep-b", Segments: []study.Segment{
		{Text: "Bank", Translation: "银行"},
		{Text: "May", Translation: "五月"},
		{Text: "This is a whole sentence that should never be a term.", Translation: "这是一个完整句子，绝不能成为术语。"},
		{Text: "Good morning", Translation: "早上好"},
		{Text: "Hello", Translation: "你好"},
	}}
	if got := episodeTerms(ep); len(got) != 0 {
		t.Fatalf("unexpected terms: %#v", got)
	}
}

func TestEpisodeTermsAreLocalToTheEpisode(t *testing.T) {
	first := study.Episode{ID: "first", Segments: []study.Segment{
		{Text: "Alice", Translation: "爱丽丝"},
		{Text: "We meet Bob in Paris.", Translation: "我们在巴黎见到鲍勃。"},
	}}
	second := study.Episode{ID: "second", Segments: []study.Segment{
		{Text: "This episode only talks about weather.", Translation: "这一集只谈天气。"},
	}}
	if got := episodeTerms(first); !reflect.DeepEqual(got, []string{"Alice=爱丽丝"}) {
		t.Fatalf("first terms = %#v", got)
	}
	if got := episodeTerms(second); len(got) != 0 {
		t.Fatalf("terms leaked across episodes: %#v", got)
	}
	if got := episodeTerms(study.Episode{ID: "empty"}); len(got) != 0 {
		t.Fatalf("empty episode terms = %#v", got)
	}
}

func TestRelevantTermsUsesWordBoundariesAndDeduplicatesHits(t *testing.T) {
	terms := []string{
		"AI=人工智能",
		"Alice=爱丽丝",
		"GDP=国内生产总值",
		"Artificial Intelligence=人工智能",
		"Alice=爱丽丝",
		"US=美国",
	}
	got := relevantTerms(terms,
		"Alice and Alice mention GDP.",
		"An airline app uses AI; this is not artificial intelligence.",
		"Tell us about it.",
	)
	want := []string{"AI=人工智能", "Alice=爱丽丝", "GDP=国内生产总值"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("relevantTerms = %#v, want %#v", got, want)
	}
	if got := relevantTerms(terms); len(got) != 0 {
		t.Fatalf("no target text should yield no terms: %#v", got)
	}
	if got := relevantTerms([]string{"Alice=爱丽丝"}, "Malice"); len(got) != 0 {
		t.Fatalf("substring matched a term: %#v", got)
	}
	if got := relevantTerms([]string{"Alice=爱丽丝", "Bob=鲍勃"}, "Bob met Alice."); !reflect.DeepEqual(got, []string{"Alice=爱丽丝", "Bob=鲍勃"}) {
		t.Fatalf("terms should stay in input order: %#v", got)
	}
}
