package desktop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
)

// echoTranslator answers "中:<line>" and counts what it was asked.
type echoTranslator struct {
	calls int
	fail  error
}

func (e *echoTranslator) Translate(_ context.Context, lines []string) ([]string, error) {
	e.calls++
	if e.fail != nil {
		return nil, e.fail
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = "中:" + l
	}
	return out, nil
}

func translationApp(t *testing.T, n int, tr *echoTranslator) *app {
	t.Helper()
	a := newImportTestApp(t, podcastServer(t))
	ep := study.Episode{ID: "ep", Title: "Talk", TranscriptVersion: "v1"}
	for i := range n {
		ep.Segments = append(ep.Segments, study.Segment{ID: fmt.Sprintf("s%d", i), Start: float64(i), End: float64(i) + .9, Text: fmt.Sprintf("Line %d.", i)})
	}
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	items, err := a.store.List()
	if err != nil {
		t.Fatal(err)
	}
	a.items, a.fakeTranslator = items, tr
	return a
}

func TestEveryUntranslatedSentenceGetsChineseInBatchesAndIsSaved(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 45, tr)
	a.queueTranslation("ep")
	if tr.calls != 3 {
		t.Fatalf("45 sentences go in 3 batches of at most %d, got %d calls", translateBatch, tr.calls)
	}
	segments := a.items[0].Episode.Segments
	if segments[0].Translation != "中:Line 0." || segments[44].Translation != "中:Line 44." {
		t.Fatalf("translations missing: %q %q", segments[0].Translation, segments[44].Translation)
	}
	saved, _ := a.store.List()
	if saved[0].Episode.Segments[30].Translation != "中:Line 30." {
		t.Fatal("translations must be stored")
	}
	if a.tr.running || untranslated(saved[0].Episode) != 0 {
		t.Fatal("nothing should be left to do")
	}
	a.queueTranslation("ep")
	if tr.calls != 3 {
		t.Fatal("a fully translated episode is not sent again")
	}
}

func TestSentencesThatAlreadyHaveChineseAreKept(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 3, tr)
	a.items[0].Episode.Segments[1].Translation = "字幕文件里的译文"
	a.queueTranslation("ep")
	segments := a.items[0].Episode.Segments
	if segments[1].Translation != "字幕文件里的译文" || segments[0].Translation == "" || segments[2].Translation == "" {
		t.Fatalf("segments: %+v", segments)
	}
}

func TestTranslationFailureIsReportedAndWhatWasDoneStays(t *testing.T) {
	tr := &echoTranslator{fail: errors.New("429")}
	a := translationApp(t, 3, tr)
	a.queueTranslation("ep")
	if !strings.Contains(a.err, "中文翻译中断") || !strings.Contains(a.err, "429") || a.tr.running {
		t.Fatalf("err = %q, running = %v", a.err, a.tr.running)
	}
}

func TestImportedEpisodesAreTranslatedOnlyWhenTheSettingIsOn(t *testing.T) {
	for _, on := range []bool{true, false} {
		tr := &echoTranslator{}
		a := translationApp(t, 0, tr)
		a.items = nil
		a.prefs.AutoTranslate = on
		ep := study.Episode{ID: "new", Title: "New", TranscriptVersion: "v1", Segments: []study.Segment{{ID: "a", Start: 0, End: 1, Text: "Hello."}}}
		a.applyOutcome(outcome{episodes: []importedEpisode{{episode: ep}}})
		if got := tr.calls > 0; got != on {
			t.Fatalf("auto-translate %v: translator called = %v", on, got)
		}
		var found library.Item
		for _, it := range a.items {
			if it.Episode.ID == "new" {
				found = it
			}
		}
		if on && found.Episode.Segments[0].Translation != "中:Hello." {
			t.Fatalf("translation = %q", found.Episode.Segments[0].Translation)
		}
	}
}

func TestStudyPageOffersToTranslateAnEpisodeWithoutChinese(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 3, tr)
	a.current, a.page = 0, pageStudy
	a.subtitleView = subtitleBilingual
	a.items[0].Session = study.Session{Mode: study.Watch, Rate: 1, SegmentID: "s0"}
	tt := newTester(a, 1340, 900)
	if !tt.HasText("暂无译文") || !tt.HasText("翻译本句") || !tt.HasText("翻译全文") {
		t.Fatalf("the sentence must say it has no Chinese and offer both choices: %v", tt.Texts())
	}
	if tr.calls != 0 {
		t.Fatalf("nothing may be translated before the learner chooses: %d calls", tr.calls)
	}
	if err := tt.Click("双语"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("翻译全文"); err != nil {
		t.Fatal(err)
	}
	if tr.calls != 1 || untranslated(a.items[0].Episode) != 0 {
		t.Fatalf("calls = %d", tr.calls)
	}
	if a.translationIntent("ep") != intentFull {
		t.Fatal("a whole-episode request must be kept")
	}
	tt = newTester(a, 1340, 900)
	if tt.HasText("暂无译文") {
		t.Fatal("nothing is left to translate")
	}
}

func TestTranslationProgressFollowsTheEpisodeInTheTaskCentre(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := lookupApp(t)
			id := a.item().Episode.ID
			a.tr = translation{running: true, loading: true, episode: id, total: 5}
			a.tasksOpen = true
			tt := newTester(a, size[0], size[1])
			tt.Frame()
			if !tt.HasText("正在加载离线翻译模型") {
				t.Fatalf("the task centre should show model loading: %v", tt.Texts())
			}
			a.tr.loading, a.tr.done = false, 2
			tt.Frame()
			const progress = "已翻译 2 / 5 句"
			if !tt.HasText(progress) {
				t.Fatal("translation progress should replace loading once inference starts")
			}
			saveScreenshot(t, tt, "translation-progress-tasks-study", size)

			a.page = pageHome
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
			if !tt.HasText(progress) {
				t.Fatal("background translation progress should be visible while browsing")
			}
			if tt.HasText("翻译中 · 2 / 5 句") {
				t.Fatal("the subtitle menu is closed and its progress must not show")
			}
			a.tr.running = false
			tt.Frame()
			if tt.HasText(progress) {
				t.Fatal("a finished translation leaves the task centre")
			}
		})
	}
}
