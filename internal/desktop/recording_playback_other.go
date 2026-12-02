//go:build !windows

package desktop

import "os/exec"

func recordingPlaybackCommand(path string) *exec.Cmd {
	return exec.Command("afplay", path)
}

const microphoneSettingsURL = "x-apple.systempreferences:com.apple.preference.security?Privacy_Microphone"
const microphoneSettingsName = "隐私与安全性 → 麦克风"
const soundInputURL = "x-apple.systempreferences:com.apple.Sound-Settings.extension?input"
