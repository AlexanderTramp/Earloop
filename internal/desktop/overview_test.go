package desktop

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"earloop/internal/assistant"
	"earloop/internal/library"
	"earloop/internal/playback"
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
	if err := tt.Click("本期总结"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.page != pageSummary || !tt.HasText("去添加模型") || asked.Load() != 0 {
		t.Fatalf("page %d, asked %d", a.page, asked.Load())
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

func TestSummaryPageGeneratedCachedAndReturnsToPlayback(t *testing.T) {
	a, asked, reply := overviewTestApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if err := tt.Click("本期总结"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if asked.Load() != 0 || !tt.HasText("还没有精听笔记。") {
		t.Fatalf("opening the summary page must not spend a request: asked %d", asked.Load())
	}
	if err := tt.Click("生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if asked.Load() != 1 {
		t.Fatalf("asked %d times", asked.Load())
	}
	for _, text := range []string{"重点与难点词汇", "精选表达", "another", "另一个", "AI 生成 · 已缓存"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q (%v)", text, tt.Texts())
		}
	}
	for _, gone := range []string{"概要", "听音难点"} {
		if tt.HasText(gone) {
			t.Fatalf("an empty section is still shown: %q", gone)
		}
	}
	// Clicking play on an entry returns to study and seeks to that sentence.
	if err := tt.Click("播放原句 b：Another one"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageStudy || a.item().Session.SegmentID != "b" {
		t.Fatalf("page=%d seg=%q", a.page, a.item().Session.SegmentID)
	}
	// Re-entering uses the cached summary without calling the model again.
	a.overview = overviewState{}
	tt.Frame()
	if err := tt.Click("本期总结 · 2"); err != nil {
		// Fallback in case count hasn't refreshed before click
		if err2 := tt.Click("本期总结"); err2 != nil {
			t.Fatalf("%v / %v (%v)", err, err2, tt.Texts())
		}
	}
	tt.Frame()
	tt.Frame()
	if asked.Load() != 1 || !tt.HasText("another") {
		t.Fatalf("cached summary must load without extra request: asked %d", asked.Load())
	}
	// Failed regeneration keeps existing content visible.
	reply.Store("")
	if err := tt.Click("重新生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if asked.Load() != 2 || !tt.HasText("another") || a.overview.state != 0 {
		t.Fatalf("asked %d, state %d", asked.Load(), a.overview.state)
	}
	// Returning via 返回播放 goes back to the study page.
	if err := tt.Click("返回播放"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageStudy {
		t.Fatalf("expected pageStudy after 返回播放, got %d", a.page)
	}
}

func TestSummaryPageStructuredHighlightsAndFallback(t *testing.T) {
	a, _, reply := overviewTestApp(t)
	reply.Store(`{
		"key_words":[{"text":"spirit","type":"noun","note":"节日的气氛","line":2}],
		"collocations":[{"text":"Another one","note":"再来一个","line":2}],
		"long_sentences":[
			{
				"text":"But people need to remember that they can test what they learned.",
				"pattern":"People need to remember that …",
				"spans":[
					{"text":"But","kind":"plain"},
					{"text":"people need to remember","kind":"core"},
					{"text":"that","kind":"link"},
					{"text":"they can test what they learned.","kind":"trap"}
				],
				"core":"people need to remember that …",
				"trap":"that 里嵌套 what 从句，末尾易漏",
				"meaning":"记得去测试学到的内容。",
				"line":2
			},
			{
				"text":"If at any time it matters, it is now.",
				"pattern":"If …, it is now.",
				"note":"主干是 it is now；条件从句前置容易找不到主句。意思：就是现在。",
				"line":1
			}
		],
		"listening":[
			{
				"text":"get excited about",
				"type":"连读",
				"spans":[{"text":"get ‿ excited ‿ about","kind":"sound"}],
				"heard":"ge-texcited-about",
				"note":"辅元连续滑过，中间没有停顿。",
				"line":1
			},
			{
				"text":"would have",
				"type":"弱读",
				"note":"快速说话时读成 would've，几乎只剩轻音。",
				"line":2
			}
		]
	}`)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if err := tt.Click("本期总结"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("长难句"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, text := range []string{"主干", "易漏从句", "路标词", "连读", "难点", "意译", "people need to remember that …", "that 里嵌套 what 从句，末尾易漏", "记得去测试学到的内容。", "it is now", "就是现在。"} {
		if !tt.HasText(text) {
			t.Fatalf("missing long-sentence highlight/takeaway %q", text)
		}
	}
	if err := tt.Click("听音难点"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, text := range []string{"get ‿ excited ‿ about", "ge-texcited-about", "would've"} {
		if !tt.HasText(text) {
			t.Fatalf("missing listening highlight/heard pill %q", text)
		}
	}
}

func TestSummaryPageMarksAndOrdersWhatTheLearnerMissed(t *testing.T) {
	a, _, reply := overviewTestApp(t)
	reply.Store(`{"key_words":[{"text":"spoken","type":"adjective","note":"口头的","line":1},{"text":"another","type":"determiner","note":"另一个","line":2}],"collocations":[{"text":"Another one","note":"再来一个","line":2}]}`)
	a.review.cards = append(a.review.cards, study.SentenceReview{
		ReviewKey: study.ReviewKey{EpisodeID: "e", Version: "1", SegmentID: "b"},
		Baseline:  &study.Grade{Expected: 2, Changes: []study.WordChange{{Kind: "missing", Text: "another"}}},
	})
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
	cards := a.overviewCards(&a.overview, "key_words", a.overviewMissedWords())
	if len(cards) != 2 || cards[0].text != "another" || !cards[0].missed || cards[1].text != "spoken" || cards[1].missed {
		t.Fatalf("a missed word must come first and carry the mark: %+v", cards)
	}
	if !tt.HasText("听错过") || !tt.HasText("听错过优先排序") {
		t.Fatal("missed words are not marked or noted on the summary page")
	}
}

func TestOverviewFailureOffersRetryAndNewTranscriptStartsAgain(t *testing.T) {
	a, asked, reply := overviewTestApp(t)
	reply.Store("")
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
	a.items[0].Episode.TranscriptVersion = "2"
	tt.Frame()
	if tt.HasText("another") || !strings.Contains(a.overview.key, "@2") {
		t.Fatal("the overview of an older transcript must not be shown")
	}
	a.items[0].Episode.TranscriptVersion = "1"
	tt.Frame()
	if !tt.HasText("AI 生成 · 已缓存") || asked.Load() != 2 {
		t.Fatal("undo must restore the cached overview without another model request")
	}
	a.prov.settings.Default = "p/other"
	tt.Frame()
	if tt.HasText("AI 生成 · 已缓存") || asked.Load() != 2 {
		t.Fatal("switching models must not show the old result or generate a new one")
	}
}

func TestCollectedWordKeepsSourceAfterSubtitleCorrection(t *testing.T) {
	a, _, _ := overviewTestApp(t)
	tt := newTester(a, 1120, 760)
	tt.Frame()
	if err := tt.Click("本期总结"); err != nil {
		t.Fatal(err)
	}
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

func TestSummaryPageFitsBothWindowSizes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, _, reply := overviewTestApp(t)
		a.items = append(a.items, library.Item{Episode: study.Episode{
			ID: "other", Title: "Interview", MediaPath: "missing-test.wav", TranscriptVersion: "1",
			Segments: []study.Segment{{ID: "m1", Text: "Another one came up.", Start: 1, End: 3}},
		}})
		a.speak = func(context.Context, string) error { return nil }
		a.review.cards = append(a.review.cards, study.SentenceReview{
			ReviewKey: study.ReviewKey{EpisodeID: "e", Version: "1", SegmentID: "b"},
			Baseline:  &study.Grade{Expected: 2, Changes: []study.WordChange{{Kind: "missing", Text: "spirit"}}},
		})
		reply.Store(`{
			"key_words":[
				{"text":"spirit","type":"noun","note":"节日的气氛、心情，不是鬼魂。","line":2},
				{"text":"episode","type":"noun","note":"播客或节目的一期。","line":1},
				{"text":"carolling","type":"noun","note":"唱圣诞颂歌的活动。","line":1}
			],
			"hard_words":[{"text":"stocking","type":"noun","note":"床边装礼物的圣诞袜。","line":2}],
			"technical_words":[{"text":"spices","type":"noun","note":"热红酒里的香料。","line":1}],
			"collocations":[
				{"text":"Another one","note":"再来一个，请求或点餐时常说。","line":2},
				{"text":"quality time","note":"专注陪伴家人的高质量时光。","line":1}
			],
			"informal":[{"text":"kind of","note":"有点儿，口语常用缓和表达。","line":1}],
			"long_sentences":[
				{
					"text":"But people need to remember that they can get a free worksheet to test what they've learned.",
					"pattern":"People need to remember that … to test what …",
					"spans":[
						{"text":"But","kind":"plain"},
						{"text":"people need to remember","kind":"core"},
						{"text":"that","kind":"link"},
						{"text":"they can get a free worksheet","kind":"plain"},
						{"text":"to test what they've learned.","kind":"trap"}
					],
					"core":"people need to remember that …",
					"trap":"that 里嵌套目的结构 to test what …，听时易丢末尾",
					"meaning":"记得去领免费练习单，测试本期所学。",
					"line":2
				},
				{
					"text":"I think if at any time it's important to see people you like and love, it's around Christmas.",
					"pattern":"If …, it's around Christmas.",
					"spans":[
						{"text":"I think","kind":"weak"},
						{"text":"if","kind":"link"},
						{"text":"at any time it's important to see people","kind":"plain"},
						{"text":"you like and love,","kind":"trap"},
						{"text":"it's around Christmas.","kind":"core"}
					],
					"core":"it's around Christmas（主句很短，在句尾）",
					"trap":"前置长条件 + 中间插入定语，易找不到主句",
					"meaning":"一年里最该见所爱之人的时候，就是圣诞节前后。",
					"line":1
				}
			],
			"listening":[
				{
					"text":"get excited about that now",
					"type":"连读",
					"spans":[{"text":"get ‿ excited ‿ about","kind":"sound"},{"text":"that now","kind":"plain"}],
					"heard":"ge-texcited-about",
					"note":"辅音 + 元音连续滑过去，中间没有停顿。",
					"line":1
				},
				{
					"text":"all of the presents",
					"type":"弱读",
					"spans":[{"text":"all","kind":"stress"},{"text":"of the","kind":"weak"},{"text":"presents","kind":"stress"}],
					"heard":"/əvðə/ 轻带而过",
					"note":"夹在两个重读词中间，几乎只剩轻音。",
					"line":2
				}
			]
		}`)
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		saveScreenshot(t, tt, "study-with-summary-pill", size)
		if err := tt.Click("本期总结"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		if err := tt.Click("生成"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		saveScreenshot(t, tt, "summary-all", size)
		if err := tt.Click("长难句"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		saveScreenshot(t, tt, "summary-long-annotated", size)
		if err := tt.Click("听音难点"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		saveScreenshot(t, tt, "summary-listening-annotated", size)
	}
}

func TestOverviewEntriesCanBeCollectedAndStayCollected(t *testing.T) {
	a, asked, reply := overviewTestApp(t)
	reply.Store(`{"key_words":[{"text":"another","note":"另一个","line":2}],"collocations":[{"text":"Another one","note":"再来一个","line":2}]}`)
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
	if err := tt.Click("取消收藏重点词汇 another"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.overview.picks) != 0 || asked.Load() != 1 {
		t.Fatalf("picks %+v, asked %d", a.overview.picks, asked.Load())
	}
}

func TestSummarySpeaksWordAndPhraseWithoutMovingPlayback(t *testing.T) {
	a, _, _ := overviewTestApp(t)
	var spoken []string
	a.speak = func(_ context.Context, text string) error {
		spoken = append(spoken, text)
		return nil
	}
	a.playWhenReady = true
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if err := tt.Click("本期总结"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("生成"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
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

func TestSummaryPageCanPauseAndResumePlayback(t *testing.T) {
	a, _, _ := overviewTestApp(t)
	media := filepath.Join(t.TempDir(), "summary-play.wav")
	if err := os.WriteFile(media, testWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	player, err := playback.Open(media)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(player.Close)
	a.player = player
	a.media = mediaUsable
	a.items[0].Episode.MediaPath = media
	a.playMedia()

	tt := newTester(a, 1340, 900)
	tt.Frame()
	if err := tt.Click("本期总结"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.player.Playing() {
		t.Fatal("opening summary stopped playback")
	}
	if err := tt.Click("暂停播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.player.Playing() {
		t.Fatal("clicking 暂停播放 on summary page did not pause playback")
	}
	if !tt.HasText("播放") {
		t.Fatal("paused summary page must keep the resume control visible")
	}
	if err := tt.Click("继续播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.player.Playing() {
		t.Fatal("clicking 继续播放 on summary page did not resume playback")
	}
}

func TestSummaryPageShowsGistOutlineAndPracticeWithHints(t *testing.T) {
	a, _, reply := overviewTestApp(t)
	reply.Store(`{
		"gist":{"en":"We learn better when we turn input into our own words.","zh":"把输入变成自己的表达，学习才更扎实。"},
		"outline":[
			{"topic":"开篇观点","point":"为什么只听不够？","line":1},
			{"topic":"关键转折","point":"输出暴露了盲点","line":2}
		],
		"questions":[
			{"kind":"retell","prompt":"Summarize the main idea in one minute.","zh":"用自己的话复述主旨。"},
			{"kind":"discuss","prompt":"Do you agree with this view?","zh":"你认同这个观点吗？"}
		],
		"collocations":[{"text":"Another one","note":"再来一个","line":2}]
	}`)
	a.review.cards = append(a.review.cards, study.SentenceReview{
		ReviewKey: study.ReviewKey{EpisodeID: "e", Version: "1", SegmentID: "b"},
		Baseline:  &study.Grade{Expected: 2, Changes: []study.WordChange{{Kind: "missing", Text: "another"}}},
	})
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
	for _, want := range []string{"主旨与脉络", "We learn better when we turn input into our own words.", "展开脉络 · 2", "复述与思考 · 2 题", "去复述练习"} {
		if !tt.HasText(want) {
			t.Fatalf("summary page missing %q", want)
		}
	}
	if tt.HasText("开篇观点") || tt.HasText("关键转折") {
		t.Fatal("outline rows should start collapsed")
	}
	if err := tt.Click("展开脉络 · 2"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"收起脉络", "开篇观点", "关键转折"} {
		if !tt.HasText(want) {
			t.Fatalf("expanded outline missing %q", want)
		}
	}
	if err := tt.Click("收起脉络"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("开篇观点") {
		t.Fatal("outline did not collapse")
	}
	if err := tt.Click("去复述练习"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"试着用上", "Another one", "复述", "思考", "Summarize the main idea in one minute."} {
		if !tt.HasText(want) {
			t.Fatalf("practice tab missing %q", want)
		}
	}
	a.overview.practice.answers[0] = "I want to try another one in my own words."
	if !summaryHintUsed(a.overview.practice.answers[0], "Another one") {
		t.Fatal("hint detection failed")
	}
	reply.Store(`{"score":5,"comment":"表达很清晰，也用上了目标搭配。","fixes":[],"model":"Another one helps me remember better."}`)
	if err := tt.Click("点评问题 1 的回答"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	for _, want := range []string{"评分 5 / 5", "表达很清晰，也用上了目标搭配。", "参考说法"} {
		if !tt.HasText(want) {
			t.Fatalf("practice feedback missing %q", want)
		}
	}
}
