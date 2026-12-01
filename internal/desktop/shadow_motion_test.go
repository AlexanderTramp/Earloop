package desktop

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestShadowRecordingMotionStopsWithRecording(t *testing.T) {
	sh := shadow{stage: shadowRecording, started: time.Now(), limit: time.Minute}
	tt := ui.NewTester(func(c *ui.Context) {
		if sh.stage == shadowRecording {
			shadowRecordingStatus(c, &sh)
		}
	}, 480, 120)
	before := append([]byte(nil), tt.Image().Pix[:480*4*24]...)
	tt.Advance(recordingWavePeriod / 3)
	if bytes.Equal(before, tt.Image().Pix[:len(before)]) {
		t.Fatal("recording waveform did not move")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	still := append([]byte(nil), tt.Image().Pix[:len(before)]...)
	tt.Advance(recordingWavePeriod / 3)
	if !bytes.Equal(still, tt.Image().Pix[:len(before)]) {
		t.Fatal("recording waveform moved with reduced motion enabled")
	}
	sh.stage = shadowScoring
	tt.Frame()
	if bytes.Equal(still, tt.Image().Pix[:len(before)]) || tt.FramePending() {
		t.Fatal("recording waveform did not disappear and settle")
	}
}
