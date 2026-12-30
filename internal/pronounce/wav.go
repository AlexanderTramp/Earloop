package pronounce

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
)

const targetSampleRate = 16000

// ReadWAV16k reads a PCM/IEEE-float WAV file and returns mono float32 samples
// resampled to 16 kHz in [-1, 1].
func ReadWAV16k(path string) ([]float32, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return DecodeWAV16k(data)
}

// DecodeWAV16k decodes WAV bytes into mono 16 kHz float32 samples in [-1, 1].
func DecodeWAV16k(data []byte) ([]float32, error) {
	if len(data) < 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, errors.New("不是有效的 WAV 音频")
	}
	var (
		audioFormat   uint16
		channels      uint16
		sampleRate    uint32
		bitsPerSample uint16
		fmtFound      bool
		pcmData       []byte
	)
	for off := 12; off+8 <= len(data); {
		chunkID := string(data[off : off+4])
		chunkSize := int(binary.LittleEndian.Uint32(data[off+4 : off+8]))
		bodyStart := off + 8
		bodyEnd := bodyStart + chunkSize
		if bodyEnd > len(data) {
			bodyEnd = len(data)
		}
		switch chunkID {
		case "fmt ":
			if bodyEnd-bodyStart < 16 {
				return nil, errors.New("WAV 格式头不完整")
			}
			audioFormat = binary.LittleEndian.Uint16(data[bodyStart : bodyStart+2])
			channels = binary.LittleEndian.Uint16(data[bodyStart+2 : bodyStart+4])
			sampleRate = binary.LittleEndian.Uint32(data[bodyStart+4 : bodyStart+8])
			bitsPerSample = binary.LittleEndian.Uint16(data[bodyStart+14 : bodyStart+16])
			fmtFound = true
		case "data":
			pcmData = data[bodyStart:bodyEnd]
		}
		next := bodyEnd
		if chunkSize%2 == 1 {
			next++
		}
		if next <= off {
			break
		}
		off = next
	}
	if !fmtFound || len(pcmData) == 0 || channels == 0 || sampleRate == 0 {
		return nil, errors.New("WAV 缺少音频数据")
	}
	bytesPerSample := int(bitsPerSample) / 8
	frameBytes := bytesPerSample * int(channels)
	if frameBytes <= 0 {
		return nil, fmt.Errorf("不支持的 WAV 位深：%d", bitsPerSample)
	}
	frames := len(pcmData) / frameBytes
	if frames == 0 {
		return nil, errors.New("WAV 音频为空")
	}
	mono := make([]float32, frames)
	for i := range frames {
		var sum float32
		base := i * frameBytes
		for ch := range int(channels) {
			pos := base + ch*bytesPerSample
			switch {
			case audioFormat == 1 && bitsPerSample == 16:
				v := int16(binary.LittleEndian.Uint16(pcmData[pos : pos+2]))
				sum += float32(v) / 32768
			case audioFormat == 1 && bitsPerSample == 32:
				v := int32(binary.LittleEndian.Uint32(pcmData[pos : pos+4]))
				sum += float32(v) / 2147483648
			case audioFormat == 3 && bitsPerSample == 32:
				sum += math.Float32frombits(binary.LittleEndian.Uint32(pcmData[pos : pos+4]))
			default:
				return nil, fmt.Errorf("不支持的 WAV 编码：format=%d bits=%d", audioFormat, bitsPerSample)
			}
		}
		mono[i] = sum / float32(channels)
	}
	if sampleRate == targetSampleRate {
		return mono, nil
	}
	return resampleLinear(mono, int(sampleRate), targetSampleRate), nil
}

func resampleLinear(in []float32, fromRate, toRate int) []float32 {
	if len(in) == 0 || fromRate <= 0 || toRate <= 0 || fromRate == toRate {
		return in
	}
	outLen := int(math.Round(float64(len(in)) * float64(toRate) / float64(fromRate)))
	if outLen <= 0 {
		return nil
	}
	out := make([]float32, outLen)
	ratio := float64(fromRate) / float64(toRate)
	for i := range outLen {
		src := float64(i) * ratio
		lo := int(src)
		if lo >= len(in)-1 {
			out[i] = in[len(in)-1]
			continue
		}
		frac := float32(src - float64(lo))
		out[i] = in[lo]*(1-frac) + in[lo+1]*frac
	}
	return out
}
