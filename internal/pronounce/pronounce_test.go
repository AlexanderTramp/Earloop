package pronounce

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"earloop/internal/study"
)

func TestLexiconLookupAndInflectionIPA(t *testing.T) {
	cases := []struct {
		word       string
		wantPhones []string
		wantIPAHas string
	}{
		{"is", []string{"IH", "Z"}, "ɪz"},
		{"seems", []string{"S", "IY", "M", "Z"}, "siːmz"},
		{"experts", []string{"EH", "K", "S", "P", "ER", "T", "S"}, "ksp"},
		{"light.", []string{"L", "AY", "T"}, "laɪt"},
		{"OK.", []string{"OW", "K", "EY"}, "keɪ"},
	}
	for _, tc := range cases {
		phones := WordPhones(tc.word)
		if strings.Join(phones, " ") != strings.Join(tc.wantPhones, " ") {
			t.Errorf("WordPhones(%q) = %v, want %v", tc.word, phones, tc.wantPhones)
		}
		ipa := WordIPA(tc.word)
		if !strings.Contains(ipa, tc.wantIPAHas) {
			t.Errorf("WordIPA(%q) = %q, want substring %q", tc.word, ipa, tc.wantIPAHas)
		}
	}
	if ipa := WordIPA("is"); ipa == "bi" || ipa == "biː" {
		t.Fatalf("WordIPA(\"is\") returned lemma 'be' IPA: %q", ipa)
	}
}

func TestDecodeWAV16kResamplesAndMixesStereo(t *testing.T) {
	// 0.1s 8 kHz stereo PCM16 sine wave -> 1600 mono samples at 16 kHz.
	const sr = 8000
	const n = 800
	var pcm bytes.Buffer
	for i := range n {
		v := int16(math.Sin(2*math.Pi*440*float64(i)/sr) * 16000)
		_ = binary.Write(&pcm, binary.LittleEndian, v)
		_ = binary.Write(&pcm, binary.LittleEndian, v)
	}
	var wav bytes.Buffer
	wav.WriteString("RIFF")
	_ = binary.Write(&wav, binary.LittleEndian, uint32(36+pcm.Len()))
	wav.WriteString("WAVEfmt ")
	_ = binary.Write(&wav, binary.LittleEndian, uint32(16))
	_ = binary.Write(&wav, binary.LittleEndian, uint16(1))
	_ = binary.Write(&wav, binary.LittleEndian, uint16(2))
	_ = binary.Write(&wav, binary.LittleEndian, uint32(sr))
	_ = binary.Write(&wav, binary.LittleEndian, uint32(sr*4))
	_ = binary.Write(&wav, binary.LittleEndian, uint16(4))
	_ = binary.Write(&wav, binary.LittleEndian, uint16(16))
	wav.WriteString("data")
	_ = binary.Write(&wav, binary.LittleEndian, uint32(pcm.Len()))
	wav.Write(pcm.Bytes())

	samples, err := DecodeWAV16k(wav.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 1600 {
		t.Fatalf("resampled len = %d, want 1600", len(samples))
	}
	norm := NormalizeWaveform(samples)
	if len(norm) != len(samples) {
		t.Fatalf("normalized len = %d", len(norm))
	}
}

func TestAlignAndScoreComputesGOPAndCompetingPhone(t *testing.T) {
	// Synthesize frame logits for "light" -> L AY T, where T is mispronounced as V.
	// 5 silence frames, 6 L frames, 8 AY frames, 6 T-frames (actually peaking on V), 5 silence frames.
	const vocab = 42
	type seg struct {
		frames int
		peak   int
	}
	plan := []seg{
		{5, SilID},
		{6, PhoneToID["L"]},
		{8, PhoneToID["AY"]},
		{6, PhoneToID["V"]}, // user said V instead of T
		{5, SilID},
	}
	totalFrames := 0
	for _, s := range plan {
		totalFrames += s.frames
	}
	logits := make([]float32, totalFrames*vocab)
	f := 0
	for _, s := range plan {
		for range s.frames {
			base := f * vocab
			for c := range vocab {
				logits[base+c] = -3.0
			}
			logits[base+s.peak] = 3.0
			// Give T a weak secondary logit during the V segment so DTW places T there.
			if s.peak == PhoneToID["V"] {
				logits[base+PhoneToID["T"]] = -0.5
			}
			f++
		}
	}
	res, err := AlignAndScore(logits, totalFrames, vocab, "light")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Words) != 1 || len(res.Words[0].Phones) != 3 {
		t.Fatalf("words = %+v", res.Words)
	}
	phones := res.Words[0].Phones
	if phones[0].Score < 90 || phones[1].Score < 90 {
		t.Fatalf("L and AY should score high: %+v", phones)
	}
	if phones[2].Phone != "T" || phones[2].Score >= 50 || phones[2].HeardAs != "V" {
		t.Fatalf("expected weak T heard as V, got %+v", phones[2])
	}
	sp := study.GradeSpeech("light", []study.TimedWord{{Text: "lives", Start: 0.05, End: 0.25}}, 0.25)
	merged := MergeWithSpeech(sp, res)
	if !merged.GOPUsed || len(merged.Phonemes) != 1 {
		t.Fatalf("merged = %+v", merged)
	}
}

func TestORTLibraryLoadsWhenInstalledLocally(t *testing.T) {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		t.Skip("no APPDATA")
	}
	matches, _ := filepath.Glob(filepath.Join(appData, "Earloop", "tools", "sherpa-onnx-*", "*", "lib", "onnxruntime.dll"))
	if len(matches) == 0 {
		t.Skip("local onnxruntime.dll not installed")
	}
	lib, err := openORTLibrary(matches[0])
	if err != nil {
		t.Fatalf("openORTLibrary(%s): %v", matches[0], err)
	}
	defer lib.close()
	sym, err := lib.symbol("OrtGetApiBase")
	if err != nil {
		t.Fatalf("OrtGetApiBase: %v", err)
	}
	basePtr := callFn(sym)
	if basePtr == 0 {
		t.Fatal("OrtGetApiBase returned nil")
	}
}
