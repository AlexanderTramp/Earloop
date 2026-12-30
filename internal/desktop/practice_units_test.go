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
	a := studyApp(t)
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
		Drafts: map[string]string{"asr-3": "old raw draft", "asr-7": "another old draft"}}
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
	record := progress.Record{Length: 27, Watched: []progress.Span{{From: 0, To: 2}}, Shadowed: map[string]bool{"asr-0": true}, Dictated: map[string]bool{"asr-7": true}}
	if err := a.store.SaveRecord(ep.ID, record); err != nil {
		t.Fatal(err)
	}
	a.learn = learning{}
	return a
}

func TestPracticeUnitsGroupWithoutTranscriptOrLearningMutation(t *testing.T) {
	a := completeSentenceApp(t)
	before, _ := json.Marshal(a.item().Episode)
	record, err := a.store.Record(a.item().Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	if units := a.practiceUnits(); len(units) != 0 || a.segment().ID != "asr-3" {
		t.Fatal("watching with captions must follow the subtitle blocks")
	}
	a.setMode(study.Dictation)
	if a.index() != 3 || a.item().Session.Position != 6.8 || len(a.practiceUnits()) != 4 || a.practicePositionLabel() != "第 2 / 4 句" {
		t.Fatalf("dictation moved the raw source cursor or failed to group: %+v", a.item().Session)
	}
	want := "Although the team had been working on the new design for nearly six months, we still needed another week to finish."
	if s := a.segment(); s.Text != want || s.Start != a.item().Episode.Segments[1].Start || s.End != a.item().Episode.Segments[6].End || len(s.SourceCues) != 6 || s.ID == "asr-1" {
		t.Fatalf("incomplete derived prompt or fabricated audio bounds: %+v", s)
	}
	if a.answer != "" || a.item().Session.Drafts["asr-3"] != "old raw draft" {
		t.Fatal("old fragment draft was lost or mistaken for a complete-sentence answer")
	}
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("2 / 4") {
		t.Fatal("existing episode did not render its sentence position")
	}
	after, _ := json.Marshal(a.item().Episode)
	stored, found, err := a.store.Episode(a.item().Episode.ID)
	storedJSON, _ := json.Marshal(stored)
	if err != nil || !found || string(before) != string(after) || string(before) != string(storedJSON) {
		t.Fatal("grouping rewrote the saved episode")
	}
	gotRecord, err := a.store.Record(stored.ID)
	if err != nil || !reflect.DeepEqual(gotRecord, record) {
		t.Fatal("grouping rewrote old learning progress")
	}
	a.setMode(study.Watch)
	if a.segment().ID != "asr-3" || a.segment().Text != "on the new design" || a.answer != "old raw draft" || a.item().Session.Position != 6.8 {
		t.Fatal("watching did not recover its exact original source cursor/draft")
	}
	if !a.advanceSentence(false) || a.index() != 4 || a.segment().ID != "asr-4" {
		t.Fatal("watching must still advance exactly one original cue")
	}
}

func TestPracticeUnitsNavigationLoopsDictationAndShadowUseSameSpan(t *testing.T) {
	a := completeSentenceApp(t)
	a.setMode(study.Dictation)
	a.seek(3, false)
	if a.index() != 1 || len(a.practiceUnits()) != 4 {
		t.Fatal("seeking into a sentence selected a fragment instead of its complete unit")
	}
	unit := a.segment()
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
	studyClick(t, tt, "上一句")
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

func TestPracticeUnitsReopenPreservesBothDraftIdentities(t *testing.T) {
	a := completeSentenceApp(t)
	a.setMode(study.Dictation)
	id := a.segment().ID
	a.answer = "new complete sentence draft"
	a.saveDraft()
	a.setMode(study.Watch)
	a.seek(7, false)
	a.answer = "raw sentence draft"
	a.saveDraft()
	a.seek(3, false)
	a.seekToPosition(6.8)
	a.setMode(study.Dictation)
	if a.index() != 3 || a.item().Session.Position != 6.8 || a.segment().ID != id || a.answer != "new complete sentence draft" {
		t.Fatal("returning to dictation lost the exact raw source position or grouped draft")
	}
	if err := a.save(); err != nil {
		t.Fatal(err)
	}
	var loadErr error
	a.items, loadErr = a.store.List()
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	a.selectEpisode(0)
	if a.segment().ID != id || a.answer != "new complete sentence draft" || a.index() != 3 || a.item().Session.Position != 6.8 {
		t.Fatal("reopened episode lost its source cursor or grouped answer")
	}
	if a.item().Session.Drafts["asr-3"] != "old raw draft" || a.item().Session.Drafts["asr-7"] != "raw sentence draft" {
		t.Fatal("round trip lost original raw sentence drafts")
	}
}

func TestPracticeUnitsPendingCrossChunkSentenceIsDeferredNotDiscarded(t *testing.T) {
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
	a.item().Session = initialSession(*ep)
	a.draftID = ""
	a.loadDraft()
	a.player.Seek(0)
	a.setMode(study.Dictation)
	if len(a.practiceUnits()) != 1 || len(ep.Segments) != 3 {
		t.Fatal("the page must keep but defer a still-arriving sentence")
	}
	a.appendRecognized(ep.ID, []byte("1\n00:00:06,100 --> 00:00:08,000\nwhere the children\n\n2\n00:00:08,100 --> 00:00:10,000\ncould play safely.\n"), 10, true)
	if len(a.practiceUnits()) != 2 || a.segment().Text != "The recording has started." {
		t.Fatalf("the finished sentence must join the page without moving the open one: %d", len(a.practiceUnits()))
	}
	if !a.advanceSentence(false) || a.index() != 1 || a.segment().Text != "We were looking for a place where the children could play safely." || a.segment().Start != 2.1 || a.segment().End != 10 {
		t.Fatalf("cross-chunk exercise lost tail words or bounds: %+v", a.segment())
	}
	if ep.Segments[1].ID != "tail-a" || ep.Segments[2].ID != "tail-b" || len(ep.Segments) != 5 {
		t.Fatal("cross-chunk grouping rewrote the original recognition cues")
	}
}

func TestPracticeUnitsOpenOnTheLastFinishedSentenceWhileTheTailIsPending(t *testing.T) {
	a := completeSentenceApp(t)
	ep := &a.item().Episode
	ep.Segments = ep.Segments[:4]
	ep.Pending = &study.Pending{Done: 8.3, Total: 27, Language: "en"}
	a.setMode(study.Dictation)
	if a.segment().Text != "Yes." || !strings.Contains(a.notice, "转写尚未结束") {
		t.Fatalf("practice must open on the last finished sentence and say why: %q %q", a.segment().Text, a.notice)
	}
	a.appendRecognized(ep.ID, []byte("1\n00:00:08,400 --> 00:00:10,000\nfor nearly six months,\n\n2\n00:00:10,100 --> 00:00:13,000\nwe still needed another week to finish.\n"), 13, true)
	if !a.advanceSentence(false) || !strings.HasPrefix(a.segment().Text, "Although the team had been working on the new design for nearly six months") {
		t.Fatalf("the arrived words must complete the sentence, not fabricate it: %q", a.segment().Text)
	}
}

func TestPracticeUnitsHomepageEntryUsesCompleteSentences(t *testing.T) {
	a := completeSentenceApp(t)
	a.item().Session.Mode = study.Dictation
	a.page = pageHome
	a.openHomePractice(a.suggestedPractice())
	if a.page != pageStudy || strings.HasPrefix(a.segment().Text, "had been working") || a.segment().ID == "asr-3" {
		t.Fatal("homepage entry exposed a raw fragment")
	}
	if !strings.HasPrefix(a.segment().Text, "Although the team had been working") || a.index() != 3 {
		t.Fatal("homepage resume lost complete prompt or exact raw source cursor")
	}
}

func TestPracticeUnitsLongPromptEditorAndRecordingRemainWhole(t *testing.T) {
	a := studyApp(t)
	text := "We reviewed " + strings.Repeat("the evidence ", 180) + "carefully."
	a.item().Episode.Segments[1].Text = text
	a.listening.AnswerMode = fullDictation
	a.setMode(study.Dictation)
	tt := ui.NewTester(a.view, 1120, 760)
	studyClick(t, tt, "第 1 个词")
	tt.Type(text)
	if len(text) <= 2000 || a.answer != text {
		t.Fatal("the editor truncated a complete long source sentence")
	}
	if limit := recordingLimit(study.Segment{Start: 10, End: 70}); limit < 60*time.Second {
		t.Fatalf("long complete sentence recording truncated at %v", limit)
	}
}

func TestPracticeUnitsBlindListeningPlaysTheCompleteSentence(t *testing.T) {
	a := completeSentenceApp(t)
	a.listening.Blind = blindHints
	a.seek(3, false)
	prompt := a.segment()
	if a.index() != 1 || prompt.ID == "asr-3" || a.practicePositionLabel() != "第 2 / 4 句" {
		t.Fatalf("blind listening fragmented the prompt: %+v", prompt)
	}
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText(study.ListeningHints(prompt.Text)) {
		t.Fatal("blind listening must show the cues of the complete sentence")
	}
	studyClick(t, tt, "播放")
	a.player.Seek(seconds(8))
	a.seekSettles = time.Time{}
	tt.Frame()
	if !a.player.Playing() || a.segment().ID != prompt.ID {
		t.Fatal("blind listening left the complete sentence at an interior caption")
	}
	a.player.Seek(seconds(prompt.End))
	a.seekSettles = time.Time{}
	tt.Frame()
	if !a.player.Playing() {
		t.Fatal("blind listening must not pause at the end of the complete sentence")
	}
	a.player.Seek(seconds(prompt.End + 0.2))
	a.seekSettles = time.Time{}
	tt.Frame()
	if !a.player.Playing() || a.segment().ID == prompt.ID {
		t.Fatal("blind listening must continue past the end of the complete sentence")
	}
	a.seek(3, false)
	studyClick(t, tt, "下一句")
	if a.index() != 7 || a.segment().Text != "Thank you." || a.practicePositionLabel() != "第 3 / 4 句" {
		t.Fatal("next did not go to the following independent short reply")
	}
}

func TestPracticeUnitsFollowArrivingTranslations(t *testing.T) {
	a := completeSentenceApp(t)
	ep := &a.item().Episode
	for i := range ep.Segments {
		ep.Segments[i].Translation = ""
	}
	a.setMode(study.Dictation)
	first, last := a.sentenceBounds()
	if last-first < 1 {
		t.Fatal("fixture must exercise a multi-cue prompt")
	}
	before := a.segment()
	ids, translations := make([]string, last-first+1), make([]string, last-first+1)
	for i := range ids {
		ids[i] = ep.Segments[first+i].ID
		translations[i] = fmt.Sprintf("第%d块译文", i+1)
	}
	if a.segment().Translation != "" {
		t.Fatal("a sentence without translations must have none")
	}
	half := len(ids) / 2
	a.applyTranslations(ep.ID, ep.TranscriptVersion, ids[:half], translations[:half])
	if a.segment().Translation != "" {
		t.Fatal("partial cue translations masquerade as a complete prompt translation")
	}
	a.applyTranslations(ep.ID, ep.TranscriptVersion, ids, translations)
	if got := a.segment().Translation; got != strings.Join(translations, " ") {
		t.Fatalf("arriving translation was not carried by the sentence: %q", got)
	}
	after := a.segment()
	if after.ID != before.ID || after.Text != before.Text || after.Start != before.Start || after.End != before.End {
		t.Fatal("translation arrival changed words, identity or audio boundaries")
	}
}
