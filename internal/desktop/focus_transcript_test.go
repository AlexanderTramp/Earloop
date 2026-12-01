package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func focusTranscriptState() *app {
	ep := study.Episode{ID: "focus-transcript", Title: "A small practice in a longer episode", TranscriptVersion: "focus-v1", Segments: []study.Segment{
		{ID: "a", Start: 0, End: 10, Text: "Before the practice begins.", Translation: "开头的上下文"},
		{ID: "b", Start: 10, End: 20, Text: "An outside sentence about the weather.", Translation: "范围外的天气"},
		{ID: "c", Start: 20, End: 30, Text: "The first sentence in this practice.", Translation: "本段第一句"},
		{ID: "d", Start: 30, End: 40, Text: "The middle sentence has a unique phrase.", Translation: "范围内译文"},
		{ID: "e", Start: 40, End: 50, Text: "The last sentence in this practice.", Translation: "本段最后一句"},
		{ID: "f", Start: 50, End: 60, Text: "After the practice ends.", Translation: "结尾的上下文"},
	}}
	return &app{
		current: 0, page: pageFocus, prefs: defaultPreferences,
		items: []library.Item{{Episode: ep, Session: study.Session{
			Mode: study.Watch, Rate: 1, SegmentID: "d", Position: 30,
			Practice: &study.PracticeRange{StartID: "c", EndID: "e"},
			Drafts:   map[string]string{"d": "a saved answer"},
		}}},
		bookmarks: map[string]bool{"a": true, "f": true},
		analysed:  map[string]string{"b": "saved", "f": "saved"},
	}
}

func focusTranscriptApp(t *testing.T) *app {
	t.Helper()
	a := focusTranscriptState()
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

func TestFocusTranscriptVisibility(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*app)
		want   []int
	}{
		{"default nonzero range", func(*app) {}, []int{2, 3, 4}},
		{"whole transcript", func(a *app) { a.practiceTranscriptAll = true }, []int{0, 1, 2, 3, 4, 5}},
		{"inside text search", func(a *app) { a.query = "UNIQUE" }, []int{3}},
		{"inside translation search", func(a *app) { a.query = "范围内译文" }, []int{3}},
		{"outside search stays empty", func(a *app) { a.query = "weather" }, []int{}},
		{"whole search finds outside", func(a *app) { a.query, a.practiceTranscriptAll = "weather", true }, []int{1}},
		{"actual outside sentence", func(a *app) { a.item().Session.SegmentID = "a" }, []int{0, 1, 2, 3, 4, 5}},
		{"context before first timestamp", func(a *app) { a.practiceContext = true }, []int{0, 1, 2, 3, 4, 5}},
		{"bookmarks remain whole episode", func(a *app) { a.sidebarTab = tabBookmarks }, []int{0, 5}},
		{"grammar remains whole episode", func(a *app) { a.sidebarTab = tabGrammar }, []int{1, 5}},
		{"bookmark search remains whole episode", func(a *app) { a.sidebarTab, a.query = tabBookmarks, "After" }, []int{5}},
		{"grammar search remains whole episode", func(a *app) { a.sidebarTab, a.query = tabGrammar, "weather" }, []int{1}},
		{"legacy whole episode", func(a *app) { a.item().Session.Practice = nil }, []int{0, 1, 2, 3, 4, 5}},
		{"invalid saved range", func(a *app) { a.item().Session.Practice.EndID = "missing" }, []int{0, 1, 2, 3, 4, 5}},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := focusTranscriptState()
			test.change(a)
			if got := a.visibleSentences(); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("visible sentences = %v, want %v", got, test.want)
			}
		})
	}
}

func assertFocusTranscriptRows(t *testing.T, tt *ui.Tester, shown, hidden []string) {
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

func TestFocusTranscriptNativeScopeToggle(t *testing.T) {
	a := focusTranscriptApp(t)
	before := *a.item().Session.Practice
	segments := append([]study.Segment(nil), a.item().Episode.Segments...)
	tt := ui.NewTester(a.sentencePanel, 390, 1000)
	assertFocusTranscriptRows(t, tt, []string{"c", "d", "e"}, []string{"a", "b", "f"})
	if !tt.HasText("本段字幕  3") {
		t.Fatal("the primary transcript count must describe the selected range")
	}
	if err := tt.Click("查看整集字幕"); err != nil {
		t.Fatal(err)
	}
	assertFocusTranscriptRows(t, tt, []string{"a", "b", "c", "d", "e", "f"}, nil)
	if !tt.HasText("整集字幕  6") || !tt.HasText("本段") {
		t.Fatal("whole transcript must retain an explicit marker for in-range sentences")
	}
	if err := tt.Click("只看本段"); err != nil {
		t.Fatal(err)
	}
	assertFocusTranscriptRows(t, tt, []string{"c", "d", "e"}, []string{"a", "b", "f"})
	if *a.item().Session.Practice != before || a.index() != 3 || !reflect.DeepEqual(a.item().Episode.Segments, segments) || a.item().Session.Drafts["d"] != "a saved answer" {
		t.Fatal("changing transcript scope changed the range, playback, original units, or saved answer")
	}
}

func TestFocusTranscriptNativeSearch(t *testing.T) {
	for _, query := range []string{"UNIQUE", "范围内译文", "weather"} {
		t.Run(query, func(t *testing.T) {
			a := focusTranscriptApp(t)
			tt := ui.NewTester(a.sentencePanel, 390, 800)
			if err := tt.Click("字幕搜索"); err != nil {
				t.Fatal(err)
			}
			tt.Type(query)
			tt.Frame()
			if !tt.HasText("本段字幕  3") {
				t.Fatal("search changed the scope's total sentence count")
			}
			if query != "weather" {
				assertFocusTranscriptRows(t, tt, []string{"d"}, []string{"a", "b", "c", "e", "f"})
				if !tt.HasText("本段匹配 1 句") {
					t.Fatal("missing local search-result count")
				}
				return
			}
			assertFocusTranscriptRows(t, tt, nil, []string{"a", "b", "c", "d", "e", "f"})
			if !tt.HasText("本段匹配 0 句") || !tt.HasText("本段没有匹配的字幕。可查看整集字幕继续搜索。") {
				t.Fatal("an outside match must not silently expand the scope")
			}
			if err := tt.Click("查看整集字幕"); err != nil {
				t.Fatal(err)
			}
			assertFocusTranscriptRows(t, tt, []string{"b"}, []string{"a", "c", "d", "e", "f"})
			if a.query != query || !tt.HasText("整集匹配 1 句") || !tt.HasText("整集字幕  6") {
				t.Fatal("explicit escape must preserve the query and identify whole-episode results")
			}
			if err := tt.Click("只看本段"); err != nil {
				t.Fatal(err)
			}
			assertFocusTranscriptRows(t, tt, nil, []string{"b"})
		})
	}
}

func TestFocusTranscriptNativeContext(t *testing.T) {
	for _, flagOnly := range []bool{false, true} {
		t.Run(map[bool]string{false: "outside sentence", true: "context flag"}[flagOnly], func(t *testing.T) {
			a := focusTranscriptApp(t)
			before := *a.item().Session.Practice
			if flagOnly {
				a.practiceContext = true
			} else {
				// Also cover player updates before the context flag is recomputed.
				a.item().Session.SegmentID = "b"
			}
			tt := ui.NewTester(a.sentencePanel, 390, 1000)
			assertFocusTranscriptRows(t, tt, []string{"a", "b", "c", "d", "e", "f"}, nil)
			if !tt.HasText("正在听上下文") || !tt.HasText("整集字幕  6") || a.practiceTranscriptAll {
				t.Fatal("context must remain reachable without changing the transcript preference")
			}
			a.seek(3, false)
			assertFocusTranscriptRows(t, tt, []string{"c", "d", "e"}, []string{"a", "b", "f"})
			if !tt.HasText("本段字幕  3") || *a.item().Session.Practice != before {
				t.Fatal("returning from context must restore the unchanged selected range")
			}
		})
	}
}

func TestFocusTranscriptNativeSavedTabs(t *testing.T) {
	a := focusTranscriptApp(t)
	const document = `{"translation":"已保存的分析","annotations":[],"expressions":[]}`
	for _, id := range []string{"b", "f"} {
		if err := a.store.SaveGrammarNote(a.item().Episode, id, document); err != nil {
			t.Fatal(err)
		}
	}
	a.loadGrammarNotes(a.item().Episode)
	a.prefs.GrammarAI = true
	before := *a.item().Session.Practice
	tt := ui.NewTester(a.sentencePanel, 390, 1000)
	if err := tt.Click("收藏  2"); err != nil {
		t.Fatal(err)
	}
	assertFocusTranscriptRows(t, tt, []string{"a", "f"}, []string{"b", "c", "d", "e"})
	if _, ok := tt.Find("查看整集字幕"); ok {
		t.Fatal("bookmark scope must not imply it is limited to the practice range")
	}
	if err := tt.Click("语法  2"); err != nil {
		t.Fatal(err)
	}
	assertFocusTranscriptRows(t, tt, []string{"b", "f"}, []string{"a", "c", "d", "e"})
	if err := tt.Click("字幕搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("weather")
	assertFocusTranscriptRows(t, tt, []string{"b"}, []string{"f"})
	if !tt.HasText("匹配 1 句") || tt.HasText("本段匹配 1 句") {
		t.Fatal("saved-analysis search must retain its episode-wide scope")
	}
	if err := tt.Click("分析句子 b"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.grammar.target != "b" || !a.grammar.open || a.index() != 3 || *a.item().Session.Practice != before {
		t.Fatal("opening an outside saved analysis must not seek or reselect practice")
	}
}

func TestFocusTranscriptNativeDictationPrivacy(t *testing.T) {
	a := focusTranscriptApp(t)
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
	if err := tt.Click("查看整集字幕"); err != nil {
		t.Fatal(err)
	}
	assertHidden()
	for _, tab := range []string{"收藏  2", "语法  2", "整集字幕  6"} {
		if err := tt.Click(tab); err != nil {
			t.Fatal(err)
		}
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

func TestFocusTranscriptNativeHeaderWrap(t *testing.T) {
	a := focusTranscriptApp(t)
	tt := ui.NewTester(a.sentencePanel, 390, 800)
	for _, label := range []string{"本段字幕  3", "收藏  2", "语法  2", "查看整集字幕", "字幕搜索"} {
		r, ok := tt.Find(label)
		if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > 390 || r.Y+r.H > 800 {
			t.Fatalf("header control %q overflows the compact column: %+v", label, r)
		}
	}
}

func TestFocusTranscriptScreenshots(t *testing.T) {
	dir := os.Getenv("EARLOOP_FOCUS_TRANSCRIPT_SCREENSHOT_DIR")
	if dir == "" {
		t.Skip("EARLOOP_FOCUS_TRANSCRIPT_SCREENSHOT_DIR is not set")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, size := range []struct {
		name          string
		width, height int
	}{{"desktop", 1340, 900}, {"compact", 1120, 760}, {"column", 390, 800}} {
		for _, state := range []string{"range", "whole", "filtered", "outside-search", "context"} {
			t.Run(size.name+"-"+state, func(t *testing.T) {
				a := focusTranscriptApp(t)
				switch state {
				case "whole":
					a.practiceTranscriptAll = true
				case "filtered":
					a.query = "unique"
				case "outside-search":
					a.query = "weather"
				case "context":
					a.seek(1, false)
				}
				view := a.view
				if size.name == "column" {
					view = a.sentencePanel
				}
				tt := ui.NewTester(view, size.width, size.height)
				for range 3 {
					tt.Frame()
				}
				f, err := os.Create(filepath.Join(dir, size.name+"-"+state+".png"))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, tt.Image())
				closeErr := f.Close()
				if err != nil {
					t.Fatal(err)
				}
				if closeErr != nil {
					t.Fatal(closeErr)
				}
			})
		}
	}
}
