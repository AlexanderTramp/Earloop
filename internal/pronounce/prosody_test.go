package pronounce

import (
	"math"
	"testing"

	"earloop/internal/study"
)

func synthPitchContour(freqs []float64, amps []float64, sampleRate int) []float32 {
	out := make([]float32, len(freqs))
	phase := 0.0
	for i, f := range freqs {
		a := 0.4
		if i < len(amps) {
			a = amps[i]
		}
		if f > 0 && a > 0 {
			phase += 2 * math.Pi * f / float64(sampleRate)
			out[i] = float32(a * math.Sin(phase))
		}
	}
	return out
}

func TestCompareProsodyDetectsIntonationStressAndLinking(t *testing.T) {
	const sr = 16000
	// Synthesize 1.2s original audio: "keep our bones"
	// - "keep" (0.00..0.35): unstressed (180 Hz, amp 0.25)
	// - "our"  (0.35..0.65): seamlessly linked to "keep" (0ms gap, 185 Hz, amp 0.25)
	// - "bones"(0.65..1.15): strongly stressed (260 Hz, amp 0.75)
	origFreq := make([]float64, int(1.2*sr))
	origAmp := make([]float64, len(origFreq))
	for i := range origFreq {
		sec := float64(i) / sr
		switch {
		case sec < 0.35:
			origFreq[i], origAmp[i] = 180, 0.25
		case sec < 0.65:
			origFreq[i], origAmp[i] = 185, 0.25
		case sec < 1.15:
			origFreq[i], origAmp[i] = 260, 0.75
		}
	}

	// Learner audio: same sentence, but:
	// - inserts a 0.20s pause between "keep" and "our" (breaks C+V linking!)
	// - speaks flat pitch/amplitude on "bones" (misses stress!)
	userFreq := make([]float64, int(1.4*sr))
	userAmp := make([]float64, len(userFreq))
	for i := range userFreq {
		sec := float64(i) / sr
		switch {
		case sec < 0.35:
			userFreq[i], userAmp[i] = 130, 0.55 // over-stressed "keep"
		case sec >= 0.55 && sec < 0.85:
			userFreq[i], userAmp[i] = 130, 0.45
		case sec >= 0.85 && sec < 1.35:
			userFreq[i], userAmp[i] = 122, 0.22 // flat/weak "bones"
		}
	}

	origTimed := []study.TimedWord{
		{Text: "keep", Start: 0.00, End: 0.35},
		{Text: "our", Start: 0.35, End: 0.65},
		{Text: "bones", Start: 0.65, End: 1.15},
	}
	userTimed := []study.TimedWord{
		{Text: "keep", Start: 0.00, End: 0.35},
		{Text: "our", Start: 0.55, End: 0.85},
		{Text: "bones", Start: 0.85, End: 1.35},
	}

	cmp := CompareProsody(
		synthPitchContour(origFreq, origAmp, sr),
		synthPitchContour(userFreq, userAmp, sr),
		"keep our bones",
		origTimed,
		userTimed,
	)
	if cmp == nil {
		t.Fatal("expected prosody comparison result")
	}
	if len(cmp.Contour) < 5 {
		t.Fatalf("expected warped contour points, got %d", len(cmp.Contour))
	}
	if len(cmp.LinkingDiffs) == 0 || cmp.LinkingDiffs[0].Pair != "keep ‿ our" {
		t.Fatalf("expected broken C+V link 'keep ‿ our', got %+v", cmp.LinkingDiffs)
	}
	foundMissedBones := false
	for _, s := range cmp.StressDiffs {
		if s.Word == "bones" && s.Direction == "missed" {
			foundMissedBones = true
		}
	}
	if !foundMissedBones {
		t.Fatalf("expected missed stress on 'bones', got %+v", cmp.StressDiffs)
	}
}

func TestCompareProsodyMatchesIdenticalShapeAcrossOctaves(t *testing.T) {
	const sr = 16000
	// Female original (200 -> 300 Hz) vs male learner (100 -> 150 Hz): exact same semitone shape!
	n := sr
	origF, userF := make([]float64, n), make([]float64, n)
	for i := range n {
		p := float64(i) / float64(n)
		origF[i] = 200 * math.Pow(1.5, p)
		userF[i] = 100 * math.Pow(1.5, p)
	}
	cmp := CompareProsody(synthPitchContour(origF, nil, sr), synthPitchContour(userF, nil, sr), "hello world", nil, nil)
	if cmp == nil || cmp.IntonationScore < 90 {
		t.Fatalf("same semitone shape across octaves should score high, got %+v", cmp)
	}
}

func TestBuildSpokenGuideMarksStressLinkingAndBreath(t *testing.T) {
	tokens := BuildSpokenGuide("They get enough vitamin D in the winter, isn't it?")
	byWord := map[string]SpokenToken{}
	for _, tok := range tokens {
		byWord[tok.Text] = tok
	}
	if !byWord["They"].Weak || !byWord["the"].Weak || !byWord["in"].Weak {
		t.Fatalf("expected function words to be weak: %+v", tokens)
	}
	if !byWord["vitamin"].Stressed || !byWord["isn't"].Stressed {
		t.Fatalf("expected content/negative words to be stressed: %+v", tokens)
	}
	if byWord["get"].LinkNext != "cv" {
		t.Fatalf("expected C+V link on 'get enough', got %+v", byWord["get"])
	}
	if byWord["isn't"].LinkNext != "cv" {
		t.Fatalf("expected C+V link on 'isn't it?', got %+v", byWord["isn't"])
	}
	if !byWord["winter,"].PauseAfter {
		t.Fatalf("expected breath pause after comma on 'winter,', got %+v", byWord["winter,"])
	}
}
