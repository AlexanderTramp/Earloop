package library

import (
	"context"
	"encoding/json"

	"earloop/internal/study"
)

// difficultyKey is where the learner's verdict on an episode is kept: in the
// settings table, so that the schema stays as older versions know it.
func difficultyKey(episodeID string) string { return "difficulty:" + episodeID }

// Difficulty is the learner's own verdict on an episode, or "" when they gave
// none and the estimate stands.
func (s *Store) Difficulty(episodeID string) (study.Difficulty, error) {
	v, err := s.Get(difficultyKey(episodeID))
	if err != nil {
		return "", err
	}
	switch d := study.Difficulty(v); d {
	case study.Easy, study.Fitting, study.Hard:
		return d, nil
	}
	return "", nil
}

// SetDifficulty keeps the learner's verdict on an episode; "" takes it back.
func (s *Store) SetDifficulty(episodeID string, d study.Difficulty) error {
	if d == "" {
		_, err := s.db.Execute(context.Background(), `DELETE FROM settings WHERE key=?`, difficultyKey(episodeID))
		return err
	}
	return s.Set(difficultyKey(episodeID), string(d))
}

// showDifficultyKey is where the learner's verdict on a whole subscription is
// kept.
func showDifficultyKey(showID string) string { return "difficulty-show:" + showID }

// ShowDifficulty is the learner's verdict on a subscription, which holds for
// its episodes that have no verdict of their own; "" when there is none.
func (s *Store) ShowDifficulty(showID string) (study.Difficulty, error) {
	v, err := s.Get(showDifficultyKey(showID))
	if err != nil {
		return "", err
	}
	switch d := study.Difficulty(v); d {
	case study.Easy, study.Fitting, study.Hard:
		return d, nil
	}
	return "", nil
}

// SetShowDifficulty keeps the learner's verdict on a subscription; "" takes it
// back.
func (s *Store) SetShowDifficulty(showID string, d study.Difficulty) error {
	if d == "" {
		_, err := s.db.Execute(context.Background(), `DELETE FROM settings WHERE key=?`, showDifficultyKey(showID))
		return err
	}
	return s.Set(showDifficultyKey(showID), string(d))
}

// ShowOf is the subscription an imported episode came from; ok is false for an
// episode that came from elsewhere, such as a file.
func (s *Store) ShowOf(episodeID string) (show Show, ok bool, err error) {
	r, err := s.db.Query(context.Background(), `SELECT shows.document FROM show_items JOIN shows ON shows.id=show_items.show_id WHERE show_items.episode_id=? LIMIT 1`, episodeID)
	if err != nil || len(r.Values) == 0 {
		return Show{}, false, err
	}
	if err = json.Unmarshal([]byte(r.Values[0][0].(string)), &show); err != nil {
		return Show{}, false, err
	}
	return show, true, nil
}

// ImportedEpisodeIDs are the library episodes that came from a subscription.
func (s *Store) ImportedEpisodeIDs(showID string) ([]string, error) {
	r, err := s.db.Query(context.Background(), `SELECT episode_id FROM show_items WHERE show_id=? AND episode_id<>''`, showID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(r.Values))
	for _, v := range r.Values {
		ids = append(ids, v[0].(string))
	}
	return ids, nil
}
