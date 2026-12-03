package study

import (
	"fmt"
	"strings"
	"testing"
)

// transcript makes n sentences of `words` words, each lasting `seconds`, whose
// first `rareWords` words of each sentence are "zyzzyva".
func transcript(n, words int, seconds float64, rareWords int) []Segment {
	segments := make([]Segment, n)
	for i := range segments {
		text := make([]string, words)
		for j := range text {
			text[j] = "water"
			if j < rareWords {
				text[j] = "zyzzyva"
			}
		}
		segments[i] = Segment{ID: fmt.Sprint(i), Start: float64(i) * seconds, End: float64(i+1) * seconds, Text: strings.Join(text, " ") + "."}
	}
	return segments
}

func rareZyzzyva(w string) bool { return w == "zyzzyva" }

func TestEstimateDifficultyFollowsPaceLengthAndRareWords(t *testing.T) {
	for _, tc := range []struct {
		name     string
		segments []Segment
		want     Difficulty
	}{
		// 8 words in 4 s is 120 words per minute: slow, short, plain.
		{"slow and short", transcript(20, 8, 4, 0), Easy},
		// 12 words in 4.2 s is 171 per minute, one word in 12 rare.
		{"in between", transcript(20, 12, 4.2, 1), Fitting},
		// 16 words in 5 s is 192 per minute, long, a quarter rare.
		{"fast, long and rare", transcript(20, 16, 5, 4), Hard},
	} {
		got, ok := EstimateDifficulty(tc.segments, false, rareZyzzyva)
		if !ok || got.Level != tc.want {
			t.Errorf("%s: %+v (ok %v), want %s", tc.name, got, ok, tc.want)
		}
	}
}

func TestAPictureMakesTheSameWordsEasier(t *testing.T) {
	segments := transcript(20, 8, 3, 0) // 160 words per minute: fitting without a picture
	plain, _ := EstimateDifficulty(segments, false, rareZyzzyva)
	shown, _ := EstimateDifficulty(segments, true, rareZyzzyva)
	if plain.Level != Fitting || shown.Level != Easy || shown.Score >= plain.Score {
		t.Fatalf("without %+v, with %+v", plain, shown)
	}
	if !strings.HasPrefix(shown.Reason, "有画面，") {
		t.Fatalf("the reason must say the picture counted: %q", shown.Reason)
	}
}

func TestEstimateDifficultyNeedsEnoughText(t *testing.T) {
	if _, ok := EstimateDifficulty(transcript(5, 20, 5, 0), false, rareZyzzyva); ok {
		t.Fatal("5 sentences are too few to judge")
	}
	if _, ok := EstimateDifficulty(transcript(20, 3, 3, 0), false, rareZyzzyva); ok {
		t.Fatal("60 words are too few to judge")
	}
	if _, ok := EstimateDifficulty(transcript(20, 8, 0, 0), false, rareZyzzyva); ok {
		t.Fatal("a transcript without any time cannot give a pace")
	}
}

func TestEstimateReasonSaysWhatStandsOut(t *testing.T) {
	got, _ := EstimateDifficulty(transcript(20, 16, 5, 4), false, rareZyzzyva)
	for _, part := range []string{"语速偏快", "句子偏长", "生僻词偏多", "192 词/分", "句均 16 词", "25%"} {
		if !strings.Contains(got.Reason, part) {
			t.Errorf("reason %q lacks %q", got.Reason, part)
		}
	}
	plain, _ := EstimateDifficulty(transcript(20, 8, 4.5, 0), false, rareZyzzyva)
	if !strings.Contains(plain.Reason, "语速偏慢") || !strings.Contains(plain.Reason, "句子偏短") || !strings.Contains(plain.Reason, "用词常见") {
		t.Errorf("reason %q says nothing of the slow, short, plain text", plain.Reason)
	}
	middle := Estimate{WordsPerMinute: 160, SentenceWords: 11, RareShare: .12}
	if !strings.Contains(middle.reason(), "适中") {
		t.Errorf("reason %q should say it is in the middle", middle.reason())
	}
}

func TestWordsOfKeepsContractionsAndDropsNumbers(t *testing.T) {
	got := wordsOf("It’s 2027 — don't stop, well-known 'quoted' words!")
	want := []string{"it's", "don't", "stop", "well-known", "quoted", "words"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("wordsOf = %q, want %q", got, want)
	}
}
