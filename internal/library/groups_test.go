package library

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"earloop/internal/document"
	"earloop/internal/study"
)

func TestMaterialGroupsAndSnapshot(t *testing.T) {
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
	defer func() { s.Close() }()
	ep := study.Episode{ID: "media", Title: "Original", TranscriptVersion: "v1", MediaPath: "original.mp3"}
	check(s.SaveEpisode(ep))
	check(s.SaveSession(ep.ID, study.Session{Position: 9}))
	m, err := s.Memberships()
	check(err)
	if len(m) != 0 {
		t.Fatal(m)
	}
	a, err := s.CreateGroup(" A ")
	check(err)
	b, err := s.CreateGroup("B")
	check(err)
	if _, err = s.CreateGroup("A"); err == nil {
		t.Fatal("duplicate")
	}
	check(s.OrderGroups([]string{b, a}))
	check(s.RenameGroup(b, "Lessons"))
	if s.OrderGroups([]string{a, a}) == nil {
		t.Fatal("duplicate order")
	}
	src := filepath.Join(dir, "test.txt")
	check(os.WriteFile(src, []byte("Go. Go."), 0600))
	d, err := document.Read(src)
	check(err)
	if _, err = s.ImportDocument(d, "missing"); err == nil {
		t.Fatal("invalid group")
	}
	id, err := s.ImportDocument(d, a)
	check(err)
	check(os.Rename(src, src+".moved"))
	check(s.SaveReadingPosition(id, d.Sentences[1].ID))
	if s.SaveReadingPosition(id, "missing") == nil {
		t.Fatal("invalid position")
	}
	check(s.MoveMaterials([]string{id, ep.ID}, b))
	if s.MoveMaterials([]string{id, "missing"}, a) == nil {
		t.Fatal("partial move")
	}
	check(s.Close())
	s, err = Open(path)
	check(err)
	groups, err := s.Groups()
	check(err)
	if !reflect.DeepEqual(groups, []Group{{b, "Lessons"}, {a, "A"}}) {
		t.Fatal(groups)
	}
	m, err = s.Memberships()
	check(err)
	if m[id] != b || m[ep.ID] != b {
		t.Fatal(m)
	}
	check(s.DeleteGroup(b))
	m, err = s.Memberships()
	check(err)
	if len(m) != 0 {
		t.Fatal(m)
	}
	docs, err := s.Documents()
	check(err)
	if len(docs) != 1 || docs[0].ID != id {
		t.Fatal(docs)
	}
	got, pos, err := s.ReadDocument(id)
	check(err)
	if !reflect.DeepEqual(got, d) || pos != d.Sentences[1].ID {
		t.Fatal(got, pos)
	}
	items, err := s.List()
	check(err)
	if len(items) != 1 || items[0].Session.Position != 9 || items[0].Episode.MediaPath != ep.MediaPath {
		t.Fatal(items)
	}
	check(s.MoveMaterials([]string{id, ep.ID}, a))
	check(s.DeleteEpisode(ep.ID))
	check(s.DeleteDocument(id))
	m, err = s.Memberships()
	check(err)
	if len(m) != 0 {
		t.Fatal(m)
	}
}
