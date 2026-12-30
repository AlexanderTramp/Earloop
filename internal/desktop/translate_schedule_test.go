package desktop

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"earloop/internal/providers"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func numbered(n int) []translationLine {
	lines := make([]translationLine, n)
	for i := range lines {
		lines[i] = translationLine{index: i, id: fmt.Sprintf("s%d", i), text: fmt.Sprintf("Line %d.", i)}
	}
	return lines
}

func TestTranslationsStartWithTheCurrentSentenceThenTheRound(t *testing.T) {
	lines, done := numbered(40), make([]bool, 40)
	f := translationFocus{current: 12, roundFirst: 10, roundLast: 14, visibleFirst: -1, visibleLast: -1}
	batch := nextTranslations(lines, done, f, 20)
	if len(batch) != urgentBatch || batch[0] != 12 {
		t.Fatalf("the current sentence leads a small batch: %v", batch)
	}
	for _, p := range batch {
		done[p] = true
	}
	if batch = nextTranslations(lines, done, f, 20); batch[0] != 10 {
		t.Fatalf("the rest of the round follows: %v", batch)
	}
}

func TestTranslationsGoForwardFromTheLearnerBeforeTheSentencesBehind(t *testing.T) {
	lines, done := numbered(60), make([]bool, 60)
	for i := 20; i <= 30; i++ {
		done[i] = true
	}
	f := translationFocus{current: 20, roundFirst: -1, roundLast: -1, visibleFirst: -1, visibleLast: -1}
	if batch := nextTranslations(lines, done, f, 20); batch[0] != 31 {
		t.Fatalf("what lies ahead comes before what lies behind: %v", batch)
	}
	if batch := nextTranslations(lines, make([]bool, 60), translationFocus{-1, -1, -1, -1, -1}, 20); batch[0] != 0 || len(batch) != 20 {
		t.Fatalf("without a learner the episode goes in order: %v", batch)
	}
	for i := range done {
		done[i] = true
	}
	if nextTranslations(lines, done, f, 20) != nil {
		t.Fatal("nothing is left")
	}
}

func TestARepeatedLineOfABatchIsAskedOnce(t *testing.T) {
	t.Setenv(translateContextEnv, "")
	a, rec := contextTranslationApp(t, []string{"Hi.", "Bye.", "Hi."})
	a.translateFull("ep")
	if len(rec.calls) != 1 || len(rec.calls[0].items) != 2 {
		t.Fatalf("a repeated line in one batch must be asked once: %+v", rec.calls)
	}
	if rec.calls[0].items[0].Text != "Hi." || rec.calls[0].items[1].Text != "Bye." {
		t.Fatalf("unique lines sent = %+v", rec.calls[0].items)
	}
	if a.items[0].Episode.Segments[0].Translation != "中:Hi." || a.items[0].Episode.Segments[2].Translation != "中:Hi." {
		t.Fatalf("the repeated line must fill both sentences: %+v", a.items[0].Episode.Segments)
	}
}

func TestAWholeEpisodeRequestSurvivesAFailureAndARestart(t *testing.T) {
	tr := &echoTranslator{fail: errors.New("网络不可用")}
	a := translationApp(t, 4, tr)
	a.translateFull("ep")
	if untranslated(a.items[0].Episode) != 4 || a.failureOf(failureKey{taskTranslate, "ep"}) == nil {
		t.Fatalf("a failure is kept, with nothing translated: %+v", a.failures)
	}
	if a.translationIntent("ep") != intentFull {
		t.Fatal("the request must outlive the failure")
	}
	tr.fail = nil
	a.tr, a.failures = translation{}, nil // a restart: only the store is left
	a.resumeTranslations()
	if untranslated(a.items[0].Episode) != 0 {
		t.Fatal("a restart must go on with the request")
	}
}

func TestSentencesMadeLaterJoinAWholeEpisodeRequest(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 2, tr)
	a.translateFull("ep")
	a.items[0].Episode.Segments = append(a.items[0].Episode.Segments, study.Segment{ID: "late", Start: 9, End: 10, Text: "Late line."})
	a.resumeTranslations()
	if untranslated(a.items[0].Episode) != 0 || a.items[0].Episode.Segments[2].Translation != "中:Late line." {
		t.Fatalf("a sentence generated later must be translated: %+v", a.items[0].Episode.Segments)
	}
}

func TestPausedTranslationStaysPausedUntilResumed(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 3, tr)
	a.pauseTranslation("ep")
	a.queueTranslation("ep")
	if tr.calls != 0 || a.translationIntent("ep") == intentFull {
		t.Fatalf("a paused episode is not translated: %d calls", tr.calls)
	}
	a.resumeTranslation("ep")
	if untranslated(a.items[0].Episode) != 0 || a.tr.paused["ep"] {
		t.Fatal("resume must finish the episode")
	}
}

func TestRetranslatingKeepsTheOldChineseUntilTheNewArrives(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 2, tr)
	a.translateFull("ep")
	a.items[0].Episode.Segments[0].Translation = "旧译文"
	tr.fail = errors.New("额度已用完")
	a.retranslate("ep")
	if got := a.items[0].Episode.Segments[0].Translation; got != "旧译文" {
		t.Fatalf("a failed re-translation lost the old Chinese: %q", got)
	}
	tr.fail = nil
	a.translateFull("ep")
	if got := a.items[0].Episode.Segments[0].Translation; got != "中:Line 0." {
		t.Fatalf("the new Chinese replaces the old: %q", got)
	}
}

func TestTranslationOfOneSentenceIsCachedAndNotRepeated(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 2, tr)
	a.current, a.page = 0, pageStudy
	a.translateSentence("s0")
	a.translateSentence("s0")
	if tr.calls != 1 || a.items[0].Episode.Segments[0].Translation == "" || a.items[0].Episode.Segments[1].Translation != "" {
		t.Fatalf("one sentence, once: %d calls", tr.calls)
	}
}

func TestSentenceStateFollowsTheRequest(t *testing.T) {
	tr := &echoTranslator{fail: errors.New("offline")}
	a := translationApp(t, 2, tr)
	a.current, a.page = 0, pageStudy
	s := a.items[0].Episode.Segments[0]
	if a.sentenceState(s) != translationWanted {
		t.Fatal("nobody asked yet")
	}
	a.translateSentence("s0")
	if a.sentenceState(s) != translationFailed {
		t.Fatal("a failed request offers a retry")
	}
	a.pauseTranslation("ep")
	a.tr.sentences = nil
	if a.sentenceState(s) != translationStopped {
		t.Fatal("a stopped episode says so")
	}
}

func TestBlindListeningNeverShowsOrStartsATranslation(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 2, tr)
	a.current, a.page = 0, pageStudy
	a.items[0].Session = study.Session{Mode: study.Watch, Rate: 1, SegmentID: "s0"}
	a.listening.Blind = blindHints
	a.translateSentence("s0")
	if tr.calls != 0 {
		t.Fatal("a sentence the learner has not heard yet must not be translated: the Chinese gives it away")
	}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		tt := newTester(a, size[0], size[1])
		if tt.HasText("翻译本句") || tt.HasText("暂无译文") || tt.HasText("Line 0.") {
			t.Fatalf("blind listening shows nothing of the sentence or its translation: %v", tt.Texts())
		}
	}
}

func TestAutomaticTranslationOnlyAsksThroughTheFreeModel(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 2, tr)
	a.current, a.page = 0, pageStudy
	a.prefs.AutoTranslate = true
	a.watchTranslationNeed()
	if tr.calls != 0 {
		t.Fatal("a configured provider is paid for by the request: the learner chooses")
	}
}

func TestOfflineAutoTranslationPrewarmsInOriginalSubtitleMode(t *testing.T) {
	a := translationApp(t, 2, nil)
	a.prov.settings = providers.Settings{Tasks: map[string]string{providers.TaskTranslate: offlineTranslationRef}}
	installModel(t, a)
	a.current, a.page = 0, pageStudy
	a.items[0].Session = study.Session{Mode: study.Watch, Rate: 1, SegmentID: "s0"}
	a.prefs.AutoTranslate = true
	// Hold execution of translateNext so the test observes queueing without needing the native offline runtime.
	a.tr.running = true
	a.tr.episode = "other"

	// Hidden captions and blind listening do not trigger background pre-translation.
	a.subtitleView = subtitleHidden
	a.watchTranslationNeed()
	if a.tr.autoAsked["ep"] || len(a.tr.queue) != 0 {
		t.Fatalf("hidden subtitles triggered auto-translation: asked=%v queue=%v", a.tr.autoAsked["ep"], a.tr.queue)
	}
	a.subtitleView = subtitleOriginal
	a.listening.Blind = blindHints
	a.watchTranslationNeed()
	if a.tr.autoAsked["ep"] || len(a.tr.queue) != 0 {
		t.Fatalf("blind listening triggered auto-translation: asked=%v queue=%v", a.tr.autoAsked["ep"], a.tr.queue)
	}

	// Default 原文 mode pre-translates quietly through the free offline model.
	a.listening.Blind = blindOff
	a.watchTranslationNeed()
	if !a.tr.autoAsked["ep"] || len(a.tr.queue) != 1 || a.tr.queue[0] != "ep" {
		t.Fatalf("原文 mode must queue offline pre-translation: asked=%v queue=%v", a.tr.autoAsked["ep"], a.tr.queue)
	}
}

func TestBilingualMaterialNeedsNoModelAndShowsNoTranslationControls(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 3, tr)
	for i := range a.items[0].Episode.Segments {
		a.items[0].Episode.Segments[i].Translation = fmt.Sprintf("第 %d 行。", i)
	}
	a.current, a.page = 0, pageStudy
	a.subtitleView = subtitleBilingual
	a.prefs.AutoTranslate = true
	a.watchTranslationNeed()
	tt := newTester(a, 1340, 900)
	tt.Frame()
	studyClick(t, tt, "双语")
	for _, absent := range []string{"翻译本句", "暂无译文", "继续翻译", "重试翻译"} {
		if tt.HasText(absent) {
			t.Fatalf("a bilingual episode offers no %q", absent)
		}
	}
	if tr.calls != 0 || len(a.taskGroups()) != 0 || len(a.failures) != 0 || len(a.tr.queue) != 0 {
		t.Fatalf("nothing is asked, queued or kept: %d calls, %d tasks", tr.calls, len(a.taskGroups()))
	}
}

// mainCaptionY is where the English line of the practice column stands, apart
// from the same sentence in the list.
func mainCaptionY(tt *ui.Tester, text string, width int) (float32, bool) {
	for _, info := range tt.AccessAll() {
		if info.Name == text && info.Bounds.X < float32(width)*.6 && info.Bounds.H > 0 {
			return info.Bounds.Y, true
		}
	}
	return 0, false
}

func TestTranslationArrivesWithoutMovingTheEnglish(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 3, tr)
	a.current, a.page = 0, pageStudy
	a.subtitleView = subtitleBilingual
	a.items[0].Session = study.Session{Mode: study.Watch, Rate: 1, SegmentID: "s0"}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for i := range a.items[0].Episode.Segments {
			a.items[0].Episode.Segments[i].Translation = ""
		}
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		tt.Advance(400 * time.Millisecond)
		before, ok := mainCaptionY(tt, "Line 0.", size[0])
		if !ok || !tt.HasText("暂无译文") {
			t.Fatalf("%v: the line says it has no Chinese: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "translation-wanted", size)
		studyClick(t, tt, "翻译本句")
		tt.Advance(400 * time.Millisecond)
		after, ok := mainCaptionY(tt, "Line 0.", size[0])
		if !ok || !tt.HasText("中:Line 0.") || tt.HasText("暂无译文") {
			t.Fatalf("%v: the Chinese replaces the state line: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "translation-arrived", size)
		if before != after {
			t.Fatalf("%v: the English moved from %v to %v", size, before, after)
		}
		saveScreenshot(t, tt, "translation-arrived", size)
	}
}

func TestTranslationStateOfAFailedSentenceOffersRetryInPlace(t *testing.T) {
	tr := &echoTranslator{fail: errors.New("额度已用完")}
	a := translationApp(t, 2, tr)
	a.subtitleView = subtitleBilingual
	a.current, a.page = 0, pageStudy
	a.items[0].Session = study.Session{Mode: study.Watch, Rate: 1, SegmentID: "s0"}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	studyClick(t, tt, "翻译本句")
	tt.Frame()
	if !tt.HasText("翻译失败") || !tt.HasText("Line 0.") {
		t.Fatalf("a failure is said in place and the original stays: %v", tt.Texts())
	}
	saveScreenshot(t, tt, "translation-failed", [2]int{1340, 900})
	tr.fail = nil
	studyClick(t, tt, "重试")
	tt.Frame()
	if !tt.HasText("中:Line 0.") {
		t.Fatalf("retry must translate: %v", tt.Texts())
	}
}

func TestDraftsSurviveIncomingSubtitlesAndTranslations(t *testing.T) {
	a := partialApp(t)
	a.items[0].Session.Mode = study.Dictation
	a.items[0].Session.Drafts = map[string]string{"2": "half typed"}
	a.answer, a.draftID = "half typed", "2"
	ep := a.items[0].Episode
	a.applyRecognized(ep.ID, ep.TranscriptVersion, srtAt(20, "A later line."), 20, 24, false)
	a.applyTranslations(ep.ID, ep.TranscriptVersion, []string{"2"}, []string{"第二句"})
	if a.answer != "half typed" || a.item().Session.Drafts["2"] != "half typed" {
		t.Fatalf("an answer in progress must survive: %q %v", a.answer, a.item().Session.Drafts)
	}
}
