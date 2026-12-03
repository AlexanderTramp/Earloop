package library

import (
	"path/filepath"
	"testing"

	"earloop/internal/study"
)

func TestDifficultyVerdictIsKeptPerEpisodeAndGoneWithIt(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "lib.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if d, err := s.Difficulty("a"); err != nil || d != "" {
		t.Fatalf("no verdict yet: %q, %v", d, err)
	}
	if err := s.SetDifficulty("a", study.Hard); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDifficulty("b", study.Easy); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.Difficulty("a"); d != study.Hard {
		t.Fatalf("a = %q", d)
	}
	if d, _ := s.Difficulty("b"); d != study.Easy {
		t.Fatalf("b = %q", d)
	}
	if err := s.SetDifficulty("a", ""); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.Difficulty("a"); d != "" {
		t.Fatalf("a taken back = %q", d)
	}
	if err := s.Set(difficultyKey("c"), "bogus"); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.Difficulty("c"); d != "" {
		t.Fatalf("an unknown verdict must be ignored, got %q", d)
	}
	if err := s.DeleteEpisode("b"); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.Difficulty("b"); d != "" {
		t.Fatalf("deleting the episode keeps its verdict: %q", d)
	}
}

func TestShowVerdictAndEpisodesOfAShow(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "lib.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	show := Show{ID: "s1", Title: "Slow News", FeedURL: "https://example.com/feed"}
	if _, err := s.SaveShow(show, []ShowItem{{GUID: "g1", Title: "One"}, {GUID: "g2", Title: "Two"}, {GUID: "g3", Title: "Three"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkImported("s1", "g1", "ep1"); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkImported("s1", "g2", "ep2"); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.ShowOf("ep2")
	if err != nil || !ok || got.Title != "Slow News" {
		t.Fatalf("ShowOf = %+v, %v, %v", got, ok, err)
	}
	if _, ok, _ := s.ShowOf("from-a-file"); ok {
		t.Fatal("an episode that came from a file has no show")
	}
	ids, _ := s.ImportedEpisodeIDs("s1")
	if len(ids) != 2 {
		t.Fatalf("imported = %v, want the two that were linked", ids)
	}
	if err := s.SetShowDifficulty("s1", study.Hard); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.ShowDifficulty("s1"); d != study.Hard {
		t.Fatalf("show verdict = %q", d)
	}
	if err := s.SetShowDifficulty("s1", ""); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.ShowDifficulty("s1"); d != "" {
		t.Fatalf("show verdict taken back = %q", d)
	}
}
