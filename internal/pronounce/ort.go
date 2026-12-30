package pronounce

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"
)

const (
	ortAPIVersion     = 17
	ortLogError       = 3
	ortTensorFloat32  = 1
	ortArenaAllocator = 1
	ortMemTypeDefault = 0
)

// Exact function-pointer indices in struct OrtApi (onnxruntime_c_api.h v1.17+).
const (
	idxGetErrorMessage                = 2
	idxCreateEnv                      = 3
	idxCreateSession                  = 7
	idxRun                            = 9
	idxCreateSessionOptions           = 10
	idxSetIntraOpNumThreads           = 24
	idxSessionGetInputName            = 36
	idxSessionGetOutputName           = 37
	idxCreateTensorWithDataAsOrtValue = 49
	idxGetTensorMutableData           = 51
	idxGetDimensionsCount             = 61
	idxGetDimensions                  = 62
	idxGetTensorTypeAndShape          = 65
	idxCreateCpuMemoryInfo            = 69
	idxAllocatorFree                  = 76
	idxGetAllocatorWithDefaultOptions = 78
	idxReleaseEnv                     = 92
	idxReleaseStatus                  = 93
	idxReleaseMemoryInfo              = 94
	idxReleaseSession                 = 95
	idxReleaseValue                   = 96
	idxReleaseTensorTypeAndShapeInfo  = 99
	idxReleaseSessionOptions          = 100
)

// ORTLibraryPath locates onnxruntime beside a sherpa-onnx C API library path.
func ORTLibraryPath(sherpaLibraryPath string) (string, bool) {
	if sherpaLibraryPath == "" {
		return "", false
	}
	dir := filepath.Dir(sherpaLibraryPath)
	name := "libonnxruntime.dylib"
	if runtime.GOOS == "windows" {
		name = "onnxruntime.dll"
	}
	p := filepath.Join(dir, name)
	if info, err := os.Stat(p); err == nil && !info.IsDir() {
		return p, true
	}
	return "", false
}

// Engine holds a loaded ONNX Runtime session for en_w2v2_fc_10ms and serialises
// inference calls across goroutines.
type Engine struct {
	mu         sync.Mutex
	lib        *ortLib
	api        *[128]uintptr
	env        uintptr
	opts       uintptr
	session    uintptr
	memInfo    uintptr
	inputName  []byte
	outputName []byte
	closed     bool
}

// NewEngine loads onnxruntime from ortPath and opens the phoneme ONNX model at
// modelPath.
func NewEngine(ortPath, modelPath string) (*Engine, error) {
	if ortPath == "" || modelPath == "" {
		return nil, errors.New("缺少 ONNX Runtime 或音素模型路径")
	}
	if _, err := os.Stat(modelPath); err != nil {
		return nil, err
	}
	lib, err := openORTLibrary(ortPath)
	if err != nil {
		return nil, fmt.Errorf("无法加载 ONNX Runtime：%w", err)
	}
	getBaseSym, err := lib.symbol("OrtGetApiBase")
	if err != nil {
		_ = lib.close()
		return nil, err
	}
	basePtr := callFn(getBaseSym)
	if basePtr == 0 {
		_ = lib.close()
		return nil, errors.New("OrtGetApiBase 返回空指针")
	}
	base := (*[2]uintptr)(cPtr(basePtr))
	apiPtr := callFn(base[0], ortAPIVersion)
	if apiPtr == 0 {
		_ = lib.close()
		return nil, fmt.Errorf("ONNX Runtime 不支持 API 版本 %d", ortAPIVersion)
	}
	e := &Engine{
		lib: lib,
		api: (*[128]uintptr)(cPtr(apiPtr)),
	}
	cleanup := true
	defer func() {
		if cleanup {
			e.Close()
		}
	}()

	logID := append([]byte("earloop-pronounce"), 0)
	if err := e.check(callFn(e.api[idxCreateEnv], ortLogError, uintptr(unsafe.Pointer(&logID[0])), uintptr(unsafe.Pointer(&e.env)))); err != nil {
		return nil, err
	}
	runtime.KeepAlive(logID)

	if err := e.check(callFn(e.api[idxCreateSessionOptions], uintptr(unsafe.Pointer(&e.opts)))); err != nil {
		return nil, err
	}
	threads := min(max(runtime.NumCPU()/2, 1), 4)
	if err := e.check(callFn(e.api[idxSetIntraOpNumThreads], e.opts, uintptr(threads))); err != nil {
		return nil, err
	}

	pathPtr, keepPath, err := modelPathArg(modelPath)
	if err != nil {
		return nil, err
	}
	if err := e.check(callFn(e.api[idxCreateSession], e.env, pathPtr, e.opts, uintptr(unsafe.Pointer(&e.session)))); err != nil {
		return nil, err
	}
	runtime.KeepAlive(keepPath)

	if err := e.check(callFn(e.api[idxCreateCpuMemoryInfo], ortArenaAllocator, ortMemTypeDefault, uintptr(unsafe.Pointer(&e.memInfo)))); err != nil {
		return nil, err
	}

	var allocator uintptr
	if err := e.check(callFn(e.api[idxGetAllocatorWithDefaultOptions], uintptr(unsafe.Pointer(&allocator)))); err != nil {
		return nil, err
	}
	inName, err := e.sessionIOName(idxSessionGetInputName, allocator)
	if err != nil {
		inName = "input_values"
	}
	outName, err := e.sessionIOName(idxSessionGetOutputName, allocator)
	if err != nil {
		outName = "logits"
	}
	e.inputName = append([]byte(inName), 0)
	e.outputName = append([]byte(outName), 0)

	cleanup = false
	return e, nil
}

func (e *Engine) sessionIOName(fnIdx int, allocator uintptr) (string, error) {
	var raw uintptr
	if err := e.check(callFn(e.api[fnIdx], e.session, 0, allocator, uintptr(unsafe.Pointer(&raw)))); err != nil {
		return "", err
	}
	if raw == 0 {
		return "", errors.New("空的张量名")
	}
	defer callFn(e.api[idxAllocatorFree], allocator, raw)
	return goString(raw), nil
}

// ScoreWAV scores a WAV recording against the target English sentence.
func (e *Engine) ScoreWAV(ctx context.Context, wavPath, text string) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	samples, err := ReadWAV16k(wavPath)
	if err != nil {
		return Result{}, err
	}
	if len(samples) < 800 { // < 50 ms
		return Result{}, errors.New("录音过短")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	logits, frames, vocab, err := e.infer(NormalizeWaveform(samples))
	if err != nil {
		return Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	return AlignAndScore(logits, frames, vocab, text)
}

func (e *Engine) infer(waveform []float32) ([]float32, int, int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed || e.session == 0 {
		return nil, 0, 0, errors.New("音素评分引擎已关闭")
	}
	if len(waveform) == 0 {
		return nil, 0, 0, errors.New("音频为空")
	}

	shape := [2]int64{1, int64(len(waveform))}
	var inputTensor uintptr
	status := callFn(
		e.api[idxCreateTensorWithDataAsOrtValue],
		e.memInfo,
		uintptr(unsafe.Pointer(&waveform[0])),
		uintptr(len(waveform)*4),
		uintptr(unsafe.Pointer(&shape[0])),
		uintptr(len(shape)),
		ortTensorFloat32,
		uintptr(unsafe.Pointer(&inputTensor)),
	)
	if err := e.check(status); err != nil {
		return nil, 0, 0, err
	}
	defer callFn(e.api[idxReleaseValue], inputTensor)

	inNames := [1]uintptr{uintptr(unsafe.Pointer(&e.inputName[0]))}
	outNames := [1]uintptr{uintptr(unsafe.Pointer(&e.outputName[0]))}
	inputs := [1]uintptr{inputTensor}
	var outputs [1]uintptr

	status = callFn(
		e.api[idxRun],
		e.session,
		0,
		uintptr(unsafe.Pointer(&inNames[0])),
		uintptr(unsafe.Pointer(&inputs[0])),
		1,
		uintptr(unsafe.Pointer(&outNames[0])),
		1,
		uintptr(unsafe.Pointer(&outputs[0])),
	)
	runtime.KeepAlive(waveform)
	runtime.KeepAlive(shape)
	runtime.KeepAlive(inNames)
	runtime.KeepAlive(outNames)
	runtime.KeepAlive(inputs)
	if err := e.check(status); err != nil {
		return nil, 0, 0, err
	}
	outVal := outputs[0]
	if outVal == 0 {
		return nil, 0, 0, errors.New("ONNX Runtime 未返回输出张量")
	}
	defer callFn(e.api[idxReleaseValue], outVal)

	var shapeInfo uintptr
	if err := e.check(callFn(e.api[idxGetTensorTypeAndShape], outVal, uintptr(unsafe.Pointer(&shapeInfo)))); err != nil {
		return nil, 0, 0, err
	}
	defer callFn(e.api[idxReleaseTensorTypeAndShapeInfo], shapeInfo)

	var dimCount uintptr
	if err := e.check(callFn(e.api[idxGetDimensionsCount], shapeInfo, uintptr(unsafe.Pointer(&dimCount)))); err != nil {
		return nil, 0, 0, err
	}
	if dimCount < 2 || dimCount > 4 {
		return nil, 0, 0, fmt.Errorf("音素输出维度异常：%d", dimCount)
	}
	dims := make([]int64, dimCount)
	if err := e.check(callFn(e.api[idxGetDimensions], shapeInfo, uintptr(unsafe.Pointer(&dims[0])), dimCount)); err != nil {
		return nil, 0, 0, err
	}
	var frames, vocab int
	if len(dims) == 3 {
		frames, vocab = int(dims[1]), int(dims[2])
	} else {
		frames, vocab = int(dims[0]), int(dims[1])
	}
	total := frames * vocab
	if frames <= 0 || vocab <= 0 {
		return nil, 0, 0, fmt.Errorf("音素输出形状异常：%v", dims)
	}

	var dataPtr uintptr
	if err := e.check(callFn(e.api[idxGetTensorMutableData], outVal, uintptr(unsafe.Pointer(&dataPtr)))); err != nil {
		return nil, 0, 0, err
	}
	if dataPtr == 0 {
		return nil, 0, 0, errors.New("无法读取音素输出数据")
	}
	src := unsafe.Slice((*float32)(cPtr(dataPtr)), total)
	out := make([]float32, total)
	copy(out, src)
	return out, frames, vocab, nil
}

// Close releases the ONNX Runtime session and library resources.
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
	if e.api != nil {
		if e.memInfo != 0 {
			callFn(e.api[idxReleaseMemoryInfo], e.memInfo)
			e.memInfo = 0
		}
		if e.session != 0 {
			callFn(e.api[idxReleaseSession], e.session)
			e.session = 0
		}
		if e.opts != 0 {
			callFn(e.api[idxReleaseSessionOptions], e.opts)
			e.opts = 0
		}
		if e.env != 0 {
			callFn(e.api[idxReleaseEnv], e.env)
			e.env = 0
		}
	}
	if e.lib != nil {
		_ = e.lib.close()
		e.lib = nil
	}
}

func (e *Engine) check(status uintptr) error {
	if status == 0 {
		return nil
	}
	msgPtr := callFn(e.api[idxGetErrorMessage], status)
	msg := goString(msgPtr)
	callFn(e.api[idxReleaseStatus], status)
	if msg == "" {
		msg = "ONNX Runtime 执行失败"
	}
	return errors.New(msg)
}

// cPtr turns a C-heap pointer returned as uintptr from a shared library call
// into an unsafe.Pointer without triggering go vet's Go-heap pointer check.
func cPtr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func goString(p uintptr) string {
	if p == 0 {
		return ""
	}
	base := cPtr(p)
	var out []byte
	for i := uintptr(0); i < 4096; i++ {
		b := *(*byte)(unsafe.Add(base, i))
		if b == 0 {
			break
		}
		out = append(out, b)
	}
	return string(out)
}
