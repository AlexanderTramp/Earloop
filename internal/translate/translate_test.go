package translate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"earloop/internal/assistant"
)

type upper struct {
	// refuse makes batches longer than this fail the way a model that lost
	// count of the lines does.
	refuse int
	calls  [][]string
}

func (u *upper) Translate(_ context.Context, lines []string) ([]string, error) {
	u.calls = append(u.calls, append([]string(nil), lines...))
	if u.refuse > 0 && len(lines) > u.refuse {
		return nil, errCount
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.ToUpper(l)
	}
	return out, nil
}

func collect(t *testing.T, tr Translator, lines []string, size int) []string {
	t.Helper()
	got := make([]string, len(lines))
	err := Run(context.Background(), tr, lines, size, func(start int, out []string) { copy(got[start:], out) })
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestRunTranslatesInBatchesAndKeepsOrder(t *testing.T) {
	u := &upper{}
	got := collect(t, u, []string{"a", "b", "c", "d", "e"}, 2)
	if strings.Join(got, "") != "ABCDE" || len(u.calls) != 3 {
		t.Fatalf("got %v in %d calls", got, len(u.calls))
	}
}

func TestRunSplitsABatchTheServiceMiscounted(t *testing.T) {
	u := &upper{refuse: 2}
	got := collect(t, u, []string{"a", "b", "c", "d", "e"}, 5)
	if strings.Join(got, "") != "ABCDE" {
		t.Fatalf("got %v", got)
	}
}

func TestRunStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Run(ctx, &upper{}, []string{"a"}, 1, func(int, []string) { t.Fatal("nothing should finish") })
	if err == nil {
		t.Fatal("a cancelled run reports it")
	}
}

func sse(text string) string {
	return fmt.Sprintf("data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\ndata: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":7,\"completion_tokens\":3}}\n\ndata: [DONE]\n\n", text)
}

func TestLLMReadsAJSONArrayEvenInsideACodeFence(t *testing.T) {
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 4096)
		n, _ := r.Body.Read(buf)
		sent = string(buf[:n])
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, sse("```json\n[\"你好\",\"再见\"]\n```"))
	}))
	defer srv.Close()
	var used assistant.Usage
	llm := LLM{Client: assistant.Client{Config: assistant.Config{BaseURL: srv.URL, Model: "m"}}, OnUsage: func(u assistant.Usage) { used = u }}
	got, err := llm.Translate(context.Background(), []string{"hello", "bye"})
	if err != nil || strings.Join(got, "|") != "你好|再见" {
		t.Fatalf("got %v, %v", got, err)
	}
	if used.Prompt != 7 || used.Completion != 3 || !strings.Contains(sent, `hello`) {
		t.Fatalf("usage %+v, request %s", used, sent)
	}
}

func TestLLMReportsAMiscountSoRunCanSplit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, sse(`["只有一句"]`))
	}))
	defer srv.Close()
	llm := LLM{Client: assistant.Client{Config: assistant.Config{BaseURL: srv.URL, Model: "m"}}}
	if _, err := llm.Translate(context.Background(), []string{"a", "b"}); err != errCount {
		t.Fatalf("err = %v", err)
	}
	if _, err := parseLines("not json"); err == nil {
		t.Fatal("garbage must be an error")
	}
}

func TestGoogleSendsEveryLineAndReadsBothAnswerShapes(t *testing.T) {
	var queries []string
	reply := `["你好","再见"]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries = r.URL.Query()["q"]
		fmt.Fprint(w, reply)
	}))
	defer srv.Close()
	g := Google{HTTP: srv.Client(), Endpoint: srv.URL}
	got, err := g.Translate(context.Background(), []string{"hello", "bye\nbye"})
	if err != nil || strings.Join(got, "|") != "你好|再见" || len(queries) != 2 || queries[1] != "bye\nbye" {
		t.Fatalf("got %v, %v, queries %q", got, err, queries)
	}
	reply = `[["你好","en"],["再见","en"]]`
	if got, err = g.Translate(context.Background(), []string{"hello", "bye"}); err != nil || got[1] != "再见" {
		t.Fatalf("pairs: %v, %v", got, err)
	}
	reply = `["只有一句"]`
	if _, err = g.Translate(context.Background(), []string{"a", "b"}); err != errCount {
		t.Fatalf("miscount: %v", err)
	}
}

func TestGoogleExplainsAnHTTPRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(429) }))
	defer srv.Close()
	_, err := Google{HTTP: srv.Client(), Endpoint: srv.URL}.Translate(context.Background(), []string{"a"})
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("err = %v", err)
	}
}

type googleTransport func(*http.Request) (*http.Response, error)

func (transport googleTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func TestGoogleRetriesATimeoutWithoutResendingOtherBatches(t *testing.T) {
	var attempts []string
	g := Google{HTTP: &http.Client{Transport: googleTransport(func(req *http.Request) (*http.Response, error) {
		line := req.URL.Query().Get("q")
		attempts = append(attempts, line)
		if len(attempts) == 2 {
			return nil, context.DeadlineExceeded
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(fmt.Sprintf("[%q]", strings.ToUpper(line))))}, nil
	})}}
	if got := collect(t, g, []string{"first", "second"}, 1); strings.Join(got, ",") != "FIRST,SECOND" {
		t.Fatalf("translations = %v", got)
	}
	if got := strings.Join(attempts, ","); got != "first,second,second" {
		t.Fatalf("attempts = %s", got)
	}
}

func TestGoogleStopsAfterTheSecondTimeoutAndKeepsSubtitlesOutOfErrors(t *testing.T) {
	calls := 0
	g := Google{HTTP: &http.Client{Transport: googleTransport(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, context.DeadlineExceeded
	})}}
	_, err := g.Translate(t.Context(), []string{"sensitive subtitle"})
	if calls != 2 || !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "翻译成中文") || strings.Contains(err.Error(), "sensitive") {
		t.Fatalf("attempts = %d, error = %v", calls, err)
	}
}

func TestGoogleSkipsTheRetryWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	g := Google{HTTP: &http.Client{Transport: googleTransport(func(*http.Request) (*http.Response, error) {
		calls++
		cancel()
		return nil, context.DeadlineExceeded
	})}}
	if _, err := g.Translate(ctx, []string{"hello"}); calls != 1 || !errors.Is(err, context.Canceled) {
		t.Fatalf("attempts = %d, error = %v", calls, err)
	}
}
