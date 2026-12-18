// Package ocr extracts burned-in (hardcoded) bilingual subtitles from videos
// using ffmpeg frame sampling and the cross-platform RapidOCR ONNX binary.
package ocr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"earloop/internal/dict"
	"earloop/internal/subprocess"
)

// Engine runs burned-in subtitle extraction with ffmpeg and RapidOcrOnnx.
type Engine struct {
	FFmpeg    string
	RapidOCR  string
	ModelsDir string
	// FPS is the frame sampling rate. Defaults to 2 fps (every 0.5s).
	FPS float64
	// Threads is passed to RapidOcrOnnx --numThread. Defaults to min(4, NumCPU).
	Threads int
}

// Cue is one merged burned-in subtitle segment.
type Cue struct {
	Start      float64
	End        float64
	En         string
	Zh         string
	Highlights []string
}

// Result is the extracted SRT payload together with any matched Chinese lines
// and color-highlighted vocabulary phrases from the video.
type Result struct {
	SRT          []byte
	Cues         []Cue
	Translations map[string]string
	Highlights   map[string][]string
}

// ErrNoHardSubtitles is returned when no sustained burned-in English subtitles
// are detected in the video's bottom subtitle band.
var ErrNoHardSubtitles = errors.New("未检测到画面硬字幕")

type textBox struct {
	Index    int
	MinX     int
	MaxX     int
	MinY     int
	MaxY     int
	BoxScore float64
	Text     string
	AvgScore float64
}

type frameSample struct {
	Time       float64
	En         string
	Zh         string
	Highlights []string
}

// Extract samples the bottom subtitle band of videoPath, deduplicates static
// frames, runs RapidOCR on changing frames, separates English/Chinese lines,
// restores glued English word spaces with the offline dictionary, and merges
// consecutive frames into an SRT transcript.
func (e Engine) Extract(ctx context.Context, videoPath string, report func(string)) (Result, error) {
	if e.FFmpeg == "" || e.RapidOCR == "" || e.ModelsDir == "" {
		return Result{}, errors.New("缺少硬字幕识别组件")
	}
	fps := e.FPS
	if fps <= 0 {
		fps = 2
	}
	threads := e.Threads
	if threads <= 0 {
		threads = min(4, max(1, runtime.NumCPU()))
	}

	tmpDir, err := os.MkdirTemp("", "earloop-ocr-*")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(tmpDir)

	if report != nil {
		report("正在提取视频字幕画面…")
	}
	frames, err := e.sampleFrames(ctx, videoPath, tmpDir, fps)
	if err != nil {
		return Result{}, err
	}
	if len(frames) == 0 {
		return Result{}, ErrNoHardSubtitles
	}

	keyIndices := selectKeyFrames(frames)
	dictionary, _ := dict.Load()

	// Run RapidOCR only on keyframes and carry results forward across unchanged frames.
	keyResults := make(map[int]frameSample, len(keyIndices))
	for i, idx := range keyIndices {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		if report != nil {
			report(fmt.Sprintf("正在识别画面字幕 %d/%d…", i+1, len(keyIndices)))
		}
		boxes, err := e.recognizeFrame(ctx, frames[idx], threads)
		if err != nil {
			if ctx.Err() != nil {
				return Result{}, ctx.Err()
			}
			continue
		}
		frameImg := decodeImage(frames[idx])
		frameW := 0
		if frameImg != nil {
			frameW = frameImg.Bounds().Dx()
		}
		en, zh, highlights := splitBilingualLines(boxes, dictionary, frameImg, frameW)
		keyResults[idx] = frameSample{
			Time:       float64(idx) / fps,
			En:         en,
			Zh:         zh,
			Highlights: highlights,
		}
	}

	samples := make([]frameSample, len(frames))
	var current frameSample
	for i := range frames {
		if res, ok := keyResults[i]; ok {
			current = res
		}
		samples[i] = frameSample{
			Time:       float64(i) / fps,
			En:         current.En,
			Zh:         current.Zh,
			Highlights: current.Highlights,
		}
	}

	totalDuration := float64(len(frames)) / fps
	cues := mergeTimeline(samples, 1.0/fps, totalDuration)
	if len(cues) == 0 {
		return Result{}, ErrNoHardSubtitles
	}

	translations := make(map[string]string, len(cues))
	highlights := make(map[string][]string)
	for _, c := range cues {
		if c.En != "" && c.Zh != "" {
			if _, exists := translations[c.En]; !exists {
				translations[c.En] = c.Zh
			}
		}
		if c.En != "" && len(c.Highlights) > 0 {
			if _, exists := highlights[c.En]; !exists {
				highlights[c.En] = c.Highlights
			}
		}
	}
	return Result{
		SRT:          FormatSRT(cues),
		Cues:         cues,
		Translations: translations,
		Highlights:   highlights,
	}, nil
}

func (e Engine) sampleFrames(ctx context.Context, videoPath, outDir string, fps float64) ([]string, error) {
	pattern := filepath.Join(outDir, "frame_%05d.jpg")
	vf := fmt.Sprintf("fps=%.4g,crop=iw:ih*0.34:0:ih*0.66,scale='min(960,iw)':-2", fps)
	cmd := subprocess.CommandContext(ctx, e.FFmpeg,
		"-hide_banner", "-loglevel", "error",
		"-i", videoPath,
		"-vf", vf,
		"-q:v", "4",
		pattern,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("提取视频画面失败：%s", strings.TrimSpace(stderr.String()))
	}
	matches, err := filepath.Glob(filepath.Join(outDir, "frame_*.jpg"))
	if err != nil {
		return nil, err
	}
	sort.Strings(matches)
	return matches, nil
}

// selectKeyFrames picks frames whose bottom subtitle region visually changed
// enough from the last selected keyframe to warrant an OCR pass.
func selectKeyFrames(frames []string) []int {
	if len(frames) == 0 {
		return nil
	}
	const (
		gridW    = 32
		gridH    = 16
		meanDiff = 3.2
		maxDiff  = 16.0
	)
	var selected []int
	var lastSig []float64
	for i, path := range frames {
		sig := imageSignature(path, gridW, gridH)
		if sig == nil {
			selected = append(selected, i)
			continue
		}
		if lastSig == nil || signatureChanged(lastSig, sig, meanDiff, maxDiff) {
			selected = append(selected, i)
			lastSig = sig
		}
	}
	return selected
}

func imageSignature(path string, gw, gh int) []float64 {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	sig := make([]float64, gw*gh)
	for gy := 0; gy < gh; gy++ {
		y := b.Min.Y + (gy*h)/gh
		for gx := 0; gx < gw; gx++ {
			x := b.Min.X + (gx*w)/gw
			r, g, bl, _ := img.At(x, y).RGBA()
			// Rec.601 luma in 0..255
			luma := (0.299*float64(r>>8) + 0.587*float64(g>>8) + 0.114*float64(bl>>8))
			sig[gy*gw+gx] = luma
		}
	}
	return sig
}

func signatureChanged(a, b []float64, meanThresh, maxThresh float64) bool {
	if len(a) != len(b) || len(a) == 0 {
		return true
	}
	var sum, peak float64
	for i := range a {
		d := math.Abs(a[i] - b[i])
		sum += d
		if d > peak {
			peak = d
		}
	}
	return sum/float64(len(a)) >= meanThresh || peak >= maxThresh
}

func (e Engine) recognizeFrame(ctx context.Context, imagePath string, threads int) ([]textBox, error) {
	cmd := subprocess.CommandContext(ctx, e.RapidOCR,
		"--models", e.ModelsDir,
		"--det", "ch_PP-OCRv4_det_infer.onnx",
		"--cls", "ch_ppocr_mobile_v2.0_cls_infer.onnx",
		"--rec", "ch_PP-OCRv4_rec_infer.onnx",
		"--keys", "ppocr_keys_v1.txt",
		"--image", imagePath,
		"--doAngle", "0",
		"--mostAngle", "0",
		"--numThread", strconv.Itoa(threads),
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	// RapidOcrOnnx writes sidecar result files next to the input image; remove them immediately.
	_ = os.Remove(imagePath + "-result.txt")
	_ = os.Remove(imagePath + "-result.jpg")
	if err != nil {
		return nil, fmt.Errorf("OCR 运行失败：%w (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return parseRapidOCROutput(stdout.String()), nil
}

var (
	reTextBox    = regexp.MustCompile(`^TextBox\[(\d+)\].*?score\(([0-9.]+)\)(.*)$`)
	rePoint      = regexp.MustCompile(`\[x:\s*(-?\d+),\s*y:\s*(-?\d+)\]`)
	reTextLine   = regexp.MustCompile(`^textLine\[(\d+)\]\((.*)\)$`)
	reTextScores = regexp.MustCompile(`^textScores\[(\d+)\]\{([^}]*)\}$`)
)

func parseRapidOCROutput(output string) []textBox {
	byIdx := map[int]*textBox{}
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if m := reTextBox.FindStringSubmatch(line); m != nil {
			idx, _ := strconv.Atoi(m[1])
			score, _ := strconv.ParseFloat(m[2], 64)
			tb := &textBox{Index: idx, BoxScore: score, MinX: math.MaxInt, MinY: math.MaxInt}
			for _, pt := range rePoint.FindAllStringSubmatch(m[3], -1) {
				x, _ := strconv.Atoi(pt[1])
				y, _ := strconv.Atoi(pt[2])
				if x < tb.MinX {
					tb.MinX = x
				}
				if x > tb.MaxX {
					tb.MaxX = x
				}
				if y < tb.MinY {
					tb.MinY = y
				}
				if y > tb.MaxY {
					tb.MaxY = y
				}
			}
			byIdx[idx] = tb
		} else if m := reTextLine.FindStringSubmatch(line); m != nil {
			idx, _ := strconv.Atoi(m[1])
			if tb, ok := byIdx[idx]; ok {
				tb.Text = strings.TrimSpace(m[2])
			}
		} else if m := reTextScores.FindStringSubmatch(line); m != nil {
			idx, _ := strconv.Atoi(m[1])
			if tb, ok := byIdx[idx]; ok {
				var sum float64
				var cnt int
				for _, part := range strings.Split(m[2], ",") {
					if v, err := strconv.ParseFloat(strings.TrimSpace(part), 64); err == nil {
						sum += v
						cnt++
					}
				}
				if cnt > 0 {
					tb.AvgScore = sum / float64(cnt)
				}
			}
		}
	}

	boxes := make([]textBox, 0, len(byIdx))
	for _, tb := range byIdx {
		if tb.Text == "" || tb.AvgScore < 0.62 {
			continue
		}
		boxes = append(boxes, *tb)
	}
	sort.Slice(boxes, func(i, j int) bool {
		if absInt(boxes[i].MinY-boxes[j].MinY) > 12 {
			return boxes[i].MinY < boxes[j].MinY
		}
		return boxes[i].MinX < boxes[j].MinX
	})
	return boxes
}

// visualLine groups horizontally adjacent OCR boxes sitting on the same
// subtitle baseline (e.g. a long bilingual subtitle split into a white left
// half and a yellow highlighted right half).
type visualLine struct {
	parts []textBox
	minX  int
	maxX  int
	minY  int
	maxY  int
}

func groupVisualLines(boxes []textBox, frameW int) []visualLine {
	if len(boxes) == 0 {
		return nil
	}
	sorted := append([]textBox(nil), boxes...)
	sort.Slice(sorted, func(i, j int) bool {
		if absInt(sorted[i].MinY-sorted[j].MinY) > 14 {
			return sorted[i].MinY < sorted[j].MinY
		}
		return sorted[i].MinX < sorted[j].MinX
	})

	maxGap := 48
	if frameW > 0 {
		maxGap = max(36, frameW/20)
	}

	var lines []visualLine
	for _, b := range sorted {
		bH := max(1, b.MaxY-b.MinY)
		bCY := (b.MinY + b.MaxY) / 2
		placed := false
		for i := range lines {
			ln := &lines[i]
			lnH := max(1, ln.maxY-ln.minY)
			lnCY := (ln.minY + ln.maxY) / 2
			avgH := (bH + lnH) / 2
			sameBaseline := absInt(bCY-lnCY) <= max(10, avgH*6/10)
			similarHeight := float64(min(bH, lnH)) >= float64(max(bH, lnH))*0.55
			gap := b.MinX - ln.maxX
			if sameBaseline && similarHeight && gap >= -avgH && gap <= maxGap {
				ln.parts = append(ln.parts, b)
				if b.MinX < ln.minX {
					ln.minX = b.MinX
				}
				if b.MaxX > ln.maxX {
					ln.maxX = b.MaxX
				}
				if b.MinY < ln.minY {
					ln.minY = b.MinY
				}
				if b.MaxY > ln.maxY {
					ln.maxY = b.MaxY
				}
				placed = true
				break
			}
		}
		if !placed {
			lines = append(lines, visualLine{
				parts: []textBox{b},
				minX:  b.MinX,
				maxX:  b.MaxX,
				minY:  b.MinY,
				maxY:  b.MaxY,
			})
		}
	}
	return lines
}

// splitBilingualLines separates detected subtitle boxes into English main lines,
// Chinese translation lines, and any color-highlighted English phrases.
// Boxes on the same horizontal baseline are grouped first so long two-color
// subtitles split into left/right OCR boxes stay intact and pass centering.
func splitBilingualLines(boxes []textBox, d *dict.Dict, frameImg image.Image, frameW int) (en, zh string, highlights []string) {
	var rawEn, rawZh []textBox
	for _, b := range boxes {
		latin, han, total := scriptCounts(b.Text)
		if total == 0 {
			continue
		}
		switch {
		case latin >= 2 && float64(latin)/float64(total) >= 0.55:
			if isLikelyBackgroundSign(b.Text) {
				continue
			}
			rawEn = append(rawEn, b)
		case han >= 2 && float64(han)/float64(total) >= 0.35:
			rawZh = append(rawZh, b)
		}
	}

	enLines := filterCenteredVisualLines(groupVisualLines(rawEn, frameW), frameW, true)
	zhLines := filterCenteredVisualLines(groupVisualLines(rawZh, frameW), frameW, false)

	var enParts, zhParts []string
	seenHL := map[string]bool{}
	for _, ln := range enLines {
		partTexts := make([]string, len(ln.parts))
		for i, p := range ln.parts {
			partTexts[i] = restoreEnglishSpaces(p.Text, d)
		}
		lineText := strings.Join(partTexts, " ")
		enParts = append(enParts, lineText)
		if frameImg != nil {
			for _, phrase := range detectHighlightedPhrasesInLine(frameImg, ln.parts, partTexts) {
				key := strings.ToLower(phrase)
				if !seenHL[key] {
					seenHL[key] = true
					highlights = append(highlights, phrase)
				}
			}
		}
	}
	for _, ln := range zhLines {
		var parts []string
		for _, p := range ln.parts {
			parts = append(parts, strings.TrimSpace(p.Text))
		}
		zhParts = append(zhParts, strings.Join(parts, " "))
	}
	en = strings.Join(enParts, " ")
	zh = strings.Join(zhParts, " ")
	return strings.TrimSpace(en), strings.TrimSpace(zh), highlights
}

func filterCenteredVisualLines(lines []visualLine, frameW int, dropAllCapsSign bool) []visualLine {
	var kept []visualLine
	maxH := 0
	for _, ln := range lines {
		if frameW > 0 {
			centerRatio := (float64(ln.minX+ln.maxX) / 2.0) / float64(frameW)
			if centerRatio < 0.28 || centerRatio > 0.72 {
				continue
			}
		}
		if dropAllCapsSign && len(ln.parts) == 1 && isLikelyBackgroundSign(ln.parts[0].Text) {
			continue
		}
		if h := ln.maxY - ln.minY; h > maxH {
			maxH = h
		}
		kept = append(kept, ln)
	}
	if len(kept) <= 1 || maxH <= 0 {
		return kept
	}
	out := make([]visualLine, 0, len(kept))
	for _, ln := range kept {
		if float64(ln.maxY-ln.minY) >= float64(maxH)*0.55 {
			out = append(out, ln)
		}
	}
	return out
}

// isLikelyBackgroundSign rejects short all-caps tokens (e.g. "STAR RUCK",
// "EKYOTS", "EXIT") that come from physical signs in the video scene.
func isLikelyBackgroundSign(s string) bool {
	var upper, lower int
	for _, r := range s {
		if r >= 'A' && r <= 'Z' {
			upper++
		} else if r >= 'a' && r <= 'z' {
			lower++
		}
	}
	return upper >= 3 && lower == 0 && len(strings.Fields(s)) <= 3
}

func decodeImage(path string) image.Image {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	return img
}

// detectHighlightedPhrases inspects pixel colors inside a single English subtitle box.
func detectHighlightedPhrases(img image.Image, box textBox, text string) []string {
	return detectHighlightedPhrasesInLine(img, []textBox{box}, []string{text})
}

// detectHighlightedPhrasesInLine inspects pixel colors across all horizontally
// grouped boxes of one visual English subtitle line so a two-color line split
// into white left + yellow right boxes still detects the yellow right half.
func detectHighlightedPhrasesInLine(img image.Image, boxes []textBox, texts []string) []string {
	if img == nil || len(boxes) == 0 || len(boxes) != len(texts) {
		return nil
	}
	type wordSample struct {
		text        string
		highlighted bool
	}
	bounds := img.Bounds()
	var allWords []wordSample
	hlCount := 0

	for bi, box := range boxes {
		text := texts[bi]
		if text == "" || box.MaxX <= box.MinX || box.MaxY <= box.MinY {
			continue
		}
		boxW := box.MaxX - box.MinX
		boxH := box.MaxY - box.MinY
		y0 := max(bounds.Min.Y, box.MinY+boxH/10)
		y1 := min(bounds.Max.Y, box.MaxY-boxH/10)
		if y1 <= y0 {
			y0, y1 = max(bounds.Min.Y, box.MinY), min(bounds.Max.Y, box.MaxY)
		}
		totalChars := len(text)
		for i := 0; i < len(text); {
			for i < len(text) && text[i] == ' ' {
				i++
			}
			if i >= len(text) {
				break
			}
			j := i
			for j < len(text) && text[j] != ' ' {
				j++
			}
			lead, core, _ := trimEdgePunct(text[i:j])
			startIdx := i
			i = j
			if core == "" {
				continue
			}
			charStart := startIdx + len(lead)
			charEnd := charStart + len(core)

			x0 := max(bounds.Min.X, box.MinX+(charStart*boxW)/totalChars)
			x1 := min(bounds.Max.X, box.MinX+(charEnd*boxW)/totalChars)
			isHL := false
			if x1 > x0 {
				var totalPx, whitePx, chromaticPx int
				for y := y0; y < y1; y++ {
					for x := x0; x < x1; x++ {
						totalPx++
						r, g, b, _ := img.At(x, y).RGBA()
						s, v := rgbSV(uint8(r>>8), uint8(g>>8), uint8(b>>8))
						if v >= 0.78 && s <= 0.18 {
							whitePx++
						} else if v >= 0.72 && s >= 0.52 {
							chromaticPx++
						}
					}
				}
				if totalPx > 0 {
					whiteRatio := float64(whitePx) / float64(totalPx)
					chromaRatio := float64(chromaticPx) / float64(totalPx)
					if chromaticPx >= 6 && chromaRatio >= 0.12 && whiteRatio < 0.06 && chromaticPx >= whitePx*4 {
						isHL = true
						hlCount++
					}
				}
			}
			allWords = append(allWords, wordSample{text: core, highlighted: isHL})
		}
	}

	if hlCount == 0 || (len(allWords) >= 4 && float64(hlCount)/float64(len(allWords)) >= 0.85) {
		return nil
	}

	var phrases []string
	for i := 0; i < len(allWords); {
		if !allWords[i].highlighted {
			i++
			continue
		}
		j := i
		for j < len(allWords) && allWords[j].highlighted {
			j++
		}
		parts := make([]string, 0, j-i)
		for k := i; k < j; k++ {
			parts = append(parts, allWords[k].text)
		}
		phrases = append(phrases, strings.Join(parts, " "))
		i = j
	}
	return phrases
}

func rgbSV(r, g, b uint8) (s, v float64) {
	rf, gf, bf := float64(r)/255.0, float64(g)/255.0, float64(b)/255.0
	mx := max(rf, max(gf, bf))
	mn := min(rf, min(gf, bf))
	v = mx
	if mx > 0 {
		s = (mx - mn) / mx
	}
	return s, v
}

func scriptCounts(s string) (latin, han, total int) {
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			latin++
			total++
		case unicode.Is(unicode.Han, r):
			han++
			total++
		case unicode.IsDigit(r):
			total++
		}
	}
	return latin, han, total
}

// Common short function words and contractions that help split glued OCR tokens.
var extraEnglishWords = map[string]bool{
	"a": true, "i": true, "im": true, "am": true, "an": true, "as": true, "at": true,
	"be": true, "by": true, "do": true, "go": true, "he": true, "if": true, "in": true,
	"is": true, "it": true, "me": true, "my": true, "no": true, "of": true, "ok": true,
	"on": true, "or": true, "so": true, "to": true, "up": true, "us": true, "we": true,
	"are": true, "not": true, "you": true, "the": true, "and": true, "for": true,
	"can": true, "did": true, "has": true, "had": true, "her": true, "him": true,
	"his": true, "how": true, "its": true, "let": true, "may": true, "new": true,
	"now": true, "off": true, "one": true, "our": true, "out": true, "own": true,
	"put": true, "say": true, "see": true, "she": true, "too": true, "two": true,
	"use": true, "was": true, "way": true, "who": true, "why": true, "yes": true,
	"yet": true, "all": true, "any": true, "but": true, "get": true, "got": true,
	"just": true, "will": true, "with": true, "have": true, "this": true, "that": true,
	"from": true, "they": true, "your": true, "what": true, "when": true, "where": true,
	"here": true, "there": true, "been": true, "were": true, "into": true, "over": true,
	"more": true, "some": true, "than": true, "them": true, "then": true, "very": true,
	"also": true, "back": true, "only": true, "come": true, "make": true, "like": true,
	"need": true, "want": true, "know": true, "take": true, "give": true, "please": true,
	"would": true, "could": true, "should": true, "about": true, "their": true,
}

func isKnownEnglishWord(w string, d *dict.Dict) bool {
	lw := strings.ToLower(w)
	if extraEnglishWords[lw] {
		return true
	}
	if d == nil || len(lw) < 2 {
		return false
	}
	if _, ok := d.Lookup(lw); ok {
		return true
	}
	// Handle regular plural / past / progressive inflections not directly listed.
	for _, suf := range []string{"s", "es", "ed", "ing"} {
		if len(lw) > len(suf)+2 && strings.HasSuffix(lw, suf) {
			stem := lw[:len(lw)-len(suf)]
			if _, ok := d.Lookup(stem); ok {
				return true
			}
		}
	}
	return false
}

// restoreEnglishSpaces splits glued lowercase English runs produced by
// Chinese-centric PP-OCRv4 models (e.g. "arenotwillingto" -> "are not willing to").
func restoreEnglishSpaces(line string, d *dict.Dict) string {
	fields := strings.Fields(line)
	out := make([]string, 0, len(fields))
	for _, tok := range fields {
		out = append(out, splitGluedToken(tok, d))
	}
	return strings.Join(out, " ")
}

func splitGluedToken(tok string, d *dict.Dict) string {
	// Preserve leading/trailing punctuation.
	lead, core, trail := trimEdgePunct(tok)
	if len(core) < 7 || !isASCIIAlpha(core) || isKnownEnglishWord(core, d) {
		return tok
	}
	lower := strings.ToLower(core)
	n := len(lower)
	const inf = 1 << 20
	dp := make([]int, n+1)
	prev := make([]int, n+1)
	for i := 1; i <= n; i++ {
		dp[i] = inf
	}
	for i := 0; i < n; i++ {
		if dp[i] >= inf {
			continue
		}
		for j := i + 1; j <= n && j-i <= 18; j++ {
			word := lower[i:j]
			if len(word) <= 2 && !extraEnglishWords[word] {
				continue
			}
			if !isKnownEnglishWord(word, d) {
				continue
			}
			// Prefer fewer words and slightly penalize 1-letter words unless necessary.
			cost := 10
			if len(word) == 1 {
				cost = 18
			} else if len(word) == 2 {
				cost = 12
			}
			if dp[i]+cost < dp[j] {
				dp[j] = dp[i] + cost
				prev[j] = i
			}
		}
	}
	if dp[n] >= inf {
		return tok
	}
	var parts []string
	for pos := n; pos > 0; pos = prev[pos] {
		parts = append(parts, core[prev[pos]:pos])
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return lead + strings.Join(parts, " ") + trail
}

func trimEdgePunct(s string) (lead, core, trail string) {
	i, j := 0, len(s)
	for i < j && !isASCIIAlphaByte(s[i]) {
		i++
	}
	for j > i && !isASCIIAlphaByte(s[j-1]) {
		j--
	}
	return s[:i], s[i:j], s[j:]
}

func isASCIIAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isASCIIAlphaByte(s[i]) {
			return false
		}
	}
	return len(s) > 0
}

func isASCIIAlphaByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// mergeTimeline collapses consecutive frame samples with similar English lines
// into clean subtitle cues and filters out static watermarks and micro-glitches.
func mergeTimeline(samples []frameSample, step, totalDuration float64) []Cue {
	type run struct {
		start   float64
		end     float64
		enVotes map[string]int
		zhVotes map[string]int
		hlVotes map[string]int
		frames  int
		anchor  string
	}
	var runs []*run
	for _, s := range samples {
		if s.En == "" {
			if len(runs) > 0 && runs[len(runs)-1].anchor != "" {
				// Mark a gap by appending an empty break marker via nil check below.
				runs = append(runs, &run{start: s.Time, end: s.Time + step})
			}
			continue
		}
		norm := normalizeForCompare(s.En)
		if norm == "" {
			continue
		}
		if len(runs) > 0 && runs[len(runs)-1].anchor != "" && sameSubtitleSample(runs[len(runs)-1].anchor, bestVote(runs[len(runs)-1].zhVotes), norm, s.Zh) {
			cur := runs[len(runs)-1]
			cur.end = s.Time + step
			cur.frames++
			cur.enVotes[s.En]++
			if s.Zh != "" {
				cur.zhVotes[s.Zh]++
			}
			for _, h := range s.Highlights {
				cur.hlVotes[h]++
			}
			continue
		}
		r := &run{
			start:   s.Time,
			end:     s.Time + step,
			enVotes: map[string]int{s.En: 1},
			zhVotes: map[string]int{},
			hlVotes: map[string]int{},
			frames:  1,
			anchor:  norm,
		}
		if s.Zh != "" {
			r.zhVotes[s.Zh] = 1
		}
		for _, h := range s.Highlights {
			r.hlVotes[h]++
		}
		runs = append(runs, r)
	}

	var cues []Cue
	for _, r := range runs {
		if r.anchor == "" {
			continue
		}
		dur := r.end - r.start
		en := bestVote(r.enVotes)
		// Drop single-frame glitch noise.
		if dur < step*0.9 && len(en) < 6 {
			continue
		}
		// Drop static full-video watermark banners that never change.
		if totalDuration >= 10 && dur >= totalDuration*0.75 && len(runs) <= 2 {
			continue
		}
		cue := Cue{
			Start:      r.start,
			End:        r.end,
			En:         en,
			Zh:         bestVote(r.zhVotes),
			Highlights: pickHighlights(r.hlVotes, r.frames),
		}
		// Merge adjacent identical or near-duplicate cues (including flicker gaps
		// or minor OCR noise on the same subtitle line).
		if len(cues) > 0 && cue.Start-cues[len(cues)-1].End <= step*2.2 &&
			sameSubtitleSample(normalizeForCompare(cues[len(cues)-1].En), cues[len(cues)-1].Zh, normalizeForCompare(cue.En), cue.Zh) {
			prev := &cues[len(cues)-1]
			prev.End = cue.End
			if prev.Zh == "" {
				prev.Zh = cue.Zh
			}
			if len(prev.Highlights) == 0 {
				prev.Highlights = cue.Highlights
			}
			continue
		}
		cues = append(cues, cue)
	}
	return cues
}

// sameSubtitleSample reports whether two consecutive OCR samples belong to the
// same subtitle sentence, tolerating minor OCR jitter or transient noise.
func sameSubtitleSample(normA, zhA, normB, zhB string) bool {
	if textSimilarity(normA, normB) >= 0.76 {
		return true
	}
	// If one English line contains the other (e.g. a stray token appeared on one
	// frame) and the Chinese translation matches, they are the same subtitle.
	if len(normA) >= 6 && len(normB) >= 6 && (strings.Contains(normA, normB) || strings.Contains(normB, normA)) {
		if zhA != "" && zhB != "" && (zhA == zhB || strings.Contains(zhA, zhB) || strings.Contains(zhB, zhA)) {
			return true
		}
	}
	return false
}

func pickHighlights(votes map[string]int, frames int) []string {
	if len(votes) == 0 {
		return nil
	}
	minVotes := max(1, frames/2)
	var out []string
	for text, cnt := range votes {
		if cnt >= minVotes {
			out = append(out, text)
		}
	}
	sort.Strings(out)
	return out
}

func bestVote(votes map[string]int) string {
	best, bestCount := "", 0
	for text, cnt := range votes {
		if cnt > bestCount || (cnt == bestCount && len(text) > len(best)) {
			best, bestCount = text, cnt
		}
	}
	return best
}

func normalizeForCompare(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func textSimilarity(a, b string) float64 {
	if a == b {
		return 1
	}
	la, lb := len(a), len(b)
	if la == 0 || lb == 0 {
		return 0
	}
	dist := levenshtein(a, b)
	return 1.0 - float64(dist)/float64(max(la, lb))
}

func levenshtein(a, b string) int {
	la, lb := len(a), len(b)
	prev := make([]int, lb+1)
	curr := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[j] = min(prev[j]+1, min(curr[j-1]+1, prev[j-1]+cost))
		}
		prev, curr = curr, prev
	}
	return prev[lb]
}

// FormatSRT renders merged cues as standard UTF-8 SubRip (.srt).
func FormatSRT(cues []Cue) []byte {
	var b strings.Builder
	for i, c := range cues {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, formatSRTTime(c.Start), formatSRTTime(c.End), c.En)
	}
	return []byte(b.String())
}

func formatSRTTime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	ms := int(math.Round(sec * 1000))
	h := ms / 3600000
	ms %= 3600000
	m := ms / 60000
	ms %= 60000
	s := ms / 1000
	ms %= 1000
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
