// Package kokoro synthesizes speech with the official sherpa-onnx Kokoro
// multi-language model through its shared C API. The library and model are
// loaded at runtime and all generation goes through one serialized engine.
package kokoro

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"
)

const (
	sampleRate = 24000
	sidMax     = int(^uint32(0) >> 1)
)

// Speaker IDs in kokoro-multi-lang-v1_0.
const (
	SIDHeart   = 3  // af_heart
	SIDMichael = 16 // am_michael
	SIDEmma    = 21 // bf_emma
	SIDGeorge  = 26 // bm_george
)

// The following layouts mirror sherpa-onnx v1.13.8 c-api.h exactly.
// C strings are passed as *byte pointing to null-terminated Go memory that is
// kept alive for the duration of the create call.
type offlineTtsVitsModelConfig struct {
	Model       *byte
	Lexicon     *byte
	Tokens      *byte
	DataDir     *byte
	NoiseScale  float32
	NoiseScaleW float32
	LengthScale float32
	DictDir     *byte
}

type offlineTtsMatchaModelConfig struct {
	AcousticModel *byte
	Vocoder       *byte
	Lexicon       *byte
	Tokens        *byte
	DataDir       *byte
	NoiseScale    float32
	LengthScale   float32
	DictDir       *byte
}

type offlineTtsKokoroModelConfig struct {
	Model       *byte
	Voices      *byte
	Tokens      *byte
	DataDir     *byte
	LengthScale float32
	DictDir     *byte
	Lexicon     *byte
	Lang        *byte
}

type offlineTtsKittenModelConfig struct {
	Model       *byte
	Voices      *byte
	Tokens      *byte
	DataDir     *byte
	LengthScale float32
}

type offlineTtsZipvoiceModelConfig struct {
	Tokens        *byte
	Encoder       *byte
	Decoder       *byte
	Vocoder       *byte
	DataDir       *byte
	Lexicon       *byte
	FeatScale     float32
	TShift        float32
	TargetRMS     float32
	GuidanceScale float32
}

type offlineTtsPocketModelConfig struct {
	LmFlow                      *byte
	LmMain                      *byte
	Encoder                     *byte
	Decoder                     *byte
	TextConditioner             *byte
	VocabJSON                   *byte
	TokenScoresJSON             *byte
	VoiceEmbeddingCacheCapacity int32
}

type offlineTtsSupertonicModelConfig struct {
	DurationPredictor *byte
	TextEncoder       *byte
	VectorEstimator   *byte
	Vocoder           *byte
	TtsJSON           *byte
	UnicodeIndexer    *byte
	VoiceStyle        *byte
}

type offlineTtsModelConfig struct {
	Vits       offlineTtsVitsModelConfig
	NumThreads int32
	Debug      int32
	Provider   *byte
	Matcha     offlineTtsMatchaModelConfig
	Kokoro     offlineTtsKokoroModelConfig
	Kitten     offlineTtsKittenModelConfig
	Zipvoice   offlineTtsZipvoiceModelConfig
	Pocket     offlineTtsPocketModelConfig
	Supertonic offlineTtsSupertonicModelConfig
}

type offlineTtsConfig struct {
	Model           offlineTtsModelConfig
	RuleFsts        *byte
	MaxNumSentences int32
	RuleFars        *byte
	SilenceScale    float32
}

type generationConfig struct {
	SilenceScale        float32
	Speed               float32
	SID                 int32
	ReferenceAudio      *float32
	ReferenceAudioLen   int32
	ReferenceSampleRate int32
	ReferenceText       *byte
	NumSteps            int32
	Extra               *byte
}

type generatedAudio struct {
	Samples    *float32
	N          int32
	SampleRate int32
}

type api struct {
	create           func(*offlineTtsConfig) uintptr
	destroy          func(uintptr)
	sampleRate       func(uintptr) int32
	numSpeakers      func(uintptr) int32
	generateWithCfg  func(uintptr, string, *generationConfig, uintptr, uintptr) *generatedAudio
	destroyGenerated func(*generatedAudio)
}

// Engine owns one loaded sherpa-onnx TTS engine. Calls are serialized; Close
// may be called more than once.
type Engine struct {
	mu          sync.Mutex
	lib         *library
	api         api
	tts         uintptr
	sampleRate  int32
	numSpeakers int32
	closed      bool
}

// New loads the sherpa-onnx C API library and creates a Kokoro engine for the
// model at modelPath with the American English lexicon. NewForSpeaker chooses
// the lexicon for a known speaker. libraryPath is the full path to the shared
// library; other required files (voices.bin, tokens.txt, espeak-ng-data, and
// the English/Chinese lexicons) are expected beside model.onnx.
func New(libraryPath, modelPath string) (*Engine, error) {
	return newEngine(libraryPath, modelPath, lexiconFileForSpeaker(SIDHeart))
}

// NewForSpeaker creates an engine using the English lexicon matching sid:
// Emma (21) and George (26) use the British lexicon; other voices use the
// American one. The Chinese lexicon is always included.
func NewForSpeaker(libraryPath, modelPath string, sid int) (*Engine, error) {
	if sid < 0 || sid > sidMax {
		return nil, fmt.Errorf("语音 ID 无效：%d", sid)
	}
	engine, err := newEngine(libraryPath, modelPath, lexiconFileForSpeaker(sid))
	if err != nil {
		return nil, err
	}
	if engine.numSpeakers > 0 {
		if int32(sid) >= engine.numSpeakers {
			engine.Close()
			return nil, fmt.Errorf("语音 ID 超出范围：%d（共 %d 个）", sid, engine.numSpeakers)
		}
	} else if sid != 0 {
		engine.Close()
		return nil, fmt.Errorf("当前模型仅支持语音 ID 0：%d", sid)
	}
	return engine, nil
}

func lexiconFileForSpeaker(sid int) string {
	switch sid {
	case SIDEmma, SIDGeorge:
		return "lexicon-gb-en.txt"
	default:
		return "lexicon-us-en.txt"
	}
}

func newEngine(libraryPath, modelPath, lexiconEnglish string) (*Engine, error) {
	if strings.TrimSpace(libraryPath) == "" || strings.TrimSpace(modelPath) == "" {
		return nil, errors.New("Kokoro 库或模型路径为空")
	}
	var err error
	if libraryPath, err = filepath.Abs(libraryPath); err != nil {
		return nil, fmt.Errorf("Kokoro 库路径无效：%w", err)
	}
	if modelPath, err = filepath.Abs(modelPath); err != nil {
		return nil, fmt.Errorf("Kokoro 模型路径无效：%w", err)
	}
	dir := filepath.Dir(modelPath)
	voices := filepath.Join(dir, "voices.bin")
	tokens := filepath.Join(dir, "tokens.txt")
	dataDir := filepath.Join(dir, "espeak-ng-data")
	lexiconEn := filepath.Join(dir, lexiconEnglish)
	lexiconZh := filepath.Join(dir, "lexicon-zh.txt")
	for _, required := range []string{modelPath, voices, tokens, dataDir, lexiconEn, lexiconZh} {
		if _, err := os.Stat(required); err != nil {
			return nil, fmt.Errorf("缺少 Kokoro 资源 %s：%w", required, err)
		}
	}
	lib, err := openLibrary(libraryPath)
	if err != nil {
		return nil, fmt.Errorf("加载 Kokoro 库失败：%w", err)
	}
	fail := func(err error) (*Engine, error) {
		_ = lib.close()
		return nil, err
	}
	var funcs api
	bindings := []struct {
		name string
		ptr  any
	}{
		{"SherpaOnnxCreateOfflineTts", &funcs.create},
		{"SherpaOnnxDestroyOfflineTts", &funcs.destroy},
		{"SherpaOnnxOfflineTtsSampleRate", &funcs.sampleRate},
		{"SherpaOnnxOfflineTtsNumSpeakers", &funcs.numSpeakers},
		{"SherpaOnnxOfflineTtsGenerateWithConfig", &funcs.generateWithCfg},
		{"SherpaOnnxDestroyOfflineTtsGeneratedAudio", &funcs.destroyGenerated},
	}
	for _, binding := range bindings {
		sym, err := lib.symbol(binding.name)
		if err != nil {
			return fail(fmt.Errorf("查找 Kokoro 符号 %s 失败：%w", binding.name, err))
		}
		if err := registerFunc(binding.ptr, sym); err != nil {
			return fail(fmt.Errorf("绑定 Kokoro 符号 %s 失败：%w", binding.name, err))
		}
	}

	var keep [][]byte
	cfg := offlineTtsConfig{
		MaxNumSentences: 1,
		SilenceScale:    0.2,
	}
	cfg.Model.NumThreads = 2
	cfg.Model.Provider = cString("cpu", &keep)
	cfg.Model.Kokoro = offlineTtsKokoroModelConfig{
		Model:       cString(modelPath, &keep),
		Voices:      cString(voices, &keep),
		Tokens:      cString(tokens, &keep),
		DataDir:     cString(dataDir, &keep),
		LengthScale: 1,
		Lexicon:     cString(lexiconEn+","+lexiconZh, &keep),
	}
	tts := funcs.create(&cfg)
	runtime.KeepAlive(keep)
	if tts == 0 {
		return fail(errors.New("初始化 Kokoro 引擎失败"))
	}
	rate := funcs.sampleRate(tts)
	if rate != sampleRate {
		funcs.destroy(tts)
		return fail(fmt.Errorf("Kokoro 输出采样率为 %d，期望 %d", rate, sampleRate))
	}
	return &Engine{
		lib:         lib,
		api:         funcs,
		tts:         tts,
		sampleRate:  rate,
		numSpeakers: funcs.numSpeakers(tts),
	}, nil
}

func cString(s string, keep *[][]byte) *byte {
	if s == "" {
		return nil
	}
	b := make([]byte, len(s)+1)
	copy(b, s)
	*keep = append(*keep, b)
	return &b[0]
}

// Close releases the native engine and the loaded library. It waits for any
// synthesis already in progress and is safe to call repeatedly.
func (e *Engine) Close() {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	e.closed = true
	if e.tts != 0 {
		e.api.destroy(e.tts)
		e.tts = 0
	}
	if e.lib != nil {
		_ = e.lib.close()
		e.lib = nil
	}
}

// Synthesize returns mono 24 kHz int16 PCM. The engine serializes calls; the
// context is checked before and after native generation.
func (e *Engine) Synthesize(ctx context.Context, text string, sid int) ([]int16, error) {
	if e == nil {
		return nil, errors.New("Kokoro 引擎未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("没有可合成的文字")
	}
	if strings.IndexByte(text, 0) >= 0 {
		return nil, errors.New("合成文字包含非法字符")
	}
	if sid < 0 || sid > sidMax {
		return nil, fmt.Errorf("语音 ID 无效：%d", sid)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || e.tts == 0 {
		return nil, errors.New("Kokoro 引擎已关闭")
	}
	if e.numSpeakers > 0 {
		if int32(sid) >= e.numSpeakers {
			return nil, fmt.Errorf("语音 ID 超出范围：%d（共 %d 个）", sid, e.numSpeakers)
		}
	} else if sid != 0 {
		return nil, fmt.Errorf("当前模型仅支持语音 ID 0：%d", sid)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	gen := generationConfig{
		SilenceScale: 0.2,
		Speed:        1,
		SID:          int32(sid),
	}
	audioPtr := e.api.generateWithCfg(e.tts, text, &gen, 0, 0)
	runtime.KeepAlive(&gen)
	if audioPtr == nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("语音合成失败")
	}
	audio := *audioPtr
	defer e.api.destroyGenerated(audioPtr)
	if audio.N <= 0 || audio.Samples == nil {
		return nil, errors.New("语音合成没有返回音频")
	}
	if audio.SampleRate != sampleRate {
		return nil, fmt.Errorf("语音合成采样率为 %d，期望 %d", audio.SampleRate, sampleRate)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	floats := unsafe.Slice(audio.Samples, int(audio.N))
	pcm := make([]int16, len(floats))
	for i, sample := range floats {
		pcm[i] = pcm16(sample)
	}
	return pcm, nil
}

func pcm16(sample float32) int16 {
	f := float64(sample)
	if math.IsNaN(f) {
		return 0
	}
	if f > 1 {
		f = 1
	} else if f < -1 {
		f = -1
	}
	return int16(math.Round(f * 32767))
}
