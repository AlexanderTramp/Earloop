package desktop

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/playback"
	"earloop/internal/providers"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestToggleSubtitlesShortcutRemembersLastMode(t *testing.T) {
	a := studyApp(t)
	a.subtitleView = subtitleBilingual
	tt := newTester(a, 1340, 900)
	tt.Frame()
	tt.Key(0, ui.KeyC)
	tt.Frame()
	if a.subtitleView != subtitleHidden {
		t.Fatalf("pressing C did not hide subtitles: view=%d", a.subtitleView)
	}
	tt.Key(0, ui.KeyC)
	tt.Frame()
	if a.subtitleView != subtitleBilingual {
		t.Fatalf("pressing C again did not restore 双语: view=%d", a.subtitleView)
	}
	// Shadow mode follows the same subtitle toggle as watch mode.
	a.items[0].Session.Mode = study.Shadow
	tt.Key(0, ui.KeyC)
	tt.Frame()
	if a.subtitleView != subtitleHidden {
		t.Fatalf("pressing C in shadow mode did not hide subtitles: view=%d", a.subtitleView)
	}
	tt.Key(0, ui.KeyC)
	tt.Frame()
	if a.subtitleView != subtitleBilingual {
		t.Fatalf("pressing C again in shadow mode did not restore 双语: view=%d", a.subtitleView)
	}
}

func TestToggleBilingualShortcutSwitchesOriginalAndBilingual(t *testing.T) {
	a := studyApp(t)
	if a.subtitleView != subtitleOriginal {
		t.Fatalf("watch mode must default to 原文, got %d", a.subtitleView)
	}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	tt.Key(0, ui.KeyX)
	tt.Frame()
	if a.subtitleView != subtitleBilingual {
		t.Fatalf("pressing X from 原文 did not switch to 双语: view=%d", a.subtitleView)
	}
	tt.Key(0, ui.KeyX)
	tt.Frame()
	if a.subtitleView != subtitleOriginal {
		t.Fatalf("pressing X from 双语 did not switch back to 原文: view=%d", a.subtitleView)
	}
	// From 译文 or 隐藏, pressing X enters 双语 and remembers it for C.
	a.subtitleView = subtitleHidden
	tt.Key(0, ui.KeyX)
	tt.Frame()
	if a.subtitleView != subtitleBilingual || a.lastSubtitleView != subtitleBilingual {
		t.Fatalf("pressing X from 隐藏 must enter 双语: view=%d last=%d", a.subtitleView, a.lastSubtitleView)
	}
	// Shadow mode follows the same 原文/双语 toggle as watch mode.
	a.items[0].Session.Mode = study.Shadow
	tt.Key(0, ui.KeyX)
	tt.Frame()
	if a.subtitleView != subtitleOriginal {
		t.Fatalf("pressing X in shadow mode did not switch to 原文: view=%d", a.subtitleView)
	}
	tt.Key(0, ui.KeyX)
	tt.Frame()
	if a.subtitleView != subtitleBilingual {
		t.Fatalf("pressing X again in shadow mode did not restore 双语: view=%d", a.subtitleView)
	}
	// Blind listening still ignores the toggle.
	a.items[0].Session.Mode = study.Watch
	a.listening.Blind = blindHints
	tt.Key(0, ui.KeyX)
	tt.Frame()
	if a.subtitleView != subtitleBilingual {
		t.Fatalf("pressing X in blind listening changed view=%d", a.subtitleView)
	}
}

func TestPhraseCardCompactExpandsAndSaves(t *testing.T) {
	reply := `{"meaning":"一定要；记得","context":"叮嘱别人一定要做某事，记得去做。","usage":"后面接动词原形，常用来给建议或提醒。","example":"Be sure to call me when you get home.","example_zh":"到家记得给我打电话。"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		chunk, _ := json.Marshal(map[string]any{"choices": []map[string]any{{"delta": map[string]string{"content": reply}, "finish_reason": "stop"}}})
		io.WriteString(w, "data: "+string(chunk)+"\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)

	a, _ := newProviderApp(t)
	a.page = pageStudy
	a.prefs.WordAI = true
	a.prov.settings = providers.Settings{Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: srv.URL + "/v1", Models: []string{"m"}}}, Default: "p/m"}
	ep := study.Episode{
		ID: "e", Title: "Trip", TranscriptVersion: "1",
		Segments: []study.Segment{{ID: "s1", Text: "So be sure to have a plan before you arrive.", Start: 0, End: 4}},
	}
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a.current = 0
	media := filepath.Join(t.TempDir(), "phrase-card.wav")
	if err := os.WriteFile(media, testWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	player, err := playback.Open(media)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(player.Close)
	ep.MediaPath = media
	a.player = player
	a.media = mediaUsable
	a.items = []library.Item{{Episode: ep, Session: study.Session{Mode: study.Watch, SegmentID: "s1", Rate: 1}}}
	a.openPhraseCard(ep.Segments[0], 1, 3)

	tt := newTester(a, 1340, 900)
	deadline := time.Now().Add(2 * time.Second)
	for {
		tt.Frame()
		if !a.phrase.card.loading || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	saveScreenshot(t, tt, "phrase-card-compact", [2]int{1340, 900})
	for _, want := range []string{"be sure to", "一定要；记得", "详细", "收藏"} {
		if !tt.HasText(want) {
			t.Fatalf("compact phrase card missing %q (loading=%v failed=%v asked=%v ai=%+v meaning=%q)", want, a.phrase.card.loading, a.phrase.card.failed, a.phrase.card.asked, a.phrase.card.ai, a.phrase.card.meaning)
		}
	}
	if tt.HasText("语境") || tt.HasText("Be sure to call me when you get home.") {
		t.Fatal("compact phrase card should not show expanded details yet")
	}
	if err := tt.Click("详细"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	saveScreenshot(t, tt, "phrase-card-expanded", [2]int{1340, 900})
	for _, want := range []string{"语境", "叮嘱别人一定要做某事，记得去做。", "用法", "后面接动词原形，常用来给建议或提醒。", "Be sure to call me when you get home.", "到家记得给我打电话。", "收起"} {
		if !tt.HasText(want) {
			t.Fatalf("expanded phrase card missing %q", want)
		}
	}
	if err := tt.Click("收藏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("已收藏") {
		t.Fatal("clicking 收藏 on phrase card did not mark it saved")
	}
	if err := tt.Click("关闭词组卡片"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.phrase.card.open {
		t.Fatal("clicking close did not close phrase card")
	}
}

func TestPhraseCardStopLoopPausesPlayback(t *testing.T) {
	a := phraseTestApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	tt.Frame()
	a.openPhraseCard(a.segment(), 8, 9)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("循环听"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.phraseLoopActive() || !a.player.Playing() {
		t.Fatalf("expected active loop and playing audio, active=%v playing=%v", a.phraseLoopActive(), a.player.Playing())
	}
	if err := tt.Click("停止循环"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.phraseLoopActive() {
		t.Fatal("clicking 停止循环 did not clear phrase loop")
	}
	if a.player.Playing() {
		t.Fatal("clicking 停止循环 should pause playback")
	}
}

func TestPhraseHighlightWithKaraokeAndList(t *testing.T) {
	a := phraseTestApp(t)
	ep := a.items[0].Episode
	ep.Segments[0] = study.Segment{
		ID: "s1", Start: 10, End: 16,
		Text: "But when we hang out with them, it's interesting.",
		Words: []study.TimedWord{
			{Text: "But", Start: 10.0, End: 10.4},
			{Text: "when", Start: 10.4, End: 10.8},
			{Text: "we", Start: 10.8, End: 11.2},
			{Text: "hang", Start: 11.2, End: 11.8},
			{Text: "out", Start: 11.8, End: 12.2},
			{Text: "with", Start: 12.2, End: 12.6},
			{Text: "them,", Start: 12.6, End: 13.2},
			{Text: "it's", Start: 13.2, End: 13.6},
			{Text: "interesting.", Start: 13.6, End: 15.0},
		},
	}
	a.items[0].Episode = ep
	a.items[0].Session.Position = 11.4
	a.player.Seek(seconds(11.4))
	a.seekSettles = time.Now().Add(time.Minute)
	a.phrase.card = phraseCardState{open: true, segID: "s1", from: 3, to: 5, text: "hang out with", segment: ep.Segments[0], meaning: "一起玩"}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	tt.Frame()
	tt.Frame()
	saveScreenshot(t, tt, "phrase-karaoke-fixed", [2]int{1340, 900})
}

func TestPhraseCardRetryAndManualAIExplain(t *testing.T) {
	var hits atomic.Int32
	reply := `{"meaning":"季节性情感的","context":"此处指季节性情感障碍（SAD）。","usage":"常作定语修饰 disorder。","example":"Seasonal affective symptoms peak in winter.","example_zh":"季节性情感症状通常在冬季加重。"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		if hits.Add(1) == 1 {
			http.Error(w, "temporary error", http.StatusInternalServerError)
			return
		}
		chunk, _ := json.Marshal(map[string]any{"choices": []map[string]any{{"delta": map[string]string{"content": reply}, "finish_reason": "stop"}}})
		io.WriteString(w, "data: "+string(chunk)+"\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)

	a, _ := newProviderApp(t)
	a.page = pageStudy
	a.prefs.WordAI = true
	a.prov.settings = providers.Settings{Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: srv.URL + "/v1", Models: []string{"m"}}}, Default: "p/m"}
	ep := study.Episode{
		ID: "e", Title: "SAD", TranscriptVersion: "1",
		Segments: []study.Segment{{ID: "s1", Text: "Some people even experience seasonal affective disorder,", Start: 0, End: 4}},
	}
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	media := filepath.Join(t.TempDir(), "phrase-retry.wav")
	if err := os.WriteFile(media, testWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	player, err := playback.Open(media)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(player.Close)
	ep.MediaPath = media
	a.current = 0
	a.player = player
	a.media = mediaUsable
	a.items = []library.Item{{Episode: ep, Session: study.Session{Mode: study.Watch, SegmentID: "s1", Rate: 1}}}

	// First attempt fails: card should say so and offer 重试.
	a.openPhraseCard(ep.Segments[0], 4, 5)
	tt := newTester(a, 1340, 900)
	waitPhrase := func() {
		deadline := time.Now().Add(2 * time.Second)
		for {
			tt.Frame()
			if !a.phrase.card.loading || time.Now().After(deadline) {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		tt.Frame()
	}
	waitPhrase()
	if !tt.HasText("重试") {
		t.Fatalf("expected 重试 button on failure, texts=%v", tt.Texts())
	}
	if a.phrase.card.errMsg == "" || !tt.HasText(a.phrase.card.errMsg) {
		t.Fatalf("expected specific concise error reason in card, errMsg=%q texts=%v", a.phrase.card.errMsg, tt.Texts())
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	waitPhrase()
	if !tt.HasText("季节性情感的") {
		t.Fatalf("retry did not load AI meaning, failed=%v ai=%+v", a.phrase.card.failed, a.phrase.card.ai)
	}

	// With auto WordAI off, the card shows an explicit AI 释义 button.
	a.prefs.WordAI = false
	a.openPhraseCard(ep.Segments[0], 4, 5)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("AI 释义") {
		t.Fatalf("expected AI 释义 button when WordAI is off, texts=%v", tt.Texts())
	}
	if err := tt.Click("AI 释义"); err != nil {
		t.Fatal(err)
	}
	waitPhrase()
	if !tt.HasText("季节性情感的") || !tt.HasText("语境") {
		t.Fatalf("manual AI 释义 did not load details, failed=%v ai=%+v", a.phrase.card.failed, a.phrase.card.ai)
	}
}
