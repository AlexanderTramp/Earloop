package desktop

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"earloop/internal/kokoro"
	"earloop/internal/speech"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/ui"
)

func TestWordPronunciationCache(t *testing.T) {
	a := studyApp(t)
	var ids []int
	a.narration.offline = simpleOfflineHooks(t, make([]int16, 1200), nil, &ids)
	a.shortSpeech = &shortSpeech{}
	a.words().Save(wordbook.Word{ID: "rustic", Sentence: "A rustic house."}, time.Now())
	a.startWordReview([]string{"rustic"})
	if !slices.Equal(ids, []int{kokoro.SIDHeart}) {
		t.Fatalf("preparation: %v", ids)
	}
	tt := ui.NewTester(a.view, 1120, 760)
	settle(tt)
	studyClick(t, tt, "听单词")
	studyClick(t, tt, "不记得")
	studyClick(t, tt, "听单词")
	if len(ids) != 1 || a.err != "" {
		t.Fatalf("question and result: %v, %s", ids, a.err)
	}
	studyClick(t, tt, "结束复习")
	a.shortSpeech.close()
	a.shortSpeech = &shortSpeech{}
	a.prefs.NarrationVoice = "edge"
	a.startWordReview([]string{"rustic"})
	if len(ids) != 1 || a.shortSpeech.engine != nil || a.review.words.pronunciation.sound == nil {
		t.Fatal("reopening the round should only read the local cache")
	}
	a.closeReview()
	path := filepath.Join(a.dataDir, wordAudioFolder, speech.OfflinePartKey(narrationVoiceHeart, "rustic")+".wav")
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, voice := range []string{narrationVoiceHeart, narrationVoiceEmma, narrationVoiceHeart} {
		a.prefs.NarrationVoice = voice
		if _, err := a.wordSynth(false)(t.Context(), "rustic"); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(ids, []int{kokoro.SIDHeart, kokoro.SIDHeart, kokoro.SIDEmma}) {
		t.Fatalf("cache repair and voice isolation: %v", ids)
	}
}

func TestShortSpeechUsesLocalVoiceAndHonorsCancellation(t *testing.T) {
	a := studyApp(t)
	a.shortSpeech = &shortSpeech{}
	a.prefs.NarrationVoice = narrationVoiceGeorge
	var ids []int
	a.narration.offline = simpleOfflineHooks(t, []int16{1, 2, 3}, nil, &ids)
	synth := a.shortSynth(false)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := synth(ctx, "cancelled"); err != context.Canceled {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := synth(t.Context(), "First phrase"); err != nil {
		t.Fatal(err)
	}
	engine := a.shortSpeech.engine
	if _, err := synth(t.Context(), "Second phrase"); err != nil {
		t.Fatal(err)
	}
	if a.shortSpeech.engine != engine || !slices.Equal(ids, []int{kokoro.SIDGeorge, kokoro.SIDGeorge}) {
		t.Fatalf("speech routing: %v", ids)
	}
}

func TestPhrasePronunciationIsCachedAfterFirstSynthesize(t *testing.T) {
	a := studyApp(t)
	a.shortSpeech = &shortSpeech{}
	a.prefs.NarrationVoice = narrationVoiceHeart
	var ids []int
	a.narration.offline = simpleOfflineHooks(t, make([]int16, 1200), nil, &ids)

	voice := a.speechPlayer(true)
	if voice == nil {
		t.Fatal("expected speech player")
	}
	if err := voice(t.Context(), "vitamin D", nil); err != nil {
		t.Fatal(err)
	}
	if err := voice(t.Context(), "vitamin D", nil); err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 {
		t.Fatalf("phrase synthesized %d times, want 1 (second should hit disk cache)", len(ids))
	}
}
