package desktop

import (
	"testing"
	"time"
)

// The whole stage of an audio episode plays and pauses, as a video does, and
// keeps doing so when the stage is hovered and left again.
func TestAudioStageTogglesPlayback(t *testing.T) {
	a := docsApp(t)
	a.media = mediaUsable
	a.showStudy()
	tt := newTester(a, 1340, 900)
	tt.Frame()
	for a.player != nil && !a.player.Ready() {
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	if err := tt.Click("点击音频播放"); err != nil || !a.player.Playing() {
		t.Fatalf("play: %v, playing %v", err, a.player.Playing())
	}
	tt.Frame()
	if err := tt.Click("点击音频暂停"); err != nil || a.player.Playing() {
		t.Fatalf("pause: %v, playing %v", err, a.player.Playing())
	}
	tt.Frame()
	if _, ok := tt.Find("点击音频播放"); !ok {
		t.Fatal("the label must follow the state")
	}
}
