package kokoro

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"
)

// TestSynthesizeLive is an opt-in smoke test for the official sherpa-onnx
// Kokoro model. Set EARLOOP_KOKORO_LIB to the c-api library and
// EARLOOP_KOKORO_MODEL to model.onnx; optional EARLOOP_KOKORO_SID chooses one
// speaker ID, otherwise the four known voices are checked.
func TestSynthesizeLive(t *testing.T) {
	libraryPath := os.Getenv("EARLOOP_KOKORO_LIB")
	modelPath := os.Getenv("EARLOOP_KOKORO_MODEL")
	if libraryPath == "" || modelPath == "" {
		t.Skip("set EARLOOP_KOKORO_LIB and EARLOOP_KOKORO_MODEL to run the live Kokoro test")
	}
	sids := []struct {
		name string
		sid  int
	}{
		{"Heart", SIDHeart},
		{"Michael", SIDMichael},
		{"Emma", SIDEmma},
		{"George", SIDGeorge},
	}
	if raw := os.Getenv("EARLOOP_KOKORO_SID"); raw != "" {
		sid, err := strconv.Atoi(raw)
		if err != nil {
			t.Fatalf("EARLOOP_KOKORO_SID: %v", err)
		}
		sids = []struct {
			name string
			sid  int
		}{{"custom", sid}}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	for _, voice := range sids {
		eng, err := NewForSpeaker(libraryPath, modelPath, voice.sid)
		if err != nil {
			t.Fatalf("NewForSpeaker %s (%d): %v", voice.name, voice.sid, err)
		}
		pcm, err := eng.Synthesize(ctx, "Hello from Earloop.", voice.sid)
		if err != nil {
			eng.Close()
			t.Fatalf("Synthesize %s (%d): %v", voice.name, voice.sid, err)
		}
		if len(pcm) < sampleRate/10 {
			eng.Close()
			t.Fatalf("Synthesize %s returned only %d samples", voice.name, len(pcm))
		}
		nonSilent := false
		for _, sample := range pcm {
			if sample != 0 {
				nonSilent = true
				break
			}
		}
		if !nonSilent {
			eng.Close()
			t.Fatalf("Synthesize %s returned only silence", voice.name)
		}
		eng.Close()
		if _, err := eng.Synthesize(ctx, "after close", voice.sid); err == nil {
			t.Fatal("Synthesize accepted a closed engine")
		}
		eng.Close()
	}
	// A final create/synthesize/close pass checks that closing the previous
	// engines really released the native runtime.
	eng, err := New(libraryPath, modelPath)
	if err != nil {
		t.Fatalf("New after closing all voices: %v", err)
	}
	if pcm, err := eng.Synthesize(ctx, "Again.", SIDHeart); err != nil || len(pcm) == 0 {
		eng.Close()
		t.Fatalf("Synthesize after recreating: %v", err)
	}
	eng.Close()
}
