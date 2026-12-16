package desktop

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"earloop/internal/providers"
)

// delayedTranslationUI reproduces a real window: worker updates and the done
// callback are queued and run only when drain is called, after the worker has
// returned and any cancellation it caused is visible.
type translationAsyncQueue struct {
	a     *app
	posts []func()
}

func delayedTranslationUI(t *testing.T, a *app) *translationAsyncQueue {
	t.Helper()
	q := &translationAsyncQueue{a: a}
	oldBackground, oldPost := translationBackground, translationPost
	t.Cleanup(func() {
		translationBackground, translationPost = oldBackground, oldPost
	})
	translationPost = func(_ *app, fn func()) {
		q.posts = append(q.posts, fn)
	}
	translationBackground = func(_ *app, work, done func()) {
		work()
		// A real window posts done after every update the worker posted.
		q.posts = append(q.posts, done)
	}
	return q
}

func (q *translationAsyncQueue) drain() {
	for len(q.posts) > 0 {
		fn := q.posts[0]
		q.posts = q.posts[1:]
		fn()
	}
}

func TestFinalBatchIsAppliedWhenWindowUpdatesRunAfterWorkerReturns(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 25, tr)
	q := delayedTranslationUI(t, a)
	a.translateFull("ep")
	if tr.calls != 2 {
		t.Fatalf("expected two batches, got %d calls", tr.calls)
	}
	q.drain()
	if untranslated(a.items[0].Episode) != 0 {
		t.Fatalf("queued updates dropped a batch: %+v", a.items[0].Episode.Segments)
	}
	if a.items[0].Episode.Segments[24].Translation != "中:Line 24." {
		t.Fatalf("the last batch was not stored: %q", a.items[0].Episode.Segments[24].Translation)
	}
	if a.tr.running || a.tr.loading || a.tr.paused["ep"] {
		t.Fatalf("finished translation kept running state: %+v", a.tr)
	}
	saved, _ := a.store.List()
	if saved[0].Episode.Segments[24].Translation != "中:Line 24." {
		t.Fatal("the last batch was not saved")
	}
}

func TestRapidPauseAndResumeKeepsTheReschedule(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 3, tr)
	q := delayedTranslationUI(t, a)
	a.translateFull("ep")
	if tr.calls != 1 {
		t.Fatalf("calls = %d", tr.calls)
	}
	// Pause and resume before the old worker's queued updates are processed.
	a.pauseTranslation("ep")
	a.resumeTranslation("ep")
	q.drain()
	if tr.calls != 2 {
		t.Fatalf("resume was lost or served by a canceled run's cache: %d calls", tr.calls)
	}
	if untranslated(a.items[0].Episode) != 0 {
		t.Fatalf("resumed translation did not finish: %+v", a.items[0].Episode.Segments)
	}
	if a.tr.running || a.tr.again || a.tr.paused["ep"] || a.translationIntent("ep") != intentFull {
		t.Fatalf("translation state after resume: %+v intent=%q", a.tr, a.translationIntent("ep"))
	}
}

func TestCanceledCompletionKeepsReplaceAndSkipsCache(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 2, tr)
	a.items[0].Episode.Segments[0].Translation = "旧译文 0"
	a.items[0].Episode.Segments[1].Translation = "旧译文 1"
	q := delayedTranslationUI(t, a)
	a.retranslate("ep")
	if tr.calls != 1 || a.tr.replace["ep"] != 1 {
		t.Fatalf("setup: calls=%d replace=%v", tr.calls, a.tr.replace)
	}
	a.pauseTranslation("ep")
	q.drain()
	if a.items[0].Episode.Segments[0].Translation != "旧译文 0" || a.items[0].Episode.Segments[1].Translation != "旧译文 1" {
		t.Fatalf("a canceled retranslation changed the old Chinese: %+v", a.items[0].Episode.Segments)
	}
	if a.tr.replace["ep"] != 1 {
		t.Fatalf("a canceled completion cleared the replace request: %v", a.tr.replace)
	}
	if len(a.tr.cache) != 0 {
		t.Fatalf("a canceled completion wrote the cache: %v", a.tr.cache)
	}

	a.resumeTranslation("ep")
	q.drain()
	if untranslated(a.items[0].Episode) != 0 || a.tr.replace["ep"] != 0 {
		t.Fatalf("resumed replace did not finish: %+v replace=%v", a.items[0].Episode.Segments, a.tr.replace)
	}
	if a.items[0].Episode.Segments[0].Translation != "中:Line 0." || a.items[0].Episode.Segments[1].Translation != "中:Line 1." {
		t.Fatalf("new translations missing: %+v", a.items[0].Episode.Segments)
	}
	if len(a.tr.cache) == 0 {
		t.Fatal("a normal completion did not write the cache")
	}
}

func TestDeferredNormalCancelStillClearsReplaceAndWritesCache(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 2, tr)
	a.items[0].Episode.Segments[0].Translation = "旧译文 0"
	a.items[0].Episode.Segments[1].Translation = "旧译文 1"
	q := delayedTranslationUI(t, a)
	a.retranslate("ep")
	q.drain()
	if untranslated(a.items[0].Episode) != 0 {
		t.Fatalf("normal completion did not apply new translations: %+v", a.items[0].Episode.Segments)
	}
	if len(a.tr.replace) != 0 {
		t.Fatalf("normal completion did not clear replace: %v", a.tr.replace)
	}
	if len(a.tr.cache) == 0 {
		t.Fatal("normal completion did not write the cache")
	}
	if a.tr.running || a.tr.loading || a.tr.paused["ep"] {
		t.Fatalf("finished translation kept running state: %+v", a.tr)
	}
}

func TestQueuedTranslationRechecksWholeRequestBeforeOnlineWork(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "unexpected online translation call", http.StatusInternalServerError)
	}))
	defer srv.Close()

	a := translationApp(t, 2, &echoTranslator{})
	a.fakeTranslator = nil
	a.prov.settings = providers.Settings{}
	// Hold the queue while no provider is configured, as when the offline
	// model is still downloading.
	a.model.running = true
	a.queueTranslation("ep")
	if len(a.tr.queue) != 1 || a.tr.running {
		t.Fatalf("setup expected a waiting queue: %+v", a.tr)
	}
	// The learner configures an online service before the queued work starts.
	a.prov.settings = providers.Settings{
		Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: srv.URL + "/v1", Models: []string{"m"}}},
		Default:   "p/m",
	}
	a.model.running = false
	a.translateNext()
	if hits.Load() != 0 {
		t.Fatalf("queued work reached the paid service without a whole-episode request: %d calls", hits.Load())
	}
	if a.tr.running || len(a.tr.queue) != 0 || untranslated(a.items[0].Episode) != 2 {
		t.Fatalf("blocked queued work left unexpected state: %+v untranslated=%d", a.tr, untranslated(a.items[0].Episode))
	}
	if a.translationIntent("ep") == intentFull {
		t.Fatal("setup expected no whole-episode request")
	}
}
