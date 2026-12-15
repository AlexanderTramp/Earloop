package library

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"earloop/internal/document"
	"earloop/internal/study"
)

func TestMaterialCoversPersistWithMaterialsAndTheirDeletion(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "library.sqlite")
	s, err := Open(path)
	check(err)
	ep := study.Episode{ID: "media", Title: "Media", TranscriptVersion: "v1", MediaPath: "media.mp3"}
	check(s.SaveEpisode(ep))
	src := filepath.Join(dir, "lesson.txt")
	check(os.WriteFile(src, []byte("First sentence. Second sentence."), 0o600))
	d, err := document.Read(src)
	check(err)
	id, err := s.ImportDocument(d, "")
	check(err)

	if err = s.SetMaterialCover("", "a.png"); err == nil {
		t.Fatal("empty id accepted")
	}
	if err = s.SetMaterialCover(ep.ID, ""); err == nil {
		t.Fatal("empty file accepted")
	}
	check(s.SetMaterialCover(ep.ID, "first.png"))
	check(s.SetMaterialCover(ep.ID, "second.png"))
	check(s.SetMaterialCover(id, "lesson.png"))
	want := map[string]string{ep.ID: "second.png", id: "lesson.png"}
	covers, err := s.MaterialCovers()
	check(err)
	if !reflect.DeepEqual(covers, want) {
		t.Fatalf("covers = %v, want %v", covers, want)
	}
	// The choices survive reopening the store.
	check(s.Close())
	s, err = Open(path)
	check(err)
	defer s.Close()
	covers, err = s.MaterialCovers()
	check(err)
	if !reflect.DeepEqual(covers, want) {
		t.Fatalf("reopened covers = %v, want %v", covers, want)
	}

	check(s.DeleteEpisode(ep.ID))
	covers, err = s.MaterialCovers()
	check(err)
	if !reflect.DeepEqual(covers, map[string]string{id: "lesson.png"}) {
		t.Fatalf("episode deletion left cover: %v", covers)
	}
	check(s.DeleteDocument(id))
	covers, err = s.MaterialCovers()
	check(err)
	if len(covers) != 0 {
		t.Fatalf("document deletion left cover: %v", covers)
	}
	// Reset clears cover choices with everything else.
	check(s.SetMaterialCover("orphan", "old.png"))
	check(s.Reset())
	covers, err = s.MaterialCovers()
	check(err)
	if len(covers) != 0 {
		t.Fatalf("reset left covers: %v", covers)
	}
}
