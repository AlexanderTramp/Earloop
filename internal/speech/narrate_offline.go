package speech

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode"

	"earloop/internal/document"
	"earloop/internal/study"
)

const (
	narrationOfflineModel = "kokoro-multi-lang-v1_0"
	narrationOfflineMagic = "earloop-narrate-pcm-v1\n"
	offlineSampleRate     = 24000
	offlineMaxSpeechRunes = 180
)

// NarrateOffline turns a document into a stereo WAV with the local Kokoro
// engine. synth returns 24000 Hz mono 16-bit PCM samples; each sample is
// duplicated into the two channels of the same WAV format that online
// narration uses. The parts cache is isolated by model, voice and engine.
func NarrateOffline(ctx context.Context, dir, id string, d document.Document, voice string, synth func(context.Context, string) ([]int16, error), progress func(done, total int)) (study.Episode, error) {
	if synth == nil {
		return study.Episode{}, errors.New("离线合成未配置")
	}
	encoded := func(ctx context.Context, text string) ([]byte, error) {
		samples, err := synth(ctx, text)
		if err != nil {
			return nil, err
		}
		if len(samples) == 0 {
			return nil, nil
		}
		out := make([]byte, len(samples)*2)
		for i, sample := range samples {
			binary.LittleEndian.PutUint16(out[2*i:], uint16(sample))
		}
		return out, nil
	}
	return narrate(ctx, dir, id, d, encoded, progress, narrateOptions{
		chunks:     splitOfflineSpeechText,
		partKey:    func(text string) string { return narrationOfflinePartKey(voice, text) },
		cacheMagic: narrationOfflineMagic,
		appendAudio: func(ctx context.Context, w *wavWriter, audio []byte) error {
			return w.appendPCM(ctx, audio)
		},
	})
}

// splitOfflineSpeechText splits long sentences at punctuation or whitespace
// within a conservative length limit so the local model does not truncate
// them. Concatenating the chunks returns the original text.
func splitOfflineSpeechText(text string) []string {
	runes := []rune(text)
	if len(runes) <= offlineMaxSpeechRunes {
		return []string{text}
	}
	chunks := make([]string, 0, len(runes)/offlineMaxSpeechRunes+1)
	for start := 0; start < len(runes); {
		end := start + offlineMaxSpeechRunes
		if end >= len(runes) {
			chunks = append(chunks, string(runes[start:]))
			break
		}
		cut := end
		for i := end - 1; i > start; i-- {
			if isOfflineSpeechBoundary(runes[i]) {
				cut = i + 1
				break
			}
		}
		if cut-start < offlineMaxSpeechRunes/3 {
			cut = end
		}
		chunks = append(chunks, string(runes[start:cut]))
		start = cut
	}
	return chunks
}

func isOfflineSpeechBoundary(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune("。！？!?.;；，,、:：", r)
}

// narrationOfflinePartKey isolates offline parts from Edge parts and from
// other Kokoro voices and model versions.
func narrationOfflinePartKey(voice, text string) string {
	h := sha256.New()
	_, _ = io.WriteString(h, "earloop-narrate-offline-part-v1\x00")
	_, _ = io.WriteString(h, narrationOfflineModel)
	_, _ = io.WriteString(h, "\x00")
	_, _ = io.WriteString(h, voice)
	_, _ = io.WriteString(h, "\x00")
	_, _ = io.WriteString(h, text)
	return hex.EncodeToString(h.Sum(nil))
}

// appendPCM appends 24000 Hz mono signed 16-bit little-endian PCM as the two
// identical channels of the existing stereo WAV. Every input sample is one
// output frame, so timestamps follow the actual decoded sample count.
func (w *wavWriter) appendPCM(ctx context.Context, pcm []byte) error {
	if len(pcm) == 0 || len(pcm)%2 != 0 {
		return errors.New("音频格式无效：PCM 数据不完整")
	}
	if w.sampleRate != 0 && w.sampleRate != offlineSampleRate {
		return fmt.Errorf("音频格式不一致：采样率 %d 与 %d", offlineSampleRate, w.sampleRate)
	}
	frames := int64(len(pcm) / 2)
	if frames > (int64(math.MaxUint32)-wavHeaderBytes-w.dataBytes)/wavBlockAlign {
		return errors.New("朗读音频过长，无法写入 WAV")
	}
	beforeRate, beforeBytes, beforeFrames := w.sampleRate, w.dataBytes, w.frames
	rollback := func() {
		w.sampleRate, w.dataBytes, w.frames = beforeRate, beforeBytes, beforeFrames
		offset := int64(wavHeaderBytes) + beforeBytes
		_ = w.file.Truncate(offset)
		_, _ = w.file.Seek(offset, io.SeekStart)
	}
	if w.sampleRate == 0 {
		w.sampleRate = offlineSampleRate
	}
	const samplesPerChunk = 8192
	stereo := make([]byte, samplesPerChunk*4)
	for start := 0; start < len(pcm); start += samplesPerChunk * 2 {
		if err := ctx.Err(); err != nil {
			rollback()
			return err
		}
		end := min(start+samplesPerChunk*2, len(pcm))
		count := (end - start) / 2
		for i := 0; i < count; i++ {
			sample := pcm[start+2*i : start+2*i+2]
			out := stereo[4*i : 4*i+4]
			out[0], out[1], out[2], out[3] = sample[0], sample[1], sample[0], sample[1]
		}
		if _, err := w.file.Write(stereo[:4*count]); err != nil {
			rollback()
			return err
		}
		w.dataBytes += int64(4 * count)
	}
	w.frames += frames
	return nil
}
