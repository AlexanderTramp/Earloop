package library

import (
	"context"
	"encoding/json"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/plugins/sqlite"
)

func attemptStatement(a Attempt) (sqlite.Statement, error) {
	data, err := json.Marshal(a)
	return sqlite.Statement{
		SQL:  `INSERT INTO attempts(episode_id,version,segment_id,document,created_at) VALUES(?,?,?,?,?)`,
		Args: []any{a.EpisodeID, a.Version, a.SegmentID, string(data), time.Now().Unix()},
	}, err
}

func reviewStatement(r study.SentenceReview) (sqlite.Statement, error) {
	data, err := json.Marshal(r)
	return sqlite.Statement{
		SQL:  `INSERT INTO sentence_reviews(episode_id,version,segment_id,document) VALUES(?,?,?,?) ON CONFLICT(episode_id,version,segment_id) DO UPDATE SET document=excluded.document`,
		Args: []any{r.EpisodeID, r.Version, r.SegmentID, string(data)},
	}, err
}

// SaveReviews commits queue changes and their optional attempt together.
func (s *Store) SaveReviews(reviews []study.SentenceReview, attempt *Attempt) error {
	statements := make([]sqlite.Statement, 0, len(reviews)+1)
	if attempt != nil {
		statement, err := attemptStatement(*attempt)
		if err != nil {
			return err
		}
		statements = append(statements, statement)
	}
	for _, r := range reviews {
		statement, err := reviewStatement(r)
		if err != nil {
			return err
		}
		statements = append(statements, statement)
	}
	_, err := s.db.Transaction(context.Background(), statements)
	return err
}

func (s *Store) SentenceReviews() ([]study.SentenceReview, error) {
	result, err := s.db.Query(context.Background(), `SELECT document FROM sentence_reviews`)
	if err != nil {
		return nil, err
	}
	var reviews []study.SentenceReview
	for _, row := range result.Values {
		var review study.SentenceReview
		if err := json.Unmarshal([]byte(row[0].(string)), &review); err != nil {
			return nil, err
		}
		reviews = append(reviews, review)
	}
	return reviews, nil
}

// UnqueuedMistakes reads the latest mismatched attempt for each sentence that
// has no queue record, including a removal. The caller checks the live span.
func (s *Store) UnqueuedMistakes() ([]Attempt, error) {
	result, err := s.db.Query(context.Background(), `SELECT a.document FROM attempts a JOIN episodes e ON e.id=a.episode_id
		WHERE NOT EXISTS (SELECT 1 FROM sentence_reviews r WHERE r.episode_id=a.episode_id AND r.version=a.version AND r.segment_id=a.segment_id)
		ORDER BY a.id DESC`)
	if err != nil {
		return nil, err
	}
	var attempts []Attempt
	seen := make(map[study.ReviewKey]bool)
	for _, row := range result.Values {
		var a Attempt
		if err := json.Unmarshal([]byte(row[0].(string)), &a); err != nil {
			return nil, err
		}
		key := study.ReviewKey{EpisodeID: a.EpisodeID, Version: a.Version, SegmentID: a.SegmentID}
		if !seen[key] && !a.Grade.Limited && a.Grade.Expected > 0 && !a.Grade.Passed() {
			seen[key] = true
			attempts = append(attempts, a)
		}
	}
	return attempts, nil
}
