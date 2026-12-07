package translate

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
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

func TestBundledTranslatorKeepsPlainTextAligned(t *testing.T) {
	input := []string{"The deal fell through.", "Shares dropped 5%."}
	want := []string{"交易告吹了。", "股价下跌了 5%。"}
	request := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role, Content string
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		i := request
		request++
		if i >= len(input) || len(body.Messages) != 1 || body.Messages[0].Role != "user" ||
			!strings.HasSuffix(body.Messages[0].Content, "\n\n"+input[i]) {
			t.Errorf("unexpected translation request: %+v", body)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, sse(" "+want[i]+"\n"))
	}))
	defer server.Close()

	translator := bundledTranslator{client: assistant.Client{
		Config: assistant.Config{BaseURL: server.URL, Model: "local"},
	}}
	got, err := translator.Translate(context.Background(), input)
	if err != nil || strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, %v, want %q", got, err, want)
	}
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

func TestOfflineEngineNeedsTheShippedRuntimeAndTheDownloadedModel(t *testing.T) {
	resources, models := t.TempDir(), t.TempDir()
	server := filepath.Join(resources, "offline-translation", "runtime", "llama-server")
	if runtime.GOOS == "windows" {
		server += ".exe"
	}
	model := filepath.Join(models, "model.gguf")
	if HasRuntime(resources) {
		t.Fatal("a build without the runtime has none")
	}
	if err := os.MkdirAll(filepath.Dir(server), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(server, []byte("engine"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !HasRuntime(resources) {
		t.Fatal("the shipped runtime is not found")
	}
	if _, ok := FindBundled(resources, model); ok {
		t.Fatal("the engine is offered before the model is downloaded")
	}
	if err := os.WriteFile(model, []byte("GGUF"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := FindBundled(resources, model); !ok {
		t.Fatal("runtime and model are both there")
	}
	if _, ok := FindBundled(t.TempDir(), model); ok {
		t.Fatal("a model alone is not an engine")
	}
}
