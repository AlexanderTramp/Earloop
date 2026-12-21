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

	"earloop/internal/library"
	"earloop/internal/providers"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// grammarTestApp is a study page on a Watch session whose "grammar" requests
// go to a fake model; asked counts them and prompts keeps the sentences.
func grammarTestApp(t *testing.T) (a *app, asked *atomic.Int32, prompts *[]string) {
	t.Helper()
	asked, prompts = new(atomic.Int32), new([]string)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		body, _ := io.ReadAll(r.Body)
		*prompts = append(*prompts, string(body))
		answer := `{"translation":"说出的一句话。","annotations":[{"text":"Spoken line","type":"subject"},{"text":"line","type":"object","form":"clause","note":"测试"},{"text":"Spoken","type":"predicate"}],"expressions":[]}`
		if strings.Contains(string(body), "Another one.") {
			answer = `{"translation":"再来一个。","annotations":[],"expressions":[{"text":"Another one","meaning":"再来一个","usage":"用来请求再给一个同类的东西。","example":"Can I have another one?","example_zh":"能再给我一个吗？"}]}`
		}
		if strings.Contains(string(body), "Nothing matches the answer") {
			answer = `{"translation":"","annotations":[{"text":"missing","type":"subject"}],"expressions":[]}`
		}
		chunk, _ := json.Marshal(map[string]any{"choices": []map[string]any{{"delta": map[string]string{"content": answer}, "finish_reason": "stop"}}})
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
	return a, asked, prompts
}

func TestGrammarAnalysisStartsFromASentenceButton(t *testing.T) {
	a, asked, prompts := grammarTestApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if asked.Load() != 0 || tt.HasText("只看主干") {
		t.Fatal("the analysis is off until the learner asks for a sentence")
	}
	if _, found := tt.AccessByRole(ui.RoleButton, "语法分析"); found {
		t.Fatal("the control bar must not repeat the analysis of the subtitle list")
	}
	if err := tt.Click("分析句子 a"); err != nil {
		t.Fatal(err)
	}
	if !a.prefs.GrammarAI {
		t.Fatal("the sentence button must turn the analysis on")
	}
	tt.Frame()
	tt.Frame()
	if asked.Load() != 1 || !strings.Contains((*prompts)[0], "Spoken line.") {
		t.Fatalf("asked %d, %v", asked.Load(), *prompts)
	}
	for _, text := range []string{"主语", "只看主干"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q", text)
		}
	}
	if tt.HasText("习惯用法与词组") {
		t.Fatal("an empty expression list must not draw the heading")
	}
	// The same sentence is not asked again, and the panel stays on the
	// sentence it was put on when the playback moves to the next one. It says
	// so, since the marked sentence is no longer the one in the caption.
	tt.Frame()
	if asked.Load() != 1 {
		t.Fatalf("asked %d times for one sentence", asked.Load())
	}
	a.items[0].Session.SegmentID = "b"
	tt.Frame()
	tt.Frame()
	if asked.Load() != 1 || a.grammar.target != "a" {
		t.Fatalf("asked %d times; the panel moved to %q on its own", asked.Load(), a.grammar.target)
	}
	if !tt.HasText("正在看 00:00 这一句 · 播放已到 00:02") {
		t.Fatal("the panel must say that it is pinned to another sentence")
	}
	// A sentence of the list is analysed when its button is clicked.
	choosePanelView(t, tt, "字幕  2")
	tt.Frame()
	if err := tt.Click("分析句子 b"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if asked.Load() != 2 || a.grammar.target != "b" {
		t.Fatalf("asked %d times for two sentences", asked.Load())
	}
	// The learner closes it again.
	if err := tt.Click("关闭语法分析"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.prefs.GrammarAI || tt.HasText("只看主干") {
		t.Fatal("closing the pane must turn the analysis off")
	}
}

// TestGrammarPaneCanFollowThePlayingSentence: the panel stays on the sentence
// it was put on, but offers to move to the one playing now, so a reader is
// never left with notes for a sentence the caption no longer shows.
func TestGrammarPaneCanFollowThePlayingSentence(t *testing.T) {
	a, asked, _ := grammarTestApp(t)
	a.prefs.GrammarAI = true
	a.analyseSentence("a")
	tt := newTester(a, 1340, 900)
	for range 3 {
		tt.Frame()
	}
	a.items[0].Session.SegmentID = "b"
	tt.Frame()
	if err := tt.Click("看当前句"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		tt.Frame()
	}
	if a.grammar.target != "b" || asked.Load() != 2 {
		t.Fatalf("target %q, asked %d times", a.grammar.target, asked.Load())
	}
	if tt.HasText("正在看 00:02 这一句 · 播放已到 00:02") {
		t.Fatal("the pinned hint must go once the panel follows the playback")
	}
}

// TestGrammarPaneSaysWhenNothingIsWorthExplaining: a finished analysis with no
// marks and no expressions says so, instead of leaving the pane blank.
func TestGrammarPaneSaysWhenNothingIsWorthExplaining(t *testing.T) {
	a, _, _ := grammarTestApp(t)
	a.prefs.GrammarAI = true
	a.items[0].Episode.Segments[0].Text = "Nothing here at all."
	a.analyseSentence("a")
	tt := newTester(a, 1340, 900)
	for range 3 {
		tt.Frame()
	}
	if !tt.HasText("没有找到需要拆解的结构，也没有需要单独讲解的习惯用法。") {
		t.Fatal("an empty analysis must say what happened")
	}
	if tt.HasText("习惯用法与词组") {
		t.Fatal("no heading without expressions")
	}
}

// TestGrammarExpressionCanBeSpoken: a phrase in the analysis has its own
// pronunciation, using the same voice as the word book.
func TestGrammarExpressionCanBeSpoken(t *testing.T) {
	a, _, _ := grammarTestApp(t)
	var spoken []string
	a.speak = func(_ context.Context, text string) error {
		spoken = append(spoken, text)
		return nil
	}
	a.prefs.GrammarAI = true
	a.analyseSentence("b")
	a.playWhenReady = true
	tt := newTester(a, 1340, 900)
	for range 3 {
		tt.Frame()
	}
	if err := tt.Click("播放词组 Another one"); err != nil {
		t.Fatal(err)
	}
	if len(spoken) != 1 || spoken[0] != "Another one" {
		t.Fatalf("spoken %v", spoken)
	}
	if !a.playWhenReady {
		t.Fatal("speaking a phrase must not pause or reset the episode")
	}
}

func TestGrammarAnalysisAsksNothingInDictationOrWithoutAModel(t *testing.T) {
	a, asked, _ := grammarTestApp(t)
	a.prefs.GrammarAI = true
	a.items[0].Session.Mode = study.Dictation
	unlockAll(t, a)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if asked.Load() != 0 || tt.HasText("只看主干") {
		t.Fatal("dictation must not show the analysis: it would give the answer")
	}
	a.items[0].Session.Mode = study.Watch
	a.prov.settings = providers.Settings{}
	a.analyseSentence("a")
	tt.Frame()
	if asked.Load() != 0 || !tt.HasText("暂无可用模型") {
		t.Fatal("without a model the analysis says how to get one")
	}
	if err := tt.Click("去添加模型"); err != nil || a.page != pageSettings || a.settingsTab != settingsAI {
		t.Fatalf("the note must lead to the model settings: err=%v page=%v tab=%v", err, a.page, a.settingsTab)
	}
}

// TestGrammarFailureWaitsForTheLearner: an answer that cannot be drawn is not
// asked for again on every frame, only when "重试" is clicked.
func TestGrammarFailureWaitsForTheLearner(t *testing.T) {
	a, asked, _ := grammarTestApp(t)
	a.prefs.GrammarAI = true
	a.items[0].Episode.Segments[0].Text = "Nothing matches the answer"
	a.analyseSentence("a")
	tt := newTester(a, 1340, 900)
	for range 4 {
		tt.Frame()
	}
	if asked.Load() != 1 || !tt.HasText("分析失败了。") {
		t.Fatalf("asked %d times", asked.Load())
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if asked.Load() != 2 {
		t.Fatalf("asked %d times after the retry", asked.Load())
	}
}

// TestGrammarPaneSwitches: the pane offers the trunk, slashes and the list of
// marks, and each switch changes what is drawn.
func TestGrammarPaneSwitches(t *testing.T) {
	a, _, _ := grammarTestApp(t)
	a.prefs.GrammarAI = true
	a.analyseSentence("a")
	tt := newTester(a, 1340, 900)
	tt.Frame()
	tt.Frame()
	if tt.HasText("谓语 · ") || a.grammar.details {
		t.Fatal("the list of marks is off at first")
	}
	for _, name := range []string{"只看主干", "断句", "详情"} {
		if err := tt.Click(name); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	tt.Frame()
	if !a.grammar.trunkOnly || !a.grammar.slashes || !a.grammar.details {
		t.Fatalf("switches: %+v", a.grammar)
	}
	// The list shows the name of each mark: the clause's chip is in it too.
	if !tt.HasText("宾语从句") {
		t.Fatal("the details must list the marks")
	}
}

// TestAnalysedSentencesAreSavedAndListed: an analysis the pane shows is kept,
// the sentence is listed in its own tab, and after reopening the episode the
// analysis is there without asking the model again.
func TestAnalysedSentencesAreSavedAndListed(t *testing.T) {
	a, asked, _ := grammarTestApp(t)
	a.prefs.GrammarAI = true
	a.analyseSentence("a")
	tt := newTester(a, 1340, 900)
	for range 3 {
		tt.Frame()
	}
	if asked.Load() != 1 || a.analysed["a"] == "" || a.analysed["b"] != "" {
		t.Fatalf("asked %d, analysed %v", asked.Load(), a.analysed)
	}
	saved, err := a.store.GrammarNotes(a.item().Episode)
	if err != nil || saved["a"] == "" {
		t.Fatalf("saved %v, %v", saved, err)
	}
	if err = tt.Click("已分析的句子"); err != nil {
		t.Fatalf("no way back to the analysed sentences: %v", err)
	}
	tt.Frame()
	if a.sidebarTab != tabGrammar || a.grammar.open || tt.HasText("Another one.") {
		t.Fatal("the tab must list only analysed sentences")
	}

	// Reopened: the marks come from the saved copy.
	a.grammar.notes = nil
	a.analysed = nil
	a.selectEpisode(0)
	if a.analysed["a"] == "" || a.grammar.notes["Spoken line."] == nil || a.grammar.notes["Spoken line."].state != noteReady {
		t.Fatalf("saved analysis not loaded: %v", a.analysed)
	}
	a.analyseSentence("a")
	tt.Frame()
	tt.Frame()
	if asked.Load() != 1 {
		t.Fatalf("asked %d times: a saved analysis needs no model", asked.Load())
	}
}

// TestGrammarAnalysisCanBeDeleted: an analysis can be dropped from the open
// pane and from the list of analysed sentences, and it does not come back
// from the store or get asked for again by itself.
func TestGrammarAnalysisCanBeDeleted(t *testing.T) {
	a, asked, _ := grammarTestApp(t)
	a.prefs.GrammarAI = true
	a.analyseSentence("a")
	tt := newTester(a, 1340, 900)
	for range 3 {
		tt.Frame()
	}
	if a.analysed["a"] == "" {
		t.Fatal("the analysis should be saved before it can be deleted")
	}
	// The trash next to the close button drops the analysis that is open.
	if err := tt.Click("删除这句的语法分析"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	saved, err := a.store.GrammarNotes(a.item().Episode)
	if err != nil {
		t.Fatal(err)
	}
	if a.analysed["a"] != "" || a.grammar.notes["Spoken line."] != nil || saved["a"] != "" {
		t.Fatalf("analysis not deleted: %v, %v", a.analysed, saved)
	}
	if a.grammar.open || a.notice == "" || asked.Load() != 1 {
		t.Fatalf("open %v, notice %q, asked %d", a.grammar.open, a.notice, asked.Load())
	}
	if !tt.HasText("还没有分析过的句子。") {
		t.Fatal("the list of analysed sentences should be empty again")
	}

	// Analysed again, it can be dropped from the list's row as well.
	choosePanelView(t, tt, "字幕  2")
	tt.Frame()
	if err := tt.Click("分析句子 a"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		tt.Frame()
	}
	if a.analysed["a"] == "" {
		t.Fatal("analysing the sentence again should save it again")
	}
	if err := tt.Click("已分析的句子"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("删除句子 a 的语法分析"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if saved, err = a.store.GrammarNotes(a.item().Episode); err != nil || saved["a"] != "" || a.analysed["a"] != "" {
		t.Fatalf("the row's trash must delete the saved analysis: %v, %v", saved, err)
	}
}

// TestGrammarBookCollectsAnalysesFromTheSidebar: the 语法 entry above the
// subscription list lists every saved analysis, shows one on its own page
// without moving the episode that is playing, and can delete it.
func TestGrammarBookCollectsAnalysesFromTheSidebar(t *testing.T) {
	a, _, _ := grammarTestApp(t)
	document := `{"translation":"再来一个。","annotations":[],"expressions":[{"text":"Another one","meaning":"再来一个"}]}`
	if err := a.store.SaveGrammarNote(a.item().Episode, "b", document); err != nil {
		t.Fatal(err)
	}
	a.prefs.GrammarAI = true
	a.page = pageHome
	tt := newTester(a, 1340, 900)
	for range 2 {
		tt.Frame()
	}
	if err := tt.Click("生词宝库"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("语法"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.page != pageCollection || a.collectTab != collectGrammar || !tt.HasText("再来一个。") || !tt.HasText("Another one") {
		t.Fatalf("the collection should list the saved analysis, page %v", a.page)
	}
	if err := tt.Click("查看分析 b"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.grammar.detail == nil || a.page != pageCollection || a.collectTab != collectGrammar {
		t.Fatalf("opening an entry: detail %v, page %v", a.grammar.detail, a.page)
	}
	if a.current != 0 || a.items[0].Session.SegmentID != "a" || a.grammar.target != "" || a.grammar.open {
		t.Fatalf("the detail page moved the episode: current %d, segment %q, target %q, open %v",
			a.current, a.items[0].Session.SegmentID, a.grammar.target, a.grammar.open)
	}
	if !tt.HasText("再来一个。") || !tt.HasText("Another one") {
		t.Fatal("the detail page should show the saved analysis")
	}
	if err := tt.Click("语法列表"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.grammar.detail != nil || a.page != pageCollection || a.collectTab != collectGrammar {
		t.Fatalf("going back: detail %v, page %v", a.grammar.detail, a.page)
	}
	if err := tt.Click("查看分析 b"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("删除语法分析 b"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if saved, err := a.store.GrammarNotes(a.item().Episode); err != nil || saved["b"] != "" {
		t.Fatalf("the saved analysis should be deleted: %v, %v", saved, err)
	}
	if a.current != 0 || a.items[0].Session.SegmentID != "a" {
		t.Fatal("deleting a collected analysis must not move the episode either")
	}
	if tt.HasText("再来一个。") {
		t.Fatal("the deleted entry should leave the collection")
	}
}

func TestGrammarBookPlaysOnlyDisplayedCaption(t *testing.T) {
	a, _, _ := grammarTestApp(t)
	ep := &a.item().Episode
	ep.MediaPath = writeMedia(t, "talk.wav", testWAV())
	ep.Segments = []study.Segment{
		{ID: "a", Start: 65, End: 69, Text: "This camera makes me feel nostalgic."},
		{ID: "b", Start: 70, End: 75, Text: "Nostalgia is that warm, sometimes bittersweet feeling you get"},
		{ID: "c", Start: 76, End: 79, Text: "when you remember something from your past."},
		{ID: "d", Start: 79, End: 81, Text: "Past."},
	}
	document := `{"translation":"怀旧是一种温暖又苦乐参半的感觉。","annotations":[],"expressions":[]}`
	if err := a.store.SaveGrammarNote(*ep, "b", document); err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a.openCollection(collectGrammar)
		tt := newTester(a, size[0], size[1])
		if err := tt.Click("查看分析 b"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("播放原句"); err != nil {
			t.Fatal(err)
		}
		if a.page != pageStudy || a.segment().ID != "b" || a.item().Session.Mode != study.Watch || a.player == nil || !a.stopAfterCaption {
			t.Fatalf("did not open the selected source caption: page=%v session=%+v", a.page, a.item().Session)
		}
	}
}

func TestSavedGrammarCanBeEnrichedWithExpressions(t *testing.T) {
	a, asked, _ := grammarTestApp(t)
	legacy := `[{"text":"Another","type":"subject"}]`
	if err := a.store.SaveGrammarNote(a.item().Episode, "b", legacy); err != nil {
		t.Fatal(err)
	}
	a.loadGrammarNotes(a.item().Episode)
	a.analyseSentence("b")
	tt := newTester(a, 1340, 900)
	for range 3 {
		tt.Frame()
	}
	if asked.Load() != 0 || a.grammar.target != "b" || !tt.HasText("只看主干") {
		t.Fatal("the saved markings should show before any new request")
	}
	if err := tt.Click("补充习惯用法"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		tt.Frame()
	}
	if asked.Load() != 1 || tt.HasText("只看主干") {
		t.Fatalf("expected an expression-only analysis after one request, got %d requests", asked.Load())
	}
	for _, label := range []string{"习惯用法与词组", "Another one", "用来请求再给一个同类的东西。", "Can I have another one?", "能再给我一个吗？"} {
		if !tt.HasText(label) {
			t.Errorf("missing %q", label)
		}
	}
	a.grammar.notes = nil
	a.loadGrammarNotes(a.item().Episode)
	a.prov.settings = providers.Settings{}
	tt.Frame()
	if asked.Load() != 1 || !tt.HasText("习惯用法与词组") || a.analysed["b"] == legacy {
		t.Fatal("the updated analysis should be saved and available without a model")
	}
}

// TestGrammarTabButtonSwitchesTheAnalysisOn: the list of analysed sentences
// offers the analysis button even while the analysis is off.
func TestGrammarTabButtonSwitchesTheAnalysisOn(t *testing.T) {
	a, _, _ := grammarTestApp(t)
	a.prefs.GrammarAI = true
	a.analyseSentence("a")
	tt := newTester(a, 1340, 900)
	for range 3 {
		tt.Frame()
	}
	if err := tt.Click("已分析的句子"); err != nil {
		t.Fatal(err)
	}
	a.prefs.GrammarAI = false
	a.grammar.open = false
	tt.Frame()
	if err := tt.Click("分析句子 a"); err != nil {
		t.Fatalf("no button while the analysis is off: %v", err)
	}
	if !a.prefs.GrammarAI || a.grammar.target != "a" {
		t.Fatal("the button must switch the analysis on at that sentence")
	}
}

// A sentence's corner holds the bookmark, the analysis and the menu of the
// rarer corrections, in that order from the left, on the sentence being
// practised.
func TestSentenceRowButtonsKeepTheirOrder(t *testing.T) {
	a, _, _ := grammarTestApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	bookmark, bOK := tt.AccessByRole(ui.RoleButton, "标记句子 a")
	grammar, gOK := tt.AccessByRole(ui.RoleButton, "分析句子 a")
	boundary, fOK := tt.AccessByRole(ui.RoleMenuButton, "更多句子操作 a")
	if !bOK || !gOK || !fOK {
		t.Fatalf("missing a row button: bookmark %t, grammar %t, boundary %t", bOK, gOK, fOK)
	}
	if !(bookmark.Bounds.X < grammar.Bounds.X && grammar.Bounds.X < boundary.Bounds.X) || grammar.Bounds.Y != boundary.Bounds.Y {
		t.Fatalf("order: bookmark %+v, grammar %+v, boundary %+v", bookmark.Bounds, grammar.Bounds, boundary.Bounds)
	}
}
