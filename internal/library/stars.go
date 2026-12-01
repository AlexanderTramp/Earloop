package library

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"earloop/internal/progress"
	"earloop/internal/study"
)

// Star is one star: the ability of an episode that earned it, and the day
// (YYYY-MM-DD, local time) it was earned.
type Star struct {
	EpisodeID string
	Ability   study.Mode
	Day       string
}

// Record returns what the learner has done in an episode; the zero record for
// one that was not studied yet.
func (s *Store) Record(episodeID string) (progress.Record, error) {
	var rec progress.Record
	r, err := s.db.Query(context.Background(), `SELECT document FROM learning WHERE episode_id=?`, episodeID)
	if err != nil || len(r.Values) == 0 {
		return rec, err
	}
	if err = json.Unmarshal([]byte(r.Values[0][0].(string)), &rec); err != nil {
		return progress.Record{}, fmt.Errorf("学习记录无法读取：%w", err)
	}
	return rec, nil
}

// SaveRecord stores what the learner has done in an episode.
func (s *Store) SaveRecord(episodeID string, rec progress.Record) error {
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	_, err = s.db.Execute(context.Background(), `INSERT INTO learning(episode_id,document) VALUES(?,?) ON CONFLICT(episode_id) DO UPDATE SET document=excluded.document`, episodeID, string(b))
	return err
}

// AwardStar gives an episode the star of an ability, once: it reports whether
// the star is new. Practising again earns nothing more, and the day stays the
// day of the first time.
func (s *Store) AwardStar(episodeID string, ability study.Mode, day string) (bool, error) {
	res, err := s.db.Execute(context.Background(), `INSERT OR IGNORE INTO stars(episode_id,ability,day,earned_at) VALUES(?,?,?,?)`, episodeID, string(ability), day, time.Now().Unix())
	if err != nil {
		return false, err
	}
	return res.Changes > 0, nil
}

// Stars lists every star earned, by day.
func (s *Store) Stars() ([]Star, error) {
	r, err := s.db.Query(context.Background(), `SELECT episode_id,ability,day FROM stars ORDER BY day, episode_id, ability`)
	if err != nil {
		return nil, err
	}
	stars := make([]Star, 0, len(r.Values))
	for _, v := range r.Values {
		stars = append(stars, Star{EpisodeID: v[0].(string), Ability: study.Mode(v[1].(string)), Day: v[2].(string)})
	}
	return stars, nil
}
