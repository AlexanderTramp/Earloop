package desktop

import (
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/providers"
	"earloop/internal/study"
	"earloop/internal/tools"
	"earloop/internal/translate"
	"github.com/egoist/mygo/ui"
)

func retranslateApp(t *testing.T, texts, translations []string) (*app, *recordingTranslator) {
	t.Helper()
	t.Setenv(translateContextEnv, "")
	a, rec := contextTranslationApp(t, texts)
	for i := range a.items[0].Episode.Segments {
		a.items[0].Episode.Segments[i].Translation = translations[i]
	}
	if err := a.store.SaveEpisode(a.items[0].Episode); err != nil {
		t.Fatal(err)
	}
	a.items[0].Session = study.Session{Mode: study.Watch, Rate: 1, SegmentID: "s0"}
	a.subtitleView = subtitleBilingual
	a.current, a.page = 0, pageStudy
	return a, rec
}

func storedSegmentTranslation(t *testing.T, a *app, id string) string {
	t.Helper()
	items, err := a.store.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Episode.ID != "ep" {
			continue
		}
		for _, s := range item.Episode.Segments {
			if s.ID == id {
				return s.Translation
			}
		}
	}
	t.Fatalf("stored segment %s not found", id)
	return ""
}

func openSentenceMoreMenu(t *testing.T, tt *ui.Tester, id string) {
	t.Helper()
	b, ok := tt.AccessByRole(ui.RoleMenuButton, "更多句子操作 "+id)
	if !ok {
		t.Fatalf("more menu of %s is missing: %v", id, tt.Texts())
	}
	tt.ClickAt(b.Bounds.X+b.Bounds.W/2, b.Bounds.Y+b.Bounds.H/2)
	tt.Frame()
	tt.Advance(240 * time.Millisecond)
}

func saveRetranslateShot(t *testing.T, tt *ui.Tester, scene string, size [2]int) {
	t.Helper()
	dir := "/tmp/earloop-retr-shots"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%dx%d.png", scene, size[0], size[1]))
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRetranslateSentenceBypassesCacheKeepsOldAndUndoPersists(t *testing.T) {
	a, rec := retranslateApp(t, []string{"First line.", "Second line."}, []string{"旧一", "旧二"})
	in := translationInputFor(a.items[0].Episode, translationLine{index: 0, id: "s0", text: "First line."}, "测试翻译", false, nil)
	a.tr.cache = map[string]string{in.key: "缓存译文"}
	rec.reply = func(items []translate.Item) []string {
		out := make([]string, len(items))
		for i, item := range items {
			out[i] = "新:" + item.Text
		}
		return out
	}
	var sawOld bool
	rec.during = func() {
		s := a.items[0].Episode.Segments[0]
		sawOld = s.Translation == "旧一" && a.tr.sentences[sentenceRequestKey("ep", "v1", "s0")].busy
	}
	a.retranslateSentence("s0")
	if len(rec.calls) != 1 || len(rec.calls[0].items) != 1 || rec.calls[0].items[0].Text != "First line." {
		t.Fatalf("re-translate must ask only the target once: %+v", rec.calls)
	}
	if !sawOld {
		t.Fatal("the old Chinese must stay readable while the new one runs")
	}
	if got := a.items[0].Episode.Segments[0].Translation; got != "新:First line." {
		t.Fatalf("new translation = %q", got)
	}
	if got := a.items[0].Episode.Segments[1].Translation; got != "旧二" {
		t.Fatalf("neighbor changed: %q", got)
	}
	if got := storedSegmentTranslation(t, a, "s0"); got != "新:First line." {
		t.Fatalf("new translation was not stored: %q", got)
	}
	if _, ok := a.tr.cache[in.key]; ok {
		t.Fatal("a re-translated sentence was written back to the cache")
	}
	if a.sentenceRetranslation("s0") == nil {
		t.Fatal("the replaced Chinese must remain undoable")
	}
	a.undoRetranslateSentence("s0")
	if got := a.items[0].Episode.Segments[0].Translation; got != "旧一" {
		t.Fatalf("undo restored %q", got)
	}
	if got := storedSegmentTranslation(t, a, "s0"); got != "旧一" {
		t.Fatalf("undo was not stored: %q", got)
	}
	if a.sentenceRetranslation("s0") != nil || len(a.tr.retranslations) != 0 {
		t.Fatal("undo must be consumed")
	}
	if _, ok := a.tr.cache[in.key]; ok {
		t.Fatal("undo left the new translation in the cache")
	}
}

func TestRetranslateSentenceMenuAndRetryAtBothSizes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a, rec := retranslateApp(t, []string{"First line.", "Second line."}, []string{"旧一", "旧二"})
			rec.err = errors.New("网络不可用")
			tt := newTester(a, size[0], size[1])
			tt.Frame()

			openSentenceMoreMenu(t, tt, "s0")
			items := tt.Menu()
			joined := strings.Join(items, "|")
			if !strings.Contains(joined, "修正这句的断句") || !strings.Contains(joined, "重新翻译本句") || strings.Contains(joined, "撤销本次重译") {
				t.Fatalf("menu before retranslate = %v", items)
			}
			saveRetranslateShot(t, tt, "retranslate-menu", size)
			if err := tt.ChooseMenuItem("重新翻译本句"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Advance(400 * time.Millisecond)
			if len(rec.calls) != 1 || !tt.HasText("旧一") || !tt.HasText("重译失败") ||
				tt.HasText("新:First line.") || tt.HasText("翻译失败") {
				t.Fatalf("in-place failure state: calls=%d texts=%v", len(rec.calls), tt.Texts())
			}
			openSentenceMoreMenu(t, tt, "s0")
			items = tt.Menu()
			joined = strings.Join(items, "|")
			if !strings.Contains(joined, "修正这句的断句") || !strings.Contains(joined, "重试翻译本句") ||
				strings.Contains(joined, "撤销本次重译") || strings.Contains(joined, "重新翻译本句") {
				t.Fatalf("menu after failure = %v", items)
			}
			saveRetranslateShot(t, tt, "retranslate-failed", size)

			rec.err = nil
			rec.reply = func(items []translate.Item) []string {
				out := make([]string, len(items))
				for i, item := range items {
					out[i] = "新:" + item.Text
				}
				return out
			}
			if err := tt.ChooseMenuItem("重试翻译本句"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Advance(400 * time.Millisecond)
			if !tt.HasText("新:First line.") || tt.HasText("重译失败") ||
				tt.HasText("重试翻译本句") || storedSegmentTranslation(t, a, "s0") != "新:First line." {
				t.Fatalf("retry did not store and show the new Chinese: %v", tt.Texts())
			}
			openSentenceMoreMenu(t, tt, "s0")
			items = tt.Menu()
			if !strings.Contains(strings.Join(items, "|"), "撤销本次重译") {
				t.Fatalf("menu after retranslate = %v", items)
			}
			saveRetranslateShot(t, tt, "retranslate-undo-menu", size)
			if err := tt.ChooseMenuItem("撤销本次重译"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Advance(400 * time.Millisecond)
			if !tt.HasText("旧一") || tt.HasText("新:First line.") || storedSegmentTranslation(t, a, "s0") != "旧一" {
				t.Fatalf("undo did not restore and store the old Chinese: %v", tt.Texts())
			}
			openSentenceMoreMenu(t, tt, "s0")
			if strings.Contains(strings.Join(tt.Menu(), "|"), "撤销本次重译") {
				t.Fatal("undo must disappear once used")
			}
			tt.CloseMenu()
		})
	}
}

func TestRetranslateSentenceMenuEligibilityAndSecrecy(t *testing.T) {
	for _, tc := range []struct {
		name        string
		text, trans string
		want        bool
	}{
		{"existing English translation", "First line.", "旧一", true},
		{"no translation yet", "First line.", "", false},
		{"Chinese source text", "中文句子。", "中文句子。", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := retranslateApp(t, []string{tc.text}, []string{tc.trans})
			tt := newTester(a, 1340, 900)
			tt.Frame()
			openSentenceMoreMenu(t, tt, "s0")
			items := strings.Join(tt.Menu(), "|")
			if !strings.Contains(items, "修正这句的断句") || strings.Contains(items, "重新翻译本句") != tc.want {
				t.Fatalf("menu = %q", items)
			}
			tt.CloseMenu()
		})
	}

	a, rec := retranslateApp(t, []string{"First line."}, []string{"旧一"})
	a.listening.Blind = blindHints
	a.items[0].Session.Mode = study.Watch
	a.retranslateSentence("s0")
	if len(rec.calls) != 0 {
		t.Fatal("blind listening must not start a re-translation")
	}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	openSentenceMoreMenu(t, tt, "s0")
	items := strings.Join(tt.Menu(), "|")
	if strings.Contains(items, "重新翻译本句") || strings.Contains(items, "撤销本次重译") || !strings.Contains(items, "修正这句的断句") {
		t.Fatalf("blind menu = %q", items)
	}
	tt.CloseMenu()

	b, recB := retranslateApp(t, []string{"First line."}, []string{"旧一"})
	recB.reply = func(items []translate.Item) []string { return []string{"新译文"} }
	recB.during = func() { b.listening.Blind = blindHints }
	b.retranslateSentence("s0")
	if got := b.items[0].Episode.Segments[0].Translation; got != "旧一" || storedSegmentTranslation(t, b, "s0") != "旧一" {
		t.Fatalf("a hidden answer changed the stored Chinese: %q", got)
	}
	if len(b.tr.sentences) != 0 || len(b.tr.retranslations) != 0 || len(b.tr.cache) != 0 {
		t.Fatalf("hidden result left state: %+v", b.tr)
	}
}

func TestRetranslateSentenceBusyUndoAndLateResults(t *testing.T) {
	t.Run("busy prevents a duplicate request", func(t *testing.T) {
		a, rec := retranslateApp(t, []string{"First line."}, []string{"旧一"})
		rec.reply = func(items []translate.Item) []string { return []string{"新译文"} }
		var nested bool
		rec.during = func() {
			if !nested {
				nested = true
				a.retranslateSentence("s0")
			}
		}
		a.retranslateSentence("s0")
		if len(rec.calls) != 1 || a.items[0].Episode.Segments[0].Translation != "新译文" {
			t.Fatalf("busy re-translate requested again: calls=%d translation=%q", len(rec.calls), a.items[0].Episode.Segments[0].Translation)
		}
	})

	t.Run("undo rejects the late result and cache", func(t *testing.T) {
		a, rec := retranslateApp(t, []string{"First line."}, []string{"旧一"})
		rec.reply = func(items []translate.Item) []string { return []string{"迟到译文"} }
		rec.during = func() { a.undoRetranslateSentence("s0") }
		a.retranslateSentence("s0")
		if got := a.items[0].Episode.Segments[0].Translation; got != "旧一" || storedSegmentTranslation(t, a, "s0") != "旧一" {
			t.Fatalf("late result broke undo: %q", got)
		}
		if len(a.tr.sentences) != 0 || len(a.tr.retranslations) != 0 || len(a.tr.cache) != 0 {
			t.Fatalf("late result left state: %+v", a.tr)
		}
	})
}

func TestRetranslateSentenceStaleVersionDeleteAndSwitch(t *testing.T) {
	t.Run("transcript version", func(t *testing.T) {
		a, rec := retranslateApp(t, []string{"First line."}, []string{"旧一"})
		rec.reply = func(items []translate.Item) []string { return []string{"新译文"} }
		rec.during = func() { a.items[0].Episode.TranscriptVersion = "v2" }
		a.retranslateSentence("s0")
		if got := a.items[0].Episode.Segments[0].Translation; got != "旧一" {
			t.Fatalf("old version result was written: %q", got)
		}
		if len(a.tr.sentences) != 0 || len(a.tr.retranslations) != 0 || len(a.tr.cache) != 0 {
			t.Fatalf("old version left state: %+v", a.tr)
		}
	})

	t.Run("deleted episode", func(t *testing.T) {
		a, rec := retranslateApp(t, []string{"First line."}, []string{"旧一"})
		rec.reply = func(items []translate.Item) []string { return []string{"新译文"} }
		rec.during = func() { a.items = nil }
		a.retranslateSentence("s0")
		if len(a.tr.sentences) != 0 || len(a.tr.retranslations) != 0 || len(a.tr.cache) != 0 {
			t.Fatalf("deleted result left state: %+v", a.tr)
		}
	})

	t.Run("switch episode", func(t *testing.T) {
		a, rec := retranslateApp(t, []string{"First line."}, []string{"旧一"})
		second := study.Episode{ID: "ep2", TranscriptVersion: "v1", Segments: []study.Segment{{ID: "s0", Start: 0, End: 1, Text: "Other line.", Translation: "另一旧译"}}}
		a.items = append(a.items, libraryItemForTest(second))
		rec.reply = func(items []translate.Item) []string { return []string{"新译文"} }
		rec.during = func() { a.current = 1 }
		a.retranslateSentence("s0")
		if a.items[0].Episode.Segments[0].Translation != "新译文" || a.items[1].Episode.Segments[0].Translation != "另一旧译" {
			t.Fatalf("switch mixed episodes: %+v / %+v", a.items[0].Episode.Segments[0], a.items[1].Episode.Segments[0])
		}
		if a.sentenceRetranslation("s0") != nil {
			t.Fatal("undo from the old episode leaked into the open episode")
		}
	})
}

func libraryItemForTest(ep study.Episode) library.Item {
	return library.Item{Episode: ep, Session: study.Session{Mode: study.Watch, Rate: 1, SegmentID: "s0"}}
}

func TestRetranslateSentenceConflictsWithWholeEpisodeRetranslation(t *testing.T) {
	t.Run("whole retranslation wins over a running single retranslation", func(t *testing.T) {
		a, rec := retranslateApp(t, []string{"One.", "Two."}, []string{"旧一", "旧二"})
		var nested bool
		rec.reply = func(items []translate.Item) []string {
			out := make([]string, len(items))
			for i, item := range items {
				if len(items) == 1 {
					out[i] = "单:" + item.Text
				} else {
					out[i] = "全:" + item.Text
				}
			}
			return out
		}
		rec.during = func() {
			if !nested {
				nested = true
				a.retranslate("ep")
			}
		}
		a.retranslateSentence("s0")
		if len(rec.calls) != 2 {
			t.Fatalf("calls = %d", len(rec.calls))
		}
		for i, s := range a.items[0].Episode.Segments {
			if s.Translation != "全:"+s.Text {
				t.Fatalf("segment %d = %q, want whole retranslation", i, s.Translation)
			}
		}
		if len(a.tr.retranslations) != 0 {
			t.Fatalf("single undo survived whole retranslation: %v", a.tr.retranslations)
		}
	})

	t.Run("single action is ignored while whole retranslation runs", func(t *testing.T) {
		a, rec := retranslateApp(t, []string{"One.", "Two."}, []string{"旧一", "旧二"})
		var nested bool
		rec.during = func() {
			if !nested {
				nested = true
				a.retranslateSentence("s0")
			}
		}
		a.retranslate("ep")
		if len(rec.calls) != 1 {
			t.Fatalf("a single request ran during whole retranslation: %d calls", len(rec.calls))
		}
	})
}

func TestRetranslateOfflineCallbackRespectsUndoSwitchAndPaid(t *testing.T) {
	offline := func(t *testing.T) (*app, *recordingTranslator) {
		a, rec := retranslateApp(t, []string{"First line."}, []string{"旧一"})
		rec.reply = func(items []translate.Item) []string { return []string{"新译文"} }
		a.fakeTranslator = nil
		a.prov.settings = providers.Settings{Tasks: map[string]string{providers.TaskTranslate: offlineTranslationRef}}
		a.tools = tools.NewManager(t.TempDir())
		a.model.hasRuntime = func() bool { return true }
		a.model.running = true
		return a, rec
	}

	t.Run("duplicate while waiting and undo before callback", func(t *testing.T) {
		a, rec := offline(t)
		a.retranslateSentence("s0")
		a.retranslateSentence("s0")
		if len(a.model.after) != 1 || len(a.tr.sentences) != 1 || len(a.tr.retranslations) != 0 {
			t.Fatalf("offline pending state duplicated: after=%d sentences=%v undo=%v", len(a.model.after), a.tr.sentences, a.tr.retranslations)
		}
		a.undoRetranslateSentence("s0")
		if len(a.tr.sentences) != 0 || len(a.tr.retranslations) != 0 || a.items[0].Episode.Segments[0].Translation != "旧一" {
			t.Fatalf("undo did not clear offline pending: %+v", a.tr)
		}
		a.model.after[0]()
		if len(rec.calls) != 0 || len(a.tr.sentences) != 0 || len(a.tr.retranslations) != 0 || len(a.model.after) != 1 {
			t.Fatalf("late offline callback restarted work: calls=%d sentences=%v after=%d", len(rec.calls), a.tr.sentences, len(a.model.after))
		}
	})

	t.Run("switch and version changes drop the callback", func(t *testing.T) {
		a, _ := offline(t)
		second := study.Episode{ID: "ep2", TranscriptVersion: "v1", Segments: []study.Segment{{ID: "s0", Start: 0, End: 1, Text: "Other line.", Translation: "另一旧译"}}}
		a.items = append(a.items, libraryItemForTest(second))
		a.retranslateSentence("s0")
		cb := a.model.after[0]
		a.current = 1
		cb()
		if len(a.tr.sentences) != 0 || len(a.tr.retranslations) != 0 || len(a.model.after) != 1 || a.items[0].Episode.Segments[0].Translation != "旧一" {
			t.Fatalf("switched callback started work: %+v after=%d", a.tr, len(a.model.after))
		}

		b, _ := offline(t)
		b.retranslateSentence("s0")
		cb = b.model.after[0]
		b.items[0].Episode.TranscriptVersion = "v2"
		cb()
		if len(b.tr.sentences) != 0 || len(b.tr.retranslations) != 0 || b.items[0].Episode.Segments[0].Translation != "旧一" {
			t.Fatalf("old version callback started work: %+v", b.tr)
		}
	})

	t.Run("no automatic switch to a paid provider", func(t *testing.T) {
		a, rec := retranslateApp(t, []string{"First line."}, []string{"旧一"})
		rec.reply = func(items []translate.Item) []string { return []string{"新译文"} }
		a.fakeTranslator = nil
		a.prov.settings = providers.Settings{}
		a.tools = tools.NewManager(t.TempDir())
		a.model.hasRuntime = func() bool { return true }
		a.model.running = true
		a.retranslateSentence("s0")
		a.prov.settings = providers.Settings{
			Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: "http://127.0.0.1:1/v1", Models: []string{"m"}}},
			Default:   "p/m",
		}
		a.model.after[0]()
		if len(rec.calls) != 0 || len(a.tr.sentences) != 0 || len(a.tr.retranslations) != 0 || a.items[0].Episode.Segments[0].Translation != "旧一" {
			t.Fatalf("callback switched to paid work: calls=%d state=%+v translation=%q", len(rec.calls), a.tr, a.items[0].Episode.Segments[0].Translation)
		}
	})

	t.Run("refused download clears pending work", func(t *testing.T) {
		a, _ := retranslateApp(t, []string{"First line."}, []string{"旧一"})
		a.fakeTranslator = nil
		a.prov.settings = providers.Settings{}
		a.tools = tools.NewManager(t.TempDir())
		a.model.hasRuntime = func() bool { return true }
		a.retranslateSentence("s0")
		if a.componentAsk == nil || len(a.tr.sentences) != 1 || len(a.tr.retranslations) != 0 {
			t.Fatalf("setup expected a pending question: ask=%v state=%+v", a.componentAsk, a.tr)
		}
		a.answerComponent(false)
		if len(a.tr.sentences) != 0 || len(a.tr.retranslations) != 0 || a.items[0].Episode.Segments[0].Translation != "旧一" {
			t.Fatalf("refusal left pending work: %+v", a.tr)
		}
		a.retranslateSentence("s0")
		if a.componentAsk == nil || len(a.tr.sentences) != 1 {
			t.Fatalf("refusal blocked retry: ask=%v state=%+v", a.componentAsk, a.tr)
		}
	})
}

func TestRetranslateSentenceUndoOnlyAfterDifferentSuccess(t *testing.T) {
	t.Run("failure and same translation keep the earlier undo", func(t *testing.T) {
		a, rec := retranslateApp(t, []string{"First line."}, []string{"旧一"})
		rec.reply = func(items []translate.Item) []string { return []string{"新一"} }
		a.retranslateSentence("s0")
		record := a.sentenceRetranslation("s0")
		if record == nil || record.previous != "旧一" || record.result != "新一" {
			t.Fatalf("undo after success = %+v", record)
		}
		rec.err = errors.New("网络不可用")
		a.retranslateSentence("s0")
		record = a.sentenceRetranslation("s0")
		if record == nil || record.previous != "旧一" || record.result != "新一" {
			t.Fatalf("failure lost the earlier undo: %+v", record)
		}
		if got := a.items[0].Episode.Segments[0].Translation; got != "新一" || storedSegmentTranslation(t, a, "s0") != "新一" {
			t.Fatalf("failure changed the Chinese: %q", got)
		}
		rec.err = nil
		rec.reply = func(items []translate.Item) []string { return []string{"新一"} }
		a.retranslateSentence("s0")
		record = a.sentenceRetranslation("s0")
		if record == nil || record.previous != "旧一" || record.result != "新一" || len(a.tr.retranslations) != 1 {
			t.Fatalf("same translation replaced the earlier undo: %+v / %d", record, len(a.tr.retranslations))
		}
		rec.reply = func(items []translate.Item) []string { return []string{"新二"} }
		a.retranslateSentence("s0")
		record = a.sentenceRetranslation("s0")
		if record == nil || record.previous != "新一" || record.result != "新二" {
			t.Fatalf("a different success did not replace the undo: %+v", record)
		}
		a.undoRetranslateSentence("s0")
		if got := a.items[0].Episode.Segments[0].Translation; got != "新一" || storedSegmentTranslation(t, a, "s0") != "新一" {
			t.Fatalf("undo of the later success restored %q", got)
		}
	})

	t.Run("undo only matches the current translation", func(t *testing.T) {
		a, rec := retranslateApp(t, []string{"First line."}, []string{"旧一"})
		rec.reply = func(items []translate.Item) []string { return []string{"新一"} }
		a.retranslateSentence("s0")
		a.items[0].Episode.Segments[0].Translation = "外部译文"
		if a.sentenceRetranslation("s0") != nil {
			t.Fatal("an undo whose result is no longer shown must be invalid")
		}
		a.undoRetranslateSentence("s0")
		if got := a.items[0].Episode.Segments[0].Translation; got != "外部译文" {
			t.Fatalf("invalid undo changed the current Chinese: %q", got)
		}
	})

	t.Run("initial failure and same translation record no undo", func(t *testing.T) {
		a, rec := retranslateApp(t, []string{"First line."}, []string{"旧一"})
		rec.err = errors.New("网络不可用")
		a.retranslateSentence("s0")
		if a.sentenceRetranslation("s0") != nil || len(a.tr.retranslations) != 0 {
			t.Fatalf("a failed retranslation left an undo: %+v", a.tr.retranslations)
		}
		rec.err = nil
		rec.reply = func(items []translate.Item) []string { return []string{"旧一"} }
		a.retranslateSentence("s0")
		if a.sentenceRetranslation("s0") != nil || len(a.tr.retranslations) != 0 {
			t.Fatalf("the same translation left an undo: %+v", a.tr.retranslations)
		}
	})
}

func TestRetranslateSentenceSaveFailureKeepsChineseAndUndo(t *testing.T) {
	t.Run("replacement and undo keep state when saving fails", func(t *testing.T) {
		a, rec := retranslateApp(t, []string{"First line."}, []string{"旧一"})
		rec.reply = func(items []translate.Item) []string { return []string{"新一"} }
		a.retranslateSentence("s0")
		if err := a.store.Close(); err != nil {
			t.Fatal(err)
		}
		rec.reply = func(items []translate.Item) []string { return []string{"新二"} }
		a.retranslateSentence("s0")
		if got := a.items[0].Episode.Segments[0].Translation; got != "新一" {
			t.Fatalf("failed save changed the Chinese in memory: %q", got)
		}
		if !strings.Contains(a.err, "译文未保存") {
			t.Fatalf("failed save was not reported: %q", a.err)
		}
		record := a.sentenceRetranslation("s0")
		if record == nil || record.previous != "旧一" || record.result != "新一" {
			t.Fatalf("failed save lost the earlier undo: %+v", record)
		}
		if request := a.tr.sentences[sentenceRequestKey("ep", "v1", "s0")]; request == nil || request.err == "" || request.busy {
			t.Fatalf("failed save did not leave a retryable failure: %+v", request)
		}
		a.err = ""
		a.undoRetranslateSentence("s0")
		if got := a.items[0].Episode.Segments[0].Translation; got != "新一" {
			t.Fatalf("failed undo save changed the Chinese in memory: %q", got)
		}
		if !strings.Contains(a.err, "译文未保存") {
			t.Fatalf("failed undo save was not reported: %q", a.err)
		}
		if record = a.sentenceRetranslation("s0"); record == nil || record.previous != "旧一" || record.result != "新一" {
			t.Fatalf("failed undo save consumed the undo: %+v", record)
		}
	})

	t.Run("initial failed save changes nothing", func(t *testing.T) {
		a, rec := retranslateApp(t, []string{"First line."}, []string{"旧一"})
		if err := a.store.Close(); err != nil {
			t.Fatal(err)
		}
		rec.reply = func(items []translate.Item) []string { return []string{"新一"} }
		a.retranslateSentence("s0")
		if got := a.items[0].Episode.Segments[0].Translation; got != "旧一" {
			t.Fatalf("failed save changed the Chinese: %q", got)
		}
		if a.sentenceRetranslation("s0") != nil || len(a.tr.retranslations) != 0 || !strings.Contains(a.err, "译文未保存") {
			t.Fatalf("failed save left state or no feedback: %v, %q", a.tr.retranslations, a.err)
		}
	})
}

func TestRetranslateSentenceMenuStatesAndNonCurrentRow(t *testing.T) {
	t.Run("busy is disabled and conflict is disabled", func(t *testing.T) {
		a, rec := retranslateApp(t, []string{"First line."}, []string{"旧一"})
		key := sentenceRequestKey("ep", "v1", "s0")
		a.tr.sentences = map[string]*sentenceTranslation{key: {busy: true, retranslate: true, previous: "旧一"}}
		tt := newTester(a, 1340, 900)
		tt.Frame()
		openSentenceMoreMenu(t, tt, "s0")
		items := strings.Join(tt.Menu(), "|")
		if !strings.Contains(items, "重译中") || strings.Contains(items, "重新翻译本句") || !strings.Contains(items, "修正这句的断句") {
			t.Fatalf("busy menu = %q", items)
		}
		if err := tt.ChooseMenuItem("重译中"); err == nil || !strings.Contains(err.Error(), "disabled") {
			t.Fatalf("busy item must be disabled: %v", err)
		}
		tt.CloseMenu()

		b, recB := retranslateApp(t, []string{"First line."}, []string{"旧一"})
		b.tr.replace = map[string]int{"ep": 1}
		ttB := newTester(b, 1340, 900)
		ttB.Frame()
		openSentenceMoreMenu(t, ttB, "s0")
		itemsB := strings.Join(ttB.Menu(), "|")
		if !strings.Contains(itemsB, "重新翻译本句") || strings.Contains(itemsB, "重试翻译本句") {
			t.Fatalf("conflict menu = %q", itemsB)
		}
		if err := ttB.ChooseMenuItem("重新翻译本句"); err == nil || !strings.Contains(err.Error(), "disabled") {
			t.Fatalf("whole retranslation conflict must disable the action: %v", err)
		}
		ttB.CloseMenu()
		b.retranslateSentence("s0")
		if len(recB.calls) != 0 || len(rec.calls) != 0 {
			t.Fatalf("disabled actions started work: %d / %d", len(rec.calls), len(recB.calls))
		}
	})

	t.Run("non-current row shows its own failure and retry", func(t *testing.T) {
		a, rec := retranslateApp(t, []string{"First line.", "Second line."}, []string{"旧一", "旧二"})
		rec.err = errors.New("网络不可用")
		a.retranslateSentence("s1")
		tt := newTester(a, 1340, 900)
		tt.Frame()
		if !tt.HasText("重译失败") || !tt.HasText("旧二") {
			t.Fatalf("the failed row did not show its short status: %v", tt.Texts())
		}
		hoverSentence(t, tt, "s1")
		openSentenceMoreMenu(t, tt, "s1")
		items := strings.Join(tt.Menu(), "|")
		if !strings.Contains(items, "重试翻译本句") || !strings.Contains(items, "修正这句的断句") || strings.Contains(items, "撤销本次重译") {
			t.Fatalf("non-current failed menu = %q", items)
		}
		openSentenceMoreMenu(t, tt, "s0")
		items = strings.Join(tt.Menu(), "|")
		if !strings.Contains(items, "重新翻译本句") || strings.Contains(items, "重试翻译本句") {
			t.Fatalf("another row's menu shared the failure: %q", items)
		}
		tt.CloseMenu()
		hoverSentence(t, tt, "s1")
		openSentenceMoreMenu(t, tt, "s1")
		rec.err = nil
		rec.reply = func(items []translate.Item) []string { return []string{"新二"} }
		if err := tt.ChooseMenuItem("重试翻译本句"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(400 * time.Millisecond)
		if a.items[0].Episode.Segments[1].Translation != "新二" || storedSegmentTranslation(t, a, "s1") != "新二" || a.items[0].Episode.Segments[0].Translation != "旧一" {
			t.Fatalf("retry on the non-current row did not save only its sentence: %+v", a.items[0].Episode.Segments)
		}
		hoverSentence(t, tt, "s1")
		openSentenceMoreMenu(t, tt, "s1")
		if !strings.Contains(strings.Join(tt.Menu(), "|"), "撤销本次重译") {
			t.Fatalf("non-current row has no undo: %v", tt.Menu())
		}
		if err := tt.ChooseMenuItem("撤销本次重译"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.items[0].Episode.Segments[1].Translation != "旧二" || storedSegmentTranslation(t, a, "s1") != "旧二" {
			t.Fatal("undo on the non-current row did not restore the old Chinese")
		}
	})
}

func TestRetranslateSentenceHiddenDictationRowAndOfflineCallback(t *testing.T) {
	a, rec := retranslateApp(t, []string{"First line.", "Second line."}, []string{"旧一", "旧二"})
	a.items[0].Session.Mode = study.Dictation
	a.listening.AnswerMode = fullDictation
	a.revealed = false
	a.retranslateSentence("s0")
	a.retranslateSentence("s1")
	if len(rec.calls) != 0 || a.canRetranslateSentence("s0") || a.canRetranslateSentence("s1") {
		t.Fatalf("hidden dictation rows started work: calls=%d", len(rec.calls))
	}
	a.tr.retranslations = map[string]*sentenceRetranslation{
		sentenceRequestKey("ep", "v1", "s0"): {previous: "旧一", result: "旧一", text: "First line."},
	}
	if a.sentenceRetranslation("s0") != nil {
		t.Fatal("hidden dictation row exposed undo")
	}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	openSentenceMoreMenu(t, tt, "s0")
	items := strings.Join(tt.Menu(), "|")
	if strings.Contains(items, "重新翻译本句") || strings.Contains(items, "重试翻译本句") ||
		strings.Contains(items, "撤销本次重译") || !strings.Contains(items, "修正这句的断句") {
		t.Fatalf("hidden dictation menu = %q", items)
	}
	tt.CloseMenu()

	b, recB := retranslateApp(t, []string{"First line."}, []string{"旧一"})
	b.items[0].Session.Mode = study.Dictation
	b.listening.AnswerMode = fullDictation
	b.revealed = true
	b.fakeTranslator = nil
	b.prov.settings = providers.Settings{Tasks: map[string]string{providers.TaskTranslate: offlineTranslationRef}}
	b.tools = tools.NewManager(t.TempDir())
	b.model.hasRuntime = func() bool { return true }
	b.model.running = true
	b.retranslateSentence("s0")
	if len(b.model.after) != 1 {
		t.Fatalf("offline retranslation did not wait for its model: %d", len(b.model.after))
	}
	b.revealed = false
	b.model.after[0]()
	if len(recB.calls) != 0 || len(b.tr.sentences) != 0 || len(b.tr.retranslations) != 0 ||
		b.items[0].Episode.Segments[0].Translation != "旧一" || storedSegmentTranslation(t, b, "s0") != "旧一" {
		t.Fatalf("hidden offline callback started work or changed state: calls=%d state=%+v", len(recB.calls), b.tr)
	}
}

func TestRetranslateSentenceDownloadRefusalKeepsEarlierUndo(t *testing.T) {
	a, rec := retranslateApp(t, []string{"First line."}, []string{"旧一"})
	rec.reply = func(items []translate.Item) []string { return []string{"新一"} }
	a.retranslateSentence("s0")
	a.fakeTranslator = nil
	a.prov.settings = providers.Settings{}
	a.tools = tools.NewManager(t.TempDir())
	a.model.hasRuntime = func() bool { return true }
	a.retranslateSentence("s0")
	if a.componentAsk == nil {
		t.Fatalf("setup expected a download question: %+v", a.tr)
	}
	a.answerComponent(false)
	record := a.sentenceRetranslation("s0")
	if record == nil || record.previous != "旧一" || record.result != "新一" {
		t.Fatalf("refusing the download lost the earlier undo: %+v", record)
	}
	if len(a.tr.sentences) != 0 || a.items[0].Episode.Segments[0].Translation != "新一" ||
		storedSegmentTranslation(t, a, "s0") != "新一" {
		t.Fatalf("refusal left pending work or changed the Chinese: %+v", a.tr)
	}
}

func TestSentenceMoreMenuStaysOpenWhenPointerMovesToItem(t *testing.T) {
	for _, tc := range []struct {
		id   string
		seg  int
		text string
	}{{"s0", 0, "新:First line."}, {"s1", 1, "新:Second line."}} {
		t.Run(tc.id, func(t *testing.T) {
			a, rec := retranslateApp(t, []string{"First line.", "Second line."}, []string{"旧一", "旧二"})
			rec.reply = func(items []translate.Item) []string {
				out := make([]string, len(items))
				for i, item := range items {
					out[i] = "新:" + item.Text
				}
				return out
			}
			tt := newTester(a, 1340, 900)
			tt.Frame()
			hoverSentence(t, tt, tc.id)
			openSentenceMoreMenu(t, tt, tc.id)
			item, ok := tt.AccessByRole(ui.RoleMenuItem, "重新翻译本句")
			if !ok {
				t.Fatalf("the retranslate item is missing: %v", tt.Menu())
			}
			x, y := item.Bounds.X+item.Bounds.W/2, item.Bounds.Y+item.Bounds.H/2
			tt.Move(x, y)
			tt.Frame()
			if len(tt.Menu()) == 0 {
				t.Fatal("moving the pointer onto the menu closed it")
			}
			tt.ClickAt(x, y)
			tt.Frame()
			tt.Advance(400 * time.Millisecond)
			if len(rec.calls) != 1 || a.items[0].Episode.Segments[tc.seg].Translation != tc.text {
				t.Fatalf("menu item click did not retranslate: calls=%d translation=%q", len(rec.calls), a.items[0].Episode.Segments[tc.seg].Translation)
			}
		})
	}
}

func TestSentenceMoreMenuStaysOpenFromKeyboard(t *testing.T) {
	a, rec := retranslateApp(t, []string{"First line.", "Second line."}, []string{"旧一", "旧二"})
	rec.reply = func(items []translate.Item) []string { return []string{"新译文"} }
	tt := newTester(a, 1340, 900)
	tt.Frame()
	found := false
	for range 120 {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if tt.Focused("更多句子操作 s1") {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("keyboard could not reach the more button of the second sentence")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(tt.Menu()) == 0 {
		t.Fatal("opening the menu from the keyboard closed it")
	}
	if err := tt.ChooseMenuItem("重新翻译本句"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	if len(rec.calls) != 1 || a.items[0].Episode.Segments[1].Translation != "新译文" {
		t.Fatalf("keyboard menu choice did not retranslate: calls=%d translation=%q", len(rec.calls), a.items[0].Episode.Segments[1].Translation)
	}
}
