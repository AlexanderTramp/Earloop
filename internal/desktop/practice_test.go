package desktop

import (
	"image/png"
	"os"
	"reflect"
	"testing"

	"earloop/internal/speech"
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

func TestPracticeNewImportPersistsInitialSessionWithoutAutoplay(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	ep := practiceEpisode()
	a.applyOutcome(outcome{episodes: []importedEpisode{{episode: ep}}})
	session := persistedPracticeSession(t, a)
	if session.SegmentID != "a" || session.Position != 5 || session.Rate != 1 || session.Mode != study.Watch {
		t.Fatalf("initial session = %+v", session)
	}
	if a.page != pageStudy || a.playWhenReady || a.player != nil && a.player.Playing() {
		t.Fatal("new import must open directly, paused at the first sentence")
	}
}

func TestPracticeDuplicateImportsPreserveSavedSessions(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	ep := practiceEpisode()
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	session := study.Session{Mode: study.Dictation, Rate: .75, Loop: true, SegmentID: "c", Position: 73, Drafts: map[string]string{"c": "unfinished answer"}}
	if err := a.store.SaveSession(ep.ID, session); err != nil {
		t.Fatal(err)
	}
	// A different incoming transcript must not replace the identities the
	// saved drafts refer to.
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
}

func TestPracticeReopenRestoresPositionAndDrafts(t *testing.T) {
	a := practiceApp(t)
	a.seek(2, false)
	a.item().Session.Mode = study.Dictation
	a.item().Session.Rate = .75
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
}

func TestPracticeSentencesArrivingDuringTheEndScreenJoinTheEpisode(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	ep := practiceEpisode()
	ep.Segments = ep.Segments[:3]
	ep.Pending = &study.Pending{Done: 95, Total: 245, Language: "en"}
	// Keep this deterministic: no background worker is needed to apply chunks.
	a.closed = true
	a.applyOutcome(outcome{episodes: []importedEpisode{{episode: ep}}})
	a.closed = false
	a.showStudy()
	a.setMode(study.Dictation)
	a.seek(2, false)
	if a.advanceSentence(false) || !a.practice.Finished {
		t.Fatal("the last ready sentence must end the practice")
	}
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	for _, text := range []string{"已练完现有字幕", "后面的字幕还在准备，准备好后可以继续练习。"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q", text)
		}
	}
	a.appendRecognized(ep.ID, []byte("1\n00:01:35,000 --> 00:02:05,000\nA newly ready sentence.\n\n2\n00:02:05,000 --> 00:02:35,000\nAnother newly ready sentence.\n"), 155, false)
	if units := a.practiceUnits(); len(units) != 5 || !a.practice.Finished {
		t.Fatalf("appended sentences must join the page without leaving the end screen: %d units", len(units))
	}
	a.practice.Finished = false
	a.seek(2, false)
	if !a.advanceSentence(false) || a.index() != 3 || a.playWhenReady {
		t.Fatal("the practice must go on into the appended sentences without autoplay")
	}
}

func TestPracticeCompletionPausesTheRealPlayerIncludingEOF(t *testing.T) {
	for _, eof := range []bool{false, true} {
		t.Run(map[bool]string{false: "playing", true: "EOF"}[eof], func(t *testing.T) {
			a := docsApp(t)
			a.showStudy()
			a.setMode(study.Dictation)
			end := len(a.item().Episode.Segments) - 1
			until := a.item().Episode.Segments[end].End
			a.seek(end, false)
			a.player.Seek(seconds(until))
			if !eof {
				a.player.Play()
			}
			a.finishPractice()
			if a.player.Playing() || !a.practice.Finished || a.index() != end {
				t.Fatal("completion must pause the player at the last sentence, even after EOF")
			}
		})
	}
}

func TestPracticeCompletionAwardsNoMasteryAndReplays(t *testing.T) {
	a := practiceApp(t)
	a.setMode(study.Dictation)
	a.seek(7, false)
	if a.practiceFinished() {
		t.Fatal("finished before the last sentence was left")
	}
	a.finishPractice()
	if !a.practiceFinished() || a.index() != 7 || a.item().Session.Position != 245 {
		t.Fatalf("completion session %+v", a.item().Session)
	}
	if a.totalStars() != 0 || a.fractionOf(study.Watch) != 0 || a.fractionOf(study.Dictation) != 0 || a.fractionOf(study.Shadow) != 0 {
		t.Fatal("completion must not award progress or mastery")
	}
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	for _, text := range []string{"整集已听完", "再听一遍", "结束练习"} {
		if !tt.HasText(text) {
			t.Fatalf("missing completion action %q", text)
		}
	}
	a.replayPractice()
	if a.index() != 0 || a.practice.Finished {
		t.Fatal("replay must return to the first sentence and leave the end screen")
	}
}

func TestPracticeNextActionsRespectTheEndInEveryMode(t *testing.T) {
	modes := map[string]func(*app){
		"dictation": func(a *app) { a.setMode(study.Dictation) },
		"shadow":    func(a *app) { a.setMode(study.Shadow) },
		"blind":     func(a *app) { a.listening.Blind = blindHidden },
	}
	for name, enter := range modes {
		t.Run(name, func(t *testing.T) {
			a := practiceApp(t)
			enter(a)
			a.seek(6, false)
			if !a.advanceSentence(false) || a.index() != 7 || a.practice.Finished {
				t.Fatal("next must reach, not skip, the last sentence")
			}
			if a.advanceSentence(true) || a.index() != 7 || !a.practice.Finished || a.playWhenReady {
				t.Fatal("next at the last sentence must end the episode without autoplay")
			}
		})
	}
}

// Watching with captions follows the subtitle blocks: it has no end screen and
// the last block is the end.
func TestPracticeWatchingFollowsSubtitleBlocks(t *testing.T) {
	a := practiceApp(t)
	a.seek(6, false)
	if !a.advanceSentence(false) || a.index() != 7 || a.practicePositionLabel() != "8 / 8" {
		t.Fatal("watching must advance one subtitle block")
	}
	if a.advanceSentence(false) || a.practice.Finished || a.canAdvanceSentence() {
		t.Fatal("the last subtitle block has nothing after it, and no end screen")
	}
}

func TestPracticeDictationAndShadowNextButtonsFinishAtTheEnd(t *testing.T) {
	for _, mode := range []study.Mode{study.Dictation, study.Shadow} {
		t.Run(string(mode), func(t *testing.T) {
			a := practiceApp(t)
			a.item().Session.Mode = mode
			a.seek(7, false)
			grade := study.GradeDictation(a.segment().Text, a.segment().Text)
			label := "通过了，听下一句"
			view := a.dictationPrimary
			if mode == study.Dictation {
				a.listening.AnswerMode = fullDictation
				a.grade = &grade
			} else {
				speech := &study.Speech{}
				speech.Grade = grade
				a.shadow = shadow{stage: shadowDone, segmentID: a.segment().ID, speech: speech}
				view = func(c *ui.Context) { a.shadowNext(c, &a.shadow, primaryButton) }
			}
			label = "完成本集"
			tt := ui.NewTester(view, 600, 600)
			tt.Frame()
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			if a.index() != 7 || !a.practice.Finished || a.shadow.stage == shadowListening {
				t.Fatal("passing next must end the episode, not play or record another sentence")
			}
		})
	}
}

func TestPracticeExplicitSentenceAndABLoopsKeepTheirSemantics(t *testing.T) {
	a := practiceApp(t)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if err := tt.Click("单句循环"); err != nil {
		t.Fatal(err)
	}
	if !a.item().Session.Loop || a.practice.Finished {
		t.Fatal("the page must keep the explicit sentence loop and never finish the practice")
	}
	a.beginRange()
	if a.item().Session.Loop {
		t.Fatal("AB must replace the sentence loop with its own")
	}
	a.pickSentence(1)
	a.pickSentence(2)
	if !a.wrapRange(95) || a.index() != 1 || a.rng.state != rangeOn {
		t.Fatal("AB must continue to loop its selected complete sentences")
	}
}

func TestPracticeEndingTheEpisodeKeepsTheLastSentence(t *testing.T) {
	a := practiceApp(t)
	a.setMode(study.Dictation)
	a.seek(7, false)
	a.advanceSentence(false)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if err := tt.Click("结束练习"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.page != pageStudy || a.practice.Finished || a.index() != 7 {
		t.Fatal("ending the practice must keep the last sentence on the page")
	}
}

func TestPracticeScreenshot(t *testing.T) {
	path := os.Getenv("EARLOOP_PRACTICE_SCREENSHOT")
	if path == "" {
		t.Skip("EARLOOP_PRACTICE_SCREENSHOT is not set")
	}
	a := docsApp(t)
	a.page = pageStudy
	a.setMode(study.Dictation)
	a.seek(4, false)
	a.finishPractice()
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

func TestNarrationSessionOpensAtSlowerRateAndMigrationKeepsLaterChoices(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	ep := practiceEpisode()
	ep.Source = speech.NarrationSource
	ep.TranscriptVersion = "narration-v1"
	a.applyOutcome(outcome{episodes: []importedEpisode{{episode: ep, skipAutoTranslate: true}}})
	if got := persistedPracticeSession(t, a).Rate; got != narrationPlaybackRate {
		t.Fatalf("narration session rate = %v, want %v", got, narrationPlaybackRate)
	}

	// A narration session saved before this default moves once; ordinary
	// recordings keep their speed.
	b := newImportTestApp(t, podcastServer(t))
	legacy := practiceEpisode()
	legacy.ID, legacy.Source, legacy.TranscriptVersion = "legacy-narration", speech.NarrationSource, "legacy-v1"
	normal := practiceEpisode()
	normal.ID, normal.Source, normal.TranscriptVersion = "legacy-media", "本地文件", "legacy-media-v1"
	for _, item := range []struct {
		ep  study.Episode
		ses study.Session
	}{
		{legacy, study.Session{Mode: study.Watch, Rate: 1, SegmentID: "a"}},
		{normal, study.Session{Mode: study.Watch, Rate: 1, SegmentID: "a"}},
	} {
		if err := b.store.SaveEpisode(item.ep); err != nil {
			t.Fatal(err)
		}
		if err := b.store.SaveSession(item.ep.ID, item.ses); err != nil {
			t.Fatal(err)
		}
	}
	items, err := b.store.List()
	if err != nil {
		t.Fatal(err)
	}
	b.items = items
	b.migrateNarrationRates()
	items, err = b.store.List()
	if err != nil {
		t.Fatal(err)
	}
	b.items = items
	for _, item := range b.items {
		want := 1.0
		if item.Episode.ID == legacy.ID {
			want = narrationPlaybackRate
		}
		if item.Session.Rate != want {
			t.Fatalf("%s rate = %v, want %v", item.Episode.ID, item.Session.Rate, want)
		}
	}

	// After the one-time move, a speed the learner chooses is kept.
	for i := range b.items {
		if b.items[i].Episode.ID == legacy.ID {
			b.items[i].Session.Rate = 1
			if err := b.store.SaveSession(legacy.ID, b.items[i].Session); err != nil {
				t.Fatal(err)
			}
		}
	}
	b.migrateNarrationRates()
	items, err = b.store.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if item.Episode.ID == legacy.ID && item.Session.Rate != 1 {
			t.Fatalf("later speed choice was overwritten: %v", item.Session.Rate)
		}
	}
}
