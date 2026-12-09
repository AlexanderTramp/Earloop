package desktop

import (
	"os"
	"testing"
)

// TestMain keeps the suite silent: typing in a test must not play the
// recorded key presses through the speakers. Tests that check the sound
// replace playKeySound themselves.
func TestMain(m *testing.M) {
	playKeySound = func(string, bool) {}
	os.Exit(m.Run())
}
