package desktop

import (
	"context"
	"fmt"
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo/plugins/permissionflow"
)

// The first three fields of AudioObjectPropertyAddress in CoreAudio.
type audioPropertyAddress struct {
	selector, scope, element uint32
}

var audioPropertyData = sync.OnceValues(func() (func(uint32, *audioPropertyAddress, uint32, uintptr, *uint32, *uint32) int32, error) {
	handle, err := purego.Dlopen("/System/Library/Frameworks/CoreAudio.framework/CoreAudio", purego.RTLD_LAZY)
	if err != nil {
		return nil, err
	}
	var get func(uint32, *audioPropertyAddress, uint32, uintptr, *uint32, *uint32) int32
	purego.RegisterLibFunc(&get, handle, "AudioObjectGetPropertyData")
	return get, nil
})

func defaultMicrophone() error {
	get, err := audioPropertyData()
	if err != nil {
		return err
	}
	const systemAudioObject = 1
	property := audioPropertyAddress{selector: 0x64496e20, scope: 0x676c6f62} // 'dIn ', 'glob'
	var device uint32
	size := uint32(4)
	if status := get(systemAudioObject, &property, 0, 0, &size, &device); status != 0 {
		return fmt.Errorf("Core Audio 无法读取默认输入设备（%d）：%w", status, errMicrophone)
	}
	if device == 0 {
		return errNoMicrophone
	}
	return nil
}

var loadAVFoundation = sync.OnceValues(func() (uintptr, error) {
	return purego.Dlopen("/System/Library/Frameworks/AVFoundation.framework/AVFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
})

type macRecorder struct {
	object objc.ID
	path   string
}

func startRecording(ctx context.Context, path string) (recorder, error) {
	if err := defaultMicrophone(); err != nil {
		return nil, err
	}
	status, err := permissionflow.Request(ctx, permissionflow.Microphone)
	if err != nil {
		return nil, fmt.Errorf("无法请求麦克风权限：%w", err)
	}
	if status != permissionflow.Granted {
		return nil, errMicrophoneDenied
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return openMacRecorder(path)
}

func openMacRecorder(path string) (recorder, error) {
	if _, err := loadAVFoundation(); err != nil {
		return nil, err
	}
	pop := recordingPool()
	defer pop()
	sel := objc.RegisterName
	alloc, release := sel("alloc"), sel("release")
	const pcmInt16 = 3 // AVAudioPCMFormatInt16
	format := objc.ID(objc.GetClass("AVAudioFormat")).Send(alloc).Send(sel("initWithCommonFormat:sampleRate:channels:interleaved:"), uintptr(pcmInt16), float64(16000), uint32(1), true)
	if format == 0 {
		return nil, fmt.Errorf("无法创建跟读录音格式")
	}
	defer format.Send(release)
	pathBytes := append([]byte(path), 0)
	name := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), &pathBytes[0])
	url := objc.ID(objc.GetClass("NSURL")).Send(sel("fileURLWithPath:"), name)
	var nativeError objc.ID
	object := objc.ID(objc.GetClass("AVAudioRecorder")).Send(alloc).Send(sel("initWithURL:format:error:"), url, format, &nativeError)
	if object == 0 {
		return nil, fmt.Errorf("无法初始化系统录音（错误码 %d）：%w", objc.Send[int](nativeError, sel("code")), errMicrophone)
	}
	if !objc.Send[bool](object, sel("record")) {
		object.Send(release)
		return nil, fmt.Errorf("系统无法启动录音：%w", errMicrophone)
	}
	return &macRecorder{object: object, path: path}, nil
}

// Objective-C autorelease pools must begin and end on the same OS thread.
func recordingPool() func() {
	runtime.LockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	return func() {
		pool.Send(objc.RegisterName("drain"))
		runtime.UnlockOSThread()
	}
}

func (r *macRecorder) failure() error {
	pop := recordingPool()
	defer pop()
	if objc.Send[bool](r.object, objc.RegisterName("isRecording")) {
		return nil
	}
	if err := defaultMicrophone(); err != nil {
		return err
	}
	return fmt.Errorf("系统录音已中断：%w", errMicrophone)
}

func (r *macRecorder) Stop() error {
	r.Abort()
	return checkRecording(r.path)
}

func (r *macRecorder) Abort() {
	pop := recordingPool()
	defer pop()
	r.object.Send(objc.RegisterName("stop"))
	r.object.Send(objc.RegisterName("release"))
	r.object = 0
}
