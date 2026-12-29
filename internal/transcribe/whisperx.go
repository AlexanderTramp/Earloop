package transcribe

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"earloop/internal/netx"
	"earloop/internal/subprocess"
)

const WhisperXVersion = "3.8.6"

//go:embed whisperx.py
var whisperXWorker string

// FindWhisperX finds the Python executable from a uv tool installation, or a
// dedicated environment selected by the user.
func FindWhisperX() string {
	if path := os.Getenv("EARLOOP_WHISPERX_PYTHON"); path != "" {
		if filepath.IsAbs(path) && isFile(path) {
			return path
		}
		return ""
	}
	dir := os.Getenv("UV_TOOL_DIR")
	if dir == "" {
		if runtime.GOOS == "windows" {
			dir = filepath.Join(os.Getenv("APPDATA"), "uv", "data", "tools")
		} else {
			data := os.Getenv("XDG_DATA_HOME")
			if data == "" {
				home, _ := os.UserHomeDir()
				data = filepath.Join(home, ".local", "share")
			}
			dir = filepath.Join(data, "uv", "tools")
		}
	}
	python := filepath.Join(dir, "whisperx", "bin", "python")
	if runtime.GOOS == "windows" {
		python = filepath.Join(dir, "whisperx", "Scripts", "python.exe")
	}
	if filepath.IsAbs(python) && isFile(python) {
		return python
	}
	return ""
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

type whisperXWord struct {
	Start *float64 `json:"start"`
	End   *float64 `json:"end"`
	Text  string   `json:"word"`
}

type whisperXSegment struct {
	Start float64        `json:"start"`
	End   float64        `json:"end"`
	Text  string         `json:"text"`
	Words []whisperXWord `json:"words"`
}

func (e Engine) recognizeWhisperX(ctx context.Context, wav, dir string, progress func(string, int)) ([]cue, error) {
	var result struct {
		Segments []whisperXSegment `json:"segments"`
	}
	err := e.runWhisperX(ctx, wav, dir, "transcribe", "正在转写", progress, &result,
		e.Model, e.Language, e.Prompt, strconv.FormatBool(e.Words))
	if err != nil {
		return nil, err
	}
	var cues []cue
	for _, segment := range result.Segments {
		if e.Words && len(segment.Words) > 0 {
			cues = append(cues, whisperXWordCues(segment)...)
		} else {
			cues = append(cues, cue{start: segment.Start, end: segment.End, text: strings.TrimSpace(segment.Text)})
		}
	}
	return cues, nil
}

// WhisperX can return a word without alignment. Keep it with its nearest
// timed word so decoding subtitles never drops what the model transcribed.
func whisperXWordCues(segment whisperXSegment) []cue {
	var out []cue
	var leading string
	for _, word := range segment.Words {
		text := strings.TrimSpace(word.Text)
		if text == "" {
			continue
		}
		if word.Start == nil || word.End == nil {
			if len(out) == 0 {
				leading = joinWhisperXWords(leading, text)
			} else {
				last := &out[len(out)-1]
				last.text = joinWhisperXWords(last.text, text)
			}
			continue
		}
		out = append(out, cue{start: *word.Start, end: *word.End, text: joinWhisperXWords(leading, text)})
		leading = ""
	}
	if len(out) == 0 {
		return []cue{{start: segment.Start, end: segment.End, text: strings.TrimSpace(segment.Text)}}
	}
	return out
}

func joinWhisperXWords(left, right string) string {
	if left == "" || HasHan(left) && HasHan(right) || strings.ContainsRune(".,!?;:。！？；，、", []rune(right)[0]) {
		return left + right
	}
	return left + " " + right
}

func (e Engine) runWhisperX(ctx context.Context, wav, dir, action, stage string, progress func(string, int), result any, options ...string) error {
	out := filepath.Join(dir, "result.json")
	args := append([]string{"-I", "-c", whisperXWorker, action, wav, out, WhisperXVersion}, options...)
	cmd := subprocess.CommandContext(ctx, e.WhisperX, args...)
	env := append(netx.ProxyEnv(cmd.Environ()), "HF_HUB_DISABLE_TELEMETRY=1")
	if e.HFEndpoint != "" && !hasEnvVar(env, "HF_ENDPOINT") {
		env = append(env, "HF_ENDPOINT="+e.HFEndpoint)
	}
	cmd.Env = env
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("%s失败：无法读取 WhisperX 输出", stage)
	}
	if err = cmd.Start(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("无法启动 WhisperX，请检查本机安装")
	}
	progress(stage, 0)
	var log outputLog
	readErr := drainLines(stderr, func(line string) {
		if m := asrProgress.FindStringSubmatch(line); m != nil {
			percent, _ := strconv.Atoi(m[1])
			progress(stage, min(percent, 100))
		} else {
			log.add(line)
		}
	})
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		reason := failureReason(log.String(), e.WhisperX, e.Prompt, e.FFmpeg, wav, dir,
			os.Getenv("HF_TOKEN"), os.Getenv("HUGGING_FACE_HUB_TOKEN"))
		if reason == "" {
			return errors.New("WhisperX 转写失败，请检查本机安装")
		}
		return fmt.Errorf("WhisperX 转写失败：%s", reason)
	}
	if readErr != nil && !errors.Is(readErr, os.ErrClosed) {
		return errors.New("无法读取 WhisperX 输出")
	}
	file, err := os.Open(out)
	if err != nil {
		return errors.New("WhisperX 没有生成结果")
	}
	defer file.Close()
	if err := json.NewDecoder(file).Decode(result); err != nil {
		return errors.New("WhisperX 返回的结果无法读取")
	}
	return nil
}

func hasEnvVar(env []string, name string) bool {
	for _, entry := range env {
		key, val, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(strings.TrimSpace(key), name) && strings.TrimSpace(val) != "" {
			return true
		}
	}
	return false
}
