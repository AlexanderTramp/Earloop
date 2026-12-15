package speech

import (
	"context"
	"math"
	"os"
	"testing"
	"time"

	"earloop/internal/document"
)

// TestNarrateLiveEdge is an opt-in smoke test for the real Edge synthesis
// service. Set EARLOOP_LIVE_EDGE=1 to run it; it uses only synthetic sentences
// and a temporary directory.
func TestNarrateLiveEdge(t *testing.T) {
	if os.Getenv("EARLOOP_LIVE_EDGE") != "1" {
		t.Skip("set EARLOOP_LIVE_EDGE=1 to run the live Edge smoke test")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()

	d := document.Document{
		Title: "Live Edge smoke test",
		Sentences: []document.Sentence{
			{ID: "live-1", Text: "Hello, this is a short narration test."},
			{ID: "live-2", Text: "The audio should be complete and easy to decode."},
		},
	}
	dir := t.TempDir()
	ep, err := Narrate(ctx, dir, "live-edge-smoke", d, nil, nil)
	if err != nil {
		t.Fatalf("Narrate with the default Edge engine: %v", err)
	}
	if ep.ID != "live-edge-smoke" || ep.Source != narrationSource || len(ep.Segments) != 2 {
		t.Fatalf("episode = %+v", ep)
	}
	raw, err := os.ReadFile(ep.MediaPath)
	if err != nil {
		t.Fatal(err)
	}
	wav := parseWAV(t, raw)
	if wav.sampleRate <= 0 || wav.channels != 2 || wav.bits != 16 || len(wav.pcm) == 0 {
		t.Fatalf("decoded WAV format = %+v", wav)
	}
	if len(wav.pcm) != int(ep.Segments[len(ep.Segments)-1].End*float64(wav.sampleRate))*4 {
		t.Fatalf("WAV duration does not match the final segment end")
	}
	nonSilent := false
	for i := 0; i+1 < len(wav.pcm); i += 2 {
		if wav.pcm[i] != 0 || wav.pcm[i+1] != 0 {
			nonSilent = true
			break
		}
	}
	if !nonSilent {
		t.Fatal("synthesized WAV contains only silence")
	}
	for i, seg := range ep.Segments {
		want := d.Sentences[i]
		if seg.ID != want.ID || seg.Text != want.Text {
			t.Fatalf("segment %d = %+v, want ID %q text %q", i, seg, want.ID, want.Text)
		}
		if math.IsNaN(seg.Start) || math.IsNaN(seg.End) || seg.Start < 0 || seg.End <= seg.Start {
			t.Fatalf("segment %d has invalid timing: %+v", i, seg)
		}
		if i == 0 && seg.Start != 0 {
			t.Fatalf("first segment starts at %v, want 0", seg.Start)
		}
		if i > 0 && math.Abs(seg.Start-ep.Segments[i-1].End) > 1e-9 {
			t.Fatalf("segment %d start %v does not follow previous end %v", i, seg.Start, ep.Segments[i-1].End)
		}
	}
	if ep.MediaSize != int64(len(raw)) || ep.MediaModified == 0 || ep.TranscriptVersion == "" {
		t.Fatalf("episode metadata = %+v", ep)
	}
}
