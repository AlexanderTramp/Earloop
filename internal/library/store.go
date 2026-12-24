// Package library persists imported content and learning history. Transcript
// versions and attempts are stored together, so replacing subtitles does not
// attach an old answer to a different sentence.
package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"earloop/internal/study"
	"github.com/egoist/mygo/plugins/sqlite"
)

// schemaVersion 6 adds local cover images for materials. The independent
// learning_events ledger is added without changing the version, so v6 stores
// open in place; a short-lived development v7 is recognised and marked back
// to 6 only when its complete schema is compatible.
const schemaVersion = 6

var schemaTables = []string{
	`CREATE TABLE IF NOT EXISTS episodes(id TEXT PRIMARY KEY, document TEXT NOT NULL, session TEXT NOT NULL DEFAULT '{}', updated_at INTEGER NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS attempts(id INTEGER PRIMARY KEY, episode_id TEXT NOT NULL, version TEXT NOT NULL, segment_id TEXT NOT NULL, document TEXT NOT NULL, created_at INTEGER NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS sentence_reviews(episode_id TEXT NOT NULL, version TEXT NOT NULL, segment_id TEXT NOT NULL, document TEXT NOT NULL, PRIMARY KEY(episode_id,version,segment_id))`,
	`CREATE TABLE IF NOT EXISTS bookmarks(episode_id TEXT NOT NULL, version TEXT NOT NULL, segment_id TEXT NOT NULL, PRIMARY KEY(episode_id,version,segment_id))`,
	`CREATE TABLE IF NOT EXISTS grammar_notes(episode_id TEXT NOT NULL, version TEXT NOT NULL, segment_id TEXT NOT NULL, document TEXT NOT NULL, created_at INTEGER NOT NULL, PRIMARY KEY(episode_id,version,segment_id))`,
	`CREATE TABLE IF NOT EXISTS overview_picks(episode_id TEXT NOT NULL, kind TEXT NOT NULL, text TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', type TEXT NOT NULL DEFAULT '', segment_id TEXT NOT NULL DEFAULT '', source TEXT NOT NULL DEFAULT '', pattern TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, PRIMARY KEY(episode_id,kind,text))`,
	`CREATE TABLE IF NOT EXISTS ai_results(cache_key TEXT PRIMARY KEY, document TEXT NOT NULL, created_at INTEGER NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY,value TEXT NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS transcript_versions(episode_id TEXT NOT NULL, version TEXT NOT NULL, document TEXT NOT NULL, PRIMARY KEY(episode_id,version))`,
	`CREATE TABLE IF NOT EXISTS shows(id TEXT PRIMARY KEY, document TEXT NOT NULL, added_at INTEGER NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS show_items(show_id TEXT NOT NULL, guid TEXT NOT NULL, document TEXT NOT NULL, published INTEGER NOT NULL, episode_id TEXT NOT NULL DEFAULT '', PRIMARY KEY(show_id,guid))`,
	`CREATE TABLE IF NOT EXISTS ai_usage(day TEXT NOT NULL, provider TEXT NOT NULL, model TEXT NOT NULL, task TEXT NOT NULL, calls INTEGER NOT NULL, prompt_tokens INTEGER NOT NULL, completion_tokens INTEGER NOT NULL, PRIMARY KEY(day,provider,model,task))`,
	`CREATE TABLE IF NOT EXISTS learning(episode_id TEXT PRIMARY KEY, document TEXT NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS stars(episode_id TEXT NOT NULL, ability TEXT NOT NULL, day TEXT NOT NULL, earned_at INTEGER NOT NULL, PRIMARY KEY(episode_id,ability))`,
	`CREATE TABLE IF NOT EXISTS material_groups(id TEXT PRIMARY KEY, name TEXT NOT NULL UNIQUE COLLATE NOCASE, rank INTEGER NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS material_memberships(material_id TEXT PRIMARY KEY NOT NULL, group_id TEXT NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS reading_documents(id TEXT PRIMARY KEY,title TEXT NOT NULL,file_hash TEXT NOT NULL,body_hash TEXT NOT NULL,snapshot TEXT NOT NULL,sentence_id TEXT NOT NULL DEFAULT '')`,
	`CREATE TABLE IF NOT EXISTS material_covers(material_id TEXT PRIMARY KEY NOT NULL, file TEXT NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS learning_events(day TEXT NOT NULL, kind TEXT NOT NULL, episode_id TEXT NOT NULL DEFAULT '', version TEXT NOT NULL DEFAULT '', unit_id TEXT NOT NULL DEFAULT '', episode_title TEXT NOT NULL DEFAULT '', independence TEXT NOT NULL DEFAULT '', correct INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, PRIMARY KEY(day,kind,episode_id,version,unit_id))`,
}

type Store struct {
	db          *sqlite.DB
	newerBackup string
}
type Item struct {
	Episode study.Episode
	Session study.Session
	// Updated is when the episode was imported or last studied (Unix seconds).
	Updated int64
}
type Attempt struct {
	EpisodeID, Version, SegmentID, Answer string
	Grade                                 study.Grade
	// SourceIDs maps an attempt on a derived practice unit back to persisted transcript cues.
	SourceIDs    []string `json:",omitempty"`
	ReviewResult string   `json:",omitempty"`
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	db, err := sqlite.Open(context.Background(), path, sqlite.OpenOptions{})
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	version, err := db.Query(context.Background(), `PRAGMA user_version`)
	if err != nil {
		db.Close()
		return nil, err
	}
	currentVersion := int64(0)
	if len(version.Values) > 0 {
		currentVersion, _ = version.Values[0][0].(int64)
	}
	compatibleV7 := false
	if currentVersion == 7 {
		ok, err := compatibleOutcomeV7(db)
		if err != nil {
			db.Close()
			return nil, err
		}
		compatibleV7 = ok
	}
	if currentVersion > schemaVersion && !compatibleV7 {
		// A newer version wrote this learning record. Keep it intact beside the
		// new file instead of refusing to start or downgrading its marker.
		from := currentVersion
		if err = db.Close(); err != nil {
			return nil, err
		}
		backup, err := backupNewerDatabase(path, from)
		if err != nil {
			return nil, err
		}
		db, err = sqlite.Open(context.Background(), path, sqlite.OpenOptions{})
		if err != nil {
			return nil, err
		}
		s = &Store{db: db, newerBackup: backup}
	}
	if err = os.Chmod(path, 0600); err != nil {
		db.Close()
		return nil, err
	}
	hadLearningEvents, err := tableExists(db, "learning_events")
	if err != nil {
		db.Close()
		return nil, err
	}
	statements := make([]sqlite.Statement, 0, len(schemaTables)+1)
	for _, create := range schemaTables {
		statements = append(statements, sqlite.Statement{SQL: create})
	}
	statements = append(statements, sqlite.Statement{SQL: `PRAGMA user_version=6`})
	if _, err = db.Transaction(context.Background(), statements); err != nil {
		db.Close()
		return nil, err
	}
	if err = s.migratePicks(); err != nil {
		db.Close()
		return nil, err
	}
	if err = s.importOutcomeHistory(hadLearningEvents); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func tableExists(db *sqlite.DB, name string) (bool, error) {
	r, err := db.Query(context.Background(), `SELECT 1 FROM sqlite_master WHERE type='table' AND name=?`, name)
	if err != nil {
		return false, err
	}
	return len(r.Values) > 0, nil
}

func quoteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func schemaFingerprint(ctx context.Context, db *sqlite.DB) ([]string, error) {
	objects, err := db.Query(ctx, `SELECT type,name FROM sqlite_master ORDER BY type,name`)
	if err != nil {
		return nil, err
	}
	var lines []string
	var tables []string
	for _, row := range objects.Values {
		kind, _ := row[0].(string)
		name, _ := row[1].(string)
		switch kind {
		case "table":
			if strings.HasPrefix(name, "sqlite_") {
				continue
			}
			tables = append(tables, name)
			lines = append(lines, "table:"+name)
		case "index":
			if !strings.HasPrefix(name, "sqlite_autoindex_") {
				lines = append(lines, "unexpected-index:"+name)
			}
		default:
			lines = append(lines, "unexpected-"+kind+":"+name)
		}
	}
	for _, table := range tables {
		quoted := quoteIdentifier(table)
		columns, err := db.Query(ctx, `PRAGMA table_info(`+quoted+`)`)
		if err != nil {
			return nil, err
		}
		for _, row := range columns.Values {
			lines = append(lines, fmt.Sprintf("column:%s|%v|%v|%v|%v|%v", table, row[1], row[2], row[3], row[4], row[5]))
		}
		foreign, err := db.Query(ctx, `PRAGMA foreign_key_list(`+quoted+`)`)
		if err != nil {
			return nil, err
		}
		for _, row := range foreign.Values {
			lines = append(lines, fmt.Sprintf("foreign-key:%s|%v", table, row))
		}
		indexes, err := db.Query(ctx, `PRAGMA index_list(`+quoted+`)`)
		if err != nil {
			return nil, err
		}
		for _, row := range indexes.Values {
			indexName, _ := row[1].(string)
			if !strings.HasPrefix(indexName, "sqlite_autoindex_") {
				lines = append(lines, fmt.Sprintf("index:%s|%s", table, indexName))
				continue
			}
			info, err := db.Query(ctx, `PRAGMA index_info(`+quoteIdentifier(indexName)+`)`)
			if err != nil {
				return nil, err
			}
			columns := make([]string, 0, len(info.Values))
			for _, col := range info.Values {
				columns = append(columns, fmt.Sprintf("%v:%v", col[0], col[2]))
			}
			lines = append(lines, fmt.Sprintf("autoindex:%s|%v|%v|%v|%v|%s", table, indexName, row[2], row[3], row[4], strings.Join(columns, ",")))
		}
	}
	sort.Strings(lines)
	return lines, nil
}

func fullExpectedSchemaFingerprint() ([]string, error) {
	ctx := context.Background()
	db, err := sqlite.Open(ctx, ":memory:", sqlite.OpenOptions{})
	if err != nil {
		return nil, err
	}
	defer db.Close()
	statements := make([]sqlite.Statement, 0, len(schemaTables))
	for _, create := range schemaTables {
		statements = append(statements, sqlite.Statement{SQL: create})
	}
	if _, err = db.Transaction(ctx, statements); err != nil {
		return nil, err
	}
	return schemaFingerprint(ctx, db)
}

// compatibleOutcomeV7 recognises only a development v7 database whose complete
// schema equals the v6 schema plus the learning_events table, allowing SQLite's
// own autoindexes. Any extra object or changed table is left untouched for the
// newer-version backup path.
func compatibleOutcomeV7(db *sqlite.DB) (bool, error) {
	ctx := context.Background()
	actual, err := schemaFingerprint(ctx, db)
	if err != nil {
		return false, err
	}
	expected, err := fullExpectedSchemaFingerprint()
	if err != nil {
		return false, err
	}
	if len(actual) != len(expected) {
		return false, nil
	}
	for i := range expected {
		if actual[i] != expected[i] {
			return false, nil
		}
	}
	return true, nil
}

func backupNewerDatabase(path string, version int64) (string, error) {
	for n := 0; ; n++ {
		suffix := fmt.Sprintf(".v%d.bak", version)
		if n > 0 {
			suffix = fmt.Sprintf(".v%d.%d.bak", version, n)
		}
		backup := path + suffix
		if _, err := os.Stat(backup); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		for _, pair := range [][2]string{{path + "-wal", backup + "-wal"}, {path + "-shm", backup + "-shm"}, {path, backup}} {
			if err := os.Rename(pair[0], pair[1]); err != nil && !errors.Is(err, os.ErrNotExist) {
				return "", err
			}
		}
		return backup, nil
	}
}

// NewerBackup is the path of a learning record from a newer app version that
// was moved aside when this store opened with a fresh record; empty otherwise.
func (s *Store) NewerBackup() string { return s.newerBackup }

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) ClearAIResults() error {
	_, err := s.db.Execute(context.Background(), `DELETE FROM ai_results`)
	return err
}

// Reset deletes every record: episodes and their study history, subscriptions,
// reviews, stars, cached AI results and saved settings. The schema stays, so
// the store is as empty as on the first launch.
func (s *Store) Reset() error {
	tables, err := s.db.Query(context.Background(), `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		return err
	}
	statements := make([]sqlite.Statement, 0, len(tables.Values)+1)
	for _, row := range tables.Values {
		statements = append(statements, sqlite.Statement{SQL: `DELETE FROM "` + row[0].(string) + `"`})
	}
	// A reset store starts history import from the beginning again, now that
	// the old attempts and events are gone.
	statements = append(statements, watermarkStatement(0))
	_, err = s.db.Transaction(context.Background(), statements)
	return err
}

func (s *Store) SaveEpisode(ep study.Episode) error {
	b, err := json.Marshal(ep)
	if err != nil {
		return err
	}
	_, err = s.db.Transaction(context.Background(), []sqlite.Statement{
		{SQL: `INSERT INTO transcript_versions(episode_id,version,document) VALUES(?,?,?) ON CONFLICT(episode_id,version) DO UPDATE SET document=excluded.document`, Args: []any{ep.ID, ep.TranscriptVersion, string(b)}},
		{SQL: `INSERT INTO episodes(id,document,updated_at) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET document=excluded.document,updated_at=excluded.updated_at,session=CASE WHEN json_extract(episodes.document,'$.transcriptVersion')=json_extract(excluded.document,'$.transcriptVersion') THEN episodes.session ELSE '{}' END`, Args: []any{ep.ID, string(b), time.Now().Unix()}},
	})
	return err
}

// Episode reads one imported episode, reporting false when it is not stored.
func (s *Store) Episode(id string) (study.Episode, bool, error) {
	var ep study.Episode
	r, err := s.db.Query(context.Background(), `SELECT document FROM episodes WHERE id=?`, id)
	if err != nil || len(r.Values) == 0 {
		return ep, false, err
	}
	if err = json.Unmarshal([]byte(r.Values[0][0].(string)), &ep); err != nil {
		return study.Episode{}, false, fmt.Errorf("内容库数据无法读取：%w", err)
	}
	return ep, true, nil
}

// DeleteEpisode removes an episode with its transcript versions, study
// session, learning progress, dictation attempts, bookmarks, saved grammar
// analyses and collected entries of the content analysis. A reading document
// whose ID is shared with synthetic narration is removed too. Stars stay: they
// are earned, and the episode's progress is not what they are. A subscription
// episode that became it is listed as not imported again. Cached AI answers
// are keyed by content and left alone.
func (s *Store) DeleteEpisode(id string) error {
	_, err := s.db.Transaction(context.Background(), []sqlite.Statement{
		{SQL: `DELETE FROM attempts WHERE episode_id=?`, Args: []any{id}},
		{SQL: `DELETE FROM learning_events WHERE episode_id=?`, Args: []any{id}},
		{SQL: `DELETE FROM sentence_reviews WHERE episode_id=?`, Args: []any{id}},
		{SQL: `DELETE FROM bookmarks WHERE episode_id=?`, Args: []any{id}},
		{SQL: `DELETE FROM grammar_notes WHERE episode_id=?`, Args: []any{id}},
		{SQL: `DELETE FROM overview_picks WHERE episode_id=?`, Args: []any{id}},
		{SQL: `DELETE FROM learning WHERE episode_id=?`, Args: []any{id}},
		{SQL: `DELETE FROM settings WHERE key=?`, Args: []any{difficultyKey(id)}},
		{SQL: `DELETE FROM settings WHERE key=?`, Args: []any{worksheetKey(id)}},
		{SQL: `DELETE FROM settings WHERE key=?`, Args: []any{worksheetProgressKey(id)}},
		{SQL: `DELETE FROM transcript_versions WHERE episode_id=?`, Args: []any{id}},
		{SQL: `UPDATE show_items SET episode_id='' WHERE episode_id=?`, Args: []any{id}},
		{SQL: `DELETE FROM material_memberships WHERE material_id=?`, Args: []any{id}},
		{SQL: `DELETE FROM material_covers WHERE material_id=?`, Args: []any{id}},
		{SQL: `DELETE FROM reading_documents WHERE id=?`, Args: []any{id}},
		{SQL: `DELETE FROM episodes WHERE id=?`, Args: []any{id}},
	})
	return err
}

// RebaseMedia points the media of every episode stored under the folder from
// at the folder to instead, for a data folder that was renamed. Both folders
// end with a path separator.
func (s *Store) RebaseMedia(from, to string) error {
	n := utf8.RuneCountInString(from)
	statements := make([]sqlite.Statement, 0, 2)
	for _, table := range []string{"episodes", "transcript_versions"} {
		statements = append(statements, sqlite.Statement{
			SQL:  `UPDATE ` + table + ` SET document=json_set(document,'$.mediaPath',?||substr(json_extract(document,'$.mediaPath'),?)) WHERE substr(json_extract(document,'$.mediaPath'),1,?)=?`,
			Args: []any{to, n + 1, n, from},
		})
	}
	_, err := s.db.Transaction(context.Background(), statements)
	return err
}

func (s *Store) List() ([]Item, error) {
	r, err := s.db.Query(context.Background(), `SELECT document,session,updated_at FROM episodes ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(r.Values))
	for _, row := range r.Values {
		var item Item
		if err = json.Unmarshal([]byte(row[0].(string)), &item.Episode); err != nil {
			return nil, fmt.Errorf("内容库数据无法读取：%w", err)
		}
		if err = json.Unmarshal([]byte(row[1].(string)), &item.Session); err != nil {
			return nil, fmt.Errorf("学习进度无法读取：%w", err)
		}
		item.Updated, _ = row[2].(int64)
		if item.Session.Rate <= 0 {
			item.Session.Rate = 1
		}
		if item.Session.Mode == "" {
			item.Session.Mode = study.Watch
		}
		items = append(items, item)
	}
	return items, nil
}

// SaveSession stores study progress and marks the episode as recently studied.
func (s *Store) SaveSession(id string, session study.Session) error {
	b, err := json.Marshal(session)
	if err != nil {
		return err
	}
	_, err = s.db.Execute(context.Background(), `UPDATE episodes SET session=?,updated_at=? WHERE id=?`, string(b), time.Now().Unix(), id)
	return err
}

func (s *Store) Bookmarks(ep study.Episode) (map[string]bool, error) {
	r, err := s.db.Query(context.Background(), `SELECT segment_id FROM bookmarks WHERE episode_id=? AND version=?`, ep.ID, ep.TranscriptVersion)
	if err != nil {
		return nil, err
	}
	m := map[string]bool{}
	for _, row := range r.Values {
		m[row[0].(string)] = true
	}
	return m, nil
}

func (s *Store) Bookmark(ep study.Episode, id string, save bool) error {
	query := `INSERT OR IGNORE INTO bookmarks(episode_id,version,segment_id) VALUES(?,?,?)`
	if !save {
		query = `DELETE FROM bookmarks WHERE episode_id=? AND version=? AND segment_id=?`
	}
	_, err := s.db.Execute(context.Background(), query, ep.ID, ep.TranscriptVersion, id)
	return err
}

func (s *Store) Get(key string) (string, error) {
	r, err := s.db.Query(context.Background(), `SELECT value FROM settings WHERE key=?`, key)
	if err != nil {
		return "", err
	}
	if len(r.Values) == 0 {
		return "", nil
	}
	return r.Values[0][0].(string), nil
}
func (s *Store) Set(key, value string) error {
	_, err := s.db.Execute(context.Background(), `INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}
func (s *Store) AIResult(key string) (string, error) {
	r, err := s.db.Query(context.Background(), `SELECT document FROM ai_results WHERE cache_key=?`, key)
	if err != nil {
		return "", err
	}
	if len(r.Values) == 0 {
		return "", nil
	}
	return r.Values[0][0].(string), nil
}

const saveAIResultSQL = `INSERT INTO ai_results(cache_key,document,created_at) VALUES(?,?,?) ON CONFLICT(cache_key) DO UPDATE SET document=excluded.document,created_at=excluded.created_at`

func (s *Store) SaveAIResult(key, text string) error {
	_, err := s.db.Execute(context.Background(), saveAIResultSQL, key, text, time.Now().Unix())
	return err
}

// SaveAIResults replaces all parts of a regenerated answer together.
func (s *Store) SaveAIResults(documents map[string]string) error {
	now := time.Now().Unix()
	statements := make([]sqlite.Statement, 0, len(documents))
	for key, text := range documents {
		statements = append(statements, sqlite.Statement{SQL: saveAIResultSQL, Args: []any{key, text, now}})
	}
	_, err := s.db.Transaction(context.Background(), statements)
	return err
}
