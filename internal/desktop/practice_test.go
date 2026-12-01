package desktop

import (
	"image/png"
	"os"
	"reflect"
	"strings"
	"testing"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func practiceEpisode() study.Episode {
	ep := study.Episode{ID: "short-practice", Title: "Short practice", TranscriptVersion: "practice-v1"}
	for i, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		ep.Segments = append(ep.Segments, study.Segment{ID: id, Start: 5 + float64(i)*30, End: 35 + float64(i)*30, Text: "This is sentence " + id + "."})
	}
	return ep
}

func practiceApp(t *testing.T) *app {
	t.Helper()
	a := newImportTestApp(t, podcastServer(t))
	ep := practiceEpisode()
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	var err error
	if a.items, err = a.store.List(); err != nil {
		t.Fatal(err)
	}
	a.selectEpisode(0)
	a.showStudy()
	if !a.startPractice(0) {
		t.Fatal("could not start practice")
	}
	a.enterFocus()
	return a
}

func persistedPracticeSession(t *testing.T, a *app) study.Session {
	t.Helper()
	items, err := a.store.List()
	if err != nil || len(items) != 1 {
		t.Fatalf("stored items %v: %v", items, err)
	}
	return items[0].Session
}

func TestPracticeNewImportPersistsFirstReadyRangeWithoutAutoplay(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	ep := practiceEpisode()
	a.applyOutcome(outcome{episodes: []importedEpisode{{episode: ep}}})
	session := persistedPracticeSession(t, a)
	want := &study.PracticeRange{StartID: "a", EndID: "d"}
	if !reflect.DeepEqual(session.Practice, want) || session.SegmentID != "a" || session.Position != 5 || session.Rate != 1 || session.Mode != study.Watch {
		t.Fatalf("initial session = %+v", session)
	}
	if a.page != pageStudy || a.playWhenReady || a.player != nil && a.player.Playing() {
		t.Fatal("new import must open directly, paused at the first sentence")
	}
}

func TestPracticeDuplicateImportsPreserveLegacyAndActiveSessions(t *testing.T) {
	for _, active := range []bool{false, true} {
		t.Run(map[bool]string{false: "legacy", true: "short"}[active], func(t *testing.T) {
			a := newImportTestApp(t, podcastServer(t))
			ep := practiceEpisode()
			if err := a.store.SaveEpisode(ep); err != nil {
				t.Fatal(err)
			}
			session := study.Session{Mode: study.Dictation, Rate: .75, Loop: true, SegmentID: "c", Position: 73, Drafts: map[string]string{"c": "unfinished answer"}}
			if active {
				session.Practice = &study.PracticeRange{StartID: "b", EndID: "e", Completed: true}
			}
			if err := a.store.SaveSession(ep.ID, session); err != nil {
				t.Fatal(err)
			}
			// A different incoming transcript must not replace the identities the
			// saved drafts and range refer to.
			incoming := ep
			incoming.TranscriptVersion = "replacement"
			incoming.Segments = []study.Segment{{ID: "replacement", Start: 0, End: 1, Text: "Not the saved transcript."}}
			a.applyOutcome(outcome{episodes: []importedEpisode{{episode: incoming}}})
			if got := persistedPracticeSession(t, a); !reflect.DeepEqual(got, session) {
				t.Fatalf("reimport changed session: got %+v, want %+v", got, session)
			}
			if a.item().Episode.TranscriptVersion != ep.TranscriptVersion || !reflect.DeepEqual(a.item().Episode.Segments, ep.Segments) || a.answer != "unfinished answer" {
				t.Fatal("reimport lost the original transcript or draft")
			}
		})
	}
}

func TestPracticeReopenRestoresFrozenRangePositionAndDrafts(t *testing.T) {
	for _, completed := range []bool{false, true} {
		t.Run(map[bool]string{false: "unfinished", true: "completed"}[completed], func(t *testing.T) {
			a := practiceApp(t)
			a.seek(2, false)
			a.item().Session.Mode = study.Dictation
			a.item().Session.Rate = .75
			a.item().Session.Practice.Completed = completed
			a.answer = "my unfinished sentence"
			if err := a.save(); err != nil {
				t.Fatal(err)
			}
			before := persistedPracticeSession(t, a)
			a.current = -1
			var err error
			if a.items, err = a.store.List(); err != nil {
				t.Fatal(err)
			}
			a.selectEpisode(0)
			if !reflect.DeepEqual(a.item().Session, before) || a.answer != "my unfinished sentence" || a.index() != 2 || a.playWhenReady {
				t.Fatalf("restored session %+v, answer %q", a.item().Session, a.answer)
			}
			if start, end, ok := a.practiceBounds(); !ok || start != 0 || end != 3 {
				t.Fatalf("restored bounds %d..%d, %v", start, end, ok)
			}
		})
	}
}

func TestPracticeReadyNinetySecondsFreezesAcrossPendingAppend(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	ep := practiceEpisode()
	ep.Segments = ep.Segments[:3]
	ep.Pending = &study.Pending{Done: 95, Total: 245, Language: "en"}
	// Keep this deterministic: no background worker is needed to apply chunks.
	a.closed = true
	a.applyOutcome(outcome{episodes: []importedEpisode{{episode: ep}}})
	a.closed = false
	before := *a.item().Session.Practice
	if before.StartID != "a" || before.EndID != "c" {
		t.Fatalf("ready range %+v", before)
	}
	a.enterFocus()
	a.seek(2, false)
	if a.advanceSentence(false) || !a.item().Session.Practice.Completed {
		t.Fatal("last ready sentence must end the range")
	}
	position, selected := a.item().Session.Position, a.item().Session.SegmentID
	if a.nextPractice() || a.item().Session.Position != position || a.item().Session.SegmentID != selected || !strings.Contains(a.notice, "准备中") {
		t.Fatal("pending next must retain the completed range and selection")
	}
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	for _, text := range []string{"专注练习", "本段第 3 / 3 句", "本段已听完", "下一段字幕准备中，可以先再听本段。"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q", text)
		}
	}
	a.appendRecognized(ep.ID, []byte("1\n00:01:35,000 --> 00:02:05,000\nA newly ready sentence.\n\n2\n00:02:05,000 --> 00:02:35,000\nAnother newly ready sentence.\n"), 155, false)
	if a.item().Session.Practice.StartID != before.StartID || a.item().Session.Practice.EndID != before.EndID {
		t.Fatal("appending subtitles extended a frozen range")
	}
	if !a.nextPractice() || a.index() != 3 || a.item().Session.Practice.StartID != a.item().Episode.Segments[3].ID || a.item().Session.Practice.Completed || a.playWhenReady {
		t.Fatal("the next range must begin at the first appended sentence without autoplay")
	}
	if start, end, ok := a.practiceBounds(); !ok || start != 3 || end != 4 {
		t.Fatalf("next ready bounds %d..%d, %v", start, end, ok)
	}
	stored := persistedPracticeSession(t, a)
	if !reflect.DeepEqual(stored.Practice, a.item().Session.Practice) {
		t.Fatal("next range was not persisted")
	}
}

func TestPracticeAppendDoesNotExtendAnUnfinishedReadyRange(t *testing.T) {
	a := practiceApp(t)
	item := a.item()
	item.Episode.Segments = item.Episode.Segments[:3]
	item.Episode.Pending = &study.Pending{Done: 95, Total: 245, Language: "en"}
	if !a.startPractice(0) {
		t.Fatal("could not start the ready ninety seconds")
	}
	a.seek(1, false)
	a.answer = "an unfinished draft"
	before := *item.Session.Practice
	a.appendRecognized(item.Episode.ID, []byte("1\n00:01:35,000 --> 00:02:05,000\nA newly ready sentence.\n"), 125, false)
	if *item.Session.Practice != before || a.index() != 1 || a.answer != "an unfinished draft" || len(item.Episode.Segments) != 4 {
		t.Fatal("background append changed the range, selection or draft")
	}
	if end := item.Episode.Segments[2].End; !a.finishPracticeAt(end) || a.index() != 2 {
		t.Fatal("the old frozen end must still stop watching")
	}
}

func TestPracticeCompletionPausesTheRealPlayerIncludingEOF(t *testing.T) {
	for _, eof := range []bool{false, true} {
		t.Run(map[bool]string{false: "playing", true: "EOF"}[eof], func(t *testing.T) {
			a := docsApp(t)
			end, until := 1, 9.
			if eof {
				end, until = 4, 27
			}
			a.item().Session.Practice = &study.PracticeRange{StartID: "1", EndID: a.item().Episode.Segments[end].ID}
			a.enterFocus()
			a.seek(end, false)
			a.player.Seek(seconds(until))
			if !eof {
				a.player.Play()
			}
			if !a.finishPracticeAt(until) || a.player.Playing() || !a.item().Session.Practice.Completed || a.index() != end {
				t.Fatal("completion must pause the player at the frozen last sentence, even after EOF")
			}
		})
	}
}

func TestPracticeNaturalWatchingStopsAtEndWithoutMastery(t *testing.T) {
	a := practiceApp(t)
	if a.finishPracticeAt(124.99) {
		t.Fatal("completed before the actual end")
	}
	if !a.finishPracticeAt(125) || !a.item().Session.Practice.Completed || a.index() != 3 || a.item().Session.Position != 125 {
		t.Fatalf("natural completion session %+v", a.item().Session)
	}
	if !persistedPracticeSession(t, a).Practice.Completed {
		t.Fatal("completion was not saved")
	}
	if a.totalStars() != 0 || a.fractionOf(study.Watch) != 0 || a.fractionOf(study.Dictation) != 0 || a.fractionOf(study.Shadow) != 0 {
		t.Fatal("listening completion must not award progress or mastery")
	}
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	for _, text := range []string{"本段已听完", "再听一遍", "继续下一段", "结束练习"} {
		if !tt.HasText(text) {
			t.Fatalf("missing completion action %q", text)
		}
	}
	a.replayPractice()
	if a.index() != 0 || a.item().Session.Practice.Completed || persistedPracticeSession(t, a).Practice.Completed {
		t.Fatal("replay must return to the frozen start and reset only completion")
	}
}

func TestPracticeNextActionsRespectEndInEveryMode(t *testing.T) {
	for _, mode := range []study.Mode{study.Watch, study.Dictation, study.Shadow} {
		t.Run(string(mode), func(t *testing.T) {
			a := practiceApp(t)
			a.item().Session.Mode = mode
			a.seek(2, false)
			if !a.advanceSentence(false) || a.index() != 3 || a.item().Session.Practice.Completed {
				t.Fatal("next must reach, not skip, the last sentence")
			}
			if a.advanceSentence(true) || a.index() != 3 || !a.item().Session.Practice.Completed {
				t.Fatal("next must complete rather than enter the next range")
			}
			if !a.nextPractice() || a.index() != 4 || a.item().Session.Practice.StartID != "e" || a.item().Session.Practice.EndID != "h" || a.playWhenReady {
				t.Fatal("next range must neither skip nor repeat a sentence or autoplay")
			}
			a.seek(7, false)
			a.advanceSentence(false)
			before := *a.item().Session.Practice
			if a.nextPractice() || *a.item().Session.Practice != before || a.index() != 7 {
				t.Fatal("EOF must preserve the last range, not restart it")
			}
		})
	}
}

func TestPracticeDictationAndShadowNextButtonsStopAtRangeEnd(t *testing.T) {
	for _, mode := range []study.Mode{study.Dictation, study.Shadow} {
		t.Run(string(mode), func(t *testing.T) {
			a := practiceApp(t)
			a.item().Session.Mode = mode
			a.seek(3, false)
			grade := study.GradeDictation(a.segment().Text, a.segment().Text)
			label := "通过了，听下一句"
			view := a.dictationPrimary
			if mode == study.Dictation {
				a.grade = &grade
			} else {
				speech := &study.Speech{}
				speech.Grade = grade
				a.shadow = shadow{stage: shadowDone, segmentID: a.segment().ID, speech: speech}
				label = "读对了，跟读下一句"
				view = func(c *ui.Context) { a.shadowNext(c, &a.shadow, primaryButton) }
			}
			tt := ui.NewTester(view, 600, 600)
			tt.Frame()
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			if a.index() != 3 || !a.item().Session.Practice.Completed || a.shadow.stage == shadowListening {
				t.Fatal("passing next must not play or record the next range")
			}
		})
	}
}

func TestPracticeContextBrowsingDoesNotReselectOrComplete(t *testing.T) {
	a := practiceApp(t)
	before := *a.item().Session.Practice
	a.answer = "draft inside range"
	a.seek(6, false)
	if a.finishPracticeAt(215) || *a.item().Session.Practice != before || a.item().Session.Drafts["a"] != "draft inside range" {
		t.Fatal("context browsing changed or completed the range, or lost its draft")
	}
	if !a.advanceSentence(false) || a.index() != 7 || *a.item().Session.Practice != before {
		t.Fatal("context outside the range must remain accessible")
	}
	a.seek(1, false)
	if !a.finishPracticeAt(125) || !a.item().Session.Practice.Completed {
		t.Fatal("returning inside the range must restore its listening boundary")
	}
}

func TestPracticeExplicitSentenceAndABLoopsKeepTheirSemantics(t *testing.T) {
	a := practiceApp(t)
	before := *a.item().Session.Practice
	a.exitFocus()
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if err := tt.Click("单句循环"); err != nil {
		t.Fatal(err)
	}
	if !a.item().Session.Loop || a.finishPracticeAt(125) || a.item().Session.Practice.Completed {
		t.Fatal("short practice must not swallow the explicit sentence loop")
	}
	a.beginRange()
	if a.item().Session.Practice == nil || *a.item().Session.Practice != before || a.item().Session.Loop || *persistedPracticeSession(t, a).Practice != before {
		t.Fatal("AB must preserve the saved focus range while keeping its own loop")
	}
	a.pickSentence(1)
	a.pickSentence(2)
	if !a.wrapRange(95) || a.index() != 1 || a.rng.state != rangeOn {
		t.Fatal("AB must continue to loop its selected complete sentences")
	}
}

func TestPracticeWholeEpisodeExitAndReselection(t *testing.T) {
	a := practiceApp(t)
	a.seek(2, false)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if err := tt.Click("普通"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageStudy || a.item().Session.Practice == nil || persistedPracticeSession(t, a).Practice == nil || a.index() != 2 || a.finishPracticeAt(245) {
		t.Fatal("whole-episode exit must preserve position and the saved range")
	}
	if !a.startPractice(a.index()) {
		t.Fatal("explicit range selection failed")
	}
	a.enterFocus()
	if a.item().Session.Practice.StartID != "c" || a.item().Session.Practice.EndID != "f" || a.index() != 2 {
		t.Fatal("explicit reselection must begin at the selected sentence")
	}
	a.seek(5, false)
	a.advanceSentence(false)
	tt.Frame()
	if err := tt.Click("结束练习"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageStudy || a.item().Session.Practice == nil || a.index() != 5 || !a.advanceSentence(false) || a.index() != 6 {
		t.Fatal("completion exit must preserve the range and allow the next whole-episode sentence")
	}
}

func TestPracticeScreenshot(t *testing.T) {
	path := os.Getenv("EARLOOP_PRACTICE_SCREENSHOT")
	if path == "" {
		t.Skip("EARLOOP_PRACTICE_SCREENSHOT is not set")
	}
	a := docsApp(t)
	a.page = pageStudy
	a.item().Session.Practice = &study.PracticeRange{StartID: "1", EndID: "5"}
	a.enterFocus()
	a.seek(4, false)
	a.finishPracticeAt(27)
	tt := ui.NewTester(a.view, 1340, 900)
	for range 3 {
		tt.Frame()
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
