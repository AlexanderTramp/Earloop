package desktop

import (
	"context"
	"testing"
)

// Chunks from the decoder need not end at a bar boundary.
func TestEnvelopePeakBoundaries(t *testing.T) {
	w := peakWriter{peaks: make([]float32, 3), total: 6}
	for _, chunk := range [][]byte{{128}, {128, 64, 130, 0}, {255, 254}} {
		n, err := w.Write(chunk)
		if n != len(chunk) || err != nil {
			t.Fatalf("write = %d, %v", n, err)
		}
	}
	if w.count != 6 || w.peaks[0] != 0 || w.peaks[1] != .5 || w.peaks[2] != 1 {
		t.Fatalf("frames = %d, peaks = %v", w.count, w.peaks)
	}
}

func TestEnvelopeFollowsMediaAndCancelsSupersededDecode(t *testing.T) {
	a := studyApp(t)
	ep := a.item().Episode
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.envelope = &mediaEnvelope{path: ep.MediaPath, modified: ep.MediaModified, size: ep.MediaSize, peaks: make([]float32, 8), start: 0, duration: 1, cancel: cancel}
	old := a.envelope
	if got := a.mediaPeaks(ep, 0, 1, 8); got != nil {
		t.Fatal("pending decode must not report silence")
	}
	old.decoded = true
	if got := a.mediaPeaks(ep, 0, 1, 8); len(got) != 8 {
		t.Fatal("decoded silence must retain its peaks")
	}
	if a.envelope != old || ctx.Err() != nil {
		t.Fatal("repeat frame replaced the cached clip")
	}
	a.mediaPeaks(ep, 1, 1, 8)
	if ctx.Err() == nil || a.envelope == old {
		t.Fatal("a new clip did not supersede the old decode")
	}
	if len(a.envelope.peaks) != 8 {
		t.Fatal("wrong peak count")
	}
	for _, v := range a.envelope.peaks {
		if v != 0 {
			t.Fatal("silence rendered as sound")
		}
	}
}
