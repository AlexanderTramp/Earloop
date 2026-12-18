package ocr

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"earloop/internal/dict"
	"earloop/internal/study"
)

func TestParseRapidOCRAndRestoreEnglishSpaces(t *testing.T) {
	sample := `
TextBox[14](+padding)[score(0.642199),[x: 103, y: 372], [x: 558, y: 375], [x: 557, y: 402], [x: 103, y: 399]]
TextBox[15](+padding)[score(0.767596),[x: 200, y: 397], [x: 461, y: 397], [x: 461, y: 421], [x: 200, y: 421]]
TextBox[16](+padding)[score(0.525332),[x: 472, y: 411], [x: 520, y: 416], [x: 518, y: 430], [x: 471, y: 425]]
textLine[14](if you arenotwillingto assistcrewmembers)
textScores[14]{0.99,0.99,0.98,0.99}
textLine[15](如果您不愿意协助机组人员)
textScores[15]{0.99,0.98,0.99}
textLine[16](IOS)
textScores[16]{0.23,0.17,0.19}
`
	boxes := parseRapidOCROutput(sample)
	if len(boxes) != 2 {
		t.Fatalf("expected low-confidence noise filtered out, got %+v", boxes)
	}

	d, err := dict.Load()
	if err != nil {
		t.Fatalf("dict.Load: %v", err)
	}
	en, zh, _ := splitBilingualLines(boxes, d, nil, 0)
	if en != "if you are not willing to assist crewmembers" && en != "if you are not willing to assist crew members" {
		t.Fatalf("unexpected restored English: %q", en)
	}
	if zh != "如果您不愿意协助机组人员" {
		t.Fatalf("unexpected Chinese translation: %q", zh)
	}
	if got := restoreEnglishSpaces("hereismypassport", d); got != "here is my passport" {
		t.Fatalf("unexpected glued phrase split: %q", got)
	}
	if got := restoreEnglishSpaces("do you take alipay", d); got != "do you take alipay" {
		t.Fatalf("proper noun alipay must not be split: %q", got)
	}
}

func TestMergeTimelineAndFormatSRT(t *testing.T) {
	samples := []frameSample{
		{Time: 0.0, En: "", Zh: ""},
		{Time: 0.5, En: "Good evening, welcome aboard.", Zh: "晚上好，欢迎登机。"},
		{Time: 1.0, En: "Good evening, welcome aboard.", Zh: "晚上好，欢迎登机。"},
		{Time: 1.5, En: "Good evening, welcome aboard", Zh: "晚上好，欢迎登机。"},
		{Time: 2.0, En: "", Zh: ""},
		{Time: 2.5, En: "You are seated in an exit row.", Zh: "您坐在紧急出口排。"},
		{Time: 3.0, En: "You are seated in an exit row.", Zh: "您坐在紧急出口排。"},
	}
	cues := mergeTimeline(samples, 0.5, 10.0)
	if len(cues) != 2 {
		t.Fatalf("expected 2 merged cues, got %+v", cues)
	}
	if cues[0].Start != 0.5 || cues[0].End != 2.0 || cues[0].Zh != "晚上好，欢迎登机。" {
		t.Fatalf("unexpected first cue: %+v", cues[0])
	}
	if cues[1].Start != 2.5 || cues[1].End != 3.5 || cues[1].En != "You are seated in an exit row." {
		t.Fatalf("unexpected second cue: %+v", cues[1])
	}
	srt := FormatSRT(cues)
	if !strings.Contains(string(srt), "00:00:00,500 --> 00:00:02,000") {
		t.Fatalf("unexpected SRT formatting:\n%s", srt)
	}
	segs, _, err := study.ParseSubtitles(srt)
	if err != nil || len(segs) != 2 {
		t.Fatalf("FormatSRT must parse cleanly via study.ParseSubtitles: err=%v len=%d", err, len(segs))
	}
}

func TestDetectHighlightedPhrases(t *testing.T) {
	// Synthesize a subtitle frame where "place it on the scale" is bright yellow
	// and the surrounding words ("Could you" / "please?") are white.
	text := "Could you place it on the scale, please?"
	w, h := 400, 40
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := color.RGBA{R: 20, G: 20, B: 20, A: 255}
	white := color.RGBA{R: 250, G: 250, B: 250, A: 255}
	yellow := color.RGBA{R: 250, G: 210, B: 20, A: 255}

	hlStart := strings.Index(text, "place")
	hlEnd := strings.Index(text, "scale") + len("scale")
	pxStart := (hlStart * w) / len(text)
	pxEnd := (hlEnd * w) / len(text)

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := bg
			if y >= 10 && y < 30 {
				if x >= pxStart && x < pxEnd {
					c = yellow
				} else {
					c = white
				}
			}
			img.SetRGBA(x, y, c)
		}
	}

	box := textBox{MinX: 0, MaxX: w, MinY: 0, MaxY: h, Text: text, AvgScore: 0.99}
	got := detectHighlightedPhrases(img, box, text)
	if len(got) != 1 || got[0] != "place it on the scale" {
		t.Fatalf("expected [\"place it on the scale\"], got %#v", got)
	}

	// Uniformly colored line (all yellow) must not highlight the whole sentence.
	allYellow := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			allYellow.SetRGBA(x, y, yellow)
		}
	}
	if got := detectHighlightedPhrases(allYellow, box, text); len(got) != 0 {
		t.Fatalf("all-yellow line should return no selective highlights, got %#v", got)
	}

	// White subtitle text placed over a vivid red/orange poster background must
	// NOT trigger false highlights because white glyph core pixels are present.
	redPoster := image.NewRGBA(image.Rect(0, 0, w, h))
	red := color.RGBA{R: 235, G: 55, B: 30, A: 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := red
			if y >= 14 && y < 22 { // ~25% white glyph stroke over vivid red background
				c = white
			}
			redPoster.SetRGBA(x, y, c)
		}
	}
	if got := detectHighlightedPhrases(redPoster, box, "do you take alipay"); len(got) != 0 {
		t.Fatalf("white text over vivid red background must not be highlighted, got %#v", got)
	}
}

func TestFilterBackgroundSignsAndDedupTimeline(t *testing.T) {
	d, err := dict.Load()
	if err != nil {
		t.Fatalf("dict.Load: %v", err)
	}
	// Frame width 960: corner Starbucks sign at x=40..180 and all-caps sign must be ignored,
	// while centered subtitle at x=300..660 is kept.
	boxes := []textBox{
		{MinX: 40, MaxX: 180, MinY: 20, MaxY: 42, Text: "STARBUCKS", AvgScore: 0.95},
		{MinX: 300, MaxX: 660, MinY: 60, MaxY: 96, Text: "one thousand", AvgScore: 0.99},
		{MinX: 430, MaxX: 530, MinY: 100, MaxY: 130, Text: "一千", AvgScore: 0.99},
		{MinX: 780, MaxX: 900, MinY: 65, MaxY: 88, Text: "EKYOTS", AvgScore: 0.90},
	}
	en, zh, _ := splitBilingualLines(boxes, d, nil, 960)
	if en != "one thousand" || zh != "一千" {
		t.Fatalf("expected clean centered subtitle, got en=%q zh=%q", en, zh)
	}

	// Timeline with transient OCR noise on the same subtitle line must collapse into one cue.
	samples := []frameSample{
		{Time: 18.0, En: "one thousand", Zh: "一千"},
		{Time: 18.5, En: "one thousand EKYOTS", Zh: "一千 EKYOTS"},
		{Time: 19.0, En: "one thousand", Zh: "一千"},
		{Time: 21.0, En: "six hundred and thirty-five", Zh: "六百三十五"},
		{Time: 21.5, En: "six hundred and thirty-five", Zh: "六百三十五"},
	}
	cues := mergeTimeline(samples, 0.5, 30.0)
	if len(cues) != 2 {
		t.Fatalf("expected 2 deduplicated cues, got %+v", cues)
	}
	if cues[0].En != "one thousand" || cues[1].En != "six hundred and thirty-five" {
		t.Fatalf("unexpected merged cues: %+v", cues)
	}
}

func TestTwoColorSplitSubtitleLineKeptAndHighlighted(t *testing.T) {
	d, err := dict.Load()
	if err != nil {
		t.Fatalf("dict.Load: %v", err)
	}
	// Simulate a 960px wide frame where one long subtitle is split by OCR into
	// a white left box (x=60..500) and a yellow right box (x=512..900, center=73%).
	w, h := 960, 120
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := color.RGBA{R: 20, G: 20, B: 20, A: 255}
	white := color.RGBA{R: 250, G: 250, B: 250, A: 255}
	yellow := color.RGBA{R: 250, G: 210, B: 20, A: 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := bg
			if y >= 35 && y < 65 {
				if x >= 60 && x < 500 {
					c = white
				} else if x >= 512 && x < 900 {
					c = yellow
				}
			}
			img.SetRGBA(x, y, c)
		}
	}
	boxes := []textBox{
		{MinX: 60, MaxX: 500, MinY: 30, MaxY: 70, Text: "please put your luggage (in the)", AvgScore: 0.99},
		{MinX: 512, MaxX: 900, MinY: 30, MaxY: 70, Text: "overhead compartment", AvgScore: 0.99},
	}
	en, _, hl := splitBilingualLines(boxes, d, img, w)
	if en != "please put your luggage (in the) overhead compartment" {
		t.Fatalf("expected full joined line, got %q", en)
	}
	if len(hl) != 1 || hl[0] != "overhead compartment" {
		t.Fatalf("expected [\"overhead compartment\"] highlighted, got %#v", hl)
	}
}
