package desktop

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"earloop/internal/assistant"
	"earloop/internal/library"
	"earloop/internal/providers"
	"earloop/internal/study"
)

// overviewTestApp is a study page whose "listening_notes" requests go to a
// fake model; asked counts them and reply is what the model answers.
func overviewTestApp(t *testing.T) (a *app, asked *atomic.Int32, reply *atomic.Value) {
	t.Helper()
	asked, reply = new(atomic.Int32), new(atomic.Value)
	reply.Store(`{"key_words":[{"text":"another","type":"determiner","note":"另一个","line":2}],"collocations":[{"text":"Another one","note":"再来一个","line":2}]}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		io.Copy(io.Discard, r.Body)
		if fail, _ := reply.Load().(string); fail == "" {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		chunk, _ := json.Marshal(map[string]any{"choices": []map[string]any{{"delta": map[string]string{"content": reply.Load().(string)}, "finish_reason": "stop"}}})
		io.WriteString(w, "data: "+string(chunk)+"\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	a, _ = newProviderApp(t)
	a.page = pageStudy
	a.prov.settings = providers.Settings{Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: srv.URL + "/v1", Models: []string{"m"}}}, Default: "p/m"}
	ep := study.Episode{ID: "e", Title: "Practice", TranscriptVersion: "1", Segments: []study.Segment{{ID: "a", Text: "Spoken line.", Start: 0, End: 2}, {ID: "b", Text: "Another one.", Start: 2, End: 4}}}
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a.current = 0
	a.items = []library.Item{{Episode: ep, Session: study.Session{Mode: study.Watch, SegmentID: "a", Rate: 1}}}
	return a, asked, reply
}

func TestOverviewTabAsksForTheModelFirst(t *testing.T) {
	a, asked, _ := overviewTestApp(t)
	a.prov.settings = providers.Settings{}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	choosePanelView(t, tt, "精听")
	tt.Frame()
	if a.sidebarTab != tabOverview || !tt.HasText("去添加模型") || asked.Load() != 0 {
		t.Fatalf("tab %d, asked %d", a.sidebarTab, asked.Load())
	}
}

func TestFailedOverviewRefreshPreservesEveryCachedPart(t *testing.T) {
	a, _, _ := overviewTestApp(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 2 {
			http.Error(w, "down", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"{\"key_words\":[{\"text\":\"new\",\"line\":1}]}"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	config := assistant.Config{BaseURL: srv.URL, Model: "m"}
	p := providers.Provider{ID: "p", BaseURL: srv.URL}
	requests := assistant.OverviewRequests("long", []string{strings.Repeat("a", 12000), "end"})
	const old = `{"key_words":[{"text":"old","line":1}]}`
	for _, r := range requests {
		if err := a.store.SaveAIResult(assistant.CacheKey(config, r), old); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := a.overviewParts(p, config, requests, true, true); err == nil || calls.Load() != 2 {
		t.Fatalf("expected failure on second part, got %v after %d calls", err, calls.Load())
	}
	for _, r := range requests {
		if got, err := a.store.AIResult(assistant.CacheKey(config, r)); err != nil || got != old {
			t.Fatalf("partial refresh replaced cached result: %q, %v", got, err)
		}
	}
}

func TestOverviewIsGeneratedCachedAndLeadsToItsLines(t *testing.T) {
	a, asked, reply := overviewTestApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	choosePanelView(t, tt, "精听")
	tt.Frame()
	if asked.Load() != 0 || !tt.HasText("还没有精听笔记。") {
		t.Fatalf("opening the tab must not spend a request: asked %d", asked.Load())
	}
	if err := tt.Click("生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if asked.Load() != 1 {
		t.Fatalf("asked %d times", asked.Load())
	}
	for _, text := range []string{"重点词汇", "固定搭配/惯用表达", "another", "AI 生成"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q", text)
		}
	}
	for _, gone := range []string{"概要", "语法", "听音难点"} {
		if tt.HasText(gone) {
			t.Fatalf("an empty or removed section is still shown: %q", gone)
		}
	}
	if tt.HasText("另一个") {
		t.Fatal("an entry shows its explanation only once it is opened")
	}
	if err := tt.Click("重点词汇 another"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	if !tt.HasText("另一个") {
		t.Fatal("opening an entry must show its explanation")
	}
	if a.item().Session.SegmentID == "b" {
		t.Fatal("opening an entry must not move the playback")
	}
	if err := tt.Click("固定搭配/惯用表达"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	// An entry with a subtitle line takes the playback there.
	if err := tt.Click("播放原句 b：Another one"); err != nil {
		t.Fatal(err)
	}
	if a.item().Session.SegmentID != "b" {
		t.Fatalf("playback is at %q", a.item().Session.SegmentID)
	}

	// Leaving and coming back, and a new session, read the saved overview.
	a.overview = overviewState{}
	a.sidebarTab = tabSentences
	tt.Frame()
	choosePanelView(t, tt, "精听")
	tt.Frame()
	tt.Frame()
	if asked.Load() != 1 || !tt.HasText("another") {
		t.Fatalf("the saved overview must come back without a request: asked %d", asked.Load())
	}

	// A failed regeneration keeps what is shown.
	reply.Store("")
	if err := tt.Click("重新生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if asked.Load() != 2 || !tt.HasText("another") || a.overview.state != 0 {
		t.Fatalf("asked %d, state %d", asked.Load(), a.overview.state)
	}
}

func TestOverviewCardsShowContext(t *testing.T) {
	a, _, reply := overviewTestApp(t)
	reply.Store(`{"key_words":[{"text":"another","type":"determiner","note":"另一个","line":2}],"long_sentences":[{"text":"Another one","pattern":"another + noun","note":"省略了名词","line":2}],"listening":[{"text":"Another one","type":"连读","note":"读得很快","line":2}]}`)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	choosePanelView(t, tt, "精听")
	if err := tt.Click("生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("determiner") {
		t.Fatal("a word must show its part of speech")
	}
	if err := tt.Click("长难句"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	if !tt.HasText("another + noun") || !tt.HasText("省略了名词") {
		t.Fatal("a long sentence must show its structure and note")
	}
	if err := tt.Click("听音难点"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	if !tt.HasText("连读") || !tt.HasText("读得很快") {
		t.Fatal("a sound difficulty must show its type and note")
	}
	if err := tt.Click("重点词汇 another"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	if !tt.HasText("另一个") || !tt.HasText("Another one.") {
		t.Fatal("an opened word must show its explanation and its source sentence")
	}
	if tt.HasText("理解检查") {
		t.Fatal("the overview has no comprehension check")
	}
}

func TestOverviewMarksAndOrdersWhatTheLearnerMissed(t *testing.T) {
	a, _, reply := overviewTestApp(t)
	reply.Store(`{"key_words":[{"text":"spoken","type":"adjective","note":"口头的","line":1},{"text":"another","type":"determiner","note":"另一个","line":2}],"collocations":[{"text":"Another one","note":"再来一个","line":2}]}`)
	a.review.cards = append(a.review.cards, study.SentenceReview{
		ReviewKey: study.ReviewKey{EpisodeID: "e", Version: "1", SegmentID: "b"},
		Baseline:  &study.Grade{Expected: 2, Changes: []study.WordChange{{Kind: "missing", Text: "another"}}},
	})
	tt := newTester(a, 1340, 900)
	tt.Frame()
	choosePanelView(t, tt, "精听")
	if err := tt.Click("生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	saveScreenshot(t, tt, "overview-missed", [2]int{1340, 900})
	cards := a.overviewCards(&a.overview, "key_words", a.overviewMissedWords())
	if len(cards) != 2 || cards[0].text != "another" || !cards[0].missed || cards[1].text != "spoken" || cards[1].missed {
		t.Fatalf("a missed word must come first and carry the mark: %+v", cards)
	}
	if !tt.HasText("听错过") {
		t.Fatal("the missed word is not marked in the 精听 tab")
	}
	if err := tt.Click("重点词汇 another"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("另一个") {
		t.Fatal("a marked entry still opens")
	}
}

func TestOverviewFailureOffersRetryAndNewTranscriptStartsAgain(t *testing.T) {
	a, asked, reply := overviewTestApp(t)
	reply.Store("")
	tt := newTester(a, 1340, 900)
	tt.Frame()
	choosePanelView(t, tt, "精听")
	tt.Frame()
	if err := tt.Click("生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("这一期没有整理完。") || !tt.HasText("重试") {
		t.Fatal("a failure must say so and offer a retry")
	}
	reply.Store(`{"key_words":[{"text":"another","note":"另一个","line":2}]}`)
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("another") || asked.Load() != 2 {
		t.Fatalf("asked %d", asked.Load())
	}
	// A corrected transcript is another version: the overview made from the
	// old one is no longer shown.
	a.items[0].Episode.TranscriptVersion = "2"
	tt.Frame()
	if tt.HasText("another") || !strings.Contains(a.overview.key, "@2") {
		t.Fatal("the overview of an older transcript must not be shown")
	}
	a.items[0].Episode.TranscriptVersion = "1"
	tt.Frame()
	if !tt.HasText("AI 生成") || asked.Load() != 2 {
		t.Fatal("undo must restore the cached overview without another model request")
	}
	a.prov.settings.Default = "p/other"
	tt.Frame()
	if tt.HasText("AI 生成") || asked.Load() != 2 {
		t.Fatal("switching models must not show the old result or generate a new one")
	}
}

func TestCollectedWordKeepsSourceAfterSubtitleCorrection(t *testing.T) {
	a, _, _ := overviewTestApp(t)
	tt := newTester(a, 1120, 760)
	tt.Frame()
	choosePanelView(t, tt, "精听")
	if err := tt.Click("生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("收藏重点词汇 another"); err != nil {
		t.Fatal(err)
	}
	a.items[0].Episode.Segments = []study.Segment{{ID: "merged", Text: "Spoken line. Another one."}}
	a.items[0].Episode.TranscriptVersion = "merged"
	a.openCollection(collectWords)
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("Another one.") || !tt.HasText("播放原句 another") {
		t.Fatal("subtitle correction lost the saved source sentence or its playback control")
	}
}

func TestOverviewFitsBothWindowSizes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, _, reply := overviewTestApp(t)
		a.speak = func(context.Context, string) error { return nil }
		reply.Store(`{"key_words":[{"text":"another","type":"determiner","note":"另一个","line":2}],"hard_words":[{"text":"Spoken","type":"adjective","note":"弱读后容易听漏","line":1}],"technical_words":[{"text":"line","note":"台词","line":1}],"long_sentences":[{"text":"Spoken line","pattern":"adjective + noun","note":"短句作例","line":1}],"collocations":[{"text":"Another one","note":"再来一个，点餐或请求时常说","line":2}],"informal":[{"text":"Spoken","note":"口语里常这么说","line":1}],"listening":[{"text":"Spoken line","type":"连读","note":"语速快，连读较多，I'd've 读成 I-duv","line":1}]}`)
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		choosePanelView(t, tt, "精听")
		tt.Frame()
		saveScreenshot(t, tt, "overview-empty", size)
		if err := tt.Click("生成"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
		if !tt.HasText("AI 生成") {
			t.Fatalf("%v: the overview is not shown", size)
		}
		saveScreenshot(t, tt, "overview", size)
		if err := tt.Click("重点词汇 another"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(500 * time.Millisecond)
		if !tt.HasText("播放单词 another") {
			t.Fatalf("%v: the opened word has no speaker", size)
		}
		saveScreenshot(t, tt, "overview-speaking", size)
		if err := tt.Click("重点词汇 another"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(500 * time.Millisecond)
		if err := tt.Click("收藏重点词汇 another"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("听音难点"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(500 * time.Millisecond)
		saveScreenshot(t, tt, "overview-picked", size)
	}
}

func TestOverviewEntriesCanBeCollectedAndStayCollected(t *testing.T) {
	a, asked, reply := overviewTestApp(t)
	reply.Store(`{"key_words":[{"text":"another","note":"另一个","line":2}],"listening":[{"text":"Spoken line","type":"连读","note":"语速快","line":1}],"collocations":[{"text":"Another one","note":"再来一个","line":2}]}`)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	choosePanelView(t, tt, "精听")
	if err := tt.Click("生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if err := tt.Click("收藏重点词汇 another"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.overview.picks) != 1 || a.overview.picks[0].SegmentID != "b" || a.overview.picks[0].Kind != "key_words" {
		t.Fatalf("picks: %+v", a.overview.picks)
	}
	if !tt.HasText("取消收藏重点词汇 another") {
		t.Fatal("a collected entry must offer to be taken back")
	}

	// The collection is read from the store again by a new session, and the
	// overview has no switch for it: it is on the 收藏 page.
	a.overview = overviewState{}
	tt.Frame()
	tt.Frame()
	if picks := a.syncOverview().picks; len(picks) != 1 || tt.HasText("收藏  1") || !tt.HasText("取消收藏重点词汇 another") {
		t.Fatalf("picks after a new session: %+v", picks)
	}
	if err := tt.Click("播放原句 b：another"); err != nil {
		t.Fatal(err)
	}
	if a.item().Session.SegmentID != "b" {
		t.Fatalf("an entry must lead to its line, playback is at %q", a.item().Session.SegmentID)
	}
	if err := tt.Click("取消收藏重点词汇 another"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if len(a.overview.picks) != 0 || asked.Load() != 1 {
		t.Fatalf("picks %+v, asked %d", a.overview.picks, asked.Load())
	}
}

func TestOverviewFoldedEntryOpensAndLeads(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, _, _ := overviewTestApp(t)
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		choosePanelView(t, tt, "精听")
		if err := tt.Click("生成"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
		if err := tt.Click("重点词汇 another"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(500 * time.Millisecond)
		saveScreenshot(t, tt, "overview-open", size)
		if !tt.HasText("另一个") {
			t.Fatalf("%v: the explanation is not shown", size)
		}
		// Folding it again, and leading to its line, are two buttons.
		if err := tt.Click("重点词汇 another"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(500 * time.Millisecond)
		if tt.HasText("另一个") {
			t.Fatalf("%v: the explanation stays after folding", size)
		}
		if err := tt.Click("播放原句 b：another"); err != nil {
			t.Fatal(err)
		}
		if a.item().Session.SegmentID != "b" {
			t.Fatalf("%v: playback is at %q", size, a.item().Session.SegmentID)
		}
	}
}

func TestOverviewSpeaksWordAndPhraseWithoutMovingPlayback(t *testing.T) {
	a, _, _ := overviewTestApp(t)
	var spoken []string
	a.speak = func(_ context.Context, text string) error {
		spoken = append(spoken, text)
		return nil
	}
	a.playWhenReady = true
	tt := newTester(a, 1340, 900)
	tt.Frame()
	choosePanelView(t, tt, "精听")
	if err := tt.Click("生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if tt.HasText("播放单词 another") {
		t.Fatal("a folded entry shows its speaker before its note is opened")
	}
	if err := tt.Click("重点词汇 another"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	if err := tt.Click("播放单词 another"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(spoken) != 1 || spoken[0] != "another" {
		t.Fatalf("spoken %v", spoken)
	}
	if !a.playWhenReady || a.item().Session.SegmentID != "a" {
		t.Fatal("speaking a word must not seek or pause the episode")
	}
	if err := tt.Click("固定搭配/惯用表达"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	if err := tt.Click("固定搭配/惯用表达 Another one"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	if err := tt.Click("播放搭配 Another one"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(spoken) != 2 || spoken[1] != "Another one" {
		t.Fatalf("spoken %v", spoken)
	}
	if !a.playWhenReady || a.item().Session.SegmentID != "a" {
		t.Fatal("speaking a phrase must not seek or pause the episode")
	}
}
