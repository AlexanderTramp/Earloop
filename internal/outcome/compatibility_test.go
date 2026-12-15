package outcome

import (
	"testing"
	"time"
)

func TestComparisonMonthEndDoesNotOverflow(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		now                     time.Time
		lastFrom, lastTo        string
		lastDay, thisDay        string
		wantLast, wantThisUnits int
	}{
		{
			name: "March 31", now: time.Date(2026, time.March, 31, 12, 0, 0, 0, time.Local),
			lastFrom: "2026-02-01", lastTo: "2026-02-28", lastDay: "2026-02-28", thisDay: "2026-03-01",
			wantLast: 1, wantThisUnits: 1,
		},
		{
			name: "December 31", now: time.Date(2026, time.December, 31, 12, 0, 0, 0, time.Local),
			lastFrom: "2026-11-01", lastTo: "2026-11-30", lastDay: "2026-11-30", thisDay: "2026-12-01",
			wantLast: 1, wantThisUnits: 1,
		},
		{
			name: "March 30 leap year", now: time.Date(2024, time.March, 30, 12, 0, 0, 0, time.Local),
			lastFrom: "2024-02-01", lastTo: "2024-02-29", lastDay: "2024-02-29", thisDay: "2024-03-01",
			wantLast: 1, wantThisUnits: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			events := []Event{
				{Day: tc.lastDay, Kind: KindDictation, EpisodeID: "ep", Version: "v", UnitID: "last", Independence: IndependenceIndependent, Correct: true, CreatedAt: 1},
				{Day: tc.thisDay, Kind: KindDictation, EpisodeID: "ep", Version: "v", UnitID: "this", Independence: IndependenceIndependent, Correct: true, CreatedAt: 2},
			}
			s := Summarize(events, tc.now, 0)
			if s.LastMonth.From != tc.lastFrom || s.LastMonth.To != tc.lastTo {
				t.Fatalf("last month span = %s..%s, want %s..%s", s.LastMonth.From, s.LastMonth.To, tc.lastFrom, tc.lastTo)
			}
			if s.LastMonth.Units != tc.wantLast || s.LastMonth.ActiveDays != 1 {
				t.Fatalf("last month = %+v", s.LastMonth)
			}
			if s.ThisMonth.Units != tc.wantThisUnits {
				t.Fatalf("this month = %+v", s.ThisMonth)
			}
			if s.ThisMonth.From != DayOf(time.Date(tc.now.Year(), tc.now.Month(), 1, 12, 0, 0, 0, tc.now.Location())) || s.ThisMonth.To != DayOf(tc.now) {
				t.Fatalf("this month span = %s..%s", s.ThisMonth.From, s.ThisMonth.To)
			}
		})
	}
}
