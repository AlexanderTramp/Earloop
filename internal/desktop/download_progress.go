package desktop

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"earloop/internal/source"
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

// downloadDirectMedia measures the same direct-link transfer used for podcasts and
// pasted media links. It logs one start and one outcome, not every read.
func (a *app) downloadDirectMedia(ctx context.Context, report func(string), rawURL, title, kind, label string) (string, error) {
	started := time.Now()
	a.logPerformance(performanceLogEntry{Event: "download", Status: "started", Source: kind, Title: title})
	progress := downloadReporter(report, label)
	var received int64
	path, err := source.Download(ctx, a.resolver.HTTP, rawURL, filepath.Join(a.dataDir, "media"), func(done, total int64) {
		received = done
		progress(done, total)
	})
	elapsed := time.Since(started)
	entry := performanceLogEntry{Event: "download", Status: performanceStatus(err), Source: kind, Title: title,
		ElapsedMS: elapsed.Milliseconds(), Received: received, Error: performanceError(err)}
	if err == nil {
		if info, statErr := os.Stat(path); statErr == nil {
			entry.Bytes = info.Size()
		}
		entry.Media = filepath.Base(path)
		entry.CacheHit = received == 0
		if !entry.CacheHit {
			entry.MBPerSecond = performanceMBPerSecond(entry.Bytes, elapsed)
		}
	}
	a.logPerformance(entry)
	return path, err
}
