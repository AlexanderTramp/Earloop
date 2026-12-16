package speech

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"earloop/internal/document"
	"earloop/internal/study"
)

const (
	// NarrationSource is the Source of episodes made by document narration.
	NarrationSource  = "文档 · 合成朗读"
	narrationSource  = NarrationSource
	wavHeaderBytes   = 44
	wavChannels      = 2
	wavBitsPerSample = 16
	wavBlockAlign    = 4 // 2 channels * 16-bit PCM
)

type narrateOptions struct {
	chunks      func(string) []string
	partKey     func(string) string
	cacheMagic  string
	appendAudio func(context.Context, *wavWriter, []byte) error
}

func narrate(ctx context.Context, dir, id string, d document.Document, synth func(context.Context, string) ([]byte, error), progress func(done, total int), opt narrateOptions) (study.Episode, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return study.Episode{}, err
	}
	if synth == nil {
		return study.Episode{}, errors.New("合成朗读未配置")
	}
	if strings.TrimSpace(id) == "" || id != filepath.Base(id) || id == "." || id == ".." {
		return study.Episode{}, errors.New("朗读媒体标识无效")
	}
	if len(d.Sentences) == 0 {
		return study.Episode{}, errors.New("文档没有可朗读的句子")
	}
	for i, sentence := range d.Sentences {
		if strings.TrimSpace(sentence.Text) == "" {
			return study.Episode{}, fmt.Errorf("第 %d 句没有可朗读的文字", i+1)
		}
	}
	if dir == "" {
		return study.Episode{}, errors.New("朗读媒体目录无效")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return study.Episode{}, err
	}
	partsDir := filepath.Join(dir, id+".parts")
	if err := os.MkdirAll(partsDir, 0o700); err != nil {
		return study.Episode{}, err
	}

	tmp, err := os.CreateTemp(dir, "."+id+".wav-*.tmp")
	if err != nil {
		return study.Episode{}, err
	}
	tmpName := tmp.Name()
	published := false
	w, err := newWAVWriter(tmp)
	if err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return study.Episode{}, err
	}
	defer func() {
		if w.file != nil {
			_ = w.file.Close()
		}
		if !published {
			_ = os.Remove(tmpName)
		}
	}()

	total := len(d.Sentences)
	if progress != nil {
		progress(0, total)
	}
	segments := make([]study.Segment, 0, total)
	for i, sentence := range d.Sentences {
		if err := ctx.Err(); err != nil {
			return study.Episode{}, err
		}
		startFrame := w.frames
		for _, chunk := range opt.chunks(sentence.Text) {
			if err := ctx.Err(); err != nil {
				return study.Episode{}, err
			}
			cachePath := filepath.Join(partsDir, opt.partKey(chunk)+".part")
			used := false
			if raw, readErr := os.ReadFile(cachePath); readErr == nil {
				if audio, valid := readNarrationPartWithMagic(raw, opt.cacheMagic); valid {
					if err := opt.appendAudio(ctx, w, audio); err == nil {
						used = true
					} else {
						if ctx.Err() != nil {
							return study.Episode{}, ctx.Err()
						}
						_ = os.Remove(cachePath)
					}
				} else {
					_ = os.Remove(cachePath)
				}
			} else if !errors.Is(readErr, os.ErrNotExist) {
				_ = os.Remove(cachePath)
			}
			if used {
				continue
			}
			if err := ctx.Err(); err != nil {
				return study.Episode{}, err
			}
			audio, synthErr := synth(ctx, chunk)
			if synthErr != nil {
				if ctx.Err() != nil {
					return study.Episode{}, ctx.Err()
				}
				return study.Episode{}, fmt.Errorf("合成朗读失败：%w", synthErr)
			}
			if err := ctx.Err(); err != nil {
				return study.Episode{}, err
			}
			if len(audio) == 0 {
				return study.Episode{}, errors.New("合成朗读没有返回音频")
			}
			if err := opt.appendAudio(ctx, w, audio); err != nil {
				if ctx.Err() != nil {
					return study.Episode{}, ctx.Err()
				}
				return study.Episode{}, err
			}
			if err := writeNarrationPartWithMagic(cachePath, opt.cacheMagic, audio); err != nil {
				return study.Episode{}, err
			}
		}
		endFrame := w.frames
		if w.sampleRate <= 0 {
			return study.Episode{}, errors.New("朗读音频格式无效：没有采样率")
		}
		rate := float64(w.sampleRate)
		segments = append(segments, study.Segment{
			ID:    sentence.ID,
			Text:  sentence.Text,
			Start: float64(startFrame) / rate,
			End:   float64(endFrame) / rate,
		})
		if progress != nil {
			progress(i+1, total)
		}
	}
	if err := ctx.Err(); err != nil {
		return study.Episode{}, err
	}
	if err := w.finish(); err != nil {
		return study.Episode{}, err
	}
	if err := ctx.Err(); err != nil {
		return study.Episode{}, err
	}
	info, err := os.Stat(tmpName)
	if err != nil {
		return study.Episode{}, err
	}
	outPath := filepath.Join(dir, id+".wav")
	if err := os.Rename(tmpName, outPath); err != nil {
		return study.Episode{}, err
	}
	published = true
	_ = os.RemoveAll(partsDir)
	return study.Episode{
		ID:                id,
		Title:             d.Title,
		MediaPath:         outPath,
		MediaSize:         info.Size(),
		MediaModified:     info.ModTime().UnixNano(),
		Source:            narrationSource,
		TranscriptVersion: narrationVersion(id, d, segments),
		Segments:          segments,
	}, nil
}

func writeNarrationPartWithMagic(path, magic string, audio []byte) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".part-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() {
		if tmp != nil {
			_ = tmp.Close()
		}
		if err != nil {
			_ = os.Remove(name)
		}
	}()
	sum := sha256.Sum256(audio)
	if _, err = io.WriteString(tmp, magic); err != nil {
		return err
	}
	if _, err = io.WriteString(tmp, hex.EncodeToString(sum[:])+"\n"); err != nil {
		return err
	}
	if _, err = tmp.Write(audio); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		tmp = nil
		return err
	}
	tmp = nil
	if err = os.Rename(name, path); err != nil {
		return err
	}
	return nil
}

func readNarrationPartWithMagic(raw []byte, magic string) ([]byte, bool) {
	rest, ok := bytes.CutPrefix(raw, []byte(magic))
	if !ok {
		return nil, false
	}
	sumText, audio, ok := bytes.Cut(rest, []byte("\n"))
	if !ok || len(sumText) != sha256.Size*2 || len(audio) == 0 {
		return nil, false
	}
	want, err := hex.DecodeString(string(sumText))
	if err != nil || len(want) != sha256.Size {
		return nil, false
	}
	got := sha256.Sum256(audio)
	if !bytes.Equal(got[:], want) {
		return nil, false
	}
	return audio, true
}

// narrationVersion names the exact sentence timing produced for an episode.
// It stays the same for an identical result and changes when timing changes.
func narrationVersion(id string, d document.Document, segments []study.Segment) string {
	type versionSegment struct {
		ID    string  `json:"id"`
		Text  string  `json:"text"`
		Start float64 `json:"start"`
		End   float64 `json:"end"`
	}
	data, _ := json.Marshal(struct {
		Source   string           `json:"source"`
		ID       string           `json:"id"`
		FileHash string           `json:"fileHash"`
		Segments []versionSegment `json:"segments"`
	}{
		Source:   narrationSource,
		ID:       id,
		FileHash: d.FileHash,
		Segments: func() []versionSegment {
			out := make([]versionSegment, 0, len(segments))
			for _, s := range segments {
				out = append(out, versionSegment{ID: s.ID, Text: s.Text, Start: s.Start, End: s.End})
			}
			return out
		}(),
	})
	return study.Digest(data)
}

type wavWriter struct {
	file       *os.File
	sampleRate int
	dataBytes  int64
	frames     int64
}

func newWAVWriter(file *os.File) (*wavWriter, error) {
	if _, err := file.Write(make([]byte, wavHeaderBytes)); err != nil {
		return nil, err
	}
	return &wavWriter{file: file}, nil
}

func (w *wavWriter) finish() error {
	if w.file == nil {
		return errors.New("朗读音频文件未打开")
	}
	if w.sampleRate <= 0 || w.frames <= 0 || w.dataBytes <= 0 {
		return errors.New("朗读音频没有内容")
	}
	if w.dataBytes > math.MaxUint32-wavHeaderBytes {
		return errors.New("朗读音频过长，无法写入 WAV")
	}
	header := make([]byte, wavHeaderBytes)
	copy(header[0:4], "RIFF")
	binary.LittleEndian.PutUint32(header[4:8], uint32(wavHeaderBytes-8+w.dataBytes))
	copy(header[8:12], "WAVE")
	copy(header[12:16], "fmt ")
	binary.LittleEndian.PutUint32(header[16:20], 16)
	binary.LittleEndian.PutUint16(header[20:22], 1)
	binary.LittleEndian.PutUint16(header[22:24], wavChannels)
	binary.LittleEndian.PutUint32(header[24:28], uint32(w.sampleRate))
	binary.LittleEndian.PutUint32(header[28:32], uint32(w.sampleRate*wavBlockAlign))
	binary.LittleEndian.PutUint16(header[32:34], wavBlockAlign)
	binary.LittleEndian.PutUint16(header[34:36], wavBitsPerSample)
	copy(header[36:40], "data")
	binary.LittleEndian.PutUint32(header[40:44], uint32(w.dataBytes))
	if _, err := w.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := w.file.Write(header); err != nil {
		return err
	}
	err := w.file.Close()
	w.file = nil
	return err
}
