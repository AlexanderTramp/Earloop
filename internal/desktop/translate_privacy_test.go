package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"earloop/internal/library"
	"earloop/internal/providers"
	"earloop/internal/study"
	"earloop/internal/translate"
)

func privacyModelServer(t *testing.T, replyPrefix string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body struct {
			Messages []struct {
				Role, Content string
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		var lines []string
		if len(body.Messages) > 1 {
			_ = json.Unmarshal([]byte(body.Messages[len(body.Messages)-1].Content), &lines)
		}
		if len(lines) == 0 {
			lines = []string{"text"}
		}
		out := make([]string, len(lines))
		for i, line := range lines {
			out[i] = replyPrefix + line
		}
		reply, _ := json.Marshal(out)
		content, _ := json.Marshal(string(reply))
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%s},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":2}}\n\ndata: [DONE]\n\n", content)
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestWholeEpisodeOnlineTranslationRequiresExplicitFullIntent(t *testing.T) {
	t.Setenv(translateContextEnv, "")
	srv, calls := privacyModelServer(t, "译:")
	a, _ := translationModelApp(t, srv)
	a.prefs.AutoTranslate = true
	a.items[0].Session = study.Session{Mode: study.Watch, Rate: 1, SegmentID: "s0"}

	// Import, recognition, resegmentation and automatic translation all queue
	// through queueTranslation; none may turn into a paid whole-episode call.
	a.queueTranslation("ep")
	if calls.Load() != 0 || a.tr.running || len(a.tr.queue) != 0 || a.translationIntent("ep") != "" {
		t.Fatalf("auto queue started a paid request: calls=%d running=%v queue=%v intent=%q", calls.Load(), a.tr.running, a.tr.queue, a.translationIntent("ep"))
	}
	a.current, a.page = 0, pageStudy
	a.watchTranslationNeed()
	if calls.Load() != 0 {
		t.Fatalf("watch auto translation called the paid service: %d", calls.Load())
	}

	// Hidden answers also block the manual whole-episode entry.
	a.listening.Blind = blindHints
	a.askTranslateFull()
	a.translateFull("ep")
	if calls.Load() != 0 || a.translationIntent("ep") != "" {
		t.Fatalf("hidden answer started a whole-episode request: calls=%d intent=%q", calls.Load(), a.translationIntent("ep"))
	}
	a.listening.Blind = blindOff

	// The learner's explicit request is authorized and reaches the service.
	a.askTranslateFull()
	if calls.Load() != 1 || a.translationIntent("ep") != intentFull || untranslated(a.items[0].Episode) != 0 {
		t.Fatalf("explicit full request failed: calls=%d intent=%q left=%d", calls.Load(), a.translationIntent("ep"), untranslated(a.items[0].Episode))
	}
	raw, _ := json.Marshal(performanceEntries(t, a.dataDir))
	if strings.Contains(string(raw), srv.URL) {
		t.Fatalf("performance log leaked the endpoint URL: %s", raw)
	}
}

func TestRelevantTermsReachSingleAndBatchOnlyForTargetOccurrences(t *testing.T) {
	t.Setenv(translateContextEnv, "1")
	a := translationApp(t, 4, &echoTranslator{})
	rec := &recordingTranslator{}
	a.fakeTranslator = rec
	a.items[0].Episode.Segments = []study.Segment{
		{ID: "s0", Start: 0, End: 1, Text: "Alice", Translation: "爱丽丝"},
		{ID: "s1", Start: 1, End: 2, Text: "Bob", Translation: "鲍勃"},
		{ID: "s2", Start: 2, End: 3, Text: "Alice met Carol."},
		{ID: "s3", Start: 3, End: 4, Text: "Charlie left."},
	}
	a.current, a.page = 0, pageStudy

	a.translateSentence("s3")
	if len(rec.calls) != 1 || len(rec.calls[0].terms) != 0 {
		t.Fatalf("unrelated terms sent to single target: %+v", rec.calls)
	}
	a.translateSentence("s2")
	if len(rec.calls) != 2 {
		t.Fatalf("single target calls = %d", len(rec.calls))
	}
	if got := strings.Join(rec.calls[1].terms, "|"); got != "Alice=爱丽丝" {
		t.Fatalf("single target terms = %q, want only Alice", got)
	}

	for i := range a.items[0].Episode.Segments {
		if i >= 2 {
			a.items[0].Episode.Segments[i].Translation = ""
		}
	}
	rec.calls = nil
	a.tr.cache = nil
	a.translateFull("ep")
	if len(rec.calls) != 1 {
		t.Fatalf("full batch calls = %d", len(rec.calls))
	}
	if got := strings.Join(rec.calls[0].terms, "|"); got != "Alice=爱丽丝" {
		t.Fatalf("batch terms = %q, want only terms occurring in targets", got)
	}

	ep := a.items[0].Episode
	line := translationLine{index: 3, id: "s3", text: "Charlie left."}
	noTerms := translationInputFor(ep, line, "m", true, []string{"Alice=爱丽丝"})
	unrelated := translationInputFor(ep, line, "m", true, []string{"Alice=爱丽丝", "Bob=鲍勃"})
	relevant := translationInputFor(ep, line, "m", true, []string{"Charlie=查理"})
	if noTerms.key != unrelated.key {
		t.Fatal("unrelated terms changed the cache/dedup key")
	}
	if noTerms.key == relevant.key {
		t.Fatal("relevant terms did not change the cache/dedup key")
	}
}

func TestBackgroundTranslationUsesAnImmutableEpisodeSnapshot(t *testing.T) {
	t.Setenv(translateContextEnv, "1")
	a := translationApp(t, 25, &echoTranslator{})
	rec := &recordingTranslator{}
	a.fakeTranslator = rec
	for i := range a.items[0].Episode.Segments {
		a.items[0].Episode.Segments[i].Text = fmt.Sprintf("Line %d about BBC.", i)
	}
	a.current, a.page = -1, pageStudy
	var mutated bool
	rec.during = func() {
		if mutated {
			return
		}
		mutated = true
		ep := &a.items[0].Episode
		ep.Segments[19].Text = "MUTATED PREVIOUS"
		ep.Pending = &study.Pending{Done: 100, Total: 200, Language: "en", Skipped: []study.Span{{From: 18.5, To: 19.5}}}
	}
	a.translateFull("ep")
	if len(rec.calls) != 2 {
		t.Fatalf("calls = %d", len(rec.calls))
	}
	second := rec.calls[1].items[0]
	if len(second.Before) != 1 || second.Before[0] != "Line 19 about BBC." {
		t.Fatalf("background read a mutated neighbor: %+v", second)
	}
}

func TestPauseCancelAndInterruptionPreserveReplaceAndDropLateResults(t *testing.T) {
	for _, stop := range []struct {
		name string
		stop func(*app)
	}{
		{"pause", func(a *app) { a.pauseTranslation("ep") }},
		{"cancel", func(a *app) { a.cancelTranslation() }},
	} {
		t.Run(stop.name, func(t *testing.T) {
			a, rec := contextTranslationApp(t, []string{"One.", "Two."})
			a.items[0].Episode.Segments[0].Translation = "旧一"
			a.items[0].Episode.Segments[1].Translation = "旧二"
			var stopped bool
			rec.during = func() {
				if !stopped {
					stopped = true
					stop.stop(a)
				}
			}
			a.retranslate("ep")
			if got := a.items[0].Episode.Segments[0].Translation; got != "旧一" {
				t.Fatalf("late result overwrote old Chinese after %s: %q", stop.name, got)
			}
			if a.tr.replace["ep"] == 0 {
				t.Fatalf("replace request was lost on %s", stop.name)
			}
			a.resumeTranslation("ep")
			if got := a.items[0].Episode.Segments[0].Translation; got != "中:One." {
				t.Fatalf("resume did not finish replace after %s: %q", stop.name, got)
			}
		})
	}

}

func TestRetranslateRequestedWhileRunningIsNotLost(t *testing.T) {
	a, rec := contextTranslationApp(t, []string{"One.", "Two."})
	a.items[0].Episode.Segments[0].Translation = "旧一"
	a.items[0].Episode.Segments[1].Translation = "旧二"
	var nested bool
	var replyN int
	rec.during = func() {
		if !nested {
			nested = true
			a.retranslate("ep")
		}
	}
	rec.reply = func(items []translate.Item) []string {
		replyN++
		out := make([]string, len(items))
		for i, item := range items {
			out[i] = fmt.Sprintf("版本%d:%s", replyN, item.Text)
		}
		return out
	}
	a.retranslate("ep")
	if replyN != 2 || len(rec.calls) != 2 {
		t.Fatalf("retranslation requested while running was lost: replies=%d calls=%d", replyN, len(rec.calls))
	}
	if got := a.items[0].Episode.Segments[0].Translation; got != "版本2:One." {
		t.Fatalf("second translation did not replace the first: %q", got)
	}
	if a.tr.replace["ep"] != 0 {
		t.Fatalf("completed replace request stayed pending: %v", a.tr.replace)
	}
}

func TestStaleTranslationFailuresAreDropped(t *testing.T) {
	a, rec := contextTranslationApp(t, []string{"Line 0."})
	rec.err = errors.New("boom")
	rec.during = func() { a.items[0].Episode.TranscriptVersion = "v2" }
	a.translateSentence("s0")
	if a.err != "" || len(a.failures) != 0 || len(a.tr.sentences) != 0 {
		t.Fatalf("stale single failure kept: err=%q failures=%v sentences=%v", a.err, a.failures, a.tr.sentences)
	}

	b, recB := contextTranslationApp(t, []string{"Line 0.", "Line 1."})
	recB.err = errors.New("boom")
	recB.during = func() { b.items[0].Episode.TranscriptVersion = "v2" }
	b.translateFull("ep")
	if b.err != "" || len(b.failures) != 0 || len(b.tr.cache) != 0 {
		t.Fatalf("stale full failure kept: err=%q failures=%v cache=%v", b.err, b.failures, b.tr.cache)
	}
}

func TestSingleRequestsWithSameSegmentIDInDifferentEpisodesAreIsolated(t *testing.T) {
	a := translationApp(t, 1, &echoTranslator{})
	rec := &recordingTranslator{}
	a.fakeTranslator = rec
	a.items[0].Episode.ID = "ep1"
	a.items[0].Episode.Segments[0] = study.Segment{ID: "s0", Start: 0, End: 1, Text: "First."}
	a.items = append(a.items, library.Item{
		Episode: study.Episode{ID: "ep2", TranscriptVersion: "v1", Segments: []study.Segment{{ID: "s0", Start: 0, End: 1, Text: "Second."}}},
		Session: study.Session{Mode: study.Watch, Rate: 1, SegmentID: "s0"},
	})
	a.current, a.page = 0, pageStudy
	var nested bool
	rec.during = func() {
		if !nested {
			nested = true
			a.current = 1
			a.translateSentence("s0")
		}
	}
	a.translateSentence("s0")
	if len(rec.calls) != 2 {
		t.Fatalf("same segment ID in another episode was blocked: calls=%d", len(rec.calls))
	}
	if a.items[0].Episode.Segments[0].Translation != "中:First." || a.items[1].Episode.Segments[0].Translation != "中:Second." {
		t.Fatalf("episodes were not translated separately: %+v / %+v", a.items[0].Episode.Segments[0], a.items[1].Episode.Segments[0])
	}
	if len(a.tr.sentences) != 0 {
		t.Fatalf("sentence request state leaked: %v", a.tr.sentences)
	}
}

func TestCacheModelIdentityUsesServiceAndEndpointNotDisplayName(t *testing.T) {
	t.Setenv(translateContextEnv, "")
	srv1, calls1 := privacyModelServer(t, "一:")
	srv2, calls2 := privacyModelServer(t, "二:")
	a, _ := translationModelApp(t, srv1)
	a.current, a.page = 0, pageStudy
	setProvider := func(id, name, base string) {
		a.prov.settings = providers.Settings{
			Providers: []providers.Provider{{ID: id, Name: name, BaseURL: base + "/v1", Models: []string{"m"}}},
			Default:   id + "/m",
		}
	}
	setProvider("p1", "Same Name", srv1.URL)
	a.translateSentence("s0")
	if calls1.Load() != 1 || calls2.Load() != 0 {
		t.Fatalf("first provider calls = %d / %d", calls1.Load(), calls2.Load())
	}

	a.items[0].Episode.Segments[0].Translation = ""
	setProvider("p2", "Same Name", srv2.URL)
	a.translateSentence("s0")
	if calls2.Load() != 1 {
		t.Fatalf("same display name hit the old cache instead of the new endpoint: calls=%d", calls2.Load())
	}

	a.items[0].Episode.Segments[0].Translation = ""
	setProvider("p2", "Renamed", srv1.URL)
	a.translateSentence("s0")
	if calls1.Load() != 2 {
		t.Fatalf("changed endpoint did not change the cache identity: calls=%d", calls1.Load())
	}

	a.items[0].Episode.Segments[0].Translation = ""
	setProvider("p2", "Another Name", srv1.URL)
	a.translateSentence("s0")
	if calls1.Load() != 2 {
		t.Fatalf("display name alone changed the cache identity: calls=%d", calls1.Load())
	}

	raw, _ := json.Marshal(performanceEntries(t, a.dataDir))
	if strings.Contains(string(raw), srv1.URL) || strings.Contains(string(raw), srv2.URL) {
		t.Fatalf("performance log leaked an endpoint URL: %s", raw)
	}
}
