package library

import (
	"path/filepath"
	"testing"
)

func TestWorksheetIsKeptAndGoesWithItsEpisode(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "lib.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got, err := s.Worksheet("a"); err != nil || got != "" {
		t.Fatalf("a new episode has worksheet %q, %v", got, err)
	}
	for _, id := range []string{"a", "b"} {
		if err := s.SaveWorksheet(id, "sheet-"+id); err != nil {
			t.Fatal(err)
		}
		if err := s.SaveWorksheetProgress(id, "progress-"+id); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := s.Worksheet("a"); got != "sheet-a" {
		t.Fatalf("worksheet = %q", got)
	}
	if err := s.DeleteEpisode("a"); err != nil {
		t.Fatal(err)
	}
	if sheet, _ := s.Worksheet("a"); sheet != "" {
		t.Errorf("deleting the episode keeps its worksheet: %q", sheet)
	}
	if progress, _ := s.WorksheetProgress("a"); progress != "" {
		t.Errorf("deleting the episode keeps its answers: %q", progress)
	}
	if sheet, _ := s.Worksheet("b"); sheet != "sheet-b" {
		t.Errorf("another episode's worksheet was lost: %q", sheet)
	}
}
