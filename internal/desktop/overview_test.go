package desktop

import (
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

// overviewTestApp is a study page whose "episode_overview" requests go to a
// fake model; asked counts them and reply is what the model answers.
func overviewTestApp(t *testing.T) (a *app, asked *atomic.Int32, reply *atomic.Value) {
	t.Helper()
	asked, reply = new(atomic.Int32), new(atomic.Value)
	reply.Store(`{"summary":"两句话的练习。","points":[{"text":"第二句说再来一个","line":2}],"words":[{"text":"another","note":"另一个","line":2}],"expressions":[{"text":"Another one","note":"再来一个","line":9}]}`)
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
	choosePanelView(t, tt, "内容总结")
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
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"{\"summary\":\"new\"}"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	config := assistant.Config{BaseURL: srv.URL, Model: "m"}
	p := providers.Provider{ID: "p", BaseURL: srv.URL}
	requests := assistant.OverviewRequests("long", []string{strings.Repeat("a", 12000), "end"})
	const old = `{"summary":"old"}`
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
	choosePanelView(t, tt, "内容总结")
	tt.Frame()
	if asked.Load() != 0 || !tt.HasText("还没有分析这一期。") {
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
	if tt.HasText("两句话的练习。") || tt.HasText("第二句说再来一个") {
		t.Fatal("the summary and the key points are folded away until they are asked for")
	}
	for _, text := range []string{"单词", "表达", "another", "AI 生成"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q", text)
		}
	}
	if tt.HasText("另一个") {
		t.Fatal("an entry shows its explanation only once it is opened")
	}
	if err := tt.Click("单词 another"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	if !tt.HasText("另一个") {
		t.Fatal("opening an entry must show its explanation")
	}
	if a.item().Session.SegmentID == "b" {
		t.Fatal("opening an entry must not move the playback")
	}
	if tt.HasText("难点") {
		t.Fatal("an empty section must not draw its heading")
	}
	for _, name := range []string{"概要", "重点"} {
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	tt.Advance(500 * time.Millisecond)
	for _, text := range []string{"两句话的练习。", "第二句说再来一个"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q", text)
		}
	}
	// An entry with a subtitle line takes the playback there; one whose line
	// does not exist is text only.
	if err := tt.Click("定位句子 b：第二句说再来一个"); err != nil {
		t.Fatal(err)
	}
	if a.item().Session.SegmentID != "b" {
		t.Fatalf("playback is at %q", a.item().Session.SegmentID)
	}
	if tt.HasText("定位句子 b：Another one") {
		t.Fatal("an entry whose line is outside the episode must not lead anywhere")
	}

	// Leaving and coming back, and a new session, read the saved overview.
	a.overview = overviewState{}
	a.sidebarTab = tabSentences
	tt.Frame()
	choosePanelView(t, tt, "内容总结")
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

func TestOverviewCardsShowContextAndQuizChecksOneByOne(t *testing.T) {
	a, _, reply := overviewTestApp(t)
	reply.Store(`{"summary":"两句话的练习。","words":[{"text":"another","type":"noun","note":"另一个","line":2}],"grammar":[{"text":"Another one","pattern":"another + 名词","note":"用 another 加名词表示再来一个","line":2}],"questions":[{"text":"第二句是什么意思？","options":["再来一个","已经够了","换一个地方","马上离开"],"answer":0,"line":2},{"text":"第一句是什么语气？","options":["命令","陈述","疑问","感叹"],"answer":1,"line":1},{"text":"这两句一共有几句？","options":["一句","三句","两句","四句"],"answer":2,"line":1}]}`)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	choosePanelView(t, tt, "内容总结")
	if err := tt.Click("生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("noun") || !tt.HasText("another + 名词") {
		t.Fatal("a word must show its part of speech and a grammar point its pattern")
	}
	if err := tt.Click("单词 another"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	if !tt.HasText("另一个") || !tt.HasText("Another one.") {
		t.Fatal("an opened word must show its explanation and its source sentence")
	}
	if err := tt.Click("理解检查"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	if !tt.HasText("第 1 / 3 题") || !tt.HasText("第二句是什么意思？") || tt.HasText("第一句是什么语气？") {
		t.Fatal("the check must show one question at a time")
	}
	if err := tt.Click("第 1 题选项 b 已经够了"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("选错了，正确选项是 a") {
		t.Fatal("a wrong pick must be marked at once with the right option")
	}
	if err := tt.Click("下一题"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("第 2 / 3 题") {
		t.Fatal("the next question must follow")
	}
	if err := tt.Click("第 2 题选项 b 陈述"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("下一题"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("第 3 题选项 c 两句"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("答对了") || !tt.HasText("答对 2 / 3") || !tt.HasText("重新检查") {
		t.Fatal("the last question must show the score and a way to start again")
	}
	if err := tt.Click("重新检查"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("第 1 / 3 题") || tt.HasText("答对 2 / 3") {
		t.Fatal("starting again must clear the picks")
	}
	// The source of a checked answer leads to its line.
	if err := tt.Click("第 1 题选项 a 再来一个"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("定位句子 b：Another one."); err != nil {
		t.Fatal(err)
	}
	if a.item().Session.SegmentID != "b" {
		t.Fatalf("the source must lead to its line, playback is at %q", a.item().Session.SegmentID)
	}
}

func TestOverviewFailureOffersRetryAndNewTranscriptStartsAgain(t *testing.T) {
	a, asked, reply := overviewTestApp(t)
	reply.Store("")
	tt := newTester(a, 1340, 900)
	tt.Frame()
	choosePanelView(t, tt, "内容总结")
	tt.Frame()
	if err := tt.Click("生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("这一期的分析没有完成。") || !tt.HasText("重试") {
		t.Fatal("a failure must say so and offer a retry")
	}
	reply.Store(`{"summary":"好了。"}`)
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if err := tt.Click("概要"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("好了。") || asked.Load() != 2 {
		t.Fatalf("asked %d", asked.Load())
	}
	// A corrected transcript is another version: the overview made from the
	// old one is no longer shown.
	a.items[0].Episode.TranscriptVersion = "2"
	tt.Frame()
	if tt.HasText("好了。") || !strings.Contains(a.overview.key, "@2") {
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
	choosePanelView(t, tt, "内容总结")
	if err := tt.Click("生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("收藏单词 another"); err != nil {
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
		reply.Store(`{"summary":"两个人聊起了天气和周末的计划，一个想去爬山，另一个更愿意待在家里看书。","points":[{"text":"天气预报说周末会放晴","line":1},{"text":"第二个人更愿意待在家里","line":2}],"difficulties":[{"text":"Spoken line","type":"speech","note":"语速快，连读较多，I'd've 读成 I-duv","line":1},{"text":"Another one","note":"口语里的省略说法","line":2}],"words":[{"text":"another","type":"noun","note":"另一个","line":2}],"grammar":[{"text":"Another one","pattern":"another + 名词","note":"省略了动词的简短回应","line":2}],"expressions":[{"text":"Another one","note":"再来一个，点餐或请求时常说","line":2}],"questions":[{"text":"第二个人周末想做什么？","options":["去爬山","待在家里看书","去上班","去旅行"],"answer":1,"line":2}]}`)
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		choosePanelView(t, tt, "内容总结")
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
		if err := tt.Click("收藏单词 another"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("难点"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(500 * time.Millisecond)
		saveScreenshot(t, tt, "overview-picked", size)
		for _, name := range []string{"单词", "表达", "语法"} {
			if err := tt.Click(name); err != nil {
				t.Fatal(err)
			}
		}
		tt.Advance(500 * time.Millisecond)
		if err := tt.Click("理解检查"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(500 * time.Millisecond)
		if !tt.HasText("第 1 / 1 题") {
			t.Fatalf("%v: the comprehension check is not shown", size)
		}
		saveScreenshot(t, tt, "overview-quiz", size)
	}
}

func TestOverviewEntriesCanBeCollectedAndStayCollected(t *testing.T) {
	a, asked, reply := overviewTestApp(t)
	reply.Store(`{"words":[{"text":"another","note":"另一个","line":2}],"difficulties":[{"text":"Spoken line","note":"语速快","line":1}],"points":[{"text":"一个要点","line":1}]}`)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	choosePanelView(t, tt, "内容总结")
	if err := tt.Click("生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if tt.HasText("收藏点") || tt.HasText("收藏重点") {
		t.Fatal("a key point is not collected")
	}
	if err := tt.Click("收藏单词 another"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.overview.picks) != 1 || a.overview.picks[0].SegmentID != "b" {
		t.Fatalf("picks: %+v", a.overview.picks)
	}
	if !tt.HasText("取消收藏单词 another") {
		t.Fatal("a collected entry must offer to be taken back")
	}

	// The collection is read from the store again by a new session, and the
	// overview has no switch for it: it is on the 收藏 page.
	a.overview = overviewState{}
	tt.Frame()
	tt.Frame()
	if picks := a.syncOverview().picks; len(picks) != 1 || tt.HasText("收藏  1") || !tt.HasText("取消收藏单词 another") {
		t.Fatalf("picks after a new session: %+v", picks)
	}
	if err := tt.Click("定位句子 b：another"); err != nil {
		t.Fatal(err)
	}
	if a.item().Session.SegmentID != "b" {
		t.Fatalf("an entry must lead to its line, playback is at %q", a.item().Session.SegmentID)
	}
	if err := tt.Click("取消收藏单词 another"); err != nil {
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
		choosePanelView(t, tt, "内容总结")
		if err := tt.Click("生成"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
		if err := tt.Click("单词 another"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(500 * time.Millisecond)
		saveScreenshot(t, tt, "overview-open", size)
		if !tt.HasText("另一个") {
			t.Fatalf("%v: the explanation is not shown", size)
		}
		// Folding it again, and leading to its line, are two buttons.
		if err := tt.Click("单词 another"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(500 * time.Millisecond)
		if tt.HasText("另一个") {
			t.Fatalf("%v: the explanation stays after folding", size)
		}
		if err := tt.Click("定位句子 b：another"); err != nil {
			t.Fatal(err)
		}
		if a.item().Session.SegmentID != "b" {
			t.Fatalf("%v: playback is at %q", size, a.item().Session.SegmentID)
		}
	}
}
