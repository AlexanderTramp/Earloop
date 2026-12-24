package library

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"earloop/internal/study"
)

// Pick is an entry of an episode's 精听 notes that the learner collected: a
// word, a phrase, a long sentence or a place that is hard to hear. It is kept
// with its note and the subtitle line it came from, so that it stays when the
// notes are made again, by another model or from a corrected transcript.
type Pick struct {
	// EpisodeID is the episode the entry was collected from.
	EpisodeID string
	// Kind is the section of the analysis the entry belongs to.
	Kind string
	// Text is the entry itself, and with EpisodeID and Kind identifies it.
	Text string
	Note string
	// Type is what makes a difficulty hard; empty for other kinds.
	Type string
	// Pattern is the main clause skeleton of a long sentence; empty for other
	// kinds.
	Pattern string
	// SegmentID is the subtitle line the entry came from; empty when there was
	// none.
	SegmentID string
	// Source preserves the original clip when subtitle correction replaces its ID.
	Source *study.Segment
}

const pickColumns = `episode_id,kind,text,note,type,segment_id,source,pattern`

// migratePicks adds what older versions of the table lack.
func (s *Store) migratePicks() error {
	for _, column := range []string{"type", "source", "pattern"} {
		r, err := s.db.Query(context.Background(), `SELECT name FROM pragma_table_info('overview_picks') WHERE name=?`, column)
		if err != nil {
			return err
		}
		if len(r.Values) == 0 {
			if _, err := s.db.Execute(context.Background(), `ALTER TABLE overview_picks ADD COLUMN `+column+` TEXT NOT NULL DEFAULT ''`); err != nil {
				return err
			}
		}
	}
	return nil
}

func readPicks(values [][]any) ([]Pick, error) {
	picks := make([]Pick, 0, len(values))
	for _, row := range values {
		p := Pick{EpisodeID: row[0].(string), Kind: row[1].(string), Text: row[2].(string), Note: row[3].(string), Type: row[4].(string), SegmentID: row[5].(string), Pattern: row[7].(string)}
		if source := row[6].(string); source != "" {
			if err := json.Unmarshal([]byte(source), &p.Source); err != nil {
				return nil, err
			}
		}
		picks = append(picks, p)
	}
	return picks, nil
}

// Picks returns the entries collected from an episode, the earliest first.
func (s *Store) Picks(episodeID string) ([]Pick, error) {
	r, err := s.db.Query(context.Background(), `SELECT `+pickColumns+` FROM overview_picks WHERE episode_id=? ORDER BY created_at,rowid`, episodeID)
	if err != nil {
		return nil, err
	}
	return readPicks(r.Values)
}

// AllPicks returns the entries of the given kinds collected from every
// episode, the newest first.
func (s *Store) AllPicks(kinds ...string) ([]Pick, error) {
	if len(kinds) == 0 {
		return nil, nil
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(kinds)), ",")
	args := make([]any, len(kinds))
	for i, kind := range kinds {
		args[i] = kind
	}
	r, err := s.db.Query(context.Background(), `SELECT `+pickColumns+` FROM overview_picks WHERE kind IN (`+marks+`) ORDER BY created_at DESC,rowid DESC`, args...)
	if err != nil {
		return nil, err
	}
	return readPicks(r.Values)
}

// SetPick collects an entry, or takes it back when save is false.
func (s *Store) SetPick(p Pick, save bool) error {
	if !save {
		_, err := s.db.Execute(context.Background(), `DELETE FROM overview_picks WHERE episode_id=? AND kind=? AND text=?`, p.EpisodeID, p.Kind, p.Text)
		return err
	}
	source, err := json.Marshal(p.Source)
	if err != nil {
		return err
	}
	_, err = s.db.Execute(context.Background(), `INSERT INTO overview_picks(`+pickColumns+`,created_at) VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(episode_id,kind,text) DO UPDATE SET note=excluded.note,type=excluded.type,pattern=excluded.pattern,segment_id=excluded.segment_id,source=excluded.source`, p.EpisodeID, p.Kind, p.Text, p.Note, p.Type, p.SegmentID, string(source), p.Pattern, time.Now().UnixNano())
	return err
}
