package assistant

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseOverviewKeepsOnlyUsableEntries(t *testing.T) {
	reply := "Here you go:\n```json\n" + `{"summary":" 讲了天气。 ",
"points":[{"text":"天气很热","line":2},{"text":"  ","line":1}],
"difficulties":[{"text":"hard to follow","type":"speech","note":"语速快","line":9},{"text":"odd","type":"nonsense","line":1}],
"words":[{"text":"scorching","note":"酷热的","line":3}],
"grammar":[],
"expressions":[{"text":"call it a day","note":"收工","line":0}]}` + "\n```"
	o, err := ParseOverview(reply, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	if o.Summary != "讲了天气。" {
		t.Fatalf("summary = %q", o.Summary)
	}
	if want := []OverviewItem{{Text: "天气很热", Line: 2}}; !reflect.DeepEqual(o.Points, want) {
		t.Fatalf("an entry without text must go: %+v", o.Points)
	}
	if o.Difficulties[0].Line != 0 {
		t.Fatalf("a line outside the part must not lead anywhere: %+v", o.Difficulties)
	}
	if o.Difficulties[0].Type != "speech" || o.Difficulties[1].Type != "" {
		t.Fatalf("only a known type is kept: %+v", o.Difficulties)
	}
	if o.Words[0].Line != 3 || o.Grammar != nil || len(o.Expressions) != 1 {
		t.Fatalf("unexpected sections: %+v", o)
	}
}

func TestParseOverviewKeepsUsableQuestionsAndCardDetails(t *testing.T) {
	reply := `{"summary":"讲了天气。",
"words":[{"text":"scorching","type":"adjective","note":"酷热的","line":1}],
"grammar":[{"text":"need to go","pattern":"need to + verb","note":"表示有必要去","line":1}],
"questions":[
{"text":"天气怎么样？","options":["很热","下雨","下雪","刮风"],"answer":0,"line":1},
{"text":"重复选项会被丢弃","options":["甲","甲","乙","丙"],"answer":0,"line":1},
{"text":"答案越界会被丢弃","options":["甲","乙","丙","丁"],"answer":4,"line":1},
{"text":"选项太少会被丢弃","options":["甲","乙"],"answer":0,"line":1}]}`
	o, err := ParseOverview(reply, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	if o.Words[0].Type != "adjective" || o.Grammar[0].Pattern != "need to + verb" {
		t.Fatalf("card details lost: %+v", o)
	}
	if len(o.Questions) != 1 || o.Questions[0].Answer != 0 || o.Questions[0].Line != 1 {
		t.Fatalf("only the usable question is kept: %+v", o.Questions)
	}
}

func TestMergeOverviewsCapsQuestionsWithoutRepeats(t *testing.T) {
	q := func(text string) OverviewQuestion {
		return OverviewQuestion{Text: text, Options: []string{"甲", "乙", "丙"}, Answer: 1}
	}
	m := MergeOverviews([]Overview{
		{Questions: []OverviewQuestion{q("一"), q("二")}},
		{Questions: []OverviewQuestion{q("一"), q("三"), q("四")}},
	})
	if len(m.Questions) != maxOverviewQuestions || m.Questions[2].Text != "三" {
		t.Fatalf("questions = %+v", m.Questions)
	}
}

func TestParseOverviewRefusesWhatIsNotAnOverview(t *testing.T) {
	for _, reply := range []string{"no json here", `{"summary":"","points":[{"text":""}]}`, `{"summary": 3}`} {
		if _, err := ParseOverview(reply, 1, 10); err == nil {
			t.Errorf("%q was accepted", reply)
		}
	}
}

func TestParseOverviewHoldsSectionsToTheirLimit(t *testing.T) {
	var words []string
	for i := 0; i < 30; i++ {
		words = append(words, `{"text":"w`+string(rune('a'+i%26))+string(rune('a'+i/26))+`"}`)
	}
	o, err := ParseOverview(`{"words":[`+strings.Join(words, ",")+`]}`, 1, 1)
	if err != nil || len(o.Words) != maxOverviewWords {
		t.Fatalf("%d words, %v", len(o.Words), err)
	}
}

func TestOverviewDocumentRoundTrips(t *testing.T) {
	o := Overview{Summary: "概要", Words: []OverviewItem{{Text: "scorching", Note: "酷热的", Line: 2}}}
	back, err := ParseOverview(o.Document(), 1, 3)
	if err != nil || !reflect.DeepEqual(back, o) {
		t.Fatalf("%+v, %v", back, err)
	}
}

func TestOverviewRequestsSplitLongTranscriptsKeepingNumbers(t *testing.T) {
	line := strings.Repeat("a", overviewChunkRunes/2)
	requests := OverviewRequests("T", []string{line, line, line, "tail"})
	if len(requests) != 2 {
		t.Fatalf("%d requests", len(requests))
	}
	if requests[0].Offset != 0 || len(requests[0].Lines) != 2 || requests[1].Offset != 2 || len(requests[1].Lines) != 2 {
		t.Fatalf("unexpected split: %+v", requests)
	}
	_, input, err := prompt(requests[1])
	if err != nil || !strings.Contains(input, "3. "+line) || !strings.Contains(input, "4. tail") {
		t.Fatalf("the second part must continue the numbering: %v", err)
	}
	if got := OverviewRequests("T", []string{"one", "two"}); len(got) != 1 {
		t.Fatalf("a short transcript is one request, got %d", len(got))
	}
	if OverviewRequests("T", nil) != nil {
		t.Fatal("no lines, no request")
	}
}

func TestMergeOverviewsJoinsPartsWithoutRepeats(t *testing.T) {
	a := Overview{Summary: "上半", Words: []OverviewItem{{Text: "Scorching", Line: 1}}}
	b := Overview{Summary: "下半", Words: []OverviewItem{{Text: "scorching", Line: 9}, {Text: "gloomy", Line: 10}}}
	m := MergeOverviews([]Overview{a, b})
	if m.Summary != "上半\n下半" || len(m.Words) != 2 || m.Words[0].Line != 1 {
		t.Fatalf("unexpected merge: %+v", m)
	}
	if got := MergeOverviews([]Overview{a}); !reflect.DeepEqual(got, a) {
		t.Fatalf("a single part is unchanged: %+v", got)
	}
	a.Words = append(a.Words, b.Words[0])
	if got := MergeOverviews([]Overview{a}); len(got.Words) != 1 || got.Words[0].Line != 1 {
		t.Fatalf("duplicate in a single reply: %+v", got)
	}
}

func TestOverviewRequestKeysDifferByPart(t *testing.T) {
	c := Config{"https://x/v1", "m"}
	one := Request{Kind: "episode_overview", Lines: []string{"a"}}
	two := one
	two.Offset = 5
	if CacheKey(c, one) == CacheKey(c, two) {
		t.Fatal("parts at different offsets must be cached apart")
	}
}
