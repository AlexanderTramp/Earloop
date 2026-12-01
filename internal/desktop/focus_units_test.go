package desktop

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"earloop/internal/progress"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func completeSentenceApp(t *testing.T) *app {
	t.Helper()
	a := focusTransportApp(t)
	a.exitFocus()
	ep := a.item().Episode
	ep.SubtitleSource = "自动转写（Whisper base.en）"
	ep.TranscriptVersion = "existing-asr-v1"
	ep.Segments = nil
	texts := []string{"Yes.", "Although the team", "had been working", "on the new design", "for nearly six months,", "we still needed", "another week to finish.", "Thank you.", "We can start now."}
	for i, text := range texts {
		ep.Segments = append(ep.Segments, study.Segment{ID: fmt.Sprintf("asr-%d", i), Start: float64(i) * 2.1, End: float64(i)*2.1 + 2, Text: text, Translation: fmt.Sprintf("原始译文%d", i)})
	}
	a.item().Episode = ep
	a.item().Session = study.Session{Mode: study.Watch, Rate: 1, SegmentID: "asr-3", Position: 6.8,
		Practice: &study.PracticeRange{StartID: "asr-2", EndID: "asr-4", Started: true},
		Drafts:   map[string]string{"asr-3": "old raw draft", "asr-7": "another old draft"}}
	a.draftID = ""
	a.loadDraft()
	a.player.Seek(seconds(6.8))
	a.seekSettles = time.Time{}
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveSession(ep.ID, a.item().Session); err != nil {
		t.Fatal(err)
	}
	if err := a.store.Bookmark(ep, "asr-3", true); err != nil {
		t.Fatal(err)
	}
	a.bookmarks = map[string]bool{"asr-3": true}
	record := progress.Record{Length: 27, Watched: []progress.Span{{From: 0, To: 2}}, Shadowed: map[string]bool{"asr-0": true}, Dictated: map[string]bool{"asr-7": true}}
	if err := a.store.SaveRecord(ep.ID, record); err != nil {
		t.Fatal(err)
	}
	a.learn = learning{}
	return a
}

func TestFocusUnitsLegacyRangeAlignsWithoutTranscriptOrLearningMutation(t *testing.T) {
	a := completeSentenceApp(t)
	before, _ := json.Marshal(a.item().Episode)
	record, err := a.store.Record(a.item().Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	a.enterFocus()
	if start, end, ok := a.practiceBounds(); !ok || start != 1 || end != 6 {
		t.Fatalf("legacy interior range must expand to its complete source sentence: %d..%d %v", start, end, ok)
	}
	if a.index() != 3 || a.item().Session.Position != 6.8 || len(a.focus.units) != 1 || a.practicePositionLabel() != "本段第 1 / 1 句" {
		t.Fatalf("entry moved raw source cursor or failed to group: %+v", a.item().Session)
	}
	want := "Although the team had been working on the new design for nearly six months, we still needed another week to finish."
	if s := a.segment(); s.Text != want || s.Start != a.item().Episode.Segments[1].Start || s.End != a.item().Episode.Segments[6].End || len(s.SourceCues) != 6 || s.ID == "asr-1" {
		t.Fatalf("incomplete derived prompt or fabricated audio bounds: %+v", s)
	}
	if a.answer != "" || a.item().Session.Drafts["asr-3"] != "old raw draft" || !a.focusBookmarked() {
		t.Fatal("old fragment draft/bookmark was lost or mistaken for a complete-sentence answer")
	}
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText(want) || !tt.HasText("本段第 1 / 1 句") {
		t.Fatal("existing episode did not render its complete focus prompt")
	}
	after, _ := json.Marshal(a.item().Episode)
	stored, found, err := a.store.Episode(a.item().Episode.ID)
	storedJSON, _ := json.Marshal(stored)
	if err != nil || !found || string(before) != string(after) || string(before) != string(storedJSON) {
		t.Fatal("entering focus rewrote the saved episode")
	}
	gotRecord, err := a.store.Record(stored.ID)
	if err != nil || !reflect.DeepEqual(gotRecord, record) {
		t.Fatal("entering focus rewrote old learning progress")
	}
	spans := persistedPracticeSession(t, a).FocusSpans
	if !reflect.DeepEqual(spans, []study.PracticeSpan{{StartID: "asr-1", EndID: "asr-6"}}) {
		t.Fatalf("missing explicit persisted source mapping: %+v", spans)
	}
	a.exitFocus()
	if a.segment().ID != "asr-3" || a.segment().Text != "on the new design" || a.answer != "old raw draft" || a.item().Session.Position != 6.8 {
		t.Fatal("whole-episode browser did not recover its exact original source cursor/draft")
	}
	if !a.advanceSentence(false) || a.index() != 4 || a.segment().ID != "asr-4" {
		t.Fatal("ordinary browsing must still advance exactly one original cue")
	}
}

func TestFocusUnitsNavigationLoopsDictationAndShadowUseSameSpan(t *testing.T) {
	a := completeSentenceApp(t)
	a.enterFocus()
	if !a.startPractice(3) || a.index() != 1 || len(a.focus.units) != 3 {
		t.Fatal("new range selected a fragment instead of containing complete unit")
	}
	unit := a.segment()
	a.setMode(study.Dictation)
	a.seek(4, false)
	if a.index() != 1 || a.segment().ID != unit.ID || a.player.Position() != seconds(unit.Start) {
		t.Fatal("sentence replay/seek failed to resolve the whole source span")
	}
	a.answer = unit.Text
	a.gradeAnswer()
	if a.err != "" || a.grade == nil || a.grade.Accuracy != 100 || a.grade.Expected != len(study.Words(unit.Text)) {
		t.Fatalf("dictation did not grade complete grouped prompt: %+v %q", a.grade, a.err)
	}
	if a.item().Session.Drafts[unit.ID] != unit.Text || a.item().Session.Drafts["asr-3"] != "old raw draft" {
		t.Fatal("grouped draft overwrote a legacy fragment draft")
	}
	// The real player's boundary logic must not stop at an interior raw cue.
	a.player.Seek(seconds(8))
	a.player.Play()
	a.seekSettles = time.Time{}
	tt := ui.NewTester(a.view, 1340, 900)
	if !a.player.Playing() || a.segment().ID != unit.ID {
		t.Fatal("dictation stopped at an interior caption instead of the sentence end")
	}
	a.player.Seek(seconds(unit.End))
	a.seekSettles = time.Time{}
	tt.Frame()
	// MyGo advances the audio clock through its 5 ms pause fade.
	position := a.player.Position()
	endpoint := seconds(unit.End)
	if a.player.Playing() || a.item().Session.Position != unit.End || position < endpoint || position > endpoint+6*time.Millisecond {
		t.Fatalf("dictation must stop at the complete source-span end: playing=%t, saved=%v, position=%v, want=%v", a.player.Playing(), a.item().Session.Position, position, endpoint)
	}
	a.item().Session.Loop = true
	a.seek(1, true)
	a.player.Seek(seconds(unit.End))
	a.seekSettles = time.Time{}
	tt.Frame()
	if !a.player.Playing() || a.index() != 1 || a.player.Position() >= seconds(unit.End) {
		t.Fatal("single-sentence loop failed to wrap the whole source span")
	}
	a.player.Pause()
	a.item().Session.Loop = false
	if !a.advanceSentence(false) || a.index() != 7 || a.segment().Text != "Thank you." || a.item().Session.Position != a.item().Episode.Segments[7].Start {
		t.Fatal("next did not jump exactly past the grouped raw span")
	}
	tt.Frame()
	focusTransportClick(t, tt, "上一句")
	if a.index() != 1 || a.segment().ID != unit.ID || a.answer != unit.Text {
		t.Fatal("previous did not restore the grouped prompt and its own draft")
	}
	if shadowSupported {
		a.setMode(study.Shadow)
		a.startShadow()
		if a.shadow.segmentID != unit.ID || a.shadow.stage != shadowListening || a.segment().Text != unit.Text {
			t.Fatal("shadowing did not listen against the complete grouped exercise")
		}
		a.player.Pause()
		a.player.Seek(seconds(a.item().Episode.Segments[3].End))
		a.seekSettles = time.Time{}
		if a.originalEnded() {
			t.Fatal("shadowing treated an interior cue end as sentence completion")
		}
		a.player.Seek(seconds(unit.End))
		if !a.originalEnded() || recordingLimit(unit) < seconds(unit.End-unit.Start) {
			t.Fatal("shadowing did not use complete sentence timing")
		}
		a.resetShadow()
	}
	// A grouped pass credits its raw sources, while preserving older marks.
	a.prefs.StarMode = true
	a.noteSentence(study.Dictation, unit.ID, 100)
	a.saveLearning()
	record, err := a.store.Record(a.item().Episode.ID)
	if err != nil || !record.Dictated["asr-7"] || !record.Shadowed["asr-0"] {
		t.Fatal("new grouped practice lost old progress")
	}
	for i := 1; i <= 6; i++ {
		if !record.Dictated[fmt.Sprintf("asr-%d", i)] {
			t.Fatalf("grouped practice did not map grade to source %d", i)
		}
	}
}

func TestFocusUnitsWholeEpisodeBookmarksAndReopenPreserveBothDraftIdentities(t *testing.T) {
	a := completeSentenceApp(t)
	a.enterFocus()
	id := a.segment().ID
	a.answer = "new complete sentence draft"
	a.saveDraft()
	a.exitFocus()
	a.seek(7, false)
	a.answer = "raw sentence draft"
	a.saveDraft()
	a.seek(3, false)
	a.seekToPosition(6.8)
	a.enterFocus()
	if a.index() != 3 || a.item().Session.Position != 6.8 || a.segment().ID != id || a.answer != "new complete sentence draft" {
		t.Fatal("whole-episode return lost exact raw source position or grouped draft")
	}
	a.toggleFocusBookmark()
	if a.focusBookmarked() {
		t.Fatal("group bookmark must remove existing raw bookmarks, not write unreachable derived IDs")
	}
	a.toggleFocusBookmark()
	marks, err := a.store.Bookmarks(a.item().Episode)
	if err != nil || len(marks) != 6 || marks[id] {
		t.Fatalf("group bookmark source mapping: %+v %v", marks, err)
	}
	if err := a.save(); err != nil {
		t.Fatal(err)
	}
	before := persistedPracticeSession(t, a)
	a.exitFocus()
	var loadErr error
	a.items, loadErr = a.store.List()
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	a.selectEpisode(0)
	a.enterFocus()
	if a.segment().ID != id || a.answer != "new complete sentence draft" || a.index() != 3 || a.item().Session.Position != 6.8 || !reflect.DeepEqual(a.item().Session.FocusSpans, before.FocusSpans) {
		t.Fatal("reopened focus lost frozen source mapping, raw source cursor or grouped answer")
	}
	if a.item().Session.Drafts["asr-3"] != "old raw draft" || a.item().Session.Drafts["asr-7"] != "raw sentence draft" {
		t.Fatal("round trip lost original raw sentence drafts")
	}
}

func TestFocusUnitsPendingCrossChunkSentenceIsDeferredNotDiscarded(t *testing.T) {
	a := completeSentenceApp(t)
	ep := &a.item().Episode
	ep.Segments = []study.Segment{
		{ID: "ready", Start: 0, End: 2, Text: "The recording has started."},
		{ID: "tail-a", Start: 2.1, End: 4, Text: "We were looking"},
		{ID: "tail-b", Start: 4.1, End: 6, Text: "for a place"},
	}
	ep.Pending = &study.Pending{Done: 6, Total: 27, Language: "en"}
	if err := a.store.SaveEpisode(*ep); err != nil {
		t.Fatal(err)
	}
	a.item().Session = initialPracticeSession(*ep)
	a.draftID = ""
	a.loadDraft()
	a.player.Seek(0)
	a.enterFocus()
	if _, end, ok := a.practiceBounds(); !ok || end != 0 || len(ep.Segments) != 3 {
		t.Fatal("new range must retain but defer a still-arriving sentence")
	}
	frozen := append([]study.PracticeSpan(nil), a.item().Session.FocusSpans...)
	a.completePractice()
	if a.nextPractice() || !strings.Contains(a.notice, "转写尚未结束") || len(ep.Segments) != 3 {
		t.Fatal("unfinished next tail must be retained and explained")
	}
	a.appendRecognized(ep.ID, []byte("1\n00:00:06,100 --> 00:00:08,000\nwhere the children\n\n2\n00:00:08,100 --> 00:00:10,000\ncould play safely.\n"), 10, true)
	if !reflect.DeepEqual(a.item().Session.FocusSpans, frozen) || a.segment().Text != "The recording has started." {
		t.Fatal("append reshaped an active frozen exercise")
	}
	if !a.nextPractice() || a.index() != 1 || a.segment().Text != "We were looking for a place where the children could play safely." || a.segment().Start != 2.1 || a.segment().End != 10 {
		t.Fatalf("cross-chunk next exercise lost tail words or bounds: %+v", a.segment())
	}
	if ep.Segments[1].ID != "tail-a" || ep.Segments[2].ID != "tail-b" || len(ep.Segments) != 5 {
		t.Fatal("cross-chunk grouping rewrote the original recognition cues")
	}
}

func TestFocusUnitsLegacyIncompleteTailFreezesAcrossAppendAndReopen(t *testing.T) {
	a := completeSentenceApp(t)
	ep := &a.item().Episode
	ep.Segments = ep.Segments[:4]
	ep.Pending = &study.Pending{Done: 8.3, Total: 27, Language: "en"}
	a.item().Session.Practice = &study.PracticeRange{StartID: "asr-2", EndID: "asr-3", Started: true}
	a.enterFocus()
	text, id := a.segment().Text, a.segment().ID
	a.answer = "draft for available words"
	a.persistPractice()
	if !strings.Contains(a.notice, "转写尚未结束") {
		t.Fatal("legacy incomplete tail must be explained without fabricating words")
	}
	a.appendRecognized(ep.ID, []byte("1\n00:00:08,400 --> 00:00:10,000\nfor nearly six months,\n\n2\n00:00:10,100 --> 00:00:13,000\nwe still needed another week to finish.\n"), 13, true)
	if a.segment().Text != text || a.segment().ID != id || a.answer != "draft for available words" {
		t.Fatal("append silently reshaped an already-active prompt")
	}
	a.exitFocus()
	var loadErr error
	a.items, loadErr = a.store.List()
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	a.selectEpisode(0)
	a.enterFocus()
	if a.segment().Text != text || a.segment().ID != id || a.answer != "draft for available words" {
		t.Fatal("reopening silently reshaped a frozen exercise or lost its draft")
	}
}

func TestFocusUnitsHomepageEntryAndCompletedNextUseCompleteSentences(t *testing.T) {
	for _, completed := range []bool{false, true} {
		t.Run(fmt.Sprintf("completed-%v", completed), func(t *testing.T) {
			a := completeSentenceApp(t)
			if completed {
				a.item().Session.Practice = &study.PracticeRange{StartID: "asr-1", EndID: "asr-6", Started: true, Completed: true}
				a.item().Session.SegmentID = "asr-6"
				a.item().Session.Position = a.item().Episode.Segments[6].End
				a.loadDraft()
			}
			a.page = pageHome
			a.openHomePractice(a.suggestedPractice())
			if !a.practiceActive() || strings.HasPrefix(a.segment().Text, "had been working") || a.segment().ID == "asr-3" {
				t.Fatal("homepage entry exposed a raw fragment")
			}
			if completed {
				if a.index() != 7 || a.segment().Text != "Thank you." || a.item().Session.Practice.Completed {
					t.Fatal("completed homepage task reopened its old summary instead of the next complete sentence")
				}
			} else if !strings.HasPrefix(a.segment().Text, "Although the team had been working") || a.index() != 3 {
				t.Fatal("homepage resume lost complete prompt or exact raw source cursor")
			}
		})
	}
}

func TestFocusUnitsLongPromptEditorAndRecordingRemainWhole(t *testing.T) {
	a := focusTransportApp(t)
	a.exitFocus()
	text := "We reviewed " + strings.Repeat("the evidence ", 180) + "carefully."
	a.item().Episode.Segments[1].Text = text
	a.enterFocus()
	a.setMode(study.Dictation)
	tt := ui.NewTester(a.view, 1120, 760)
	focusTransportClick(t, tt, "听写答案")
	tt.Type(text)
	if len(text) <= 2000 || a.answer != text {
		t.Fatal("focus editor truncated a complete long source sentence")
	}
	if limit := recordingLimit(study.Segment{Start: 10, End: 70}); limit < 60*time.Second {
		t.Fatalf("long complete sentence recording truncated at %v", limit)
	}
}

func TestFocusUnitsListeningFollowsRawCursorWithoutFragmentingPrompt(t *testing.T) {
	a := completeSentenceApp(t)
	a.enterFocus()
	a.startPractice(3)
	prompt := a.segment()
	a.seek(1, true)
	a.player.Seek(seconds(8))
	a.seekSettles = time.Time{}
	tt := ui.NewTester(a.view, 1120, 760)
	if !a.player.Playing() || a.index() != 3 || a.segment().ID != prompt.ID || !tt.HasText(prompt.Text) || a.practicePositionLabel() != "本段第 1 / 3 句" {
		t.Fatal("listening across raw cues fragmented the prompt or lost its exact source cursor")
	}
	a.player.Seek(seconds(15.2))
	a.seekSettles = time.Time{}
	tt.Frame()
	if !a.player.Playing() || a.index() != 7 || a.segment().Text != "Thank you." || a.practicePositionLabel() != "本段第 2 / 3 句" {
		t.Fatal("listening did not advance exactly to the next independent short reply")
	}
	a.player.Pause()
}

func TestFocusUnitsPlaybackClockEndpointCompletesListening(t *testing.T) {
	a := completeSentenceApp(t)
	a.enterFocus()
	endpoint := seconds(a.segment().End)
	a.player.Seek(endpoint)
	if !a.finishPracticeAt(endpoint.Seconds()) || !a.item().Session.Practice.Completed || a.player.Position() != endpoint {
		t.Fatal("an exact native seek to a fractional source endpoint must complete the listening span")
	}
}
