package library

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"earloop/internal/outcome"
	"github.com/egoist/mygo/plugins/sqlite"
)

// outcomeHistoryWatermarkKey stores the highest attempts.id already covered
// by the historical import or by a newly recorded outcome.
const outcomeHistoryWatermarkKey = "outcome_history_attempt_id"

const setWatermarkSQL = `INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`

// RecordOutcome stores one effective learning event. It reports whether the
// event was new: the table keeps one row per day, kind, material and practice
// unit, so a repeated save or a second check of the same unit that day does
// not count twice. The historical watermark advances in the same transaction,
// so an attempt written by this version is never remapped as old history on a
// later restart, even after a timezone change.
func (s *Store) RecordOutcome(e outcome.Event) (bool, error) {
	if e.CreatedAt == 0 {
		e.CreatedAt = time.Now().Unix()
	}
	results, err := s.db.Transaction(context.Background(), []sqlite.Statement{
		{
			SQL:  `INSERT OR IGNORE INTO learning_events(day,kind,episode_id,version,unit_id,episode_title,independence,correct,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
			Args: []any{e.Day, e.Kind, e.EpisodeID, e.Version, e.UnitID, e.EpisodeTitle, e.Independence, boolInt(e.Correct), e.CreatedAt},
		},
		{
			SQL:  `INSERT INTO settings(key,value) VALUES(?, (SELECT CAST(COALESCE(MAX(id),0) AS TEXT) FROM attempts)) ON CONFLICT(key) DO UPDATE SET value=CASE WHEN CAST(excluded.value AS INTEGER) > CAST(settings.value AS INTEGER) THEN excluded.value ELSE settings.value END`,
			Args: []any{outcomeHistoryWatermarkKey},
		},
	})
	if err != nil {
		return false, err
	}
	return results[0].Changes > 0, nil
}

// LearningEvents lists the durable learning events, oldest first.
func (s *Store) LearningEvents() ([]outcome.Event, error) {
	r, err := s.db.Query(context.Background(), `SELECT day,kind,episode_id,version,unit_id,episode_title,independence,correct,created_at FROM learning_events ORDER BY created_at,day,kind,episode_id,version,unit_id`)
	if err != nil {
		return nil, err
	}
	events := make([]outcome.Event, 0, len(r.Values))
	for _, row := range r.Values {
		correct, _ := row[7].(int64)
		created, _ := row[8].(int64)
		events = append(events, outcome.Event{
			Day: row[0].(string), Kind: row[1].(string), EpisodeID: row[2].(string),
			Version: row[3].(string), UnitID: row[4].(string), EpisodeTitle: row[5].(string),
			Independence: row[6].(string), Correct: correct != 0, CreatedAt: created,
		})
	}
	return events, nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (s *Store) outcomeWatermark() (watermark int64, found bool, err error) {
	r, err := s.db.Query(context.Background(), `SELECT value FROM settings WHERE key=?`, outcomeHistoryWatermarkKey)
	if err != nil {
		return 0, false, err
	}
	if len(r.Values) == 0 {
		return 0, false, nil
	}
	text, _ := r.Values[0][0].(string)
	watermark, err = strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, false, err
	}
	return watermark, true, nil
}

func (s *Store) maxAttemptID() (int64, error) {
	r, err := s.db.Query(context.Background(), `SELECT COALESCE(MAX(id),0) FROM attempts`)
	if err != nil || len(r.Values) == 0 {
		return 0, err
	}
	maxID, _ := r.Values[0][0].(int64)
	return maxID, nil
}

func watermarkStatement(value int64) sqlite.Statement {
	return sqlite.Statement{SQL: setWatermarkSQL, Args: []any{outcomeHistoryWatermarkKey, strconv.FormatInt(value, 10)}}
}

// importOutcomeHistory imports the attempts saved before learning events
// existed. Only what an attempt proves is imported: its local day comes from
// created_at, a reviewed answer marked independent is counted as independent,
// a reviewed practice answer is kept as assisted, and a study-page dictation
// keeps an unknown independence because an old row did not record whether
// the original had been shown. Revealed originals and ungraded rows are not
// learning answers and are skipped. A persistent watermark limits each open
// to attempts newer than the last one covered, and the inserts and watermark
// update commit in one transaction.
func (s *Store) importOutcomeHistory(hadLearningEvents bool) error {
	watermark, found, err := s.outcomeWatermark()
	if err != nil {
		return err
	}
	if !found {
		if hadLearningEvents {
			// A development v7 database already has the ledger and imported its
			// old attempts. Keep those events as recorded and start watch after
			// the attempts currently present.
			maxID, err := s.maxAttemptID()
			if err != nil {
				return err
			}
			_, err = s.db.Transaction(context.Background(), []sqlite.Statement{watermarkStatement(maxID)})
			return err
		}
		watermark = 0
	}
	r, err := s.db.Query(context.Background(), `SELECT a.id,a.episode_id,a.version,a.segment_id,a.document,a.created_at,COALESCE(json_extract(e.document,'$.title'),'') FROM attempts a LEFT JOIN episodes e ON e.id=a.episode_id WHERE a.id>? ORDER BY a.id`, watermark)
	if err != nil {
		return err
	}
	if len(r.Values) == 0 && found {
		return nil
	}
	var statements []sqlite.Statement
	maxID := watermark
	for _, row := range r.Values {
		id, _ := row[0].(int64)
		if id > maxID {
			maxID = id
		}
		var a Attempt
		if err := json.Unmarshal([]byte(row[4].(string)), &a); err != nil {
			continue
		}
		if a.Grade.Limited || a.Grade.Expected <= 0 || a.ReviewResult == "revealed" || strings.TrimSpace(a.Answer) == "" {
			continue
		}
		created, _ := row[5].(int64)
		day := time.Unix(created, 0).In(time.Local).Format(outcome.DayFormat)
		kind, independence := outcome.KindDictation, outcome.IndependenceUnknown
		switch a.ReviewResult {
		case "independent":
			kind, independence = outcome.KindReview, outcome.IndependenceIndependent
		case "practice":
			kind, independence = outcome.KindReview, outcome.IndependenceAssisted
		}
		title, _ := row[6].(string)
		statements = append(statements, sqlite.Statement{
			SQL:  `INSERT OR IGNORE INTO learning_events(day,kind,episode_id,version,unit_id,episode_title,independence,correct,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
			Args: []any{day, kind, row[1].(string), row[2].(string), row[3].(string), title, independence, boolInt(a.Grade.Passed()), created},
		})
	}
	statements = append(statements, watermarkStatement(maxID))
	_, err = s.db.Transaction(context.Background(), statements)
	return err
}
