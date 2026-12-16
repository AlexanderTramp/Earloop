package assistant

import (
	"encoding/json"
	"strings"
	"testing"
)

type contextItem struct {
	Target string `json:"target"`
	Prev   string `json:"prev,omitempty"`
	Next   string `json:"next,omitempty"`
}

func TestContextTranslationEncodesTargetAndOptionalNeighbors(t *testing.T) {
	r := Request{
		Kind:  "translate_batch",
		Lines: []string{"I'm not buying it.", "The bank may cut rates by 25 basis points, analysts say."},
		Context: []LineContext{
			{Before: []string{"She made up an excuse."}, After: []string{"So we left."}},
			{Before: []string{"So we left."}},
		},
		Terms: []string{"OpenAI", "Alice"},
	}
	system, user, err := prompt(r)
	if err != nil {
		t.Fatal(err)
	}
	if system != subtitleContextPrompt {
		t.Fatalf("unexpected contextual system prompt: %q", system)
	}
	for _, want := range []string{"target", "prev", "next", "只译 target", "只读", "扁平 JSON 字符串数组", "字面义和习语", "讲解对象是英文词组"} {
		if !strings.Contains(system, want) {
			t.Fatalf("system prompt missing %q: %q", want, system)
		}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(user), &raw); err != nil {
		t.Fatalf("context payload is not a JSON object: %v: %s", err, user)
	}
	if _, ok := raw["lines"]; ok {
		t.Fatalf("payload still has a separate lines array: %s", user)
	}
	if _, ok := raw["context"]; ok {
		t.Fatalf("payload still has a separate context array: %s", user)
	}
	var payload struct {
		Items []contextItem `json:"items"`
		Terms []string      `json:"terms"`
	}
	if err := json.Unmarshal([]byte(user), &payload); err != nil {
		t.Fatal(err)
	}
	wantItems := []contextItem{
		{Target: "I'm not buying it.", Prev: "She made up an excuse.", Next: "So we left."},
		{Target: "The bank may cut rates by 25 basis points, analysts say.", Prev: "So we left."},
	}
	if len(payload.Items) != len(wantItems) {
		t.Fatalf("items = %#v", payload.Items)
	}
	for i := range wantItems {
		if payload.Items[i] != wantItems[i] {
			t.Fatalf("item %d = %#v, want %#v", i, payload.Items[i], wantItems[i])
		}
	}
	if strings.Join(payload.Terms, ",") != "OpenAI,Alice" {
		t.Fatalf("terms = %#v", payload.Terms)
	}
	var rawItems []map[string]json.RawMessage
	if err := json.Unmarshal(raw["items"], &rawItems); err != nil {
		t.Fatal(err)
	}
	if _, ok := rawItems[1]["next"]; ok {
		t.Fatalf("empty next was not omitted: %s", raw["items"])
	}
	if strings.Index(string(raw["items"]), `"target"`) > strings.Index(string(raw["items"]), `"prev"`) {
		t.Fatalf("target is not encoded first: %s", raw["items"])
	}
}

func TestContextTranslationWithOnlyTermsUsesItemsObjects(t *testing.T) {
	system, user, err := prompt(Request{
		Kind:  "translate_batch",
		Lines: []string{"Hello."},
		Terms: []string{"Earloop"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if system != subtitleContextPrompt {
		t.Fatalf("system = %q", system)
	}
	var payload struct {
		Items []contextItem `json:"items"`
		Terms []string      `json:"terms"`
	}
	if err := json.Unmarshal([]byte(user), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 1 || payload.Items[0] != (contextItem{Target: "Hello."}) {
		t.Fatalf("items = %#v", payload.Items)
	}
}

func TestContextTranslationKeepsPlainArrayWithoutContextOrTerms(t *testing.T) {
	system, user, err := prompt(Request{Kind: "translate_batch", Lines: []string{"Hello.", "Bye."}})
	if err != nil {
		t.Fatal(err)
	}
	if system != subtitleTranslationPrompt || user != `["Hello.","Bye."]` {
		t.Fatalf("default translation protocol changed: %q %q", system, user)
	}
}

func TestContextTranslationRejectsMismatchedContextLength(t *testing.T) {
	_, _, err := prompt(Request{
		Kind:    "translate_batch",
		Lines:   []string{"Hello.", "Bye."},
		Context: []LineContext{{}},
	})
	if err == nil {
		t.Fatal("mismatched context length was accepted")
	}
}
