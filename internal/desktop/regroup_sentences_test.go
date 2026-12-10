package desktop

import (
	"testing"

	"earloop/internal/source"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// regroupApp opens a BBC episode whose official captions were imported cut at
// their commas, as before the sentence rules.
func regroupApp(t *testing.T) *app {
	t.Helper()
	bbc, ok := source.BBCVideo("https://www.bbc.co.uk/learningenglish/english/features/real-easy-english/261204")
	if !ok {
		t.Fatal("not a BBC page")
	}
	a := studyApp(t)
	a.setMode(study.Watch)
	a.player.Pause()
	item := a.item()
	item.Episode.Source, item.Episode.SubtitleSource = bbc.Origin, subtitleOfficial
	item.Episode.TranscriptVersion = "bbc-raw"
	item.Episode.Segments = []study.Segment{
		{ID: "a", Start: 0, End: 4, Text: "Well, I only need one,", Translation: "嗯，我只需要一件，"},
		{ID: "b", Start: 4, End: 9, Text: "but I bought a few options.", Translation: "但我买了几件。"},
		{ID: "c", Start: 9, End: 14, Text: "Is that fine?", Translation: "可以吗？"},
		{ID: "d", Start: 14, End: 20, Text: "Yes.", Translation: "可以。"},
	}
	item.Session.SegmentID, item.Session.Position = "b", 5
	if err := a.store.SaveEpisode(item.Episode); err != nil {
		t.Fatal(err)
	}
	if err := a.store.Bookmark(item.Episode, "b", true); err != nil {
		t.Fatal(err)
	}
	a.bookmarks = map[string]bool{"b": true}
	a.fakeTranslator = &echoTranslator{}
	return a
}

func TestRegroupSentencesRewritesTheOpenEpisodeAndUndoes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := regroupApp(t)
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		if _, ok := tt.AccessByRole(ui.RoleMenuButton, "更多字幕操作"); !ok {
			t.Fatalf("%v: the correction menu is not offered", size)
		}
		saveScreenshot(t, tt, "subtitle-regroup", size)
		if err := tt.Click("更多字幕操作"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("按整句重新分句"); err != nil {
			t.Fatalf("%v: the regroup action is not offered: %v", size, err)
		}
		tt.Frame()
		got := a.item().Episode.Segments
		if len(got) != 3 || got[0].Text != "Well, I only need one, but I bought a few options." || got[0].ID == "a" {
			t.Fatalf("%v: segments = %+v", size, got)
		}
		if got[0].Translation != "中:Well, I only need one, but I bought a few options." || got[1].Translation != "可以吗？" || got[2].Translation != "可以。" {
			t.Fatalf("%v: only the rewritten sentence is translated again: %+v", size, got)
		}
		if a.item().Session.SegmentID != got[0].ID || !a.bookmarks[got[0].ID] || a.segmentation.undo == nil {
			t.Fatalf("%v: learning state was not carried over: %+v", size, a.item().Session)
		}
		if a.canRegroup() {
			t.Fatalf("%v: the action must go away once nothing is left to regroup", size)
		}
		if err := tt.Click("更多字幕操作"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("撤销上次纠正"); err != nil {
			t.Fatalf("%v: the regroup cannot be undone: %v", size, err)
		}
		tt.Frame()
		if a.segmentation.undo != nil {
			t.Fatalf("%v: the undo was not used", size)
		}
		if got := a.item().Episode.Segments; len(got) != 4 || got[0].Translation != "嗯，我只需要一件，" || a.item().Session.SegmentID != "b" {
			t.Fatalf("%v: undo: %+v", size, got)
		}
		if !a.canRegroup() {
			t.Fatalf("%v: the action does not come back after undo", size)
		}
	}
}

func TestRegroupSentencesOnlyOffersWhatItCanChange(t *testing.T) {
	a := regroupApp(t)
	for name, change := range map[string]func(*study.Episode){
		"recognised speech": func(ep *study.Episode) { ep.SubtitleSource = subtitleTranscript + "（Whisper base.en）" },
		"still recognising": func(ep *study.Episode) { ep.Pending = &study.Pending{Done: 1, Total: 10} },
	} {
		ep := a.item().Episode
		change(&ep)
		if _, _, ok := regroupPlan(ep); ok {
			t.Fatalf("%s: regrouping must not be offered", name)
		}
	}
	ep := a.item().Episode
	ep.Segments = []study.Segment{
		{ID: "a", Start: 0, End: 4, Text: "We stayed at home"},
		{ID: "b", Start: 4, End: 9, Text: "because it was late."},
	}
	if _, _, ok := regroupPlan(ep); !ok {
		t.Fatal("BBC captions are joined by sentence")
	}
	ep.Source = "BBC Learning English · BBC Learning English - Feature: Real Easy English"
	if _, _, ok := regroupPlan(ep); !ok {
		t.Fatal("a BBC show subscription is still the BBC")
	}
	ep.Source = "YouTube"
	if _, _, ok := regroupPlan(ep); ok {
		t.Fatal("other sites keep the conservative rules")
	}
}
