package desktop

import (
	"errors"
	"fmt"
	"os"
)

type recorder interface {
	failure() error
	Stop() error
	Abort()
}

var (
	errMicrophone       = errors.New("请检查麦克风")
	errNoMicrophone     = fmt.Errorf("没有可用的麦克风输入：%w", errMicrophone)
	errMicrophoneDenied = fmt.Errorf("macOS 未允许使用麦克风：%w", errMicrophone)
)

// A 16-bit mono WAV at 16 kHz needs 3200 bytes for 100 ms of sound.
const minRecordingBytes = 44 + 3200

func checkRecording(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("无法读取录音：%w", err)
	}
	if info.Size() < minRecordingBytes {
		return fmt.Errorf("没有录到声音，%w", errMicrophone)
	}
	return nil
}
