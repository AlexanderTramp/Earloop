package desktop

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestErrorLogKeepsSeparateOccurrencesAndRedactsCredentials(t *testing.T) {
	a := &app{dataDir: t.TempDir()}
	message := "导入失败：" + strings.Repeat("完整报错。", 150) +
		"\nGet https://account:password@example.com/video?token=private\nAuthorization: Bearer secret"
	start := time.Now()
	a.reportError(message)
	a.reportError(message)
	if a.err != message {
		t.Fatal("logging changed the visible error")
	}

	file, err := os.Open(errorLogPath(a.dataDir))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	for range 2 {
		var entry errorLogEntry
		if err := decoder.Decode(&entry); err != nil {
			t.Fatal(err)
		}
		if entry.Time.Before(start) || entry.Time.After(time.Now()) || entry.AppVersion != appVersion() ||
			entry.Device.OS != runtime.GOOS || entry.Device.Architecture != runtime.GOARCH || entry.Device.LogicalCPUs < 1 {
			t.Fatalf("missing time or device information: %+v", entry)
		}
		want := "导入失败：" + strings.Repeat("完整报错。", 150) +
			"\nGet https://example.com/video\n[redacted]"
		if entry.Message != want {
			t.Fatalf("the saved error differs from the redacted message: %q", entry.Message)
		}
	}
	if err := decoder.Decode(new(errorLogEntry)); !errors.Is(err, io.EOF) {
		t.Fatalf("expected exactly two log entries, got %v", err)
	}
}

func TestErrorLogRedactsWebSocketURLs(t *testing.T) {
	a := &app{dataDir: t.TempDir()}
	a.reportError("连接 ws://user:pass@example.com/socket?token=private 和 wss://account:secret@example.org/feed?key=private#part 失败")
	file, err := os.Open(errorLogPath(a.dataDir))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var entry errorLogEntry
	if err := json.NewDecoder(file).Decode(&entry); err != nil {
		t.Fatal(err)
	}
	want := "连接 ws://example.com/socket 和 wss://example.org/feed 失败"
	if entry.Message != want {
		t.Fatalf("websocket URLs were not redacted: %q, want %q", entry.Message, want)
	}
}

func TestErrorLogKeepsOnlyMostRecentArchive(t *testing.T) {
	path := errorLogPath(t.TempDir())
	for _, message := range []string{"old", "archived", "current"} {
		entry := errorLogEntry{Message: message + strings.Repeat("x", errorLogMaxBytes/2)}
		if err := appendErrorLog(path, entry); err != nil {
			t.Fatal(err)
		}
	}
	for file, want := range map[string]string{path: "current", path + ".1": "archived"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var entry errorLogEntry
		if err := json.Unmarshal(data, &entry); err != nil || !strings.HasPrefix(entry.Message, want) {
			t.Fatalf("expected %q in %s: %v", want, file, err)
		}
	}
}
