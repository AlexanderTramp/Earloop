package desktop

// The tests never open the sound device: every cue goes to a recorder, which
// tests read through cuesPlayed.
func init() { playResultSound = func(resultSound) {} }
