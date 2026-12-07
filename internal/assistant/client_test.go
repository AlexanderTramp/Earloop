package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"earloop/internal/study"
)

func TestStreamReportsTextAndUsage(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("missing auth")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data:\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"hello\"},\"finish_reason\":\"stop\"}]}\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":5}}\n\ndata: [DONE]\n\n")
	}))
	defer s.Close()
	c := Client{Config: Config{s.URL + "/v1", "test-model"}, Key: "test-key"}
	r := Request{Kind: "word", Word: "hello", Segment: study.Segment{Text: "hello there"}}
	var streamed string
	out, err := c.Generate(context.Background(), r, func(s string) { streamed = s })
	if err != nil {
		t.Fatal(err)
	}
	if out.Usage != (Usage{12, 5}) {
		t.Fatalf("usage reported after the final chunk was lost: %+v", out.Usage)
	}
	if streamed != out.Text || out.Text != "hello" {
		t.Fatalf("unexpected result %+v", out)
	}
	if strings.Contains(CacheKey(c.Config, r), "test-key") {
		t.Fatal("credential in cache identity")
	}
}

func TestCancellationStopsAStream(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := Client{Config: Config{s.URL, "test-model"}}
	_, err := c.Generate(ctx, Request{Kind: "blurb", Description: "text"}, func(string) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestCacheKeyTellsRequestsAndModelsApartWithoutACredential(t *testing.T) {
	c := Config{"http://localhost/v1", "local-model"}
	r := Request{Kind: "word", Word: "emerging", Segment: study.Segment{Text: "A new idea is emerging."}}
	key := CacheKey(c, r)
	other := r
	other.Word = "idea"
	if CacheKey(c, other) == key || CacheKey(Config{c.BaseURL, "other"}, r) == key || CacheKey(c, r) != key {
		t.Fatal("cache identity does not follow the request and the model")
	}
}

func TestUnknownAndEmptyRequestsAreRefusedBeforeAnyNetworkCall(t *testing.T) {
	for _, r := range []Request{{Kind: "explain"}, {Kind: "word"}, {Kind: "blurb"}, {Kind: "translate_batch"}} {
		if _, _, err := prompt(r); err == nil {
			t.Fatalf("%+v was accepted", r)
		}
	}
}

func TestInterruptedStreamIsNotSuccess(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n")
	}))
	defer s.Close()
	c := Client{Config: Config{s.URL, "model"}}
	_, err := c.Generate(context.Background(), Request{Kind: "blurb", Description: "text"}, nil)
	if err == nil {
		t.Fatal("accepted a truncated response")
	}
}

func TestStreamErrorsPreserveReportedUsage(t *testing.T) {
	for name, tail := range map[string]string{
		"malformed":   "data: invalid\n\n",
		"service":     "data: {\"error\":{\"message\":\"failed\"}}\n\n",
		"length":      "data: {\"choices\":[{\"finish_reason\":\"length\"}]}\n\n",
		"refusal":     "data: {\"choices\":[{\"finish_reason\":\"content_filter\"}]}\n\n",
		"interrupted": "",
		"empty":       "data: [DONE]\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, "data: {\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":5}}\n\n"+tail)
			}))
			defer server.Close()
			client := Client{Config: Config{server.URL, "local"}}
			result, err := client.Generate(context.Background(), Request{Kind: "blurb", Description: "{}"}, nil)
			if err == nil || result.Usage != (Usage{12, 5}) || result.Text != "" {
				t.Fatalf("error discarded usage or returned usable text: %+v %v", result, err)
			}
		})
	}
}

func TestCancelledStreamPreservesReportedUsage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":5},\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := Client{Config: Config{server.URL, "local"}}
	result, err := client.Generate(ctx, Request{Kind: "blurb", Description: "{}"}, func(string) { cancel() })
	if !errors.Is(err, context.Canceled) || result.Usage != (Usage{12, 5}) || result.Text != "" {
		t.Fatalf("cancellation lost usage: %+v %v", result, err)
	}
}

func TestAnswerFeedbackRequest(t *testing.T) {
	system, user, err := prompt(Request{Kind: "answer_feedback", Question: "What did you buy?", Answer: "I buyed a TV.", Hints: []string{"shipping", "return"}})
	if err != nil || !strings.Contains(system, "JSON") {
		t.Fatalf("prompt = %q, %v", system, err)
	}
	for _, want := range []string{"Question: What did you buy?", "Suggested words: shipping, return", "Answer: I buyed a TV."} {
		if !strings.Contains(user, want) {
			t.Errorf("user message lacks %q: %q", want, user)
		}
	}
	if _, _, err := prompt(Request{Kind: "answer_feedback", Question: "What did you buy?"}); err == nil {
		t.Error("an empty answer was sent for assessment")
	}
}

func TestAnswerFeedbackKeepsOtherCacheKeys(t *testing.T) {
	// The fields added for answers must not change the key of a word request.
	b, _ := json.Marshal(Request{Kind: "word", Word: "joke"})
	if strings.Contains(string(b), "Question") || strings.Contains(string(b), "Hints") {
		t.Fatalf("a word request carries answer fields: %s", b)
	}
}

func TestParseFeedback(t *testing.T) {
	reply := "Here you go:\n```json\n{\"score\": 9, \"comment\": \" 回答清楚。 \", \"fixes\": [{\"original\": \"buyed\", \"better\": \"bought\", \"reason\": \"不规则动词\"}, {\"original\": \"x\", \"better\": \"\"}], \"model\": \"I bought a TV.\"}\n```"
	f, err := ParseFeedback(reply)
	if err != nil {
		t.Fatal(err)
	}
	if f.Score != 5 || f.Comment != "回答清楚。" || len(f.Fixes) != 1 || f.Fixes[0].Better != "bought" || f.Model != "I bought a TV." {
		t.Fatalf("feedback = %+v", f)
	}
	for _, bad := range []string{"", "not json", `{"score": 3}`, `{"score": 0, "comment": "好"}`, `{"score": "x"`} {
		if _, err := ParseFeedback(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if TidyFeedback("nonsense") != "" {
		t.Error("a reply that is not an assessment was kept for the cache")
	}
	if got, err := ParseFeedback(TidyFeedback(reply)); err != nil || got.Score != 5 {
		t.Errorf("tidied reply does not parse back: %+v, %v", got, err)
	}
}
