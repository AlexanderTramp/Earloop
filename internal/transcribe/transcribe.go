// Package transcribe produces subtitles for media that has none: it reads a
// text subtitle track embedded in a video, or listens to the audio with
// WhisperX or CrispASR and writes SRT. It runs the engines and ffmpeg as
// child processes and knows nothing about the UI or the library.
package transcribe

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode"

	"earloop/internal/subprocess"
)

// ErrNoSubtitles means the media has no usable embedded text subtitle track.
var ErrNoSubtitles = errors.New("媒体中没有内嵌字幕")

// ErrUnsupportedCPU means CrispASR cannot run because this CPU lacks an
// instruction set the build needs.
var ErrUnsupportedCPU = errors.New("当前 CPU 与语音识别组件所需的指令集不兼容")

var subtitleStream = regexp.MustCompile(`Stream #0:(\d+)(?:\[0x[0-9a-fA-F]+\])?(?:\(([A-Za-z-]*)\))?: Subtitle: (\w+)`)

// textCodecs are the subtitle formats ffmpeg can convert to SRT. Bitmap
// formats such as PGS and DVD subtitles would need OCR.
var textCodecs = map[string]bool{"mov_text": true, "subrip": true, "srt": true, "ass": true, "ssa": true, "webvtt": true, "text": true, "ttml": true, "subviewer": true, "microdvd": true}

var englishCodes = map[string]bool{"eng": true, "en": true, "en-us": true, "en-gb": true}

// Embedded is the SRT of the best text subtitle track inside a media file:
// an English track, else one with no language tag. Other languages are not
// used, because the app studies English.
func Embedded(ctx context.Context, ffmpeg, media string) ([]byte, error) {
	// ffmpeg lists the streams and then complains that no output was given;
	// that exit status is expected.
	listing, _ := subprocess.CommandContext(ctx, ffmpeg, "-hide_banner", "-i", media).CombinedOutput()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stream := pickSubtitleStream(string(listing))
	if stream < 0 {
		return nil, ErrNoSubtitles
	}
	dir, err := os.MkdirTemp("", "earloop-embedded-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "embedded.srt")
	if msg, err := subprocess.CommandContext(ctx, ffmpeg, "-y", "-loglevel", "error", "-i", media, "-map", "0:"+strconv.Itoa(stream), "-f", "srt", out).CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("提取内嵌字幕失败：%s", lastLine(string(msg)))
	}
	return os.ReadFile(out)
}

// pickSubtitleStream returns the index of the preferred subtitle stream in
// an ffmpeg listing, or -1.
func pickSubtitleStream(listing string) int {
	untagged := -1
	for _, m := range subtitleStream.FindAllStringSubmatch(listing, -1) {
		if !textCodecs[m[3]] {
			continue
		}
		index, _ := strconv.Atoi(m[1])
		lang := strings.ToLower(m[2])
		switch {
		case englishCodes[lang]:
			return index
		case (lang == "" || lang == "und") && untagged < 0:
			untagged = index
		}
	}
	return untagged
}

// Engine transcribes speech to SRT.
type Engine struct {
	FFmpeg, CrispASR, Model string
	WhisperX                string // Python in the WhisperX environment
	// HFEndpoint, when set, is passed to WhisperX as HF_ENDPOINT unless the
	// environment already defines one.
	HFEndpoint string
	// Language is the spoken language code, such as "en", or Auto to detect it
	// from the audio. Empty means English.
	Language string
	// Prompt is optional text that steers the recogniser, such as the
	// script to write Chinese in.
	Prompt string
	// Words has every cue be one word, with the time it was said at, instead
	// of a sentence.
	Words bool
	// CrispASRFallback, when set, returns a CPU-compatible CrispASR executable
	// after the configured one fails with ErrUnsupportedCPU. Prefer
	// SetCrispASRFallback so later pieces of the same engine reuse the path.
	CrispASRFallback func(ctx context.Context, progress func(stage string, percent int)) (string, error)
	// compatCrispASR is shared by copies of the engine after a fallback, so a
	// later piece starts with the compatible build instead of failing again.
	compatCrispASR *atomic.Pointer[string]
}

// SetCrispASRFallback configures the CPU-compatible CrispASR used when the
// configured build reports ErrUnsupportedCPU, and shares that choice with
// copies of the engine.
func (e *Engine) SetCrispASRFallback(fallback func(ctx context.Context, progress func(stage string, percent int)) (string, error)) {
	e.CrispASRFallback = fallback
	e.compatCrispASR = &atomic.Pointer[string]{}
}

var asrProgress = regexp.MustCompile(`progress\s*=\s*(\d+)%`)

// Audio is converted to 16 kHz mono 16-bit PCM, which a WAV file holds at
// pcmBytesPerSecond after a 44 byte header.
const (
	pcmBytesPerSecond = 16000 * 2
	wavHeaderBytes    = 44
	// minAudioSeconds is the least audio worth recognising.
	minAudioSeconds = 0.5
)

var mediaDuration = regexp.MustCompile(`Duration:\s*(\d+):(\d+):(\d+(?:\.\d+)?)`)

// Duration is the length of media in seconds, or 0 when ffmpeg does not say.
func Duration(ctx context.Context, ffmpeg, media string) float64 {
	listing, _ := subprocess.CommandContext(ctx, ffmpeg, "-hide_banner", "-i", media).CombinedOutput()
	m := mediaDuration.FindSubmatch(listing)
	if m == nil {
		return 0
	}
	hours, _ := strconv.Atoi(string(m[1]))
	minutes, _ := strconv.Atoi(string(m[2]))
	seconds, _ := strconv.ParseFloat(string(m[3]), 64)
	return float64(hours*3600+minutes*60) + seconds
}

// truncatedMargin is how close to the end of a piece a sentence must end to be
// taken as cut off by it.
const truncatedMargin = 1.0

// Step recognises one piece of media: the window seconds that start at from.
// It returns the SRT of the sentences that are complete, timed from the start
// of the media, and where the next piece has to start. A sentence that touches
// the end of the piece may have been cut off, so it is left for the next piece.
// done is true when the media ended within this piece. progress hears the
// stage and the percent done of the piece (otherwise -1).
//
// Pieces are independent of each other, which lets recognition stop after any
// of them and carry on later from the place it reached.
func (e Engine) Step(ctx context.Context, media string, from, window float64, progress func(stage string, percent int)) (srt []byte, next float64, done bool, err error) {
	return e.step(ctx, media, from, window, true, progress)
}

// StepExact recognises [from, from+window] of media and returns every cue
// without trimming the trailing cue at the window boundary. It is used when
// aligning known subtitle spans separated by music or silence.
func (e Engine) StepExact(ctx context.Context, media string, from, window float64, progress func(stage string, percent int)) (srt []byte, next float64, done bool, err error) {
	return e.step(ctx, media, from, window, false, progress)
}

func (e Engine) step(ctx context.Context, media string, from, window float64, trimTail bool, progress func(stage string, percent int)) (srt []byte, next float64, done bool, err error) {
	dir, err := os.MkdirTemp("", "earloop-asr-")
	if err != nil {
		return nil, 0, false, err
	}
	defer os.RemoveAll(dir)
	wav := filepath.Join(dir, "audio.wav")
	progress("正在转换音频", -1)
	args := []string{"-y", "-loglevel", "error", "-ss", strconv.FormatFloat(from, 'f', 3, 64), "-t", strconv.FormatFloat(window, 'f', 3, 64), "-i", media, "-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", wav}
	if out, err := subprocess.CommandContext(ctx, e.FFmpeg, args...).CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return nil, 0, false, ctx.Err()
		}
		return nil, 0, false, fmt.Errorf("转换音频失败：%s", lastLine(string(out)))
	}
	info, err := os.Stat(wav)
	if err != nil {
		return nil, 0, false, err
	}
	length := float64(info.Size()-wavHeaderBytes) / pcmBytesPerSecond
	done = length < window-truncatedMargin
	if length < minAudioSeconds {
		return nil, from + max(length, 0), true, nil
	}
	var cues []cue
	if e.WhisperX != "" {
		cues, err = e.recognizeWhisperX(ctx, wav, dir, progress)
	} else {
		cues, err = e.recognizeCrispASR(ctx, wav, dir, progress)
	}
	if err != nil {
		return nil, 0, false, err
	}
	cues = normalizeCues(shiftCues(cues, from))
	if done || !trimTail {
		return renderCues(cues), from + length, true, nil
	}
	end := from + length
	if n := len(cues); n > 1 && cues[n-1].end >= end-truncatedMargin {
		cues = cues[:n-1]
	}
	next = end
	if n := len(cues); n > 0 {
		next = max(cues[n-1].end, from+truncatedMargin)
	}
	return renderCues(cues), next, false, nil
}

func (e Engine) recognizeCrispASR(ctx context.Context, wav, dir string, progress func(string, int)) ([]cue, error) {
	asr := e.CrispASR
	if e.compatCrispASR != nil {
		if p := e.compatCrispASR.Load(); p != nil && *p != "" {
			asr = *p
		}
	}
	raw, err := e.recognize(ctx, asr, wav, dir, progress)
	if errors.Is(err, ErrUnsupportedCPU) && e.CrispASRFallback != nil && ctx.Err() == nil &&
		(e.compatCrispASR == nil || e.compatCrispASR.Load() == nil) {
		compat, fallbackErr := e.CrispASRFallback(ctx, progress)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if fallbackErr != nil {
			return nil, fallbackErr
		}
		if compat != "" && compat != asr {
			if e.compatCrispASR != nil {
				e.compatCrispASR.Store(&compat)
			}
			_ = os.Remove(filepath.Join(dir, "out.srt"))
			raw, err = e.recognize(ctx, compat, wav, dir, progress)
		}
	}
	return parseCues(raw), err
}

// recognize runs CrispASR over a WAV file and returns the SRT it wrote. A file
// without speech gives an empty result.
func (e Engine) recognize(ctx context.Context, crispASR, wav, dir string, progress func(stage string, percent int)) ([]byte, error) {
	lang := e.Language
	if lang == "" {
		lang = "en"
	}
	// -sp splits cues at sentence ends; -np and -pp keep the output to
	// progress lines and the SRT file.
	args := []string{"-m", e.Model, "-f", wav, "-l", lang, "-osrt", "-of", filepath.Join(dir, "out"), "-sp", "-np", "-pp"}
	if e.Prompt != "" {
		args = append(args, "--prompt", e.Prompt)
	}
	if e.Words {
		args = append(args, "-ml", "1", "-sow")
	}
	cmd := subprocess.CommandContext(ctx, crispASR, args...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, errors.New("无法读取语音识别组件的输出")
	}
	if err = cmd.Start(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("无法启动语音识别组件")
	}
	var log outputLog
	unsupported := false
	progress("正在转写", 0)
	readErr := drainLines(stderr, func(line string) {
		if m := asrProgress.FindStringSubmatch(line); m != nil {
			percent, _ := strconv.Atoi(m[1])
			progress("正在转写", percent)
			return
		}
		if isUnsupportedCPU(line) {
			unsupported = true
		}
		log.add(line)
	})
	err = cmd.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		if unsupported {
			return nil, ErrUnsupportedCPU
		}
		reason := failureReason(log.String(), e.Prompt, e.Model, crispASR, e.FFmpeg, wav, dir)
		if reason == "" {
			return nil, errors.New("语音识别失败")
		}
		return nil, fmt.Errorf("语音识别失败：%s", reason)
	}
	if readErr != nil && !errors.Is(readErr, os.ErrClosed) {
		return nil, errors.New("无法读取语音识别组件的输出")
	}
	srt, err := os.ReadFile(filepath.Join(dir, "out.srt"))
	if err != nil {
		return nil, errors.New("没有识别出语音内容")
	}
	return srt, nil
}

const (
	maxLogBytes     = 4096
	maxLogLines     = 32
	maxSegmentBytes = 1024
	maxReasonRunes  = 240
)

// outputLog is a bounded, progress-free tail of the recogniser's output.
type outputLog struct {
	lines []string
	bytes int
}

func (l *outputLog) add(line string) {
	line = strings.TrimSpace(line)
	if line == "" || asrProgress.MatchString(line) {
		return
	}
	l.lines = append(l.lines, line)
	l.bytes += len(line) + 1
	for len(l.lines) > maxLogLines || (l.bytes > maxLogBytes && len(l.lines) > 1) {
		l.bytes -= len(l.lines[0]) + 1
		l.lines = l.lines[1:]
	}
}

func (l *outputLog) String() string {
	return strings.Join(l.lines, "\n")
}

// drainLines reads stderr in bounded segments, splitting on \r and \n and
// keeping an overlap so a message split across a long line's segments is not
// lost. It never stops reading on a long line.
func drainLines(r io.Reader, onLine func(string)) error {
	const overlap = 128
	br := bufio.NewReaderSize(r, 32*1024)
	line := make([]byte, 0, maxSegmentBytes+overlap)
	add := func(p []byte) {
		for len(p) > 0 {
			n := min(maxSegmentBytes-len(line), len(p))
			line = append(line, p[:n]...)
			p = p[n:]
			if len(line) == maxSegmentBytes {
				onLine(string(line))
				copy(line, line[len(line)-overlap:])
				line = line[:overlap]
			}
		}
	}
	for {
		chunk, err := br.ReadSlice('\n')
		for len(chunk) > 0 {
			if i := bytes.IndexAny(chunk, "\r\n"); i >= 0 {
				add(chunk[:i])
				onLine(string(line))
				line = line[:0]
				chunk = chunk[i+1:]
				continue
			}
			add(chunk)
			chunk = nil
		}
		if err != nil {
			if errors.Is(err, bufio.ErrBufferFull) {
				continue
			}
			if len(line) > 0 {
				onLine(string(line))
			}
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

// isUnsupportedCPU matches CrispASR's error for a binary compiled for another
// CPU, including its truncated last hint line. All ISA mismatches share that
// AVX2/FMA hint, so the error message stays generic.
func isUnsupportedCPU(output string) bool {
	for _, line := range strings.Split(output, "\n") {
		line = strings.ToLower(strings.Join(strings.Fields(line), " "))
		if strings.HasPrefix(line, "error: this build was compiled for ") &&
			strings.Contains(line, ", but this cpu lacks:") {
			return true
		}
		if strings.Contains(line, "for cpus without avx2/fma), or build from source on this machine") {
			return true
		}
	}
	return false
}

var failureWords = []string{"error", "failed", "fatal", "panic", "exception", "cannot", "can't", "unable", "invalid", "missing", "not found", "no such", "denied", "corrupt", "out of memory", "unsupported", "required"}

func failureReason(output string, sensitive ...string) string {
	for _, s := range sensitive {
		if s != "" {
			output = strings.ReplaceAll(output, s, "[已隐藏]")
		}
	}
	lines := strings.Split(output, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := safeReason(lines[i])
		if line == "" || strings.Contains(line, "-->") || !isFailureLine(line) {
			continue
		}
		return line
	}
	return ""
}

func isFailureLine(line string) bool {
	line = strings.ToLower(line)
	for _, word := range failureWords {
		if strings.Contains(line, word) {
			return true
		}
	}
	return false
}

func safeReason(line string) string {
	line = strings.ToValidUTF8(line, "")
	line = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\ufeff' {
			return ' '
		}
		return r
	}, line)
	parts := strings.Fields(line)
	for i, part := range parts {
		core := strings.Trim(part, "\"'()[]{}<>,;:")
		if strings.Contains(core, `:\`) || strings.HasPrefix(core, "/") ||
			strings.HasPrefix(core, `\\`) || strings.HasPrefix(core, "~/") ||
			strings.Contains(core, "://") {
			parts[i] = "[路径]"
		}
	}
	line = strings.Join(parts, " ")
	runes := []rune(line)
	if len(runes) > maxReasonRunes {
		head := maxReasonRunes * 2 / 3
		tail := maxReasonRunes - head - 1
		line = string(runes[:head]) + "…" + string(runes[len(runes)-tail:])
	}
	return line
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
