package desktop

import (
	"strings"
	"testing"
	"time"
)

func TestDownloadSpeedExcludesResumedBytesAndResetsOnRestart(t *testing.T) {
	var meter downloadMeter
	start := time.Now()
	meter.text(100e6, 190e6, start)
	text := meter.text(110e6, 190e6, start.Add(2*time.Second))
	if !strings.Contains(text, "5.0 MB/s") || !strings.Contains(text, "剩余 00:16") {
		t.Fatalf("only newly downloaded bytes contribute to speed: %q", text)
	}
	text = meter.text(0, 190e6, start.Add(3*time.Second))
	if strings.Contains(text, "MB/s") || strings.Contains(text, "剩余") {
		t.Fatalf("a restarted transfer must reset its rate: %q", text)
	}
	text = meter.text(2e6, -1, start.Add(4*time.Second))
	if !strings.Contains(text, "2.0 MB/s") || strings.Contains(text, "剩余") {
		t.Fatalf("unknown file sizes have speed but no ETA: %q", text)
	}
}
