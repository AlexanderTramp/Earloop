package library

import (
	"context"
)

// UsageRow is what one model of one provider was asked to do in a period.
type UsageRow struct {
	Provider, Model          string
	Calls                    int
	PromptTokens, Completion int
}

// AddUsage counts one generation against its day (YYYY-MM-DD), provider,
// model and task. Cached results are not generations and are not counted.
func (s *Store) AddUsage(day, provider, model, task string, promptTokens, completionTokens int) error {
	_, err := s.db.Execute(context.Background(), `INSERT INTO ai_usage(day,provider,model,task,calls,prompt_tokens,completion_tokens) VALUES(?,?,?,?,1,?,?)
		ON CONFLICT(day,provider,model,task) DO UPDATE SET calls=calls+1, prompt_tokens=prompt_tokens+excluded.prompt_tokens, completion_tokens=completion_tokens+excluded.completion_tokens`,
		day, provider, model, task, promptTokens, completionTokens)
	return err
}

// Usage totals the generations since day (inclusive), busiest first.
func (s *Store) Usage(sinceDay string) ([]UsageRow, error) {
	r, err := s.db.Query(context.Background(), `SELECT provider,model,SUM(calls),SUM(prompt_tokens),SUM(completion_tokens) FROM ai_usage WHERE day>=? GROUP BY provider,model ORDER BY SUM(calls) DESC, provider, model`, sinceDay)
	if err != nil {
		return nil, err
	}
	rows := make([]UsageRow, 0, len(r.Values))
	for _, v := range r.Values {
		rows = append(rows, UsageRow{Provider: v[0].(string), Model: v[1].(string), Calls: int(v[2].(int64)), PromptTokens: int(v[3].(int64)), Completion: int(v[4].(int64))})
	}
	return rows, nil
}

// ClearUsage forgets all recorded usage.
func (s *Store) ClearUsage() error {
	_, err := s.db.Execute(context.Background(), `DELETE FROM ai_usage`)
	return err
}
