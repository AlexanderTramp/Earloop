package pronounce

import (
	"errors"
	"math"
	"strings"

	"earloop/internal/study"
)

const (
	frameResolution = 0.01 // 10 ms per frame for en_w2v2_fc_10ms
	silThreshold    = 4    // silence runs shorter than 40 ms are treated as speech
)

// Result is the phoneme-level alignment and GOP assessment of one recording.
type Result struct {
	Words     []study.WordPronounce
	Timed     []study.TimedWord
	MeanScore int
}

// NormalizeWaveform applies wav2vec2 zero-mean unit-variance normalisation.
func NormalizeWaveform(waveform []float32) []float32 {
	if len(waveform) == 0 {
		return nil
	}
	var sum float64
	for _, x := range waveform {
		sum += float64(x)
	}
	mean := sum / float64(len(waveform))
	var varSum float64
	for _, x := range waveform {
		d := float64(x) - mean
		varSum += d * d
	}
	std := math.Sqrt(varSum/float64(len(waveform)) + 1e-7)
	out := make([]float32, len(waveform))
	for i, x := range waveform {
		out[i] = float32((float64(x) - mean) / std)
	}
	return out
}

type wordTarget struct {
	text       string
	phoneStart int
	phoneCount int
}

// AlignAndScore runs DTW forced alignment and Goodness-of-Pronunciation (GOP)
// scoring over frame logits of shape [frames, vocab] (10 ms resolution).
func AlignAndScore(logits []float32, frames, vocab int, text string) (Result, error) {
	if frames <= 0 || vocab < len(IDToPhone) || len(logits) < frames*vocab {
		return Result{}, errors.New("音素模型输出尺寸无效")
	}
	tokens := strings.Fields(text)
	var (
		targets []wordTarget
		phones  []int
	)
	for _, tok := range tokens {
		wp := WordPhones(tok)
		if len(wp) == 0 {
			continue
		}
		start := len(phones)
		for _, p := range wp {
			if id, ok := PhoneToID[p]; ok {
				phones = append(phones, id)
			}
		}
		if len(phones) > start {
			targets = append(targets, wordTarget{text: tok, phoneStart: start, phoneCount: len(phones) - start})
		}
	}
	if len(phones) == 0 {
		return Result{}, errors.New("句子没有可对齐的英文音素")
	}

	probs := make([]float32, frames*vocab)
	logProbs := make([]float32, frames*vocab)
	preds := make([]int, frames)
	for f := range frames {
		base := f * vocab
		maxV := float64(logits[base])
		bestC := 0
		for c := 1; c < vocab; c++ {
			if v := float64(logits[base+c]); v > maxV {
				maxV = v
				bestC = c
			}
		}
		preds[f] = bestC
		var sumExp float64
		for c := range vocab {
			e := math.Exp(float64(logits[base+c]) - maxV)
			probs[base+c] = float32(e)
			sumExp += e
		}
		logZ := maxV + math.Log(sumExp)
		invSum := float32(1.0 / sumExp)
		for c := range vocab {
			probs[base+c] *= invSum
			logProbs[base+c] = float32(float64(logits[base+c]) - logZ)
		}
	}

	// Demote short silence runs (< 40 ms) to speech, matching Charsiu.
	isSil := make([]bool, frames)
	for i := 0; i < frames; {
		j := i
		for j < frames && preds[j] == preds[i] {
			j++
		}
		if preds[i] == SilID && j-i >= silThreshold {
			for k := i; k < j; k++ {
				isSil[k] = true
			}
		}
		i = j
	}
	nonsil := make([]int, 0, frames)
	for f := range frames {
		if !isSil[f] {
			nonsil = append(nonsil, f)
		}
	}
	if len(nonsil) < len(phones) {
		// Fall back to all frames if aggressive silence masking left too few.
		nonsil = nonsil[:0]
		for f := range frames {
			nonsil = append(nonsil, f)
		}
	}
	if len(nonsil) < len(phones) {
		return Result{}, errors.New("录音过短，无法完成音素对齐")
	}

	aligned := dtwAlign(probs, nonsil, vocab, phones)

	// Map each phone index in phones[] to its aligned frame span in the full timeline.
	phoneFrames := make([][]int, len(phones))
	for k, pIdx := range aligned {
		phoneFrames[pIdx] = append(phoneFrames[pIdx], nonsil[k])
	}

	res := Result{
		Words: make([]study.WordPronounce, 0, len(targets)),
		Timed: make([]study.TimedWord, 0, len(targets)),
	}
	var wordScoreSum float64
	for _, wt := range targets {
		wp := study.WordPronounce{
			Word:   wt.text,
			Phones: make([]study.PhoneScore, 0, wt.phoneCount),
		}
		firstFrame, lastFrame := -1, -1
		var phoneSum float64
		minPhone := 100
		for i := range wt.phoneCount {
			pIdx := wt.phoneStart + i
			targetID := phones[pIdx]
			flist := phoneFrames[pIdx]
			if len(flist) == 0 {
				wp.Phones = append(wp.Phones, study.PhoneScore{Phone: IDToPhone[targetID], Score: 0})
				minPhone = 0
				continue
			}
			if firstFrame < 0 || flist[0] < firstFrame {
				firstFrame = flist[0]
			}
			if flist[len(flist)-1] > lastFrame {
				lastFrame = flist[len(flist)-1]
			}
			score, heardAs := scorePhoneFrames(logProbs, flist, vocab, targetID)
			wp.Phones = append(wp.Phones, study.PhoneScore{
				Phone:   IDToPhone[targetID],
				Score:   score,
				HeardAs: heardAs,
			})
			phoneSum += float64(score)
			if score < minPhone {
				minPhone = score
			}
		}
		meanPhone := phoneSum / float64(wt.phoneCount)
		// Slightly weight the weakest phoneme so a dropped ending consonant shows up.
		wp.Score = int(math.Round(0.75*meanPhone + 0.25*float64(minPhone)))
		wordScoreSum += float64(wp.Score)
		res.Words = append(res.Words, wp)
		if firstFrame >= 0 && lastFrame >= firstFrame {
			res.Timed = append(res.Timed, study.TimedWord{
				Text:  wt.text,
				Start: math.Round(float64(firstFrame)*frameResolution*100) / 100,
				End:   math.Round(float64(lastFrame+1)*frameResolution*100) / 100,
			})
		}
	}
	if len(res.Words) > 0 {
		res.MeanScore = int(math.Round(wordScoreSum / float64(len(res.Words))))
	}
	return res, nil
}

// dtwAlign performs monotonic forced alignment over selected frames against
// target phone IDs using step set {(1,1), (1,0)} minimising -prob.
func dtwAlign(probs []float32, frames []int, vocab int, phoneIDs []int) []int {
	T := len(frames)
	M := len(phoneIDs)
	inf := math.Inf(1)
	prevRow := make([]float64, M)
	currRow := make([]float64, M)
	for j := range M {
		prevRow[j] = inf
	}
	back := make([]uint8, T*M)

	prevRow[0] = -float64(probs[frames[0]*vocab+phoneIDs[0]])
	for i := 1; i < T; i++ {
		for j := range M {
			currRow[j] = inf
		}
		maxJ := min(i, M-1)
		fBase := frames[i] * vocab
		rowOff := i * M
		for j := 0; j <= maxJ; j++ {
			vert := prevRow[j]
			diag := inf
			if j > 0 {
				diag = prevRow[j-1]
			}
			var best float64
			var dir uint8
			if diag <= vert {
				best = diag
				dir = 1
			} else {
				best = vert
				dir = 0
			}
			if math.IsInf(best, 1) {
				continue
			}
			currRow[j] = best - float64(probs[fBase+phoneIDs[j]])
			back[rowOff+j] = dir
		}
		prevRow, currRow = currRow, prevRow
	}

	out := make([]int, T)
	j := M - 1
	for i := T - 1; i >= 0; i-- {
		out[i] = j
		if back[i*M+j] == 1 && j > 0 {
			j--
		}
	}
	return out
}

func scorePhoneFrames(logProbs []float32, flist []int, vocab, targetID int) (int, string) {
	var targetSum, bestSum float64
	competitors := map[int]int{}
	for _, f := range flist {
		base := f * vocab
		targetSum += float64(logProbs[base+targetID])
		bestC := -1
		bestV := math.Inf(-1)
		for c := 1; c < UnkID; c++ { // skip [SIL], [UNK], [PAD]
			if v := float64(logProbs[base+c]); v > bestV {
				bestV = v
				bestC = c
			}
		}
		if bestC >= 0 {
			bestSum += bestV
			if bestC != targetID {
				competitors[bestC]++
			}
		}
	}
	n := float64(len(flist))
	gop := (targetSum - bestSum) / n
	if gop > 0 {
		gop = 0
	}
	score := int(math.Round(100 * math.Exp(gop/2.6)))
	score = max(0, min(100, score))
	var heardAs string
	if score < 65 {
		bestCount := 0
		bestComp := -1
		for c, count := range competitors {
			if count > bestCount {
				bestCount = count
				bestComp = c
			}
		}
		if bestComp >= 0 && bestCount*2 >= len(flist) {
			heardAs = IDToPhone[bestComp]
		}
	}
	return score, heardAs
}

// MergeWithSpeech combines Whisper ASR grading with local phoneme GOP scoring.
func MergeWithSpeech(sp study.Speech, res Result) study.Speech {
	if len(res.Words) == 0 {
		return sp
	}
	sp.Phonemes = res.Words
	sp.GOPUsed = true
	if sp.Completeness == 0 {
		return sp
	}
	// Blend ASR lexical match with phoneme acoustic clarity, scaled by completeness.
	gopWeighted := float64(res.MeanScore) * float64(sp.Completeness) / 100.0
	blended := 0.55*float64(sp.Accuracy) + 0.45*gopWeighted
	sp.Accuracy = max(0, min(100, int(math.Round(blended))))
	return sp
}
