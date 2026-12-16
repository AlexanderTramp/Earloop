package library

import (
	"path/filepath"
	"testing"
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
