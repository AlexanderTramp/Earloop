package desktop

import (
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
			if !tt.HasText("匹配 1 句") {
				t.Fatal("search must show its own count")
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

// The panel offers its views as three real tabs on one row at 340 wide,
// and keeps the marked and analysed filters in the subtitle menu.
func TestSentencePanelTabsAndSubtitleFilters(t *testing.T) {
	a := worksheetApp(t)
	a.bookmarks = map[string]bool{"a": true, "f": true}
	a.analysed = map[string]string{"b": "saved", "f": "saved"}
	tt := ui.NewTester(a.sentencePanel, 340, 800)
	tt.Frame()
	var first ui.Rect
	lastRight := float32(-1)
	for i, name := range []string{"练习", "字幕", "总结", "课后题"} {
		info, ok := tt.AccessByRole(ui.RoleTab, name)
		if !ok {
			t.Fatalf("the %s tab is not a real tab", name)
		}
		tab := info.Bounds
		if tab.X < 0 || tab.X+tab.W > 400 || tab.Y < 0 || tab.Y+tab.H > 800 {
			t.Fatalf("the %s tab escapes the column: %+v", name, tab)
		}
		if i == 0 {
			first = tab
		} else if tab.Y != first.Y {
			t.Fatalf("the %s tab %+v is not on the row of 练习 %+v", name, tab, first)
		}
		if tab.X <= lastRight {
			t.Fatalf("the tabs overlap or run backwards: 练习..%s right %.0f, %s at %.0f", name, lastRight, name, tab.X)
		}
		lastRight = tab.X + tab.W
	}
	if _, ok := tt.AccessByRole(ui.RoleMenuButton, "更多字幕操作"); !ok {
		t.Fatalf("the subtitle menu is missing")
	}
	if err := tt.Click("更多字幕操作"); err != nil {
		t.Fatal(err)
	}
	items := tt.Menu()
	has := func(want string) bool {
		for _, item := range items {
			if item == want {
				return true
			}
		}
		return false
	}
	for _, want := range []string{"全部字幕  7", "标记的句子  2", "语法分析过的句子  2", "纠正整集断句"} {
		if !has(want) {
			t.Fatalf("the subtitle menu lacks %q: %v", want, items)
		}
	}
	if err := tt.ChooseMenuItem("标记的句子  2"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	assertPanelRows(t, tt, []string{"a", "f"}, []string{"b", "c", "d", "e"})
	// The tabs keep their roles and switching back to 字幕 keeps the filter;
	// choosing all subtitles in the menu clears it.
	choosePanelView(t, tt, "内容总结")
	tt.Frame()
	if sel, ok := tt.AccessByRole(ui.RoleTab, "总结"); !ok || !sel.Selected {
		t.Fatalf("总结 is not the chosen tab: %+v %v", sel, ok)
	}
	choosePanelView(t, tt, "字幕  7")
	assertPanelRows(t, tt, []string{"a", "b", "c", "d", "e", "f", "g"}, nil)
	choosePanelView(t, tt, "练习  0/9")
	tt.Frame()
	if sel, ok := tt.AccessByRole(ui.RoleTab, "课后题"); !ok || !sel.Selected {
		t.Fatalf("课后题 is not the chosen tab: %+v %v", sel, ok)
	}
	saveScreenshot(t, tt, "sentence-panel-practice-340", [2]int{340, 800})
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
	for _, label := range []string{"字幕", "总结", "更多字幕操作", "字幕搜索"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 390 || r.Y+r.H > 800 {
			t.Fatalf("header control %q overflows the compact column: %+v", label, r)
		}
	}
}

// clickPanelTab chooses one of the panel's tabs by its accessible tab role.
func clickPanelTab(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleTab, name)
	if !ok {
		t.Fatalf("the %s tab is missing", name)
	}
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
}

// choosePanelView picks a panel tab or an entry of the subtitle menu (a
// filter or a correction).
func choosePanelView(t *testing.T, tt *ui.Tester, item string) {
	t.Helper()
	switch {
	case strings.HasPrefix(item, "内容总结"):
		clickPanelTab(t, tt, "总结")
	case strings.HasPrefix(item, "练习"):
		if _, ok := tt.AccessByRole(ui.RoleTab, "课后题"); ok {
			clickPanelTab(t, tt, "课后题")
		} else {
			clickPanelTab(t, tt, "练习")
		}
	case strings.HasPrefix(item, "字幕"):
		clickPanelTab(t, tt, "字幕")
		want := "全部字幕" + strings.TrimPrefix(item, "字幕")
		if err := tt.Click("更多字幕操作"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(want); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	case strings.HasPrefix(item, "标记的句子"), strings.HasPrefix(item, "语法分析过的句子"):
		if _, ok := tt.AccessByRole(ui.RoleTab, "字幕"); ok {
			clickPanelTab(t, tt, "字幕")
		}
		if err := tt.Click("更多字幕操作"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(item); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	default:
		t.Fatalf("unknown panel view %q", item)
	}
}

// panelOffersPractice says that the panel has a real BBC worksheet tab.
func panelOffersPractice(t *testing.T, tt *ui.Tester) bool {
	t.Helper()
	_, ok := tt.AccessByRole(ui.RoleTab, "课后题")
	return ok
}

// chooseStudyMode picks one of the three study modes with one click on its tab.
func chooseStudyMode(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatal(err)
	}
	settle(tt)
}
