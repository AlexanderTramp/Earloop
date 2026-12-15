package library

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"earloop/internal/outcome"
	"earloop/internal/study"
	"github.com/egoist/mygo/plugins/sqlite"
)

func rawOutcomeDB(t *testing.T, path string, version int, includeEvents bool, extra ...string) {
	t.Helper()
	ctx := context.Background()
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var statements []sqlite.Statement
	for i, create := range schemaTables {
		if !includeEvents && i == len(schemaTables)-1 {
			continue
		}
		statements = append(statements, sqlite.Statement{SQL: create})
	}
	for _, sql := range extra {
		statements = append(statements, sqlite.Statement{SQL: sql})
	}
	statements = append(statements, sqlite.Statement{SQL: `PRAGMA user_version=` + string(rune('0'+version))})
	if _, err = db.Transaction(ctx, statements); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
}

func rawUserVersion(t *testing.T, path string) int64 {
	t.Helper()
	db, err := sqlite.Open(context.Background(), path, sqlite.OpenOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r, err := db.Query(context.Background(), `PRAGMA user_version`)
	if err != nil || len(r.Values) == 0 {
		t.Fatalf("user_version: %+v %v", r.Values, err)
	}
	v, _ := r.Values[0][0].(int64)
	return v
}

func TestOpenKeepsV6SchemaAndAddsLearningEventsTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v6.sqlite")
	rawOutcomeDB(t, path, 6, false)
	ctx := context.Background()
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Execute(ctx, `INSERT INTO settings(key,value) VALUES('probe','keep')`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.NewerBackup() != "" {
		t.Fatalf("v6 was backed up: %q", s.NewerBackup())
	}
	if got := rawUserVersion(t, path); got != 6 {
		t.Fatalf("user_version = %d, want 6", got)
	}
	if value, err := s.Get("probe"); err != nil || value != "keep" {
		t.Fatalf("v6 data lost: %q %v", value, err)
	}
	if ok, err := tableExists(s.db, "learning_events"); err != nil || !ok {
		t.Fatalf("learning_events missing: %v %v", ok, err)
	}
}

func TestOpenRecognizesDevelopmentV7AndMarksItSix(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev-v7.sqlite")
	rawOutcomeDB(t, path, 7, true)
	ctx := context.Background()
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Execute(ctx, `INSERT INTO settings(key,value) VALUES('probe','keep')`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if _, err = db.Execute(ctx, `INSERT INTO learning_events(day,kind,episode_id,version,unit_id,episode_title,independence,correct,created_at) VALUES('2026-01-02','dictation','ep','v1','u1','Old','independent',1,1700000000)`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	attempt, err := json.Marshal(Attempt{
		EpisodeID: "ep", Version: "v1", SegmentID: "u1", Answer: "answer",
		Grade:        study.GradeDictation("answer", "answer"),
		ReviewResult: "independent",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Execute(ctx, `INSERT INTO attempts(episode_id,version,segment_id,document,created_at) VALUES('ep','v1','u1',?,1700000100)`, string(attempt)); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.NewerBackup() != "" {
		t.Fatalf("compatible development v7 was backed up: %q", s.NewerBackup())
	}
	if got := rawUserVersion(t, path); got != 6 {
		t.Fatalf("user_version = %d, want 6", got)
	}
	if value, err := s.Get("probe"); err != nil || value != "keep" {
		t.Fatalf("development v7 data lost: %q %v", value, err)
	}
	events, err := s.LearningEvents()
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Day != "2026-01-02" || events[0].UnitID != "u1" {
		t.Fatalf("development v7 events were remapped: %+v", events)
	}
	if _, err := os.Stat(path + ".v7.bak"); !os.IsNotExist(err) {
		t.Fatalf("unexpected backup file: %v", err)
	}
}

func TestUnknownV7AndFutureVersionsAreBackedUp(t *testing.T) {
	for _, tc := range []struct {
		name           string
		version        int
		extra          []string
		backupSuffix   string
		preserveObject string
	}{
		{name: "unknown v7 extra table", version: 7, extra: []string{`CREATE TABLE future_notes(note TEXT)`}, backupSuffix: ".v7.bak", preserveObject: "future_notes"},
		{name: "future v8", version: 8, backupSuffix: ".v8.bak", preserveObject: "learning_events"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "future.sqlite")
			rawOutcomeDB(t, path, tc.version, true, tc.extra...)
			ctx := context.Background()
			db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = db.Execute(ctx, `INSERT INTO settings(key,value) VALUES('probe','keep')`); err != nil {
				db.Close()
				t.Fatal(err)
			}
			db.Close()

			s, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			backup := path + tc.backupSuffix
			if s.NewerBackup() != backup {
				t.Fatalf("backup = %q, want %q", s.NewerBackup(), backup)
			}
			if got := rawUserVersion(t, path); got != 6 {
				t.Fatalf("new store user_version = %d, want 6", got)
			}
			if value, err := s.Get("probe"); err != nil || value != "" {
				t.Fatalf("new store kept old data: %q %v", value, err)
			}
			if got := rawUserVersion(t, backup); got != int64(tc.version) {
				t.Fatalf("backup user_version = %d, want %d", got, tc.version)
			}
			backupDB, err := sqlite.Open(ctx, backup, sqlite.OpenOptions{ReadOnly: true})
			if err != nil {
				t.Fatal(err)
			}
			defer backupDB.Close()
			if value, err := backupDB.Query(ctx, `SELECT value FROM settings WHERE key='probe'`); err != nil || len(value.Values) != 1 || value.Values[0][0] != "keep" {
				t.Fatalf("backup lost data: %+v %v", value.Values, err)
			}
			if ok, err := tableExists(backupDB, tc.preserveObject); err != nil || !ok {
				t.Fatalf("backup missing %s: %v %v", tc.preserveObject, ok, err)
			}
		})
	}
}

func withLocal(t *testing.T, loc *time.Location) {
	t.Helper()
	old := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = old })
}

func saveOldAttempt(t *testing.T, s *Store, segment string, created int64) {
	t.Helper()
	attempt := Attempt{
		EpisodeID: "ep", Version: "v1", SegmentID: segment, Answer: "Hello there",
		Grade:        study.GradeDictation("Hello there", "Hello there"),
		ReviewResult: "independent",
	}
	if err := s.SaveReviews(nil, &attempt); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Execute(context.Background(), `UPDATE attempts SET created_at=? WHERE segment_id=?`, created, segment); err != nil {
		t.Fatal(err)
	}
}

func TestOutcomeHistoryWatermarkSurvivesTimezoneChangesAndReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.sqlite")
	withLocal(t, time.UTC)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ep := study.Episode{ID: "ep", Title: "Old talk", TranscriptVersion: "v1", Segments: []study.Segment{{ID: "u1", Start: 0, End: 2, Text: "Hello there."}}}
	if err := s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	// 23:30 UTC is the previous calendar day in UTC but the next one at +8.
	oldCreated := time.Date(2026, time.October, 12, 23, 30, 0, 0, time.UTC).Unix()
	saveOldAttempt(t, s, "u1", oldCreated)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// First open imports the historical attempt once on its UTC day.
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	events, err := s.LearningEvents()
	if err != nil || len(events) != 1 || events[0].Day != "2026-10-12" {
		t.Fatalf("first import = %+v %v", events, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// A timezone change must neither rescan nor remap the old history.
	withLocal(t, time.FixedZone("UTC+8", 8*60*60))
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	events, err = s.LearningEvents()
	if err != nil || len(events) != 1 || events[0].Day != "2026-10-12" {
		t.Fatalf("history remapped after timezone change = %+v %v", events, err)
	}

	// A new attempt recorded together with its event is not remapped on the
	// next start either.
	saveOldAttempt(t, s, "u2", oldCreated)
	if _, err := s.RecordOutcome(outcome.Event{
		Day: "2026-10-12", Kind: outcome.KindReview, EpisodeID: "ep", Version: "v1", UnitID: "u2",
		EpisodeTitle: "Old talk", Independence: outcome.IndependenceIndependent, Correct: true, CreatedAt: oldCreated,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	withLocal(t, time.UTC)
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	events, err = s.LearningEvents()
	if err != nil || len(events) != 2 {
		t.Fatalf("new recorded event was remapped: %+v %v", events, err)
	}
	for _, e := range events {
		if e.Day != "2026-10-12" {
			t.Fatalf("event day changed: %+v", e)
		}
	}

	// Only a genuinely new attempt is imported on the next open.
	saveOldAttempt(t, s, "u3", oldCreated)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	events, err = s.LearningEvents()
	if err != nil || len(events) != 3 {
		t.Fatalf("new attempt not supplemented once: %+v %v", events, err)
	}

	// Reset clears the watermark and the ledger, so history import works again.
	if err := s.Reset(); err != nil {
		t.Fatal(err)
	}
	if events, _ = s.LearningEvents(); len(events) != 0 {
		t.Fatalf("reset kept events: %+v", events)
	}
	if watermark, found, err := s.outcomeWatermark(); err != nil || !found || watermark != 0 {
		t.Fatalf("reset watermark = %d, %v, %v", watermark, found, err)
	}
	saveOldAttempt(t, s, "u4", oldCreated)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	events, err = s.LearningEvents()
	if err != nil || len(events) != 1 || events[0].UnitID != "u4" {
		t.Fatalf("import after reset = %+v %v", events, err)
	}
}
