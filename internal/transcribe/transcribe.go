// Package transcribe produces subtitles for media that has none: it reads a
// text subtitle track embedded in a video, or listens to the audio with
// CrispASR (whisper.cpp) and writes SRT. It drives ffmpeg and CrispASR as
// child processes and knows nothing about the UI or the library.
package transcribe

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"earloop/internal/subprocess"
)

// ErrNoSubtitles means the media has no usable embedded text subtitle track.
var ErrNoSubtitles = errors.New("媒体中没有内嵌字幕")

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
	// Language is the spoken language code, such as "en", or Auto to detect it
	// from the audio. Empty means English.
	Language string
	// Prompt is optional text that steers the recogniser, such as the
	// script to write Chinese in.
	Prompt string
	// Words has every cue be one word, with the time it was said at, instead
	// of a sentence.
	Words bool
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
	raw, err := e.recognize(ctx, wav, dir, progress)
	if err != nil {
		return nil, 0, false, err
	}
	cues := normalizeCues(shiftCues(parseCues(raw), from))
	if done {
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

// recognize runs CrispASR over a WAV file and returns the SRT it wrote. A file
// without speech gives an empty result.
func (e Engine) recognize(ctx context.Context, wav, dir string, progress func(stage string, percent int)) ([]byte, error) {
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
	cmd := subprocess.CommandContext(ctx, e.CrispASR, args...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	var tail bytes.Buffer
	scanner := bufio.NewScanner(stderr)
	scanner.Split(splitLines)
	progress("正在转写", 0)
	for scanner.Scan() {
		line := scanner.Text()
		if m := asrProgress.FindStringSubmatch(line); m != nil {
			percent, _ := strconv.Atoi(m[1])
			progress("正在转写", percent)
			continue
		}
		if tail.Len() < 4096 {
			tail.WriteString(line + "\n")
		}
	}
	if err = cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("语音识别失败：%s", lastLine(tail.String()))
	}
	srt, err := os.ReadFile(filepath.Join(dir, "out.srt"))
	if err != nil {
		return nil, errors.New("没有识别出语音内容")
	}
	return srt, nil
}

// splitLines splits on both \n and \r, because progress meters rewrite one
// line with carriage returns.
func splitLines(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, bytes.TrimRight(data[:i], "\r"), nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
