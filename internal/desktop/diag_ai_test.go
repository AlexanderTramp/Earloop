package desktop

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"earloop/internal/assistant"
)

func TestDiagAIEvidenceRegisteredAndPhenomenonMatches(t *testing.T) {
	for code, ev := range diagAIEvidence {
		if !diagCodes[code] || !diagStages[ev.Stage] {
			t.Fatalf("%s/%s is not registered in diagCodes/diagStages", code, ev.Stage)
		}
		got, ok := diagEvidenceFor(code)
		if !ok || got != ev {
			t.Fatalf("diagEvidenceFor(%q) = %+v, %v", code, got, ok)
		}
	}
	for src := range diagAISources {
		if !diagSources[src] {
			t.Fatalf("AI source %q is missing from diagSources", src)
		}
	}
	var aiPhen diagPhenomenon
	found := false
	for _, p := range diagPhenomena {
		if p.key == "ai" {
			aiPhen = p
			found = true
			break
		}
	}
	if !found {
		t.Fatal("missing ai phenomenon in diagPhenomena")
	}
	if !diagPhenomenonMatches(aiPhen, diagOp{Kind: "other", Source: diagAISourceSummary}) {
		t.Fatal("ai phenomenon did not match AI summary")
	}
	if !diagPhenomenonMatches(aiPhen, diagOp{Kind: "sub", Source: diagAISourceTranslate}) {
		t.Fatal("ai phenomenon did not match single-sentence translate")
	}
	if diagPhenomenonMatches(aiPhen, diagOp{Kind: "other", Source: diagHookSourceNarration}) {
		t.Fatal("ai phenomenon matched unrelated narration op")
	}
}

func TestDiagAIErrorCodeMapsStreamErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"json", &assistant.StreamError{Kind: "json", Status: 200}, diagAICodeStreamJSON},
		{"eof", &assistant.StreamError{Kind: "eof", Status: 200}, diagAICodeStreamEOF},
		{"limit", &assistant.StreamError{Kind: "limit", Status: 200}, diagAICodeStreamLimit},
		{"auth", &assistant.StreamError{Kind: "http", Status: 401}, diagAICodeAuth},
		{"rate", &assistant.StreamError{Kind: "http", Status: 429}, diagAICodeRate},
		{"http", &assistant.StreamError{Kind: "http", Status: 502}, diagAICodeHTTP},
		{"length", &assistant.StreamError{Kind: "length", Status: 200}, diagAICodeLength},
		{"empty", &assistant.StreamError{Kind: "empty", Status: 200}, diagAICodeEmpty},
		{"stream_timeout", &assistant.StreamError{Kind: "timeout", Status: 200, Err: context.DeadlineExceeded}, diagAICodeTimeout},
		{"timeout", context.DeadlineExceeded, diagAICodeTimeout},
		{"parse", errors.New("精听笔记格式无法识别"), diagAICodeParse},
		{"canceled", context.Canceled, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _ := diagAIErrorCode(tc.err)
			if code != tc.want {
				t.Fatalf("diagAIErrorCode(%v) = %q, want %q", tc.err, code, tc.want)
			}
		})
	}
}

func TestOverviewFirstFailureLogsErrorAndRecordsDiag(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"broken\n"))
	}))
	defer srv.Close()

	a, _, _ := overviewTestApp(t)
	a.dataDir = t.TempDir()
	a.diag = diagnosticState{dataDir: a.dataDir}
	p, ok := a.prov.settings.Find("p")
	if !ok {
		t.Fatal("missing test provider")
	}
	p.BaseURL = srv.URL
	a.prov.settings.Upsert(p)

	tt := newTester(a, 1340, 900)
	tt.Frame()
	if err := tt.Click("本期总结"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()

	if a.overview.err != "AI 返回内容格式异常，请重试" {
		t.Fatalf("overview UI error should stay concise, got %q", a.overview.err)
	}
	data, err := os.ReadFile(errorLogPath(a.dataDir))
	if err != nil {
		t.Fatalf("first overview failure did not write errors.jsonl: %v", err)
	}
	logText := string(data)
	for _, want := range []string{"本期总结生成失败", "unexpected end of JSON input", "HTTP 200", "ct=text/event-stream", "首尾={/x"} {
		if !strings.Contains(logText, want) {
			t.Errorf("errors.jsonl missing %q: %s", want, logText)
		}
	}
	if strings.Contains(logText, "broken") {
		t.Fatalf("errors.jsonl leaked raw stream payload: %s", logText)
	}
	if a.err != "" {
		t.Fatalf("first overview failure should not pop global error toast, got %q", a.err)
	}

	var op diagOp
	var found bool
	for _, item := range a.diagHistory() {
		if item.Source == diagAISourceSummary {
			op, found = item, true
			break
		}
	}
	if !found {
		t.Fatalf("diagnostics missing AI summary op: %+v", a.diagHistory())
	}
	if op.Status != "failed" || op.Code != diagAICodeStreamJSON || op.Dependency != diagHookDepAI || op.Stage != diagAIStageStreamBreak {
		t.Fatalf("unexpected diag op: %+v", op)
	}
}
