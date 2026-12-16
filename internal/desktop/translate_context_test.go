package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/providers"
	"earloop/internal/study"
	"earloop/internal/translate"
)

// translationInputFor builds the translation input for one line of an
// episode. Production workers snapshot the episode first and call
// translationInputForSnapshot; this wrapper keeps the tests terse.
func translationInputFor(ep study.Episode, line translationLine, model string, contextEnabled bool, terms []string) translationInput {
	return translationInputForSnapshot(snapshotEpisode(ep), line, model, contextEnabled, terms)
}

// translationNeighbors returns the immediate previous and next English lines
// of an episode, never jumping across a recognition gap.
func translationNeighbors(ep study.Episode, index int) (before, after []string) {
	return snapshotEpisode(ep).neighbors(index)
}

type translationCall struct {
	items []translate.Item
	terms []string
}

type recordingTranslator struct {
	calls  []translationCall
	reply  func(items []translate.Item) []string
	during func()
	err    error
}

func (r *recordingTranslator) Translate(ctx context.Context, lines []string) ([]string, error) {
	items := make([]translate.Item, len(lines))
	for i, line := range lines {
		items[i] = translate.Item{Text: line}
	}
	return r.TranslateItems(ctx, items, nil)
}

func (r *recordingTranslator) TranslateItems(_ context.Context, items []translate.Item, terms []string) ([]string, error) {
	r.calls = append(r.calls, translationCall{append([]translate.Item(nil), items...), append([]string(nil), terms...)})
	if r.during != nil {
		r.during()
	}
	if r.err != nil {
		return nil, r.err
	}
	out := make([]string, len(items))
	if r.reply != nil {
		copy(out, r.reply(items))
		return out, nil
	}
	for i, item := range items {
		out[i] = "中:" + item.Text
	}
	return out, nil
}

func contextTranslationApp(t *testing.T, texts []string) (*app, *recordingTranslator) {
	t.Helper()
	a := translationApp(t, len(texts), &echoTranslator{})
	rec := &recordingTranslator{}
	a.fakeTranslator = rec
	for i, text := range texts {
		a.items[0].Episode.Segments[i].Text = text
	}
	a.current, a.page = 0, pageStudy
	return a, rec
}

func TestTranslationContextIsOffByDefault(t *testing.T) {
	t.Setenv(translateContextEnv, "")
	a, rec := contextTranslationApp(t, []string{"I'm not buying it.", "Sarah works at OpenAI.", "I'm not buying it."})
	a.translateFull("ep")
	if len(rec.calls) != 1 {
		t.Fatalf("calls = %d", len(rec.calls))
	}
	if len(rec.calls[0].terms) != 0 {
		t.Fatalf("terms sent while context is off: %v", rec.calls[0].terms)
	}
	for _, item := range rec.calls[0].items {
		if len(item.Before)+len(item.After) != 0 {
			t.Fatalf("neighbors sent while context is off: %+v", item)
		}
	}
	if len(rec.calls[0].items) != 2 {
		t.Fatalf("identical inputs should still deduplicate within the batch: %d", len(rec.calls[0].items))
	}
}

func TestContextSendsImmediateNeighborsTermsAndSeparatesRepeatedText(t *testing.T) {
	t.Setenv(translateContextEnv, "1")
	a, rec := contextTranslationApp(t, []string{"I'm not buying it.", "Sarah works at BBC in New York.", "I'm not buying it."})
	a.translateFull("ep")
	if len(rec.calls) != 1 || len(rec.calls[0].items) != 3 {
		t.Fatalf("repeated text with different context must not be merged: %+v", rec.calls)
	}
	items := rec.calls[0].items
	if items[0].Text != "I'm not buying it." || len(items[0].Before) != 0 || len(items[0].After) != 1 || items[0].After[0] != "Sarah works at BBC in New York." {
		t.Fatalf("first line context = %+v", items[0])
	}
	if len(items[1].Before) != 1 || len(items[1].After) != 1 {
		t.Fatalf("middle line context = %+v", items[1])
	}
	if len(items[2].Before) != 1 || len(items[2].After) != 0 {
		t.Fatalf("last line context = %+v", items[2])
	}
	joined := strings.Join(rec.calls[0].terms, "|")
	if !strings.Contains(joined, "BBC=英国广播公司") {
		t.Fatalf("episode terms %v lack the explicit pair", rec.calls[0].terms)
	}
	for _, seg := range a.items[0].Episode.Segments {
		if seg.Translation == "" {
			t.Fatalf("translation missing: %+v", seg)
		}
	}
}

func TestContextNeverCrossesAMissingTranscriptGap(t *testing.T) {
	t.Setenv(translateContextEnv, "1")
	ep := study.Episode{ID: "ep", TranscriptVersion: "v1", Segments: []study.Segment{
		{ID: "s0", Start: 0, End: 1, Text: "Before the gap."},
		{ID: "s1", Start: 100, End: 101, Text: "After the gap."},
		{ID: "s2", Start: 102, End: 103, Text: "Next line."},
	}}
	ep.Pending = &study.Pending{Done: 150, Total: 200, Language: "en", Skipped: []study.Span{{From: 1, To: 99}}}
	if before, after := translationNeighbors(ep, 1); len(before) != 0 || len(after) != 1 || after[0] != "Next line." {
		t.Fatalf("neighbors across a gap: before=%v after=%v", before, after)
	}
	a, rec := contextTranslationApp(t, []string{"Before the gap.", "After the gap.", "Next line."})
	a.items[0].Episode = study.Episode{ID: "ep", TranscriptVersion: "v1", Pending: ep.Pending, Segments: ep.Segments}
	a.translateSentence("s1")
	if len(rec.calls) != 1 || len(rec.calls[0].items[0].Before) != 0 || len(rec.calls[0].items[0].After) != 1 {
		t.Fatalf("request crossed the gap: %+v", rec.calls)
	}
}

func TestSingleSentenceUsesTheSameScopeAsFullAndOnlyWritesItself(t *testing.T) {
	t.Setenv(translateContextEnv, "1")
	a, rec := contextTranslationApp(t, []string{"First line.", "Second line.", "Third line."})
	a.translateFull("ep")
	if len(rec.calls) != 1 {
		t.Fatalf("calls = %d", len(rec.calls))
	}
	fullTranslations := make([]string, 3)
	for i, seg := range a.items[0].Episode.Segments {
		fullTranslations[i] = seg.Translation
	}
	for i := range a.items[0].Episode.Segments {
		a.items[0].Episode.Segments[i].Translation = ""
	}
	rec.calls = nil
	a.translateSentence("s1")
	if len(rec.calls) != 0 {
		t.Fatalf("same single-line scope must hit the full-text cache: %+v", rec.calls)
	}
	if got := a.items[0].Episode.Segments[1].Translation; got != fullTranslations[1] {
		t.Fatalf("single translation differs from full: %q vs %q", got, fullTranslations[1])
	}
	if a.items[0].Episode.Segments[0].Translation != "" || a.items[0].Episode.Segments[2].Translation != "" {
		t.Fatal("translating one sentence changed its neighbors")
	}

	b, recB := contextTranslationApp(t, []string{"First line.", "Second line.", "Third line."})
	b.translateSentence("s0")
	if len(recB.calls) != 1 || len(recB.calls[0].items[0].After) != 1 {
		t.Fatalf("single request lacks context: %+v", recB.calls)
	}
	if b.items[0].Episode.Segments[1].Translation != "" || b.items[0].Episode.Segments[2].Translation != "" {
		t.Fatal("a single request wrote a neighbor")
	}
}

func TestCacheAndDedupUseTheSameInputScope(t *testing.T) {
	t.Setenv(translateContextEnv, "1")
	a, rec := contextTranslationApp(t, []string{"Same line."})
	second := study.Episode{ID: "ep2", TranscriptVersion: "v1", Segments: []study.Segment{{ID: "s0", Start: 0, End: 1, Text: "Same line."}}}
	a.items = append(a.items, library.Item{Episode: second, Session: study.Session{Mode: study.Watch, SegmentID: "s0", Rate: 1}})
	a.current = 0
	a.translateSentence("s0")
	a.current = 1
	a.translateSentence("s0")
	if len(rec.calls) != 2 {
		t.Fatalf("the same text in another episode was answered from cache: %d calls", len(rec.calls))
	}
	ep := a.items[1].Episode
	line := translationLine{index: 0, id: "s0", text: "Alice came."}
	base := translationInputFor(ep, line, "p/m", true, []string{"Alice=爱丽丝"})
	same := translationInputFor(ep, line, "p/m", true, []string{"Alice=爱丽丝"})
	if base.key != same.key {
		t.Fatal("equal inputs have different keys")
	}
	if len(base.terms) != 1 || base.terms[0] != "Alice=爱丽丝" {
		t.Fatalf("the matching term pair was not kept: %v", base.terms)
	}
	irrelevant := translationInputFor(ep, line, "p/m", true, []string{"Alice=爱丽丝", "Bob=鲍勃"})
	if irrelevant.key != base.key {
		t.Fatal("an irrelevant term changed the cache/dedup key")
	}
	for name, other := range map[string]translationInput{
		"version": translationInputFor(study.Episode{ID: "ep2", TranscriptVersion: "v2", Segments: ep.Segments}, line, "p/m", true, []string{"Alice=爱丽丝"}),
		"model":   translationInputFor(ep, line, "other/m", true, []string{"Alice=爱丽丝"}),
		"terms":   translationInputFor(ep, line, "p/m", true, []string{"Alice=艾丽丝"}),
		"context": translationInputFor(ep, line, "p/m", false, nil),
	} {
		if other.key == base.key {
			t.Fatalf("%s did not change the cache scope", name)
		}
	}
}

func TestEpisodeTermsAreSharedAcrossBatches(t *testing.T) {
	t.Setenv(translateContextEnv, "1")
	texts := make([]string, 25)
	for i := range texts {
		texts[i] = fmt.Sprintf("BBC says line %d.", i)
	}
	a, rec := contextTranslationApp(t, texts)
	a.translateFull("ep")
	if len(rec.calls) != 2 {
		t.Fatalf("calls = %d", len(rec.calls))
	}
	for i, call := range rec.calls {
		if !strings.Contains(strings.Join(call.terms, " "), "BBC=英国广播公司") {
			t.Fatalf("batch %d lost the episode term: %v", i, call.terms)
		}
	}
}

func TestEmptyReplyPreservesOldTranslations(t *testing.T) {
	a, rec := contextTranslationApp(t, []string{"First line.", "Second line."})
	a.items[0].Episode.Segments[0].Translation = "旧译文"
	rec.reply = func(items []translate.Item) []string {
		out := make([]string, len(items))
		return out
	}
	a.retranslate("ep")
	if got := a.items[0].Episode.Segments[0].Translation; got != "旧译文" {
		t.Fatalf("empty reply replaced the old translation: %q", got)
	}
	if a.items[0].Episode.Segments[1].Translation != "" {
		t.Fatal("empty reply was stored")
	}
	if len(a.tr.cache) != 0 {
		t.Fatalf("empty reply entered the cache: %v", a.tr.cache)
	}
}

func TestLateSingleResultForOldVersionOrDeletedMaterialIsDropped(t *testing.T) {
	a, rec := contextTranslationApp(t, []string{"First line."})
	rec.during = func() { a.items[0].Episode.TranscriptVersion = "v2" }
	a.translateSentence("s0")
	if a.items[0].Episode.Segments[0].Translation != "" || len(a.tr.cache) != 0 || len(a.tr.sentences) != 0 {
		t.Fatalf("old version result was written: %+v", a.items[0].Episode.Segments[0])
	}

	b, recB := contextTranslationApp(t, []string{"First line."})
	recB.during = func() { b.items = nil }
	b.translateSentence("s0")
	if len(b.tr.cache) != 0 || len(b.tr.sentences) != 0 {
		t.Fatalf("deleted material result was kept: %v %v", b.tr.cache, b.tr.sentences)
	}
}

func TestLateFullResultForOldVersionIsDropped(t *testing.T) {
	a, rec := contextTranslationApp(t, []string{"First line.", "Second line."})
	rec.during = func() { a.items[0].Episode.TranscriptVersion = "v2" }
	a.translateFull("ep")
	if a.items[0].Episode.TranscriptVersion != "v2" {
		t.Fatal("test setup did not change the version")
	}
	for _, seg := range a.items[0].Episode.Segments {
		if seg.Translation != "" {
			t.Fatalf("old version result was written: %+v", seg)
		}
	}
	if len(a.tr.cache) != 0 {
		t.Fatalf("old version result entered the cache: %v", a.tr.cache)
	}
}

func TestLateResultWhileAnswerHiddenNeverShows(t *testing.T) {
	a, rec := contextTranslationApp(t, []string{"Line 0.", "Line 1."})
	a.items[0].Session = study.Session{Mode: study.Watch, Rate: 1, SegmentID: "s0"}
	rec.during = func() { a.listening.Blind = blindHints }
	a.translateSentence("s0")
	if a.items[0].Episode.Segments[0].Translation == "" {
		t.Fatal("setup expected the late result to be stored")
	}
	tt := newTester(a, 1340, 900)
	if tt.HasText("中:Line 0.") || tt.HasText("Line 0.") || tt.HasText("翻译本句") {
		t.Fatalf("hidden answer showed the late translation: %v", tt.Texts())
	}
}

func translationModelApp(t *testing.T, srv *httptest.Server) (*app, *recordingTranslator) {
	t.Helper()
	t.Setenv("EARLOOP_AI_KEY", "test-secret")
	a, _ := contextTranslationApp(t, []string{"Line 0.", "Line 1."})
	a.fakeTranslator = nil
	a.prov.settings = providers.Settings{
		Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: srv.URL + "/v1", Models: []string{"m"}}},
		Default:   "p/m",
	}
	return a, nil
}

func TestTranslationRecordsTimingRetriesAndUsageWithoutText(t *testing.T) {
	t.Setenv(translateContextEnv, "1")
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		var body struct {
			Messages []struct {
				Role, Content string
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if len(body.Messages) != 2 || !strings.Contains(body.Messages[0].Content, "items") {
			t.Errorf("context prompt not sent: %+v", body.Messages)
		}
		var input struct {
			Items []struct {
				Target string `json:"target"`
				Prev   string `json:"prev"`
				Next   string `json:"next"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(body.Messages[1].Content), &input); err != nil || len(input.Items) == 0 || input.Items[0].Target == "" {
			t.Errorf("target lines not sent separately: %q", body.Messages[1].Content)
		}
		time.Sleep(2 * time.Millisecond)
		var reply string
		if n == 1 {
			reply = `["少了一句"]` // count mismatch forces a split into two requests
		} else {
			reply = `["译文"]`
		}
		content, _ := json.Marshal(reply)
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%s},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":7,\"completion_tokens\":3}}\n\ndata: [DONE]\n\n", content)
	}))
	defer srv.Close()
	a, _ := translationModelApp(t, srv)
	a.translateFull("ep")
	if calls.Load() != 3 {
		t.Fatalf("expected one rejected batch and two split retries, got %d calls", calls.Load())
	}
	for _, seg := range a.items[0].Episode.Segments {
		if seg.Translation != "译文" {
			t.Fatalf("split retry did not fill translations: %+v", seg)
		}
	}
	entries := performanceEntries(t, a.dataDir)
	var found bool
	for _, entry := range entries {
		if entry.Event != "translation" {
			continue
		}
		found = true
		if entry.Retries != 2 || entry.PromptTokens != 21 || entry.CompletionTokens != 9 || entry.ElapsedMS <= 0 || !entry.Context || entry.Sentences != 2 {
			t.Fatalf("translation metrics = %+v", entry)
		}
	}
	if !found {
		t.Fatalf("no translation entry in performance log: %+v", entries)
	}
	raw, _ := json.Marshal(entries)
	if strings.Contains(string(raw), "Line 0.") || strings.Contains(string(raw), "译文") || strings.Contains(string(raw), "test-secret") {
		t.Fatalf("performance log contains request text or credential: %s", raw)
	}
	rows, err := a.store.Usage("0000-00-00")
	if err != nil || len(rows) != 1 || rows[0].Calls != 3 || rows[0].PromptTokens != 21 || rows[0].Completion != 9 {
		t.Fatalf("usage rows = %+v, %v", rows, err)
	}
}
