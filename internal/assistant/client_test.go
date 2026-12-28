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
	"time"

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

func TestStreamErrorReportsSafeMetadataWithoutLeakingContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		fmt.Fprint(w, ": keep-alive\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"secret-thinking\",\"content\":\"secret-output\"}}]}\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"broken\n")
		fmt.Fprint(w, "data: \"}}]}\n\n")
	}))
	defer server.Close()
	client := Client{Config: Config{server.URL, "deepseek-reasoner"}}
	_, err := client.Generate(context.Background(), Request{Kind: "blurb", Description: "secret-prompt"}, nil)
	var se *StreamError
	if !errors.As(err, &se) {
		t.Fatalf("expected *StreamError, got %T: %v", err, err)
	}
	if se.Kind != "json" || se.Status != 200 || se.ContentType != "text/event-stream" ||
		se.ConsecutiveDataLines < 2 || se.CommentLines != 1 || !se.SawReasoning || !se.StartBrace || se.EndBrace {
		t.Fatalf("unexpected StreamError metadata: %+v (%s)", se, err.Error())
	}
	uiMsg := err.Error()
	if uiMsg != "AI 返回内容格式异常，请重试" {
		t.Fatalf("user-facing error should stay concise, got %q", uiMsg)
	}
	msg := se.LogMessage()
	for _, want := range []string{"HTTP 200", "ct=text/event-stream", "连续data=", "注释帧=1", "思考=15B", "首尾={/x"} {
		if !strings.Contains(msg, want) {
			t.Errorf("log message %q missing %q", msg, want)
		}
	}
	for _, leak := range []string{"secret-thinking", "secret-output", "secret-prompt", "broken"} {
		if strings.Contains(msg, leak) {
			t.Errorf("log message %q leaked %q", msg, leak)
		}
	}
}

func TestReasoningStreamLargerThanOld4MiBLimitSucceeds(t *testing.T) {
	// Simulate a DeepSeek reasoning stream whose raw SSE wire bytes exceed the
	// old 4 MiB limit while the actual answer text stays tiny.
	const frames = 14000
	pad := strings.Repeat("r", 32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for range frames {
			fmt.Fprintf(w, "data: {\"id\":\"chatcmpl-test\",\"object\":\"chat.completion.chunk\",\"model\":\"deepseek-reasoner\",\"choices\":[{\"index\":0,\"delta\":{\"reasoning_content\":\"%s\"},\"finish_reason\":null}]}\n\n", pad)
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	client := Client{Config: Config{server.URL, "deepseek-reasoner"}}
	out, err := client.Generate(context.Background(), Request{Kind: "blurb", Description: "text"}, nil)
	if err != nil {
		t.Fatalf("reasoning stream >4MiB failed: %v", err)
	}
	if out.Text != "ok" {
		t.Fatalf("unexpected text %q", out.Text)
	}
}

func TestParsePhraseNote(t *testing.T) {
	raw := "```json\n{\"meaning\":\" 一定要；记得 \",\"context\":\"叮嘱别人一定要做某事。\",\"usage\":\"后接动词原形。\",\"example\":\"Be sure to call me.\",\"example_zh\":\"记得给我打电话。\"}\n```"
	n, err := ParsePhraseNote(raw)
	if err != nil {
		t.Fatal(err)
	}
	if n.Meaning != "一定要；记得" || n.Context == "" || n.Usage == "" || n.Example != "Be sure to call me." || n.ExampleZH != "记得给我打电话。" {
		t.Fatalf("unexpected phrase note: %+v", n)
	}
	if TidyPhraseNote("not json") != "" {
		t.Fatal("invalid phrase note must not be cached")
	}
}

func TestStreamTextLimitStopsRunawayContent(t *testing.T) {
	old := streamTextLimit
	streamTextLimit = 10
	defer func() { streamTextLimit = old }()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"0123456789ab\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	client := Client{Config: Config{server.URL, "model"}}
	_, err := client.Generate(context.Background(), Request{Kind: "blurb", Description: "text"}, nil)
	var se *StreamError
	if !errors.As(err, &se) || se.Kind != "limit" {
		t.Fatalf("expected limit StreamError, got %v", err)
	}
}

func TestActiveStreamPastIdleTimeoutSucceeds(t *testing.T) {
	oldIdle, oldTotal := streamIdleTimeout, streamTotalTimeout
	streamIdleTimeout, streamTotalTimeout = 60*time.Millisecond, 2*time.Second
	defer func() { streamIdleTimeout, streamTotalTimeout = oldIdle, oldTotal }()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		for range 5 {
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"thinking\"}}]}\n\n")
			flusher.Flush()
			time.Sleep(25 * time.Millisecond)
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"done\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
		flusher.Flush()
	}))
	defer server.Close()

	client := Client{Config: Config{server.URL, "deepseek-reasoner"}}
	out, err := client.Generate(context.Background(), Request{Kind: "blurb", Description: "text"}, nil)
	if err != nil {
		t.Fatalf("active stream longer than idle timeout failed: %v", err)
	}
	if out.Text != "done" {
		t.Fatalf("unexpected text %q", out.Text)
	}
}

func TestIdleStreamTimesOutWithFriendlyErrorAndMetadata(t *testing.T) {
	oldIdle, oldTotal := streamIdleTimeout, streamTotalTimeout
	streamIdleTimeout, streamTotalTimeout = 60*time.Millisecond, 2*time.Second
	defer func() { streamIdleTimeout, streamTotalTimeout = oldIdle, oldTotal }()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":3},\"choices\":[{\"delta\":{\"reasoning_content\":\"think\",\"content\":\"part\"}}]}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()

	client := Client{Config: Config{server.URL, "deepseek-reasoner"}}
	out, err := client.Generate(context.Background(), Request{Kind: "blurb", Description: "text"}, nil)
	var se *StreamError
	if !errors.As(err, &se) || se.Kind != "timeout" {
		t.Fatalf("expected timeout StreamError, got %T: %v", err, err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected timeout to wrap context.DeadlineExceeded, got %v", err)
	}
	if out.Usage != (Usage{10, 3}) || out.Text != "" {
		t.Fatalf("unexpected result on idle timeout: %+v", out)
	}
	if err.Error() != "AI 响应超时，请重试或更换更快的模型" {
		t.Fatalf("unexpected UI error: %q", err.Error())
	}
	msg := se.LogMessage()
	for _, want := range []string{"stream idle timeout", "context deadline exceeded", "HTTP 200", "已出字=4B", "思考=5B"} {
		if !strings.Contains(msg, want) {
			t.Errorf("log message %q missing %q", msg, want)
		}
	}
}

func TestHeaderTimeoutReturnsTimeoutStreamError(t *testing.T) {
	oldIdle, oldTotal := streamIdleTimeout, streamTotalTimeout
	streamIdleTimeout, streamTotalTimeout = 60*time.Millisecond, 2*time.Second
	defer func() { streamIdleTimeout, streamTotalTimeout = oldIdle, oldTotal }()

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)

	client := Client{Config: Config{server.URL, "model"}}
	_, err := client.Generate(context.Background(), Request{Kind: "blurb", Description: "text"}, nil)
	var se *StreamError
	if !errors.As(err, &se) || se.Kind != "timeout" || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected timeout StreamError, got %T: %v", err, err)
	}
	if !strings.Contains(se.LogMessage(), "未收到响应头") {
		t.Fatalf("expected header-timeout marker in log message, got %q", se.LogMessage())
	}
}

func TestTotalTimeoutStopsEndlessStream(t *testing.T) {
	oldIdle, oldTotal := streamIdleTimeout, streamTotalTimeout
	streamIdleTimeout, streamTotalTimeout = 500*time.Millisecond, 80*time.Millisecond
	defer func() { streamIdleTimeout, streamTotalTimeout = oldIdle, oldTotal }()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		for r.Context().Err() == nil {
			fmt.Fprint(w, ": keep-alive\n\n")
			flusher.Flush()
			time.Sleep(15 * time.Millisecond)
		}
	}))
	defer server.Close()

	client := Client{Config: Config{server.URL, "model"}}
	_, err := client.Generate(context.Background(), Request{Kind: "blurb", Description: "text"}, nil)
	var se *StreamError
	if !errors.As(err, &se) || se.Kind != "timeout" || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected total timeout StreamError, got %T: %v", err, err)
	}
	if !strings.Contains(se.LogMessage(), "stream total timeout") {
		t.Fatalf("expected total-timeout marker in log message, got %q", se.LogMessage())
	}
}
