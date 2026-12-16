package library

import (
	"path/filepath"
	"testing"

	"earloop/internal/study"
)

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
