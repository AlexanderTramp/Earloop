package desktop

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"earloop/internal/tools"
)

func writeTool(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestRecognitionFallsBackToCompatibleCrispASRAndKeepsItForNextPiece(t *testing.T) {
	log := filepath.Join(t.TempDir(), "calls.log")
	t.Setenv("CALL_LOG", log)
	const standardScript = `#!/bin/sh
while [ $# -gt 0 ]; do case "$1" in -f) wav="$2";; esac; shift; done
printf 'standard %s\n' "$wav" >> "$CALL_LOG"
printf '%s\n' 'error: this build was compiled for AVX2/FMA, but this CPU lacks: F16C (F16C).' >&2
exit 1
`
	const compatibleScript = `#!/bin/sh
while [ $# -gt 0 ]; do case "$1" in -of) out="$2";; -f) wav="$2";; esac; shift; done
printf 'compat %s\n' "$wav" >> "$CALL_LOG"
printf '1\n00:00:00,000 --> 00:00:01,000\nCompatible line.\n' > "$out.srt"
`
	standard := tools.Asset{
		URLs:    []string{"https://example.invalid/standard.zip"},
		SHA256:  strings.Repeat("1", 64),
		Archive: tools.Zip, Whole: true,
		Dir: "crispasr-v0.8.54", Entry: "crispasr-windows-x86_64-cpu/crispasr.exe",
		Executable: true,
	}
	legacy := tools.Asset{
		URLs:    []string{"https://example.invalid/legacy.zip"},
		SHA256:  strings.Repeat("2", 64),
		Archive: tools.Zip, Whole: true,
		Dir: "crispasr-v0.8.54-cpu-legacy", Entry: "crispasr-windows-x86_64-cpu-legacy/crispasr.exe",
		Executable: true,
	}
	dir := t.TempDir()
	m := &tools.Manager{Dir: dir, Assets: map[string]tools.Asset{
		tools.FFmpeg:    {Dir: "ffmpeg", Entry: "bin"},
		tools.CrispASR:  standard,
		"model:base.en": {Dir: "models", Entry: "base.en.bin"},
	}}
	ffmpegPath := filepath.Join(dir, "ffmpeg", "bin")
	writeTool(t, ffmpegPath, fakeFFmpeg)
	standardPath := filepath.Join(dir, standard.Dir, filepath.FromSlash(standard.Entry))
	writeTool(t, standardPath, standardScript)
	legacyPath := filepath.Join(dir, legacy.Dir, filepath.FromSlash(legacy.Entry))
	writeTool(t, legacyPath, compatibleScript)
	writeTool(t, filepath.Join(dir, "models", "base.en.bin"), "model")

	a := &app{dataDir: t.TempDir(), bookmarks: map[string]bool{}}
	a.tools = m
	a.jobPrefs = preferences{Transcribe: true, Model: "base.en"}
	ctx := withPrefs(context.Background(), a.jobPrefs)
	engine, model, err := a.speechEngine(ctx, func(string) {}, "en")
	if err != nil || model != "base.en" || engine.CrispASR != standardPath {
		t.Fatalf("engine = %+v, model %q, err %v", engine, model, err)
	}
	media := writeMedia(t, "talk.wav", testWAV())
	for i := 0; i < 2; i++ {
		srt, _, _, err := recognizeSentences(ctx, engine, media, float64(i*90), 90, func(string, int) {})
		if err != nil || !strings.Contains(string(srt), "Compatible line.") {
			t.Fatalf("piece %d: srt = %q, err = %v", i, srt, err)
		}
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "standard ") || !strings.HasPrefix(lines[1], "compat ") || !strings.HasPrefix(lines[2], "compat ") {
		t.Fatalf("calls = %v, want standard, compat, compat", lines)
	}
	standardWAV := strings.TrimPrefix(lines[0], "standard ")
	compatWAV := strings.TrimPrefix(lines[1], "compat ")
	if standardWAV == "" || standardWAV != compatWAV {
		t.Fatalf("fallback retried with a different WAV: standard %q, compat %q", standardWAV, compatWAV)
	}
	path, ok := m.Find(tools.CrispASR)
	if !ok || path != legacyPath {
		t.Fatalf("Find after fallback = %q, %v; want %q", path, ok, legacyPath)
	}
	if got := m.Assets[tools.CrispASR]; !reflect.DeepEqual(got, standard) {
		t.Fatalf("fallback mutated Assets: %+v, want %+v", got, standard)
	}
}
