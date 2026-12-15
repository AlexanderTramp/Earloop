package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sync"
	"time"
)

const errorLogMaxBytes = 1 << 20

var errorLogMu sync.Mutex
var logOSVersion = sync.OnceValue(errorLogOSVersion)
var logURL = regexp.MustCompile(`(?i)(?:https?|wss?)://[^\s"'<>()\[\]，。；！、]+`)
var logCredential = regexp.MustCompile(`(?i)\b(?:authorization|cookie|set-cookie)\s*:\s*[^\r\n]+|\bbearer\s+[^\s"']+`)

type errorLogDevice struct {
	OS           string `json:"os"`
	OSVersion    string `json:"os_version,omitempty"`
	Architecture string `json:"architecture"`
	LogicalCPUs  int    `json:"logical_cpus"`
}

type errorLogEntry struct {
	Time       time.Time      `json:"time"`
	AppVersion string         `json:"app_version"`
	Device     errorLogDevice `json:"device"`
	Message    string         `json:"message"`
}

func errorLogPath(dataDir string) string {
	return filepath.Join(dataDir, "logs", "errors.jsonl")
}

func (a *app) reportError(message string) {
	a.err = message
	recordError(a.dataDir, message)
}

func recordError(dataDir, message string) {
	if dataDir == "" || message == "" {
		return
	}
	entry := errorLogEntry{
		Time:       time.Now(),
		AppVersion: appVersion(),
		Device:     errorLogDevice{OS: runtime.GOOS, OSVersion: logOSVersion(), Architecture: runtime.GOARCH, LogicalCPUs: runtime.NumCPU()},
		Message:    logCredential.ReplaceAllString(logURL.ReplaceAllStringFunc(message, redactLogURL), "[redacted]"),
	}
	if err := appendErrorLog(errorLogPath(dataDir), entry); err != nil {
		fmt.Fprintln(os.Stderr, "无法写入报错日志：", err)
	}
}

func redactLogURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "[URL]"
	}
	parsed.User, parsed.RawQuery, parsed.Fragment, parsed.RawFragment = nil, "", "", ""
	parsed.ForceQuery = false
	return parsed.String()
}

func appendErrorLog(path string, entry errorLogEntry) error {
	payload, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	payload = append(payload, '\n')

	errorLogMu.Lock()
	defer errorLogMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err == nil && info.Size() > 0 && info.Size()+int64(len(payload)) > errorLogMaxBytes {
		if err := os.Rename(path, path+".1"); err != nil {
			return err
		}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = file.Write(payload)
	return errors.Join(err, file.Close())
}
