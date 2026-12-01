package desktop

import (
	"fmt"
	"time"
)

// downloadMeter excludes resumed bytes from the measured transfer rate.
type downloadMeter struct {
	started    time.Time
	base, last int64
}

func (m *downloadMeter) text(done, total int64, now time.Time) string {
	if m.started.IsZero() || done < m.last {
		m.started, m.base = now, done
	}
	m.last = done
	text := fmt.Sprintf("%.1f MB", float64(done)/1e6)
	if total > 0 {
		text = fmt.Sprintf("%.1f / %.1f MB", float64(done)/1e6, float64(total)/1e6)
	}
	if elapsed := now.Sub(m.started).Seconds(); elapsed >= .25 && done > m.base {
		rate := float64(done-m.base) / elapsed
		text += fmt.Sprintf(" · %.1f MB/s", rate/1e6)
		if total > done {
			text += " · 剩余 " + clock(float64(total-done)/rate)
		}
	}
	return text
}

func downloadReporter(report func(string), label string) func(done, total int64) {
	var meter downloadMeter
	return func(done, total int64) {
		report(label + " " + meter.text(done, total, time.Now()))
	}
}
