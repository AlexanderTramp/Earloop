package library

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"earloop/internal/study"
)

func TestPicksKeepOrderAndAreRemovedWithTheEpisode(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ep := study.Episode{ID: "e", Title: "T", TranscriptVersion: "1"}
	if err := s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	first := Pick{EpisodeID: "e", Kind: "words", Text: "scorching", Note: "酷热的", SegmentID: "a"}
	second := Pick{EpisodeID: "e", Kind: "grammar", Text: "Had I known", Note: "倒装", Pattern: "Had + subject + past participle"}
	for _, p := range []Pick{first, second} {
		if err := s.SetPick(p, true); err != nil {
			t.Fatal(err)
		}
	}
	// Collecting again updates the entry instead of adding another.
	first.Note = "非常热的"
	if err := s.SetPick(first, true); err != nil {
		t.Fatal(err)
	}
	got, err := s.Picks("e")
	if err != nil || !reflect.DeepEqual(got, []Pick{first, second}) {
		t.Fatalf("%+v, %v", got, err)
	}
	if other, _ := s.Picks("other"); len(other) != 0 {
		t.Fatalf("another episode must not see them: %+v", other)
	}
	if err := s.SetPick(first, false); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Picks("e"); !reflect.DeepEqual(got, []Pick{second}) {
		t.Fatalf("taking an entry back left %+v", got)
	}
	if err := s.DeleteEpisode("e"); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Picks("e"); len(got) != 0 {
		t.Fatalf("deleting the episode left %+v", got)
	}
}

func TestAllPicksListsOneKindNewestFirstAndOldTablesGainTheType(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// A table made before picks had a type.
	if _, err := s.db.Execute(context.Background(), `DROP TABLE overview_picks`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Execute(context.Background(), `CREATE TABLE overview_picks(episode_id TEXT NOT NULL, kind TEXT NOT NULL, text TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', segment_id TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, PRIMARY KEY(episode_id,kind,text))`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	older := Pick{EpisodeID: "a", Kind: "difficulties", Text: "one", Type: "speech"}
	newer := Pick{EpisodeID: "b", Kind: "difficulties", Text: "two"}
	other := Pick{EpisodeID: "a", Kind: "words", Text: "three"}
	for _, p := range []Pick{older, newer, other} {
		if err := s.SetPick(p, true); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.AllPicks("difficulties")
	if err != nil || !reflect.DeepEqual(got, []Pick{newer, older}) {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestAllPicksAcceptsSeveralKinds(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, p := range []Pick{
		{EpisodeID: "e", Kind: "key_words", Text: "glow"},
		{EpisodeID: "e", Kind: "long_sentences", Text: "What matters is how it ends.", Pattern: "What ... is how ..."},
		{EpisodeID: "e", Kind: "listening", Text: "would have", Type: "缩读"},
		{EpisodeID: "e", Kind: "grammar", Text: "Had I known"},
	} {
		if err := s.SetPick(p, true); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.AllPicks("key_words", "long_sentences", "listening")
	if err != nil || len(got) != 3 {
		t.Fatalf("%+v, %v", got, err)
	}
	kinds := map[string]bool{}
	for _, p := range got {
		kinds[p.Kind] = true
	}
	if !kinds["key_words"] || !kinds["long_sentences"] || !kinds["listening"] || kinds["grammar"] {
		t.Fatalf("unexpected kinds: %+v", got)
	}
}
