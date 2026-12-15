package kokoro

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"unsafe"
)

func TestABIStructLayoutMatchesSherpaHeader(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("sherpa-onnx shared libraries are tested on 64-bit platforms")
	}
	checks := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"vits", unsafe.Sizeof(offlineTtsVitsModelConfig{}), 56},
		{"matcha", unsafe.Sizeof(offlineTtsMatchaModelConfig{}), 56},
		{"kokoro", unsafe.Sizeof(offlineTtsKokoroModelConfig{}), 64},
		{"kitten", unsafe.Sizeof(offlineTtsKittenModelConfig{}), 40},
		{"zipvoice", unsafe.Sizeof(offlineTtsZipvoiceModelConfig{}), 64},
		{"pocket", unsafe.Sizeof(offlineTtsPocketModelConfig{}), 64},
		{"supertonic", unsafe.Sizeof(offlineTtsSupertonicModelConfig{}), 56},
		{"model", unsafe.Sizeof(offlineTtsModelConfig{}), 416},
		{"tts", unsafe.Sizeof(offlineTtsConfig{}), 448},
		{"generation", unsafe.Sizeof(generationConfig{}), 56},
		{"audio", unsafe.Sizeof(generatedAudio{}), 16},
		{"kokoro.model", unsafe.Offsetof(offlineTtsKokoroModelConfig{}.Model), 0},
		{"kokoro.voices", unsafe.Offsetof(offlineTtsKokoroModelConfig{}.Voices), 8},
		{"kokoro.tokens", unsafe.Offsetof(offlineTtsKokoroModelConfig{}.Tokens), 16},
		{"kokoro.data_dir", unsafe.Offsetof(offlineTtsKokoroModelConfig{}.DataDir), 24},
		{"kokoro.length_scale", unsafe.Offsetof(offlineTtsKokoroModelConfig{}.LengthScale), 32},
		{"kokoro.dict_dir", unsafe.Offsetof(offlineTtsKokoroModelConfig{}.DictDir), 40},
		{"kokoro.lexicon", unsafe.Offsetof(offlineTtsKokoroModelConfig{}.Lexicon), 48},
		{"kokoro.lang", unsafe.Offsetof(offlineTtsKokoroModelConfig{}.Lang), 56},
		{"model.num_threads", unsafe.Offsetof(offlineTtsModelConfig{}.NumThreads), 56},
		{"model.debug", unsafe.Offsetof(offlineTtsModelConfig{}.Debug), 60},
		{"model.provider", unsafe.Offsetof(offlineTtsModelConfig{}.Provider), 64},
		{"model.matcha", unsafe.Offsetof(offlineTtsModelConfig{}.Matcha), 72},
		{"model.kokoro", unsafe.Offsetof(offlineTtsModelConfig{}.Kokoro), 128},
		{"model.kitten", unsafe.Offsetof(offlineTtsModelConfig{}.Kitten), 192},
		{"model.zipvoice", unsafe.Offsetof(offlineTtsModelConfig{}.Zipvoice), 232},
		{"model.pocket", unsafe.Offsetof(offlineTtsModelConfig{}.Pocket), 296},
		{"model.supertonic", unsafe.Offsetof(offlineTtsModelConfig{}.Supertonic), 360},
		{"tts.rule_fsts", unsafe.Offsetof(offlineTtsConfig{}.RuleFsts), 416},
		{"tts.max_num_sentences", unsafe.Offsetof(offlineTtsConfig{}.MaxNumSentences), 424},
		{"tts.rule_fars", unsafe.Offsetof(offlineTtsConfig{}.RuleFars), 432},
		{"tts.silence_scale", unsafe.Offsetof(offlineTtsConfig{}.SilenceScale), 440},
		{"gen.silence_scale", unsafe.Offsetof(generationConfig{}.SilenceScale), 0},
		{"gen.speed", unsafe.Offsetof(generationConfig{}.Speed), 4},
		{"gen.sid", unsafe.Offsetof(generationConfig{}.SID), 8},
		{"gen.reference_audio", unsafe.Offsetof(generationConfig{}.ReferenceAudio), 16},
		{"gen.reference_audio_len", unsafe.Offsetof(generationConfig{}.ReferenceAudioLen), 24},
		{"gen.reference_sample_rate", unsafe.Offsetof(generationConfig{}.ReferenceSampleRate), 28},
		{"gen.reference_text", unsafe.Offsetof(generationConfig{}.ReferenceText), 32},
		{"gen.num_steps", unsafe.Offsetof(generationConfig{}.NumSteps), 40},
		{"gen.extra", unsafe.Offsetof(generationConfig{}.Extra), 48},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s = %d, want %d", check.name, check.got, check.want)
		}
	}
}

func TestPCM16ConvertsAndClamps(t *testing.T) {
	cases := []struct {
		in   float32
		want int16
	}{
		{0, 0}, {1, 32767}, {-1, -32767}, {2, 32767}, {-2, -32767},
		{0.5, 16384}, {-0.5, -16384},
	}
	for _, c := range cases {
		if got := pcm16(c.in); got != c.want {
			t.Errorf("pcm16(%v) = %d, want %d", c.in, got, c.want)
		}
	}
	if got := pcm16(func() float32 { zero := float32(0); return zero / zero }()); got != 0 {
		t.Errorf("pcm16(NaN) = %d, want 0", got)
	}
}

func TestNewRejectsMissingInputsBeforeLoading(t *testing.T) {
	if _, err := New("", ""); err == nil {
		t.Fatal("empty paths accepted")
	}
	dir := t.TempDir()
	model := filepath.Join(dir, "model.onnx")
	if _, err := New(filepath.Join(dir, "missing.dylib"), model); err == nil {
		t.Fatal("missing model resource accepted")
	}
	if _, err := NewForSpeaker(filepath.Join(dir, "missing.dylib"), model, -1); err == nil {
		t.Fatal("negative speaker ID accepted")
	}
	if _, err := NewForSpeaker(filepath.Join(dir, "missing.dylib"), model, SIDEmma); err == nil {
		t.Fatal("missing British lexicon accepted")
	}
	// A complete set of empty placeholder files still fails to load a real library.
	for _, name := range []string{"model.onnx", "voices.bin", "tokens.txt", "lexicon-us-en.txt", "lexicon-zh.txt"} {
		if err := writeEmpty(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeEmptyDir(filepath.Join(dir, "espeak-ng-data")); err != nil {
		t.Fatal(err)
	}
	if _, err := New(filepath.Join(dir, "missing.dylib"), model); err == nil {
		t.Fatal("missing shared library accepted")
	}
}

func writeEmpty(path string) error {
	return os.WriteFile(path, nil, 0o600)
}

func writeEmptyDir(path string) error {
	return os.MkdirAll(path, 0o700)
}

func TestSpeakerLexiconSelection(t *testing.T) {
	cases := map[int]string{
		SIDHeart:   "lexicon-us-en.txt",
		SIDMichael: "lexicon-us-en.txt",
		SIDEmma:    "lexicon-gb-en.txt",
		SIDGeorge:  "lexicon-gb-en.txt",
	}
	for sid, want := range cases {
		if got := lexiconFileForSpeaker(sid); got != want {
			t.Errorf("sid %d lexicon = %q, want %q", sid, got, want)
		}
	}
}

func TestSynthesizeRejectsClosedEngineAndCanceledContext(t *testing.T) {
	eng := &Engine{closed: true}
	if _, err := eng.Synthesize(context.Background(), "hello", 0); err == nil {
		t.Fatal("closed engine accepted synthesis")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := eng.Synthesize(ctx, "hello", 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled context error = %v", err)
	}
	var nilEngine *Engine
	if _, err := nilEngine.Synthesize(context.Background(), "hello", 0); err == nil {
		t.Fatal("nil engine accepted synthesis")
	}
}
