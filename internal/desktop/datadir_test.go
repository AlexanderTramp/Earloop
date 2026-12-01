package desktop

import (
	"earloop/internal/library"
	"earloop/internal/study"
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultDataDirMovesTheOldFolder(t *testing.T) {
	base := t.TempDir()
	if got := DefaultDataDir(base); got != filepath.Join(base, "Earloop") {
		t.Fatalf("fresh install: %s", got)
	}
	legacy := filepath.Join(base, legacyDirName)
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "library.sqlite"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := DefaultDataDir(base)
	if got != filepath.Join(base, "Earloop") {
		t.Fatalf("upgrade: %s", got)
	}
	if data, err := os.ReadFile(filepath.Join(got, "library.sqlite")); err != nil || string(data) != "data" {
		t.Fatalf("the old data must come along: %v", err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatal("the old folder is gone after the move")
	}
	// A second start finds the new folder and leaves everything alone.
	if DefaultDataDir(base) != got {
		t.Fatal("the new folder stays the data folder")
	}
}

func TestDefaultDataDirKeepsNewDataWhenBothExist(t *testing.T) {
	base := t.TempDir()
	for _, name := range []string{dataDirName, legacyDirName} {
		if err := os.MkdirAll(filepath.Join(base, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if got := DefaultDataDir(base); got != filepath.Join(base, dataDirName) {
		t.Fatalf("both exist: %s", got)
	}
	if _, err := os.Stat(filepath.Join(base, legacyDirName)); err != nil {
		t.Fatal("an old folder next to a new one is not touched")
	}
}

func TestRebaseLegacyMediaFollowsTheRenamedFolder(t *testing.T) {
	base := t.TempDir()
	data := filepath.Join(base, "Earloop")
	s, err := library.Open(filepath.Join(data, "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	moved := filepath.Join(base, legacyDirName, "media", "a.mp4")
	own := filepath.Join(base, "Music", "b.mp4")
	for id, path := range map[string]string{"a": moved, "b": own} {
		ep := study.Episode{ID: id, Title: id, MediaPath: path, TranscriptVersion: "v1"}
		if err = s.SaveEpisode(ep); err != nil {
			t.Fatal(err)
		}
	}
	if err = RebaseLegacyMedia(s, data); err != nil {
		t.Fatal(err)
	}
	items, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, item := range items {
		got[item.Episode.ID] = item.Episode.MediaPath
	}
	if got["a"] != filepath.Join(data, "media", "a.mp4") {
		t.Fatalf("a downloaded file follows the folder: %s", got["a"])
	}
	if got["b"] != own {
		t.Fatalf("a file the user imported stays where it is: %s", got["b"])
	}
}

func TestRebaseLegacyMediaWaitsWhileTheOldFolderExists(t *testing.T) {
	base := t.TempDir()
	data := filepath.Join(base, "Earloop")
	s, err := library.Open(filepath.Join(data, "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	old := filepath.Join(base, legacyDirName, "media")
	if err = os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	if err = s.SaveEpisode(study.Episode{ID: "a", MediaPath: filepath.Join(old, "a.mp4"), TranscriptVersion: "v1"}); err != nil {
		t.Fatal(err)
	}
	if err = RebaseLegacyMedia(s, data); err != nil {
		t.Fatal(err)
	}
	items, _ := s.List()
	if items[0].Episode.MediaPath != filepath.Join(old, "a.mp4") {
		t.Fatalf("paths that still work are left alone: %s", items[0].Episode.MediaPath)
	}
}
