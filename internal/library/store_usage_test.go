package library

import (
	"path/filepath"
	"testing"

	"earloop/internal/study"
)

func TestUsageAccumulatesPerModelAndHonoursTheStartDay(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, u := range []struct {
		day, provider, model, task string
		in, out                    int
	}{
		{"2026-11-20", "deepseek", "chat", "translate", 10, 5},
		{"2026-11-24", "deepseek", "chat", "translate", 20, 8},
		{"2026-11-24", "deepseek", "chat", "ask", 100, 40},
		{"2026-11-24", "openrouter", "m", "ask", 1, 1},
	} {
		if err = s.AddUsage(u.day, u.provider, u.model, u.task, u.in, u.out); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.Usage("2026-11-24")
	if err != nil || len(rows) != 2 || rows[0] != (UsageRow{"deepseek", "chat", 2, 120, 48}) {
		t.Fatalf("rows since the day, tasks merged: %+v %v", rows, err)
	}
	if all, _ := s.Usage("2000-01-01"); all[0].Calls != 3 {
		t.Fatalf("%+v", all)
	}
	if err = s.ClearUsage(); err != nil {
		t.Fatal(err)
	}
	if rows, _ = s.Usage("2000-01-01"); len(rows) != 0 {
		t.Fatal("usage was not cleared")
	}
}

func TestDeleteEpisodeRemovesItsRecordsAndFreesTheSubscriptionItem(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	keep := study.Episode{ID: "keep", Title: "Keep", TranscriptVersion: "v", Segments: []study.Segment{{ID: "a", Text: "Hi."}}}
	gone := study.Episode{ID: "gone", Title: "Gone", TranscriptVersion: "v", Segments: []study.Segment{{ID: "b", Text: "Bye."}}}
	for _, ep := range []study.Episode{keep, gone} {
		if err = s.SaveEpisode(ep); err != nil {
			t.Fatal(err)
		}
		if err = s.Bookmark(ep, ep.Segments[0].ID, true); err != nil {
			t.Fatal(err)
		}
		if err = s.SaveGrammarNote(ep, ep.Segments[0].ID, `[{"text":"x"}]`); err != nil {
			t.Fatal(err)
		}
	}
	show := Show{ID: "show", Title: "Show"}
	if _, err = s.SaveShow(show, []ShowItem{{GUID: "g1", Title: "One", AudioURL: "http://x/1.mp3"}}); err != nil {
		t.Fatal(err)
	}
	if err = s.MarkImported("show", "g1", "gone"); err != nil {
		t.Fatal(err)
	}

	if err = s.DeleteEpisode("gone"); err != nil {
		t.Fatal(err)
	}
	items, _ := s.List()
	if len(items) != 1 || items[0].Episode.ID != "keep" {
		t.Fatalf("items = %+v", items)
	}
	if marks, _ := s.Bookmarks(gone); len(marks) != 0 {
		t.Fatalf("bookmarks of a deleted episode stay: %v", marks)
	}
	if marks, _ := s.Bookmarks(keep); len(marks) != 1 {
		t.Fatal("other episodes keep their bookmarks")
	}
	if notes, _ := s.GrammarNotes(gone); len(notes) != 0 {
		t.Fatalf("grammar notes of a deleted episode stay: %v", notes)
	}
	if notes, _ := s.GrammarNotes(keep); len(notes) != 1 {
		t.Fatal("other episodes keep their grammar notes")
	}
	shows, _ := s.ShowItems("show")
	if shows[0].EpisodeID != "" {
		t.Fatal("the subscription item can be imported again")
	}
}

func TestGrammarNotesAreSavedPerSentenceAndReplaced(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ep := study.Episode{ID: "e", Title: "E", TranscriptVersion: "v1", Segments: []study.Segment{{ID: "a", Text: "Hi."}, {ID: "b", Text: "Bye."}}}
	if err = s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ id, doc string }{{"a", "one"}, {"b", "two"}, {"a", "three"}} {
		if err = s.SaveGrammarNote(ep, step.id, step.doc); err != nil {
			t.Fatal(err)
		}
	}
	notes, err := s.GrammarNotes(ep)
	if err != nil || len(notes) != 2 || notes["a"] != "three" || notes["b"] != "two" {
		t.Fatalf("notes = %v, %v", notes, err)
	}
	// Another transcript of the episode starts without them.
	other := ep
	other.TranscriptVersion = "v2"
	if notes, _ = s.GrammarNotes(other); len(notes) != 0 {
		t.Fatalf("a new transcript keeps old notes: %v", notes)
	}
	if err = s.DeleteGrammarNote(ep, "a"); err != nil {
		t.Fatal(err)
	}
	if notes, _ = s.GrammarNotes(ep); len(notes) != 1 || notes["b"] != "two" {
		t.Fatalf("notes after delete = %v", notes)
	}
}
