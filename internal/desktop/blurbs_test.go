package desktop

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"earloop/internal/library"
	"earloop/internal/providers"
)

var (
	eviePitch = "🌟 JOIN EVIE'S ENGLISH CLUB! ➡ https://www.skool.com/evies-english-club For"
	evie      = []string{
		eviePitch + " grammar courses, speaking events, book club & more! ALSO includes this video in podcast form",
		eviePitch + " grammar courses, speaking events, book club & more! Wheeewwww! I needed this vacation",
		eviePitch + " grammar courses, speaking exercises, book club & more! A nice chatty podcast",
		eviePitch + " grammar courses, speaking events, book club & more! our first casual vlog here",
	}
	bbc = []string{
		"👉 Get a free transcript and worksheet on our website here: https://bbc.in/4kKJT9N Becca and Neil",
		"Find a free worksheet, transcript and quiz for this episode here 👉https://bbc.in/4tcviGi How much plastic",
		"Phil and Becca explain this news story and teach you vocabulary from the headlines.",
		"💦🌧️ Learn the English words and phrases you need to talk about tropical storms",
	}
)

func TestRepeatedOpeningIsFoundOnlyWhereEpisodesOpenAlike(t *testing.T) {
	opening := repeatedOpening(evie)
	if got := strings.Join(opening, " "); !strings.HasPrefix(got, eviePitch) || strings.Contains(got, "events") {
		t.Fatalf("opening = %q", got)
	}
	if got := repeatedOpening(bbc); got != nil {
		t.Fatalf("a show that writes each blurb has no repeated opening: %q", got)
	}
	if repeatedOpening(evie[:2]) != nil {
		t.Fatal("two alike episodes are a coincidence, not a pitch")
	}
	mixed := append(slices.Clone(bbc), evie[:3]...)
	mixed = append(mixed, bbc...)
	if repeatedOpening(mixed) != nil {
		t.Fatal("a pitch must open at least half of the descriptions")
	}
}

func TestWithoutOpeningKeepsWhatFollowsThePitch(t *testing.T) {
	opening := repeatedOpening(evie)
	if got := withoutOpening(evie[1], opening); !strings.HasPrefix(got, "events,") {
		t.Fatalf("got %q", got)
	}
	if got := withoutOpening("Something else entirely here", opening); got != "Something else entirely here" {
		t.Fatalf("a description with another opening is untouched: %q", got)
	}
}

// aiServer answers every request with one fixed summary and counts them.
func aiServer(t *testing.T, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"睡前听的轻松故事\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return srv
}

func blurbApp(t *testing.T, descriptions []string, modelURL string) (*app, library.Show, []library.ShowItem) {
	t.Helper()
	a := newImportTestApp(t, podcastServer(t))
	a.secrets = fakeSecrets{}
	show := library.Show{ID: "evie", Title: "English with Evie", FeedURL: "https://x/feed"}
	var items []library.ShowItem
	for i, d := range descriptions {
		items = append(items, library.ShowItem{GUID: fmt.Sprint("g", i), Title: fmt.Sprint("Episode ", i), Description: d, AudioURL: "https://x/a.mp3"})
	}
	if modelURL != "" {
		a.prov.settings = providers.Settings{Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: modelURL + "/v1", Models: []string{"m"}}}, Default: "p/m"}
	}
	a.prepareBlurbs(show.ID, items)
	return a, show, items
}

func TestRepeatedPitchIsReplacedByAnAISummary(t *testing.T) {
	var calls atomic.Int32
	srv := aiServer(t, &calls)
	a, show, items := blurbApp(t, evie, srv.URL)
	// The row first shows the description without the pitch; the summary
	// replaces it in the next frame, once the model has answered.
	if text, aiMade := a.itemBlurb(show, items[0]); aiMade || !strings.HasPrefix(text, "events,") {
		t.Fatalf("first frame: %q, ai=%v", text, aiMade)
	}
	text, aiMade := a.itemBlurb(show, items[0])
	if !aiMade || text != "睡前听的轻松故事" {
		t.Fatalf("got %q, ai=%v", text, aiMade)
	}
	if _, aiMade = a.itemBlurb(show, items[0]); !aiMade || calls.Load() != 1 {
		t.Fatalf("the summary must be asked for once: calls=%d", calls.Load())
	}
	// A second app on the same library finds it saved and does not ask again.
	secrets := &countingSecrets{memorySecrets: memorySecrets{}}
	b := &app{store: a.store, secrets: secrets, prov: a.prov}
	b.prepareBlurbs(show.ID, items)
	b.itemBlurb(show, items[0])
	if text, _ = b.itemBlurb(show, items[0]); text != "睡前听的轻松故事" || calls.Load() != 1 {
		t.Fatalf("saved summary: %q, calls=%d", text, calls.Load())
	}
	if secrets.gets != 0 {
		t.Fatal("cached summaries must not read the keychain")
	}
}

func TestWithoutAModelThePitchIsJustCutOff(t *testing.T) {
	a, show, items := blurbApp(t, evie, "")
	text, aiMade := a.itemBlurb(show, items[1])
	if aiMade || !strings.HasPrefix(text, "events,") {
		t.Fatalf("got %q, ai=%v", text, aiMade)
	}
}

func TestDistinctDescriptionsAreLeftAlone(t *testing.T) {
	var calls atomic.Int32
	srv := aiServer(t, &calls)
	a, show, items := blurbApp(t, bbc, srv.URL)
	if text, aiMade := a.itemBlurb(show, items[2]); aiMade || text != bbc[2] || calls.Load() != 0 {
		t.Fatalf("got %q, ai=%v, calls=%d", text, aiMade, calls.Load())
	}
}

func TestAFailedSummaryFallsBackAndIsNotRetried(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "busy", http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)
	a, show, items := blurbApp(t, evie, srv.URL)
	for range 3 {
		if text, aiMade := a.itemBlurb(show, items[0]); aiMade || !strings.HasPrefix(text, "events,") {
			t.Fatalf("got %q, ai=%v", text, aiMade)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d", calls.Load())
	}
}
