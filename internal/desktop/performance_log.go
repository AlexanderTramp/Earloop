package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const performanceLogMaxBytes = 1 << 20

var performanceLogMu sync.Mutex

// performanceLogEntry is one completed stage, or the start of a stage that
// may take a while. Durations include network setup and local processing;
// MB/s is effective file size divided by the whole download duration.
type performanceLogEntry struct {
	Time             time.Time        `json:"time"`
	AppVersion       string           `json:"app_version"`
	Device           errorLogDevice   `json:"device"`
	Event            string           `json:"event"`
	Status           string           `json:"status"`
	Source           string           `json:"source,omitempty"`
	Title            string           `json:"title,omitempty"`
	Media            string           `json:"media,omitempty"`
	Model            string           `json:"model,omitempty"`
	ElapsedMS        int64            `json:"elapsed_ms,omitempty"`
	StepMS           int64            `json:"step_ms,omitempty"`
	Steps            map[string]int64 `json:"steps_ms,omitempty"`
	Bytes            int64            `json:"bytes,omitempty"`
	Received         int64            `json:"received_bytes,omitempty"`
	SubtitleBytes    int64            `json:"subtitle_bytes,omitempty"`
	MBPerSecond      float64          `json:"effective_mb_per_s,omitempty"`
	AudioSeconds     float64          `json:"audio_seconds,omitempty"`
	FromSeconds      float64          `json:"from_seconds,omitempty"`
	NextSeconds      float64          `json:"next_seconds,omitempty"`
	Window           float64          `json:"window_seconds,omitempty"`
	Sentences        int              `json:"sentences,omitempty"`
	TranscriptSource string           `json:"transcript_source,omitempty"`
	Pending          bool             `json:"pending,omitempty"`
	Final            bool             `json:"final,omitempty"`
	CacheHit         bool             `json:"cache_hit,omitempty"`
	Retries          int              `json:"retries,omitempty"`
	PromptTokens     int              `json:"prompt_tokens,omitempty"`
	CompletionTokens int              `json:"completion_tokens,omitempty"`
	Context          bool             `json:"context,omitempty"`
	Error            string           `json:"error,omitempty"`
}

func performanceLogPath(dataDir string) string {
	return filepath.Join(dataDir, "logs", "performance.jsonl")
}

func (a *app) logPerformance(entry performanceLogEntry) {
	if a.dataDir == "" {
		return
	}
	entry.Time = time.Now()
	entry.AppVersion = appVersion()
	entry.Device = errorLogDevice{OS: runtime.GOOS, OSVersion: logOSVersion(), Architecture: runtime.GOARCH, LogicalCPUs: runtime.NumCPU()}
	entry.Title = redactPerformanceText(entry.Title)
	entry.Media = redactPerformanceText(entry.Media)
	entry.Error = redactPerformanceText(entry.Error)
	if err := appendPerformanceLog(performanceLogPath(a.dataDir), entry); err != nil {
		fmt.Fprintln(os.Stderr, "无法写入性能日志：", err)
	}
}

func redactPerformanceText(s string) string {
	return logCredential.ReplaceAllString(logURL.ReplaceAllStringFunc(s, redactLogURL), "[redacted]")
}

func appendPerformanceLog(path string, entry performanceLogEntry) error {
	payload, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	payload = append(payload, '\n')

	performanceLogMu.Lock()
	defer performanceLogMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err == nil && info.Size() > 0 && info.Size()+int64(len(payload)) > performanceLogMaxBytes {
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

func performanceError(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func performanceStatus(err error) string {
	if err == nil {
		return "completed"
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	return "failed"
}

func performanceMBPerSecond(bytes int64, elapsed time.Duration) float64 {
	if bytes <= 0 || elapsed <= 0 {
		return 0
	}
	return float64(bytes) / elapsed.Seconds() / 1e6
}

func performanceSentenceCount(srt []byte) int {
	return bytes.Count(srt, []byte(" --> "))
}

func performanceDownloadStage(text string) string {
	switch {
	case strings.HasPrefix(text, "正在下载视频"):
		return "video"
	case strings.HasPrefix(text, "正在下载音频"):
		return "audio"
	case strings.HasPrefix(text, "正在合并视频和音频"):
		return "merge"
	case strings.HasPrefix(text, "正在整理媒体文件"):
		return "fixup"
	}
	return ""
}

func (a *app) logTranscriptionPiece(media, model string, from, window, next float64, srt []byte, done bool, elapsed time.Duration, err error) {
	a.logPerformance(performanceLogEntry{Event: "transcription_piece", Status: performanceStatus(err), Media: filepath.Base(media), Model: model,
		ElapsedMS: elapsed.Milliseconds(), FromSeconds: from, Window: window, NextSeconds: next,
		Sentences: performanceSentenceCount(srt), Final: done, Error: performanceError(err)})
}

// truncateRunes cuts text to at most n characters.
func truncateRunes(text string, n int) string {
	if r := []rune(text); len(r) > n {
		return string(r[:n]) + "…"
	}
	return text
}

// ytDlpTrace logs each line yt-dlp prints (a request, a pause, a JS challenge)
// as a yt_dlp_step event: elapsed_ms since started, and step_ms since the line
// before it, so the log shows which step the waiting was in. It is safe to
// call from the goroutines that read yt-dlp's output.
func (a *app) ytDlpTrace(kind, media string, started time.Time) func(string) {
	var mu sync.Mutex
	last := started
	return func(line string) {
		mu.Lock()
		now := time.Now()
		step := now.Sub(last)
		last = now
		mu.Unlock()
		a.logPerformance(performanceLogEntry{Event: "yt_dlp_step", Status: truncateRunes(line, 140), Source: kind, Media: media,
			ElapsedMS: now.Sub(started).Milliseconds(), StepMS: step.Milliseconds()})
	}
}
