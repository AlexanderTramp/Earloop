package transcribe

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const fakeWhisperX = `
action="$4"; out="$6"; model="$8"; lang="$9"; prompt="${10}"; words="${11}"
if [ -n "$WHISPERX_ARGS_LOG" ]; then
  printf '%s|%s|%s|%s|%s\n' "$action" "$model" "$lang" "$prompt" "$words" >> "$WHISPERX_ARGS_LOG"
fi
printf 'progress = 30%%\rprogress = 100%%\n' >&2
if [ -n "$WHISPERX_FAIL" ]; then
  printf 'error: token %s is not valid\n' "$HF_TOKEN" >&2
  exit 1
fi
cat > "$out" <<'JSON'
{"segments":[{"start":0.0,"end":1.0,"text":" Hello there.","words":[
  {"word":" Hello","start":0.0,"end":0.4},
  {"word":" there.","start":0.5,"end":0.9}
]},{"start":1.0,"end":2.0,"text":"Second line."}]}
JSON
`

func TestFindWhisperXEnvAndUVToolDirectory(t *testing.T) {
	dir := t.TempDir()
	custom := filepath.Join(dir, "custom-python")
	if err := os.WriteFile(custom, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UV_TOOL_DIR", "")
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("EARLOOP_WHISPERX_PYTHON", custom)
	if got := FindWhisperX(); got != custom {
		t.Fatalf("explicit python = %q, want %q", got, custom)
	}
	uv := filepath.Join(dir, "uvtools")
	python := filepath.Join(uv, "whisperx", "bin", "python")
	if runtime.GOOS == "windows" {
		python = filepath.Join(uv, "whisperx", "Scripts", "python.exe")
	}
	if err := os.MkdirAll(filepath.Dir(python), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(python, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EARLOOP_WHISPERX_PYTHON", "")
	t.Setenv("UV_TOOL_DIR", uv)
	if got := FindWhisperX(); got != python {
		t.Fatalf("uv tool python = %q, want %q", got, python)
	}
}

func TestWhisperXAdapterReadsWordTimingsAndPassesOptions(t *testing.T) {
	log := filepath.Join(t.TempDir(), "args.log")
	t.Setenv("WHISPERX_ARGS_LOG", log)
	e := Engine{FFmpeg: script(t, fakeFFmpeg), WhisperX: script(t, fakeWhisperX), Model: "small.en", Language: Auto, Prompt: "prompt", Words: true}
	var stages []string
	srt, next, done, err := e.Step(context.Background(), "in.mp3", 0, 90, progressLog(&stages))
	if err != nil || !done || next != 1 {
		t.Fatalf("srt=%q next=%v done=%v err=%v", srt, next, done, err)
	}
	if !strings.Contains(string(srt), "00:00:00,000 --> 00:00:00,400\nHello") || !strings.Contains(string(srt), "there.") || !strings.Contains(string(srt), "Second line.") {
		t.Fatalf("word-timed SRT = %q", srt)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(data)); got != "transcribe|small.en|auto|prompt|true" {
		t.Fatalf("worker options = %q", got)
	}
	if len(stages) == 0 || !strings.Contains(strings.Join(stages, " "), "正在转写:30") {
		t.Fatalf("progress = %v", stages)
	}
}

func TestWhisperXWordCuesKeepUntimedWords(t *testing.T) {
	end := 0.8
	seg := whisperXSegment{Start: 0, End: 1, Text: "ignored", Words: []whisperXWord{
		{Text: "Hello"},
		{Text: "there", Start: new(float64), End: &end},
		{Text: "!"},
	}}
	cues := whisperXWordCues(seg)
	if len(cues) != 1 || cues[0].text != "Hello there!" {
		t.Fatalf("cues = %+v", cues)
	}
	untimed := whisperXSegment{Start: 2, End: 3, Text: "Fallback line.", Words: []whisperXWord{{Text: "Fallback line."}}}
	if got := whisperXWordCues(untimed); len(got) != 1 || got[0].text != "Fallback line." || got[0].start != 2 {
		t.Fatalf("fallback = %+v", got)
	}
}

func TestWhisperXRuntimeFailureDoesNotFallBackToCrispASR(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "crisp.log")
	t.Setenv("WHISPERX_FAIL", "1")
	t.Setenv("HF_TOKEN", "SECRET_HF_TOKEN")
	t.Setenv("CALL_LOG", calls)
	e := Engine{
		FFmpeg: script(t, fakeFFmpeg), WhisperX: script(t, fakeWhisperX),
		CrispASR: script(t, `printf 'called\n' >> "$CALL_LOG"`+fakeCrisp),
		Model:    "base.en", Language: "en", Words: true,
	}
	_, _, _, err := e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {})
	if err == nil || !strings.Contains(err.Error(), "WhisperX") {
		t.Fatalf("err = %v", err)
	}
	if errors.Is(err, ErrUnsupportedCPU) {
		t.Fatal("WhisperX failure must not be classified as a CrispASR CPU error")
	}
	if strings.Contains(err.Error(), "SECRET_HF_TOKEN") {
		t.Fatalf("token leaked in error: %v", err)
	}
	if _, statErr := os.Stat(calls); !os.IsNotExist(statErr) {
		t.Fatalf("CrispASR was called after WhisperX failed")
	}
}

func TestWhisperXInjectsHFEndpointWithoutOverridingEnv(t *testing.T) {
	envLog := filepath.Join(t.TempDir(), "env.log")
	t.Setenv("WHISPERX_ENV_LOG", envLog)
	worker := `
printf '%s\n' "$HF_ENDPOINT" > "$WHISPERX_ENV_LOG"
cat > "$6" <<'JSON'
{"segments":[{"start":0.0,"end":1.0,"text":"Hi."}]}
JSON
`
	t.Setenv("HF_ENDPOINT", "")
	e := Engine{FFmpeg: script(t, fakeFFmpeg), WhisperX: script(t, worker), Model: "base.en", HFEndpoint: "https://hf-mirror.com"}
	if _, _, _, err := e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(envLog)
	if strings.TrimSpace(string(got)) != "https://hf-mirror.com" {
		t.Fatalf("HF_ENDPOINT = %q, want https://hf-mirror.com", got)
	}

	t.Setenv("HF_ENDPOINT", "https://custom.hf.example")
	if _, _, _, err := e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {}); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(envLog)
	if strings.TrimSpace(string(got)) != "https://custom.hf.example" {
		t.Fatalf("existing HF_ENDPOINT overridden: %q", got)
	}
}
