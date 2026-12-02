package desktop

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winmm             = windows.NewLazySystemDLL("winmm.dll")
	waveInDevices     = winmm.NewProc("waveInGetNumDevs")
	mciSendString     = winmm.NewProc("mciSendStringW")
	mciGetErrorString = winmm.NewProc("mciGetErrorStringW")
	mciRecordingID    atomic.Uint64
)

const windowsPCMFormat = "format tag pcm channels 1 samplespersec 16000 bitspersample 16 alignment 2 bytespersec 32000"

type windowsRecorder struct {
	finish chan bool // save on Stop, discard on Abort
	done   chan struct{}
	once   sync.Once
	err    error // published by closing done
}

func startRecording(ctx context.Context, path string) (recorder, error) {
	r := &windowsRecorder{finish: make(chan bool, 1), done: make(chan struct{})}
	started := make(chan error, 1)
	go r.record(ctx, path, started)
	if err := <-started; err != nil {
		<-r.done
		return nil, err
	}
	return r, nil
}

func (r *windowsRecorder) record(ctx context.Context, path string, started chan<- error) {
	// Keep all commands for the device on its owning Windows thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(r.done)
	if err := ctx.Err(); err != nil {
		started <- err
		return
	}
	count, _, _ := waveInDevices.Call()
	if count == 0 {
		started <- errNoMicrophone
		return
	}
	alias := fmt.Sprintf("earloopRecording%d", mciRecordingID.Add(1))
	if err := mciCommand("open new type waveaudio alias " + alias + " wait"); err != nil {
		started <- fmt.Errorf("%v：%w", err, errMicrophone)
		return
	}
	defer func() {
		if err := mciCommand("close " + alias + " wait"); r.err == nil {
			r.err = err
		}
	}()
	if err := mciCommand("set " + alias + " " + windowsPCMFormat + " wait"); err != nil {
		started <- fmt.Errorf("%v：%w", err, errMicrophone)
		return
	}
	if err := ctx.Err(); err != nil {
		started <- err
		return
	}
	if err := mciCommand("record " + alias); err != nil {
		started <- fmt.Errorf("%v：%w", err, errMicrophone)
		return
	}
	started <- nil
	if save := <-r.finish; save {
		if err := mciCommand("stop " + alias + " wait"); err != nil {
			r.err = fmt.Errorf("%v：%w", err, errMicrophone)
			return
		}
		// The shared flow reserves the name with an empty temporary file.
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			r.err = err
			return
		}
		if r.err = mciCommand("save " + alias + " \"" + path + "\" wait"); r.err == nil {
			r.err = checkRecording(path)
		}
	}
}

func (r *windowsRecorder) failure() error {
	select {
	case <-r.done:
		return r.err
	default:
		return nil
	}
}

func (r *windowsRecorder) Stop() error {
	r.once.Do(func() { r.finish <- true })
	<-r.done
	return r.err
}

func (r *windowsRecorder) Abort() {
	r.once.Do(func() { r.finish <- false })
}

func mciCommand(command string) error {
	arg, err := windows.UTF16PtrFromString(command)
	if err != nil {
		return err
	}
	code, _, _ := mciSendString.Call(uintptr(unsafe.Pointer(arg)), 0, 0, 0)
	if code == 0 {
		return nil
	}
	var message [256]uint16
	mciGetErrorString.Call(code, uintptr(unsafe.Pointer(&message[0])), uintptr(len(message)))
	return fmt.Errorf("Windows 音频错误 %d：%s", code, windows.UTF16ToString(message[:]))
}
