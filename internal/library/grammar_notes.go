package library

import (
	"context"
	"time"

	"earloop/internal/study"
)

// GrammarNotes returns the grammar analyses saved for the episode's current
// transcript: the model's answer by sentence ID.
func (s *Store) GrammarNotes(ep study.Episode) (map[string]string, error) {
	r, err := s.db.Query(context.Background(), `SELECT segment_id,document FROM grammar_notes WHERE episode_id=? AND version=?`, ep.ID, ep.TranscriptVersion)
	if err != nil {
		return nil, err
	}
	notes := map[string]string{}
	for _, row := range r.Values {
		notes[row[0].(string)] = row[1].(string)
	}
	return notes, nil
}

// SaveGrammarNote keeps the analysis of a sentence, replacing an earlier one.
func (s *Store) SaveGrammarNote(ep study.Episode, id, document string) error {
	_, err := s.db.Execute(context.Background(), `INSERT INTO grammar_notes(episode_id,version,segment_id,document,created_at) VALUES(?,?,?,?,?) ON CONFLICT(episode_id,version,segment_id) DO UPDATE SET document=excluded.document,created_at=excluded.created_at`, ep.ID, ep.TranscriptVersion, id, document, time.Now().Unix())
	return err
}

// DeleteGrammarNote drops the saved analysis of a sentence.
func (s *Store) DeleteGrammarNote(ep study.Episode, id string) error {
	_, err := s.db.Execute(context.Background(), `DELETE FROM grammar_notes WHERE episode_id=? AND version=? AND segment_id=?`, ep.ID, ep.TranscriptVersion, id)
	return err
}
