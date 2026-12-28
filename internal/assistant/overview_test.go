package assistant

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseOverviewKeepsOnlyUsableEntries(t *testing.T) {
	reply := "Here you go:\n```json\n" + `{
		"key_words":[{"text":"scorching","type":"adjective","note":"酷热的","line":3},{"text":"  ","line":1}],
		"hard_words":[{"text":"gonna","type":"verb","note":"连读后会听漏","line":9}],
		"technical_words":[{"text":"rollout","note":"产品发布","line":2}],
		"long_sentences":[{"text":"What I want to know is why it happened.","pattern":"What ... is why ...","note":"主语从句","line":1}],
		"collocations":[{"text":"call it a day","note":"收工","line":0}],
		"informal":[{"text":"kind of","note":"有点","line":2}],
		"listening":[{"text":"want to","type":"同化","note":"t 与 t 连在一起","line":1},{"text":"sort of","type":"speech","note":"旧分类不再有效","line":1}]
	}` + "\n```"
	o, err := ParseOverview(reply, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.KeyWords) != 1 || o.KeyWords[0].Text != "scorching" || o.KeyWords[0].Type != "adjective" {
		t.Fatalf("key words: %+v", o.KeyWords)
	}
	if o.HardWords[0].Line != 0 {
		t.Fatalf("a line outside the part must not lead anywhere: %+v", o.HardWords)
	}
	if len(o.TechnicalWords) != 1 || len(o.LongSentences) != 1 || len(o.Collocations) != 1 || len(o.Informal) != 1 {
		t.Fatalf("unexpected sections: %+v", o)
	}
	if o.LongSentences[0].Pattern != "What ... is why ..." {
		t.Fatalf("long sentence pattern lost: %+v", o.LongSentences)
	}
	if o.Listening[0].Type != "同化" || o.Listening[1].Type != "" {
		t.Fatalf("only a known sound type is kept: %+v", o.Listening)
	}
}

func TestParseOverviewRefusesWhatIsNotAnOverview(t *testing.T) {
	for _, reply := range []string{
		"no json here",
		`{"summary":"","points":[{"text":"old"}]}`,
		`{"key_words":[{"text":""}]}`,
		`{"key_words":3}`,
	} {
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
	o, err := ParseOverview(`{"key_words":[`+strings.Join(words, ",")+`]}`, 1, 1)
	if err != nil || len(o.KeyWords) != maxOverviewKeyWords {
		t.Fatalf("%d key words, %v", len(o.KeyWords), err)
	}
	var listening []string
	for i := range 30 {
		listening = append(listening, `{"text":"l`+string(rune('a'+i%26))+string(rune('a'+i/26))+`","type":"连读"}`)
	}
	o, err = ParseOverview(`{"listening":[`+strings.Join(listening, ",")+`]}`, 1, 1)
	if err != nil || len(o.Listening) != maxOverviewListening {
		t.Fatalf("%d listening entries, %v", len(o.Listening), err)
	}
}

func TestOverviewDocumentRoundTrips(t *testing.T) {
	o := Overview{
		KeyWords:  []OverviewItem{{Text: "scorching", Note: "酷热的", Line: 2}},
		Listening: []OverviewItem{{Text: "want to", Type: "同化", Note: "t 与 t 连在一起", Line: 1}},
	}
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
	if requests[0].Kind != "listening_notes" {
		t.Fatalf("kind = %q", requests[0].Kind)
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
	a := Overview{KeyWords: []OverviewItem{{Text: "Scorching", Line: 1}}, Listening: []OverviewItem{{Text: "want to", Type: "同化", Line: 1}}}
	b := Overview{
		KeyWords:  []OverviewItem{{Text: "scorching", Line: 9}, {Text: "gloomy", Line: 10}},
		Informal:  []OverviewItem{{Text: "kind of", Line: 9}},
		Listening: []OverviewItem{{Text: "want to", Type: "连读", Line: 9}},
	}
	m := MergeOverviews([]Overview{a, b})
	if len(m.KeyWords) != 2 || m.KeyWords[0].Line != 1 {
		t.Fatalf("unexpected word merge: %+v", m)
	}
	if len(m.Listening) != 1 || m.Listening[0].Type != "同化" {
		t.Fatalf("unexpected listening merge: %+v", m)
	}
	if len(m.Informal) != 1 {
		t.Fatalf("unexpected informal merge: %+v", m)
	}
	if got := MergeOverviews([]Overview{a}); !reflect.DeepEqual(got, a) {
		t.Fatalf("a single part is unchanged: %+v", got)
	}
	a.KeyWords = append(a.KeyWords, b.KeyWords[0])
	if got := MergeOverviews([]Overview{a}); len(got.KeyWords) != 1 || got.KeyWords[0].Line != 1 {
		t.Fatalf("duplicate in a single reply: %+v", got)
	}
}

func TestParseOverviewKeepsGistOutlineAndQuestions(t *testing.T) {
	reply := `{
		"gist":{"en":"  AI changes both output and what we value.  ","zh":"  AI 改变了产出和我们的价值判断。 "},
		"outline":[
			{"topic":" 承认误判 ","point":" 如何面对认知失效？ ","line":1},
			{"topic":"  ","point":"ignored","line":1},
			{"topic":" 瓶颈转移 ","point":" 什么变稀缺？ ","line":99}
		],
		"questions":[
			{"kind":"retell","prompt":" Summarize the talk in your own words. ","zh":" 用自己的话复述 "},
			{"kind":"other","prompt":" Do you agree with the speaker? ","zh":" 你同意吗？ "}
		]
	}`
	o, err := ParseOverview(reply, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if o.Empty() {
		t.Fatal("gist/outline/questions overview must not be empty")
	}
	if o.Gist == nil || o.Gist.En != "AI changes both output and what we value." || o.Gist.Zh != "AI 改变了产出和我们的价值判断。" {
		t.Fatalf("unexpected gist: %+v", o.Gist)
	}
	if len(o.Outline) != 2 || o.Outline[0].Line != 1 || o.Outline[1].Line != 0 {
		t.Fatalf("unexpected outline: %+v", o.Outline)
	}
	if len(o.Questions) != 2 || o.Questions[0].Kind != "retell" || o.Questions[1].Kind != "discuss" {
		t.Fatalf("unexpected questions: %+v", o.Questions)
	}
	roundTrip, err := ParseOverview(o.Document(), 1, 2)
	if err != nil || !reflect.DeepEqual(roundTrip, o) {
		t.Fatalf("round trip mismatch: %+v, %v", roundTrip, err)
	}
}

func TestParseOverviewSanitizesStructuredSpans(t *testing.T) {
	raw := `{
		"long_sentences":[{
			"text":"People remember that it matters.",
			"pattern":"People remember that …",
			"spans":[
				{"text":"People remember","kind":"core"},
				{"text":"that","kind":"link"},
				{"text":"it matters.","kind":"bogus"}
			],
			"core":"People remember that …",
			"trap":"嵌套从句",
			"meaning":"人们记得这很重要。",
			"line":1
		}],
		"listening":[{
			"text":"get excited about",
			"type":"连读",
			"spans":[{"text":"get ‿ excited ‿ about","kind":"sound"}],
			"heard":"ge-texcited-about",
			"note":"辅元连读",
			"line":1
		}]
	}`
	o, err := ParseOverview(raw, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.LongSentences) != 1 || o.LongSentences[0].Core == "" || o.LongSentences[0].Spans[2].Kind != "plain" {
		t.Fatalf("unexpected long sentence parse: %+v", o.LongSentences)
	}
	if len(o.Listening) != 1 || o.Listening[0].Heard != "ge-texcited-about" || o.Listening[0].Spans[0].Kind != "sound" {
		t.Fatalf("unexpected listening parse: %+v", o.Listening)
	}
}

func TestOverviewRequestKeysDifferByPart(t *testing.T) {
	c := Config{"https://x/v1", "m"}
	one := Request{Kind: "listening_notes", Lines: []string{"a"}}
	two := one
	two.Offset = 5
	if CacheKey(c, one) == CacheKey(c, two) {
		t.Fatal("parts at different offsets must be cached apart")
	}
}

func TestOverviewPromptAsksForTheSevenSections(t *testing.T) {
	system, _, err := prompt(Request{Kind: "listening_notes", Lines: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"key_words", "hard_words", "technical_words", "long_sentences", "collocations", "informal", "listening"} {
		if !strings.Contains(system, `"`+key+`"`) {
			t.Fatalf("the prompt does not ask for %q", key)
		}
	}
	for _, gone := range []string{`"summary"`, `"points"`, `"grammar"`, `"difficulties"`} {
		if strings.Contains(system, gone) {
			t.Fatalf("the prompt still asks for the old section %q", gone)
		}
	}
}
