package desktop

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestMain keeps the suite silent: typing in a test must not play the
// recorded key presses through the speakers. Tests that check the sound
// replace playKeySound themselves. It also keeps a test from clearing the
// machine's real permission grants: tests that check the reset replace
// resetBrowserAccess themselves.
//
// WhisperX discovery and its model cache use isolated directories so tests
// behave the same on a developer machine that has WhisperX.
func TestMain(m *testing.M) {
	playKeySound = func(string, bool) {}
	resetBrowserAccess = func(context.Context, string) error { return nil }
	isolated, err := os.MkdirTemp("", "earloop-test-runtime-")
	if err != nil {
		panic(err)
	}
	_ = os.Unsetenv("EARLOOP_WHISPERX_PYTHON")
	_ = os.Setenv("UV_TOOL_DIR", filepath.Join(isolated, "tools"))
	_ = os.Setenv("HF_HOME", filepath.Join(isolated, "hf"))
	code := m.Run()
	_ = os.RemoveAll(isolated)
	os.Exit(code)
}
