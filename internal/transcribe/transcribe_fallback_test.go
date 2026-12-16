package transcribe

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const cpuFailureScript = `
while [ $# -gt 0 ]; do case "$1" in -f) wav="$2";; esac; shift; done
if [ -n "$CALL_LOG" ]; then printf 'standard %s\n' "$wav" >> "$CALL_LOG"; fi
printf '%s\n' 'error: this build was compiled for AVX2/FMA, but this CPU lacks: F16C (F16C).' >&2
exit 1
`

const compatibleScript = `
while [ $# -gt 0 ]; do case "$1" in -of) out="$2";; -f) wav="$2";; esac; shift; done
if [ -n "$COMPAT_LOG" ]; then printf 'compat %s\n' "$wav" >> "$COMPAT_LOG"; fi
printf '1\n00:00:00,000 --> 00:00:01,000\nCompatible.\n' > "$out.srt"
`

func readLogLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func TestStepRetriesSameWAVWithCompatibleCrispASROnce(t *testing.T) {
	log := filepath.Join(t.TempDir(), "calls.log")
	t.Setenv("CALL_LOG", log)
	compatible := script(t, compatibleScript)
	t.Setenv("COMPAT_LOG", log)
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, cpuFailureScript), Model: "m.bin"}
	fallbacks := 0
	e.SetCrispASRFallback(func(ctx context.Context, progress func(string, int)) (string, error) {
		fallbacks++
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return compatible, nil
	})
	srt, _, _, err := e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {})
	if err != nil || !strings.Contains(string(srt), "Compatible.") {
		t.Fatalf("srt = %q, err = %v", srt, err)
	}
	if fallbacks != 1 {
		t.Fatalf("fallback calls = %d, want 1", fallbacks)
	}
	lines := readLogLines(t, log)
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "standard ") || !strings.HasPrefix(lines[1], "compat ") {
		t.Fatalf("calls = %v, want standard then compatible", lines)
	}
	standardWAV := strings.TrimPrefix(lines[0], "standard ")
	compatWAV := strings.TrimPrefix(lines[1], "compat ")
	if standardWAV == "" || standardWAV != compatWAV {
		t.Fatalf("retry used a different WAV: standard %q, compatible %q", standardWAV, compatWAV)
	}

	// The next piece goes straight to the compatible build.
	if _, _, _, err = e.Step(context.Background(), "in.mp3", 90, 90, func(string, int) {}); err != nil {
		t.Fatal(err)
	}
	if fallbacks != 1 {
		t.Fatalf("later piece asked for fallback again: calls = %d", fallbacks)
	}
	lines = readLogLines(t, log)
	if len(lines) != 3 || !strings.HasPrefix(lines[2], "compat ") {
		t.Fatalf("later piece calls = %v, want only the compatible build", lines)
	}
}

func TestStepDoesNotFallbackOnOrdinaryFailure(t *testing.T) {
	log := filepath.Join(t.TempDir(), "calls.log")
	t.Setenv("CALL_LOG", log)
	failing := script(t, `
while [ $# -gt 0 ]; do case "$1" in -f) wav="$2";; esac; shift; done
printf 'standard %s\n' "$wav" >> "$CALL_LOG"
printf 'error: model not found\n' >&2
exit 3
`)
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: failing, Model: "m.bin"}
	fallbacks := 0
	e.SetCrispASRFallback(func(context.Context, func(string, int)) (string, error) {
		fallbacks++
		return script(t, compatibleScript), nil
	})
	_, _, _, err := e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {})
	if err == nil || !strings.Contains(err.Error(), "model not found") || errors.Is(err, ErrUnsupportedCPU) {
		t.Fatalf("err = %v", err)
	}
	if fallbacks != 0 {
		t.Fatalf("ordinary failure triggered fallback %d times", fallbacks)
	}
	if lines := readLogLines(t, log); len(lines) != 1 || !strings.HasPrefix(lines[0], "standard ") {
		t.Fatalf("calls = %v, want one standard call", lines)
	}
}

func TestStepDoesNotFallbackAfterCancellation(t *testing.T) {
	t.Run("canceled before step", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, cpuFailureScript), Model: "m.bin"}
		fallbacks := 0
		e.SetCrispASRFallback(func(context.Context, func(string, int)) (string, error) {
			fallbacks++
			return script(t, compatibleScript), nil
		})
		_, _, _, err := e.Step(ctx, "in.mp3", 0, 90, func(string, int) {})
		if !errors.Is(err, context.Canceled) || errors.Is(err, ErrUnsupportedCPU) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		if fallbacks != 0 {
			t.Fatalf("canceled work triggered fallback %d times", fallbacks)
		}
	})
	t.Run("canceled while cpu error is printed", func(t *testing.T) {
		const body = `
printf '%s\n' 'error: this build was compiled for AVX2/FMA, but this CPU lacks: F16C (F16C).' >&2
while :; do :; done
`
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, body), Model: "m.bin"}
		fallbacks := 0
		e.SetCrispASRFallback(func(context.Context, func(string, int)) (string, error) {
			fallbacks++
			return script(t, compatibleScript), nil
		})
		_, _, _, err := e.Step(ctx, "in.mp3", 0, 90, func(string, int) {})
		if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrUnsupportedCPU) {
			t.Fatalf("err = %v, want context deadline", err)
		}
		if fallbacks != 0 {
			t.Fatalf("cancellation triggered fallback %d times", fallbacks)
		}
	})
}

func TestStepRetriesAtMostOnceWhenCompatibleAlsoFails(t *testing.T) {
	log := filepath.Join(t.TempDir(), "calls.log")
	t.Setenv("CALL_LOG", log)
	compatible := script(t, `
while [ $# -gt 0 ]; do case "$1" in -f) wav="$2";; esac; shift; done
printf 'compat %s\n' "$wav" >> "$CALL_LOG"
printf '%s\n' 'error: this build was compiled for AVX2/FMA, but this CPU lacks: SSE4.2 (SSE4.2).' >&2
exit 2
`)
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, cpuFailureScript), Model: "m.bin"}
	fallbacks := 0
	e.SetCrispASRFallback(func(context.Context, func(string, int)) (string, error) {
		fallbacks++
		return compatible, nil
	})
	_, _, _, err := e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {})
	if !errors.Is(err, ErrUnsupportedCPU) {
		t.Fatalf("err = %v, want ErrUnsupportedCPU", err)
	}
	if fallbacks != 1 {
		t.Fatalf("fallback calls = %d, want 1", fallbacks)
	}
	lines := readLogLines(t, log)
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "standard ") || !strings.HasPrefix(lines[1], "compat ") {
		t.Fatalf("calls = %v, want one standard and one compatible call", lines)
	}
}

func TestStepDoesNotRetryWhenFallbackReturnsSamePath(t *testing.T) {
	log := filepath.Join(t.TempDir(), "calls.log")
	t.Setenv("CALL_LOG", log)
	standard := script(t, cpuFailureScript)
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: standard, Model: "m.bin"}
	fallbacks := 0
	e.SetCrispASRFallback(func(context.Context, func(string, int)) (string, error) {
		fallbacks++
		return standard, nil
	})
	_, _, _, err := e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {})
	if !errors.Is(err, ErrUnsupportedCPU) {
		t.Fatalf("err = %v, want ErrUnsupportedCPU", err)
	}
	if fallbacks != 1 {
		t.Fatalf("fallback calls = %d, want 1", fallbacks)
	}
	if lines := readLogLines(t, log); len(lines) != 1 {
		t.Fatalf("calls = %v, want one standard call", lines)
	}
}
