package desktop

import (
	"context"
	"os/exec"

	"earloop/internal/subprocess"
)

func recordingPlaybackCommand(path string) *exec.Cmd {
	const script = `
$ErrorActionPreference = 'Stop'
$player = New-Object System.Media.SoundPlayer
try {
    $player.SoundLocation = $env:EARLOOP_RECORDING_PATH
    $player.PlaySync()
} finally {
    $player.Dispose()
}
`
	cmd := subprocess.CommandContext(context.Background(), "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(cmd.Environ(), "EARLOOP_RECORDING_PATH="+path)
	return cmd
}

const microphoneSettingsURL = "ms-settings:privacy-microphone"
const microphoneSettingsName = "隐私和安全性 → 麦克风"
const soundInputURL = "ms-settings:sound"
