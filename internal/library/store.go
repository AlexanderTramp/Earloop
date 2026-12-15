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
	"time"
	"unicode/utf8"

	"earloop/internal/study"
	"github.com/egoist/mygo/plugins/sqlite"
)

// schemaVersion 6 adds local cover images for materials.
const schemaVersion = 6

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
	if len(version.Values) > 0 && version.Values[0][0].(int64) > schemaVersion {
		// A newer version wrote this learning record. Keep it intact beside the
		// new file instead of refusing to start or downgrading its marker.
		from := version.Values[0][0].(int64)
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
	statements := []sqlite.Statement{
		{SQL: `CREATE TABLE IF NOT EXISTS episodes(id TEXT PRIMARY KEY, document TEXT NOT NULL, session TEXT NOT NULL DEFAULT '{}', updated_at INTEGER NOT NULL)`},
		{SQL: `CREATE TABLE IF NOT EXISTS attempts(id INTEGER PRIMARY KEY, episode_id TEXT NOT NULL, version TEXT NOT NULL, segment_id TEXT NOT NULL, document TEXT NOT NULL, created_at INTEGER NOT NULL)`},
		{SQL: `CREATE TABLE IF NOT EXISTS sentence_reviews(episode_id TEXT NOT NULL, version TEXT NOT NULL, segment_id TEXT NOT NULL, document TEXT NOT NULL, PRIMARY KEY(episode_id,version,segment_id))`},
		{SQL: `CREATE TABLE IF NOT EXISTS bookmarks(episode_id TEXT NOT NULL, version TEXT NOT NULL, segment_id TEXT NOT NULL, PRIMARY KEY(episode_id,version,segment_id))`},
		{SQL: `CREATE TABLE IF NOT EXISTS grammar_notes(episode_id TEXT NOT NULL, version TEXT NOT NULL, segment_id TEXT NOT NULL, document TEXT NOT NULL, created_at INTEGER NOT NULL, PRIMARY KEY(episode_id,version,segment_id))`},
		{SQL: `CREATE TABLE IF NOT EXISTS overview_picks(episode_id TEXT NOT NULL, kind TEXT NOT NULL, text TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', type TEXT NOT NULL DEFAULT '', segment_id TEXT NOT NULL DEFAULT '', source TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, PRIMARY KEY(episode_id,kind,text))`},
		{SQL: `CREATE TABLE IF NOT EXISTS ai_results(cache_key TEXT PRIMARY KEY, document TEXT NOT NULL, created_at INTEGER NOT NULL)`},
		{SQL: `CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY,value TEXT NOT NULL)`},
		{SQL: `CREATE TABLE IF NOT EXISTS transcript_versions(episode_id TEXT NOT NULL, version TEXT NOT NULL, document TEXT NOT NULL, PRIMARY KEY(episode_id,version))`},
		{SQL: `CREATE TABLE IF NOT EXISTS shows(id TEXT PRIMARY KEY, document TEXT NOT NULL, added_at INTEGER NOT NULL)`},
		{SQL: `CREATE TABLE IF NOT EXISTS show_items(show_id TEXT NOT NULL, guid TEXT NOT NULL, document TEXT NOT NULL, published INTEGER NOT NULL, episode_id TEXT NOT NULL DEFAULT '', PRIMARY KEY(show_id,guid))`},
		{SQL: `CREATE TABLE IF NOT EXISTS ai_usage(day TEXT NOT NULL, provider TEXT NOT NULL, model TEXT NOT NULL, task TEXT NOT NULL, calls INTEGER NOT NULL, prompt_tokens INTEGER NOT NULL, completion_tokens INTEGER NOT NULL, PRIMARY KEY(day,provider,model,task))`},
		{SQL: `CREATE TABLE IF NOT EXISTS learning(episode_id TEXT PRIMARY KEY, document TEXT NOT NULL)`},
		{SQL: `CREATE TABLE IF NOT EXISTS stars(episode_id TEXT NOT NULL, ability TEXT NOT NULL, day TEXT NOT NULL, earned_at INTEGER NOT NULL, PRIMARY KEY(episode_id,ability))`},
		{SQL: `CREATE TABLE IF NOT EXISTS material_groups(id TEXT PRIMARY KEY, name TEXT NOT NULL UNIQUE COLLATE NOCASE, rank INTEGER NOT NULL)`},
		{SQL: `CREATE TABLE IF NOT EXISTS material_memberships(material_id TEXT PRIMARY KEY NOT NULL, group_id TEXT NOT NULL)`},
		{SQL: `CREATE TABLE IF NOT EXISTS reading_documents(id TEXT PRIMARY KEY,title TEXT NOT NULL,file_hash TEXT NOT NULL,body_hash TEXT NOT NULL,snapshot TEXT NOT NULL,sentence_id TEXT NOT NULL DEFAULT '')`},
		{SQL: `CREATE TABLE IF NOT EXISTS material_covers(material_id TEXT PRIMARY KEY NOT NULL, file TEXT NOT NULL)`},
		{SQL: `PRAGMA user_version=6`},
	}
	if _, err = db.Transaction(context.Background(), statements); err != nil {
		db.Close()
		return nil, err
	}
	if err = s.migratePicks(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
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
	statements := make([]sqlite.Statement, 0, len(tables.Values))
	for _, row := range tables.Values {
		statements = append(statements, sqlite.Statement{SQL: `DELETE FROM "` + row[0].(string) + `"`})
	}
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
