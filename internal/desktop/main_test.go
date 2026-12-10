package desktop

import (
	"context"
	"os"
	"testing"
)

// TestMain keeps the suite silent: typing in a test must not play the
// recorded key presses through the speakers. Tests that check the sound
// replace playKeySound themselves. It also keeps a test from clearing the
// machine's real permission grants: tests that check the reset replace
// resetBrowserAccess themselves.
func TestMain(m *testing.M) {
	playKeySound = func(string, bool) {}
	resetBrowserAccess = func(context.Context, string) error { return nil }
	os.Exit(m.Run())
}
