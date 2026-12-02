package desktop

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"earloop/internal/library"
)

func performanceEntries(t *testing.T, dataDir string) []performanceLogEntry {
	t.Helper()
	file, err := os.Open(performanceLogPath(dataDir))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	var entries []performanceLogEntry
	for {
		var entry performanceLogEntry
		if err := decoder.Decode(&entry); err != nil {
			if err == io.EOF {
				return entries
			}
			t.Fatal(err)
		}
		entries = append(entries, entry)
	}
}

func TestPerformanceLogRecordsDownloadAndFirstTranscription(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	installFakeTools(t, a)
	show := library.Show{Title: "Everyday English", FeedURL: srv.URL + "/feed"}
	item := library.ShowItem{Title: "Fill me in", AudioURL: srv.URL + "/ep1.wav"}
	ep, _, err := a.fetchPodcastEpisode(context.Background(), func(string) {}, show, item)
	if err != nil || len(ep.Segments) != 1 {
		t.Fatalf("prepared episode: %v, %+v", err, ep)
	}
	entries := performanceEntries(t, a.dataDir)
	want := []string{"prepare/started", "download/started", "download/completed", "transcription/started",
		"transcription/engine_ready", "transcription_piece/completed", "transcription/first_ready", "prepare/completed"}
	if len(entries) != len(want) {
		t.Fatalf("entries = %+v", entries)
	}
	for i, entry := range entries {
		if got := entry.Event + "/" + entry.Status; got != want[i] {
			t.Fatalf("entry %d = %s, want %s", i, got, want[i])
		}
		if entry.Time.IsZero() || entry.AppVersion == "" || entry.Device.LogicalCPUs < 1 {
			t.Fatalf("missing timestamp, app or device: %+v", entry)
		}
	}
	if got := entries[2]; got.Bytes != int64(len(testWAV())) || got.Received != got.Bytes || got.CacheHit || got.MBPerSecond <= 0 {
		t.Fatalf("download metrics: %+v", got)
	}
	if got := entries[6]; got.Model != "base.en" || got.Sentences != 1 || got.Pending {
		t.Fatalf("transcription metrics: %+v", got)
	}
	if got := entries[7]; got.TranscriptSource != "自动转写（Whisper base.en）" || got.Sentences != 1 {
		t.Fatalf("first-ready metrics: %+v", got)
	}
	info, err := os.Stat(performanceLogPath(a.dataDir))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("log file permissions: %v, %v", info, err)
	}
	info, err = os.Stat(filepath.Dir(performanceLogPath(a.dataDir)))
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatalf("log directory permissions: %v, %v", info, err)
	}
}

func TestPerformanceLogRedactsURLsAndCredentials(t *testing.T) {
	a := &app{dataDir: t.TempDir()}
	a.logPerformance(performanceLogEntry{Event: "download", Status: "failed",
		Title: "https://user:pass@example.com/watch?token=private",
		Error: "Get https://example.com/media?key=secret: Authorization: Bearer secret"})
	entries := performanceEntries(t, a.dataDir)
	if len(entries) != 1 || strings.Contains(entries[0].Title+entries[0].Error, "private") ||
		strings.Contains(entries[0].Title+entries[0].Error, "secret") || strings.Contains(entries[0].Title+entries[0].Error, "pass") {
		t.Fatalf("private URL or credential in log: %+v", entries)
	}
}

func TestPerformanceLogMarksCachedMedia(t *testing.T) {
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	for range 2 {
		if _, err := a.downloadDirectMedia(context.Background(), func(string) {}, srv.URL+"/ep1.wav", "Sample", "podcast", "正在下载音频"); err != nil {
			t.Fatal(err)
		}
	}
	entries := performanceEntries(t, a.dataDir)
	if len(entries) != 4 || entries[1].CacheHit || !entries[3].CacheHit || entries[3].Received != 0 || entries[3].Bytes == 0 {
		t.Fatalf("cached download metrics: %+v", entries)
	}
}
