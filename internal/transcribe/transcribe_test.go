package transcribe

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const listing = `Input #0, mov,mp4, from 'clip.mp4':
  Stream #0:0[0x1](und): Video: h264, 1280x720
  Stream #0:1[0x2](eng): Audio: aac
  Stream #0:2[0x3](fra): Subtitle: mov_text (tx3g / 0x67337874)
  Stream #0:3[0x4](eng): Subtitle: mov_text (tx3g / 0x67337874)
  Stream #0:4[0x5](und): Subtitle: subrip
At least one output file must be specified`

func TestPickSubtitleStream(t *testing.T) {
	cases := map[string]struct {
		listing string
		want    int
	}{
		"english wins over earlier french": {listing, 3},
		"untagged is the fallback":         {"Stream #0:1(fra): Subtitle: subrip\nStream #0:2: Subtitle: webvtt", 2},
		"bitmap tracks are skipped":        {"Stream #0:2(eng): Subtitle: hdmv_pgs_subtitle\nStream #0:3(eng): Subtitle: dvd_subtitle", -1},
		"other languages only":             {"Stream #0:2(fra): Subtitle: subrip", -1},
		"no subtitles":                     {"Stream #0:0(eng): Audio: aac", -1},
	}
	for name, c := range cases {
		if got := pickSubtitleStream(c.listing); got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
}

func script(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// fakeFFmpeg lists streams for "-i file" alone and writes its last argument
// otherwise, as a real conversion would: a WAV of WAV_SECONDS seconds (1 when
// unset) of silence.
const fakeFFmpeg = `
case "$*" in
  *-map*) for last; do :; done; printf '1\n00:00:00,000 --> 00:00:01,000\nHello\n' > "$last" ;;
  *-ar*) for last; do :; done; head -c $((44 + 32000 * ${WAV_SECONDS:-1})) /dev/zero > "$last" ;;
  *) echo "$LISTING" >&2; exit 1 ;;
esac
`

func TestEmbeddedExtractsEnglishTrack(t *testing.T) {
	t.Setenv("LISTING", listing)
	ffmpeg := script(t, fakeFFmpeg)
	data, err := Embedded(context.Background(), ffmpeg, "clip.mp4")
	if err != nil || !strings.Contains(string(data), "Hello") {
		t.Fatalf("%q, %v", data, err)
	}
	t.Setenv("LISTING", "Stream #0:0(eng): Audio: aac")
	if _, err = Embedded(context.Background(), ffmpeg, "clip.mp4"); err != ErrNoSubtitles {
		t.Fatalf("err = %v", err)
	}
}

const fakeCrisp = `
while [ $# -gt 0 ]; do case "$1" in -of) out="$2";; esac; shift; done
printf 'progress = 40%%\rprogress = 100%%\n' >&2
printf '1\n00:00:00,000 --> 00:00:02,000\n Fill me in.\n' > "$out.srt"
`

// fakeCrispWindow hears three sentences in a one-minute piece, the last one
// ending right at the end of the piece.
const fakeCrispWindow = `
while [ $# -gt 0 ]; do case "$1" in -of) out="$2";; esac; shift; done
printf '1\n00:00:00,000 --> 00:00:02,000\n A.\n\n2\n00:00:50,000 --> 00:00:55,000\n B 2021.\n\n3\n00:00:58,500 --> 00:01:00,000\n C cut\n' > "$out.srt"
`

func progressLog(stages *[]string) func(string, int) {
	return func(stage string, percent int) { *stages = append(*stages, fmt.Sprintf("%s:%d", stage, percent)) }
}

func TestStepReportsProgressAndReturnsSRT(t *testing.T) {
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, fakeCrisp), Model: "m.bin"}
	var stages []string
	srt, next, done, err := e.Step(context.Background(), "in.mp3", 0, 90, progressLog(&stages))
	if err != nil || !done || next != 1 || !strings.Contains(string(srt), "Fill me in.") {
		t.Fatalf("%q, next %v, done %v, %v", srt, next, done, err)
	}
	want := "正在转换音频:-1 正在转写:0 正在转写:40 正在转写:100"
	if got := strings.Join(stages, " "); got != want {
		t.Fatalf("stages = %s", got)
	}
}

func TestStepLeavesTheCutOffSentenceForTheNextPiece(t *testing.T) {
	t.Setenv("WAV_SECONDS", "60")
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, fakeCrispWindow), Model: "m.bin"}
	srt, next, done, err := e.Step(context.Background(), "in.mp3", 100, 60, func(string, int) {})
	if err != nil || done {
		t.Fatalf("done %v, %v", done, err)
	}
	got := string(srt)
	if !strings.Contains(got, "00:01:40,000 --> 00:01:42,000\nA.") || !strings.Contains(got, "00:02:30,000 --> 00:02:35,000\nB 2021.") {
		t.Fatalf("sentences must be timed from the start of the media: %q", got)
	}
	if strings.Contains(got, "cut") || next != 155 {
		t.Fatalf("the sentence at the end of the piece belongs to the next piece: next %v, %q", next, got)
	}

	// The last piece keeps everything it has.
	t.Setenv("WAV_SECONDS", "30")
	srt, next, done, err = e.Step(context.Background(), "in.mp3", 100, 60, func(string, int) {})
	if err != nil || !done || next != 130 || !strings.Contains(string(srt), "C cut") {
		t.Fatalf("last piece: %q, next %v, done %v, %v", srt, next, done, err)
	}
}

func TestStepExactKeepsTrailingCueAtWindowEnd(t *testing.T) {
	t.Setenv("WAV_SECONDS", "60")
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, fakeCrispWindow), Model: "m.bin"}
	srt, next, done, err := e.StepExact(context.Background(), "in.mp3", 100, 60, func(string, int) {})
	if err != nil || !done || next != 160 {
		t.Fatalf("StepExact: next %v, done %v, err %v", next, done, err)
	}
	if !strings.Contains(string(srt), "C cut") {
		t.Fatalf("StepExact dropped trailing cue: %q", srt)
	}
}

func TestStepPastTheEndOfTheMediaIsDone(t *testing.T) {
	t.Setenv("WAV_SECONDS", "0")
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, "exit 9\n"), Model: "m.bin"}
	srt, _, done, err := e.Step(context.Background(), "in.mp3", 600, 60, func(string, int) {})
	if err != nil || !done || len(srt) != 0 {
		t.Fatalf("%q, done %v, %v", srt, done, err)
	}
}

func TestStepReportsFailures(t *testing.T) {
	progress := func(string, int) {}
	failing := script(t, "echo 'model not found' >&2; exit 3\n")
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: failing, Model: "m.bin"}
	if _, _, _, err := e.Step(context.Background(), "in.mp3", 0, 90, progress); err == nil || !strings.Contains(err.Error(), "model not found") {
		t.Fatalf("err = %v", err)
	}
	e.FFmpeg = script(t, "echo 'no such file' >&2; exit 1\n")
	if _, _, _, err := e.Step(context.Background(), "in.mp3", 0, 90, progress); err == nil || !strings.Contains(err.Error(), "no such file") {
		t.Fatalf("ffmpeg failure: %v", err)
	}
}

func TestStepStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, fakeCrisp), Model: "m.bin"}
	if _, _, _, err := e.Step(ctx, "in.mp3", 0, 90, func(string, int) {}); err != context.Canceled {
		t.Fatalf("err = %v", err)
	}
}

func TestDurationReadsTheListing(t *testing.T) {
	t.Setenv("LISTING", "  Duration: 01:46:06.25, start: 0.000000, bitrate: 129 kb/s")
	if got := Duration(context.Background(), script(t, fakeFFmpeg), "in.m4a"); got != 6366.25 {
		t.Fatalf("duration = %v", got)
	}
	t.Setenv("LISTING", "no duration here")
	if got := Duration(context.Background(), script(t, fakeFFmpeg), "in.m4a"); got != 0 {
		t.Fatalf("unknown duration = %v", got)
	}
}

func TestCuesSurviveARoundTrip(t *testing.T) {
	in := "1\n00:00:01,500 --> 00:00:02,000\n In 2021\n\n2\n00:00:02,000 --> 00:00:03,250\n two\n lines\n"
	cues := shiftCues(parseCues([]byte(in)), 10)
	if len(cues) != 2 || cues[0].text != "In 2021" || cues[1].text != "two lines" || cues[0].start != 11.5 {
		t.Fatalf("%+v", cues)
	}
	if out := string(renderCues(cues)); !strings.Contains(out, "00:00:11,500 --> 00:00:12,000\nIn 2021\n") {
		t.Fatalf("%q", out)
	}
}

func TestCuesGetAPositiveDuration(t *testing.T) {
	in := "1\n00:00:02,000 --> 00:00:02,000\nzero\n\n2\n00:00:03,000 --> 00:00:02,500\ninverted\n"
	cues := normalizeCues(parseCues([]byte(in)))
	if len(cues) != 2 {
		t.Fatalf("cues: %+v", cues)
	}
	for _, c := range cues {
		if c.end <= c.start || c.end-c.start < minCueSeconds*0.9 {
			t.Fatalf("cue was not repaired: %+v", c)
		}
	}
	if out := string(renderCues(cues)); !strings.Contains(out, "00:00:02,000 --> 00:00:02,100\nzero\n") {
		t.Fatalf("rendered: %q", out)
	}
}

// TestRealTools runs the real binaries when EARLOOP_ASR_DIR holds ffmpeg,
// crispasr and a model: go test -run Real with that variable set.
func TestRealTools(t *testing.T) {
	dir := os.Getenv("EARLOOP_ASR_DIR")
	if dir == "" {
		t.Skip("EARLOOP_ASR_DIR is not set")
	}
	wav := filepath.Join(dir, "speech.wav")
	e := Engine{FFmpeg: filepath.Join(dir, "ffmpeg"), CrispASR: filepath.Join(dir, "crispasr"), Model: filepath.Join(dir, "model.bin")}
	srt, _, _, err := e.Step(context.Background(), wav, 0, 90, func(string, int) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s", srt)
	if !strings.Contains(strings.ToLower(string(srt)), "joke") {
		t.Fatalf("transcript missed the speech: %s", srt)
	}
	if _, err := exec.LookPath(e.FFmpeg); err != nil {
		t.Fatal(err)
	}
}

func TestStepCanAskForWordTimes(t *testing.T) {
	const crisp = `
for a in "$@"; do args="$args $a"; done
while [ $# -gt 0 ]; do case "$1" in -of) out="$2";; esac; shift; done
printf '1\n00:00:00,000 --> 00:00:01,000\nargs:%s\n' "$args" > "$out.srt"
`
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, crisp), Model: "m.bin"}
	srt, _, _, err := e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {})
	if err != nil || strings.Contains(string(srt), "-ml") {
		t.Fatalf("words are not asked for unless wanted: %q, %v", srt, err)
	}
	e.Words = true
	srt, _, _, err = e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {})
	if err != nil || !strings.Contains(string(srt), "-ml 1 -sow") {
		t.Fatalf("%q, %v", srt, err)
	}
}

func TestStepUsesAutoLanguageAndOnlyTheChosenPrompt(t *testing.T) {
	const crisp = `
for a in "$@"; do args="$args $a"; done
while [ $# -gt 0 ]; do case "$1" in -of) out="$2";; esac; shift; done
printf '1\n00:00:00,000 --> 00:00:01,000\nargs:%s\n' "$args" > "$out.srt"
`
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, crisp), Model: "m.bin", Language: Auto}
	srt, _, _, err := e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {})
	if err != nil || !strings.Contains(string(srt), "-l auto") || strings.Contains(string(srt), "--prompt") {
		t.Fatalf("auto: %q, %v", srt, err)
	}
	e.Language = "en"
	srt, _, _, err = e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {})
	if err != nil || !strings.Contains(string(srt), "-l en") || strings.Contains(string(srt), "--prompt") {
		t.Fatalf("explicit English must not send a prompt: %q, %v", srt, err)
	}
	e.Language = "zh"
	e.Prompt = "以下是普通话的句子。"
	srt, _, _, err = e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {})
	if err != nil || !strings.Contains(string(srt), "-l zh") || !strings.Contains(string(srt), "--prompt") {
		t.Fatalf("explicit Chinese with prompt: %q, %v", srt, err)
	}
}

func TestStepDetectsUnsupportedCPUError(t *testing.T) {
	cases := map[string]string{
		"real first line": `
printf '%s\n' 'error: this build was compiled for AVX2/FMA, but this CPU lacks: AVX2 (AVX2).' >&2
exit 1
`,
		"missing BMI2": `
printf '%s\n' 'error: this build was compiled for AVX2/FMA, but this CPU lacks: BMI2 (BMI2).' >&2
exit 2
`,
		"full multiline": `
printf '%s\n' \
  'error: failed to load /tmp/secret/model.bin' \
  'error: this build was compiled for AVX2/FMA, but this CPU lacks: AVX2 (AVX2).' \
  'Download a build for older CPUs (see releases for CPUs without AVX2/FMA), or build from source on this machine.' >&2
exit 3
`,
		"truncated final hint line": `
printf ' for CPUs without AVX2/FMA), or build from source on this machine.\n' >&2
exit 4
`,
		"hint line without trailing period": `
printf 'for CPUs without AVX2/FMA), or build from source on this machine\n' >&2
exit 5
`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, body), Model: "/tmp/secret/model.bin", Prompt: "SECRET_PROMPT"}
			_, _, _, err := e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {})
			if !errors.Is(err, ErrUnsupportedCPU) {
				t.Fatalf("err = %v, want ErrUnsupportedCPU", err)
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("unexpected cancellation: %v", err)
			}
			msg := err.Error()
			if !strings.Contains(msg, "指令集不兼容") {
				t.Fatalf("message should describe incompatible instruction sets: %s", msg)
			}
			for _, leaked := range []string{"/tmp/secret/model.bin", "SECRET_PROMPT", "AVX2", "for CPUs without", "error: failed"} {
				if strings.Contains(msg, leaked) {
					t.Fatalf("error leaked %q: %s", leaked, msg)
				}
			}
		})
	}
}

func TestStepDoesNotTreatCPUInfoAsUnsupportedCPU(t *testing.T) {
	const body = `
printf '%s\n' \
  'system_info: AVX2 = 1 | FMA = 1 | AVX512 = 0' \
  'system_info: CPU flags: avx2 fma avx512f' \
  'model not found' >&2
exit 3
`
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, body), Model: "/secret/model.bin", Prompt: "SECRET_PROMPT"}
	_, _, _, err := e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {})
	if err == nil || errors.Is(err, ErrUnsupportedCPU) {
		t.Fatalf("err = %v, must not be ErrUnsupportedCPU", err)
	}
	if !strings.Contains(err.Error(), "model not found") {
		t.Fatalf("ordinary failure reason was lost: %v", err)
	}
}

func TestStepDoesNotMisreadAVX2MentionsAsUnsupportedCPU(t *testing.T) {
	cases := map[string]string{
		"built without AVX2 only": `
printf '%s\n' \
  'CrispASR 0.8.54' \
  'banner: this helper was built without AVX2 support' \
  'error: model not found' >&2
exit 3
`,
		"model path mentions AVX2": `
printf 'error: cannot open /models/avx2/fma/model.bin: model not found\n' >&2
exit 4
`,
		"subtitle mentions AVX2": `
printf '1\n00:00:00,000 --> 00:00:01,000\nHow AVX2 and FMA work\n' >&2
printf 'error: model not found\n' >&2
exit 5
`,
		"banner says compiled for": `
printf '%s\n' \
  'CrispASR 0.8.54 (compiled for AVX2/FMA)' \
  'error: model not found' >&2
exit 6
`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, body), Model: "/models/avx2/fma/model.bin", Prompt: "SECRET_PROMPT"}
			_, _, _, err := e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {})
			if err == nil || errors.Is(err, ErrUnsupportedCPU) {
				t.Fatalf("err = %v, must not be ErrUnsupportedCPU", err)
			}
			msg := err.Error()
			if !strings.Contains(msg, "model not found") {
				t.Fatalf("ordinary failure reason was lost: %s", msg)
			}
			if strings.Contains(msg, "How AVX2") || strings.Contains(msg, "/models/avx2") {
				t.Fatalf("error leaked unrelated stderr: %s", msg)
			}
		})
	}
}

func TestStepSuccessDoesNotTriggerUnsupportedCPU(t *testing.T) {
	const body = `
while [ $# -gt 0 ]; do case "$1" in -of) out="$2";; esac; shift; done
printf 'error: this build was compiled for AVX2/FMA, but this CPU lacks: AVX2 (AVX2).\n' >&2
printf '1\n00:00:00,000 --> 00:00:01,000\nHello\n' > "$out.srt"
exit 0
`
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, body), Model: "m.bin"}
	srt, _, _, err := e.Step(context.Background(), "in.mp3", 0, 90, func(string, int) {})
	if err != nil || !strings.Contains(string(srt), "Hello") {
		t.Fatalf("srt = %q, err = %v", srt, err)
	}
}

func TestStepReadsLongLinesWithoutDeadlock(t *testing.T) {
	const body = `
while [ $# -gt 0 ]; do case "$1" in -of) out="$2";; esac; shift; done
printf 'progress = 25%%\r'
head -c 200000 /dev/zero | tr '\0' 'x' >&2
printf 'for CPUs without AVX2/FMA), or build from source on this machine.\n' >&2
exit 5
`
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, body), Model: "m.bin"}
	_, _, _, err := e.Step(ctx, "in.mp3", 0, 90, func(string, int) {})
	if errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("long stderr line deadlocked the reader")
	}
	if !errors.Is(err, ErrUnsupportedCPU) {
		t.Fatalf("err = %v, want ErrUnsupportedCPU", err)
	}
}

func TestStepKeepsOrdinaryFailureReasonBoundedAndRedacted(t *testing.T) {
	const body = `
printf '1\n00:00:00,000 --> 00:00:01,000\nSECRET_SUBTITLE\n' >&2
printf 'error: SECRET_PROMPT /tmp/secret/model.bin ' >&2
head -c 120000 /dev/zero | tr '\0' 'y' >&2
printf ' failed to load\n' >&2
exit 6
`
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, body), Model: "/tmp/secret/model.bin", Prompt: "SECRET_PROMPT"}
	_, _, _, err := e.Step(ctx, "in.mp3", 0, 90, func(string, int) {})
	if err == nil || errors.Is(err, ErrUnsupportedCPU) {
		t.Fatalf("err = %v", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "failed to load") {
		t.Fatalf("failure reason was lost: %s", msg)
	}
	for _, leaked := range []string{"SECRET_SUBTITLE", "SECRET_PROMPT", "/tmp/secret/model.bin"} {
		if strings.Contains(msg, leaked) {
			t.Fatalf("error leaked %q: %s", leaked, msg)
		}
	}
	if runes := []rune(msg); len(runes) > maxReasonRunes+64 {
		t.Fatalf("error message is not bounded (%d runes): %q", len(runes), msg)
	}
}

func TestStepCancellationBeatsUnsupportedCPUError(t *testing.T) {
	const body = `
printf 'error: this build was compiled for AVX2/FMA, but this CPU lacks: BMI2 (BMI2).\n' >&2
while :; do :; done
`
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	e := Engine{FFmpeg: script(t, fakeFFmpeg), CrispASR: script(t, body), Model: "m.bin"}
	_, _, _, err := e.Step(ctx, "in.mp3", 0, 90, func(string, int) {})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context deadline", err)
	}
	if errors.Is(err, ErrUnsupportedCPU) {
		t.Fatalf("cancellation must take priority: %v", err)
	}
}
