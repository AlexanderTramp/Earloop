package desktop

import (
	"context"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

func newSpeaker() func(context.Context, string) error {
	powershell, err := exec.LookPath("powershell.exe")
	if err != nil {
		return nil
	}
	const script = `
$ErrorActionPreference = 'Stop'
[Console]::InputEncoding = [System.Text.Encoding]::UTF8
Add-Type -AssemblyName System.Speech
$voice = New-Object System.Speech.Synthesis.SpeechSynthesizer
try {
    $english = $voice.GetInstalledVoices() | Where-Object { $_.Enabled -and $_.VoiceInfo.Culture.TwoLetterISOLanguageName -eq 'en' } | Select-Object -First 1
    if ($english) { $voice.SelectVoice($english.VoiceInfo.Name) }
    $voice.SetOutputToDefaultAudioDevice()
    $voice.Speak([Console]::In.ReadToEnd())
} finally {
    $voice.Dispose()
}
`
	return func(ctx context.Context, text string) error {
		cmd := exec.CommandContext(ctx, powershell, "-NoProfile", "-NonInteractive", "-Command", script)
		cmd.Stdin = strings.NewReader(text)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
		return cmd.Run()
	}
}
