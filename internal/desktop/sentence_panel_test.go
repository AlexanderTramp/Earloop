package desktop

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func panelState() *app {
	ep := study.Episode{ID: "focus-transcript", Title: "A longer episode", TranscriptVersion: "focus-v1", Segments: []study.Segment{
		{ID: "a", Start: 0, End: 10, Text: "Before the practice begins.", Translation: "开头的上下文"},
		{ID: "b", Start: 10, End: 20, Text: "An outside sentence about the weather.", Translation: "范围外的天气"},
		{ID: "c", Start: 20, End: 30, Text: "The first sentence in this practice.", Translation: "本段第一句"},
		{ID: "d", Start: 30, End: 40, Text: "The middle sentence has a unique phrase.", Translation: "范围内译文"},
		{ID: "e", Start: 40, End: 50, Text: "The last sentence in this practice.", Translation: "本段最后一句"},
		{ID: "f", Start: 50, End: 60, Text: "After the practice ends.", Translation: "结尾的上下文"},
	}}
	return &app{
		current: 0, page: pageStudy, prefs: defaultPreferences,
		items: []library.Item{{Episode: ep, Session: study.Session{
			Mode: study.Watch, Rate: 1, SegmentID: "d", Position: 30,
			Drafts: map[string]string{"d": "a saved answer"},
		}}},
		bookmarks: map[string]bool{"a": true, "f": true},
		analysed:  map[string]string{"b": "saved", "f": "saved"},
	}
}

func panelApp(t *testing.T) *app {
	t.Helper()
	a := panelState()
	var err error
	a.store, err = library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.store.Close() })
	a.dataDir = t.TempDir()
	a.prefs.WordAI = false
	if err := a.store.SaveEpisode(a.item().Episode); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveSession(a.item().Episode.ID, a.item().Session); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestSentencePanelVisibility(t *testing.T) {
	all := []int{0, 1, 2, 3, 4, 5}
	for _, test := range []struct {
		name   string
		change func(*app)
		want   []int
	}{
		{"whole episode", func(*app) {}, all},
		{"text search", func(a *app) { a.query = "UNIQUE" }, []int{3}},
		{"translation search", func(a *app) { a.query = "范围内译文" }, []int{3}},
		{"search finds any sentence", func(a *app) { a.query = "weather" }, []int{1}},
		{"bookmarks", func(a *app) { a.sidebarTab = tabBookmarks }, []int{0, 5}},
		{"grammar", func(a *app) { a.sidebarTab = tabGrammar }, []int{1, 5}},
		{"bookmark search", func(a *app) { a.sidebarTab, a.query = tabBookmarks, "After" }, []int{5}},
		{"grammar search", func(a *app) { a.sidebarTab, a.query = tabGrammar, "weather" }, []int{1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := panelState()
			test.change(a)
			if got := a.visibleSentences(); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("visible sentences = %v, want %v", got, test.want)
			}
		})
	}
}

func assertPanelRows(t *testing.T, tt *ui.Tester, shown, hidden []string) {
	t.Helper()
	tt.Frame()
	for _, id := range shown {
		if _, ok := tt.Find("定位句子 " + id); !ok {
			t.Fatalf("sentence %s is not reachable", id)
		}
	}
	for _, id := range hidden {
		if _, ok := tt.Find("定位句子 " + id); ok {
			t.Fatalf("sentence %s escaped the selected scope", id)
		}
	}
}

func TestSentencePanelSearch(t *testing.T) {
	for _, test := range []struct {
		query string
		shown []string
	}{{"UNIQUE", []string{"d"}}, {"范围内译文", []string{"d"}}, {"weather", []string{"b"}}} {
		t.Run(test.query, func(t *testing.T) {
			a := panelApp(t)
			tt := ui.NewTester(a.sentencePanel, 390, 800)
			if err := tt.Click("字幕搜索"); err != nil {
				t.Fatal(err)
			}
			tt.Type(test.query)
			tt.Frame()
			if !tt.HasText(fmt.Sprintf("%d / 6", a.index()+1)) || !tt.HasText("匹配 1 句") {
				t.Fatal("search must keep the transcript count and show its own")
			}
			var hidden []string
			for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
				if id != test.shown[0] {
					hidden = append(hidden, id)
				}
			}
			assertPanelRows(t, tt, test.shown, hidden)
		})
	}
}

func TestSentencePanelNoMatchesKeepsSearchFocus(t *testing.T) {
	a := panelApp(t)
	tt := ui.NewTester(a.sentencePanel, 390, 800)
	if err := tt.Click("字幕搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("weatherx")
	if !tt.HasText("没有匹配的字幕。") || tt.HasText("匹配 0 句") {
		t.Fatal("expected just the empty-state message")
	}
	tt.Key(0, ui.KeyBackspace)
	if tt.HasText("没有匹配的字幕。") || !tt.HasText("匹配 1 句") {
		t.Fatal("editing the search should bring matches back without refocusing")
	}
	assertPanelRows(t, tt, []string{"b"}, []string{"a", "c", "d", "e", "f"})
}

func TestSentencePanelSavedTabs(t *testing.T) {
	a := panelApp(t)
	const document = `{"translation":"已保存的分析","annotations":[],"expressions":[]}`
	for _, id := range []string{"b", "f"} {
		if err := a.store.SaveGrammarNote(a.item().Episode, id, document); err != nil {
			t.Fatal(err)
		}
	}
	a.loadGrammarNotes(a.item().Episode)
	a.prefs.GrammarAI = true
	tt := ui.NewTester(a.sentencePanel, 390, 1000)
	choosePanelView(t, tt, "标记的句子  2")
	assertPanelRows(t, tt, []string{"a", "f"}, []string{"b", "c", "d", "e"})
	choosePanelView(t, tt, "语法分析过的句子  2")
	assertPanelRows(t, tt, []string{"b", "f"}, []string{"a", "c", "d", "e"})
	if err := tt.Click("字幕搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("weather")
	assertPanelRows(t, tt, []string{"b"}, []string{"f"})
	if !tt.HasText("匹配 1 句") {
		t.Fatal("saved-analysis search must show its count")
	}
	hoverSentence(t, tt, "b")
	if err := tt.Click("分析句子 b"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.grammar.target != "b" || !a.grammar.open || a.index() != 3 {
		t.Fatal("opening a saved analysis must not seek")
	}
}

func TestSentencePanelDictationPrivacy(t *testing.T) {
	a := panelApp(t)
	a.item().Session.Mode = study.Dictation
	tt := ui.NewTester(a.sentencePanel, 390, 1000)
	assertHidden := func() {
		t.Helper()
		tt.Frame()
		for _, seg := range a.item().Episode.Segments {
			if tt.HasText(seg.Text) || tt.HasText(seg.Translation) {
				t.Fatalf("dictation leaked sentence %s", seg.ID)
			}
		}
	}
	assertHidden()
	// Every filter of the 字幕 tab keeps the sentences hidden.
	for _, tab := range []int{tabBookmarks, tabGrammar, tabSentences} {
		a.sidebarTab = tab
		assertHidden()
	}
	a.revealed = true
	tt.Frame()
	if !tt.HasText(a.segment().Translation) {
		t.Fatal("revealing the answer should still reveal the active sentence")
	}
	for _, seg := range a.item().Episode.Segments {
		if seg.ID != a.segment().ID && (tt.HasText(seg.Text) || tt.HasText(seg.Translation)) {
			t.Fatalf("revealing the current answer leaked sentence %s", seg.ID)
		}
	}
}

func TestSentencePanelHeaderWrap(t *testing.T) {
	a := panelApp(t)
	tt := ui.NewTester(a.sentencePanel, 390, 800)
	for _, label := range []string{fmt.Sprintf("%d / 6", a.index()+1), "面板视图", "字幕搜索"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 390 || r.Y+r.H > 800 {
			t.Fatalf("header control %q overflows the compact column: %+v", label, r)
		}
	}
}

// choosePanelView picks an entry of the menu of the panel's views.
func choosePanelView(t *testing.T, tt *ui.Tester, item string) {
	t.Helper()
	if err := tt.Click("面板视图"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(item); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

// panelViewItems lists the entries of the menu of the panel's views, and
// closes the menu again.
func panelViewItems(t *testing.T, tt *ui.Tester) []string {
	t.Helper()
	if err := tt.Click("面板视图"); err != nil {
		t.Fatal(err)
	}
	items := tt.Menu()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	return items
}

// panelOffersPractice says that the panel's views include the practice tab.
func panelOffersPractice(t *testing.T, tt *ui.Tester) bool {
	t.Helper()
	for _, item := range panelViewItems(t, tt) {
		if strings.HasPrefix(item, "练习") {
			return true
		}
	}
	return false
}

// chooseStudyMode picks one of the three study modes with one click on its tab.
func chooseStudyMode(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}
