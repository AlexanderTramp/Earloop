package translate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"earloop/internal/assistant"
)

type itemUpper struct {
	refuse int
	calls  []struct {
		items []Item
		terms []string
	}
}

func (u *itemUpper) Translate(_ context.Context, lines []string) ([]string, error) {
	return nil, errors.New("context translator should be used")
}

func (u *itemUpper) TranslateItems(_ context.Context, items []Item, terms []string) ([]string, error) {
	u.calls = append(u.calls, struct {
		items []Item
		terms []string
	}{append([]Item(nil), items...), append([]string(nil), terms...)})
	if u.refuse > 0 && len(items) > u.refuse {
		return nil, errCount
	}
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = strings.ToUpper(item.Text)
	}
	return out, nil
}

func TestRunItemsSplitsRetriesAndKeepsEachContextAndTerms(t *testing.T) {
	u := &itemUpper{refuse: 2}
	items := []Item{
		{Text: "a", Before: []string{"x"}},
		{Text: "b", After: []string{"y"}},
		{Text: "c"},
		{Text: "d"},
	}
	got := make([]string, len(items))
	stats, err := RunItems(context.Background(), u, items, []string{"Earloop"}, 4, func(start int, out []string) {
		copy(got[start:], out)
	})
	if err != nil || strings.Join(got, "") != "ABCD" {
		t.Fatalf("got %v, %v", got, err)
	}
	if stats.Calls != 3 || stats.Retries != 2 || len(u.calls) != 3 {
		t.Fatalf("stats = %+v, calls = %d", stats, len(u.calls))
	}
	if u.calls[1].items[0].Before[0] != "x" || u.calls[1].items[1].After[0] != "y" {
		t.Fatalf("split lost per-line context: %+v", u.calls)
	}
	for _, call := range u.calls {
		if len(call.terms) != 1 || call.terms[0] != "Earloop" {
			t.Fatalf("split lost terms: %+v", call.terms)
		}
	}
}

type badReply struct {
	out []string
	err error
}

func (b badReply) Translate(context.Context, []string) ([]string, error) {
	return b.out, b.err
}

func TestRunItemsRejectsEmptyTranslationWithoutCallingDone(t *testing.T) {
	done := false
	_, err := RunItems(context.Background(), badReply{out: []string{"好", " "}}, []Item{{Text: "a"}, {Text: "b"}}, nil, 2, func(int, []string) {
		done = true
	})
	if !errors.Is(err, errEmpty) || done {
		t.Fatalf("err = %v, done = %v", err, done)
	}
	if _, err := RunItems(context.Background(), badReply{out: []string{"一句", "多余"}}, []Item{{Text: "a"}}, nil, 1, func(int, []string) {
		done = true
	}); !errors.Is(err, errCount) || done {
		t.Fatalf("wrong count: err = %v, done = %v", err, done)
	}
}

func TestLLMRejectsEmptyAndMalformedRepliesWhileKeepingUsage(t *testing.T) {
	for name, reply := range map[string]string{
		"empty":     `[""]`,
		"blank":     `["  "]`,
		"nonstring": `["ok", 3]`,
		"malformed": `not json`,
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, sse(reply))
			}))
			defer srv.Close()
			var used assistant.Usage
			llm := LLM{
				Client:  assistant.Client{Config: assistant.Config{BaseURL: srv.URL, Model: "m"}},
				OnUsage: func(u assistant.Usage) { used = u },
			}
			_, err := llm.Translate(context.Background(), []string{"a", "b"})
			if err == nil {
				t.Fatal("bad reply was accepted")
			}
			if used != (assistant.Usage{Prompt: 7, Completion: 3}) {
				t.Fatalf("usage of rejected reply was lost: %+v", used)
			}
		})
	}
}

func TestLLMSendsContextSeparatelyFromTargetLines(t *testing.T) {
	var system, user string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role, Content string
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if len(body.Messages) == 2 {
			system, user = body.Messages[0].Content, body.Messages[1].Content
		}
		fmt.Fprint(w, sse(`["我不买这件。"]`))
	}))
	defer srv.Close()
	llm := LLM{Client: assistant.Client{Config: assistant.Config{BaseURL: srv.URL, Model: "m"}}, Context: true}
	got, err := llm.TranslateItems(context.Background(),
		[]Item{{Text: "I'm not buying it.", Before: []string{"Would you like this coat?"}, After: []string{"It is expensive."}}},
		[]string{"OpenAI"})
	if err != nil || len(got) != 1 || got[0] != "我不买这件。" {
		t.Fatalf("got %v, %v", got, err)
	}
	if !strings.Contains(system, "items") || !strings.Contains(system, "terms") {
		t.Fatalf("context system prompt was not used: %q", system)
	}
	var payload struct {
		Items []struct {
			Target string `json:"target"`
			Prev   string `json:"prev,omitempty"`
			Next   string `json:"next,omitempty"`
		} `json:"items"`
		Terms []string `json:"terms"`
	}
	if err := json.Unmarshal([]byte(user), &payload); err != nil {
		t.Fatalf("payload: %v: %q", err, user)
	}
	if len(payload.Items) != 1 || payload.Items[0].Target != "I'm not buying it." ||
		payload.Items[0].Prev != "Would you like this coat?" ||
		payload.Items[0].Next != "It is expensive." || len(payload.Terms) != 1 || payload.Terms[0] != "OpenAI" {
		t.Fatalf("unexpected payload: %s", user)
	}
}

type cancellingReply struct {
	cancel context.CancelFunc
	calls  int
}

func (c *cancellingReply) Translate(context.Context, []string) ([]string, error) {
	c.calls++
	c.cancel()
	return []string{"好"}, nil
}

func TestRunItemsDoesNotCallDoneAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	reply := &cancellingReply{cancel: cancel}
	done := false
	stats, err := RunItems(ctx, reply, []Item{{Text: "a"}}, nil, 1, func(int, []string) {
		done = true
	})
	if !errors.Is(err, context.Canceled) || done {
		t.Fatalf("err = %v, done = %v", err, done)
	}
	if stats.Calls != 1 || stats.Retries != 0 || reply.calls != 1 {
		t.Fatalf("stats = %+v, calls = %d", stats, reply.calls)
	}
}

func TestParseLinesAcceptsOnlyWholeJSONStringArraysOrJSONFences(t *testing.T) {
	good := map[string][]string{
		`["你好","再见"]`:                   {"你好", "再见"},
		"```json\n[\"你好\",\"再见\"]\n```": {"你好", "再见"},
		"  ```json\r\n[\"好\"]\r\n```  ": {"好"},
	}
	for in, want := range good {
		got, err := parseLines(in)
		if err != nil || strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("parseLines(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{
		`null`,
		`["好", null]`,
		`{"items":["好"]}`,
		`[{"target":"好"}]`,
		`说明：["好"]`,
		`["好"] 说明`,
		`[""]`,
		`["  "]`,
		`["好", 3]`,
		`[["好"]]`,
		`["[\"好\"]"]`,
		`not json`,
		"```json\n[\"好\"]\n",
		"说明\n```json\n[\"好\"]\n```",
		"```json\n[\"好\"]\n```\n说明",
		"```text\n[\"好\"]\n```",
		"```json\n[\"好\"]\n```\n```json\n[\"好\"]\n```",
	}
	for _, in := range bad {
		if got, err := parseLines(in); err == nil {
			t.Fatalf("parseLines(%q) accepted %q", in, got)
		} else if strings.Contains(err.Error(), in) || strings.Contains(err.Error(), "说明") {
			t.Fatalf("error repeats model text: %v", err)
		}
	}
}
