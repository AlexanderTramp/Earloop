package pronounce

import (
	"math"
	"sort"
	"strings"

	"earloop/internal/study"
)

// Pitch tracking, octave-error correction, semitone normalization, and
// DTW contour comparison are adapted from ToneMirror
// (https://github.com/anthonymerx/tonemirror, MIT License), implementing the
// McLeod Pitch Method (MPM, ICMC 2005) and Sakoe-Chiba DTW alignment.

const (
	prosodyMinFreq          = 65.0
	prosodyMaxFreq          = 500.0
	prosodyHopSec           = 0.015 // 15 ms hop for crisp contours at low CPU cost
	prosodyMPMClarity       = 0.90
	prosodyVoicingCutoff    = 0.55
	prosodySilenceRMS       = 0.004
	prosodyMedianWin        = 5
	prosodyMaxAlignedPoints = 320
	prosodyDTWScale         = 2.8 // ToneMirror costToScore scale
)

type pitchFrame struct {
	time     float64
	f0       float64 // 0 when unvoiced
	semitone float64
	voiced   bool
	rms      float64
}

type dtwSample struct {
	time        float64
	semitone    float64
	breakBefore bool
}

type dtwStep struct {
	refIdx int
	attIdx int
}

// CompareProsody compares a 16 kHz mono original clip against the learner's
// 16 kHz mono recording for intonation contour (ToneMirror MPM + DTW),
// per-word stress prominence (RMS + pitch), and connected-speech linking.
func CompareProsody(origSamples, userSamples []float32, text string, origTimed, userTimed []study.TimedWord) *study.SpeechCompare {
	origFrames := trackPitchMPM(origSamples, targetSampleRate)
	userFrames := trackPitchMPM(userSamples, targetSampleRate)

	refVoiced := thinSamples(toDTWSamples(origFrames), prosodyMaxAlignedPoints)
	attVoiced := thinSamples(toDTWSamples(userFrames), prosodyMaxAlignedPoints)

	cmp := &study.SpeechCompare{}
	if len(refVoiced) >= 4 && len(attVoiced) >= 4 {
		path, totalCost := dtwAlignSemitones(refVoiced, attVoiced)
		if len(path) > 0 {
			meanCost := totalCost / float64(len(path))
			cmp.IntonationScore = max(0, min(100, int(math.Round(100*math.Exp(-meanCost/prosodyDTWScale)))))
			cmp.Contour = downsampleContour(warpedOverlay(refVoiced, attVoiced, path), 64)
			cmp.PitchNote = summarizePitchShape(refVoiced, attVoiced, path)
		}
	}

	words := strings.Fields(text)
	if len(words) > 0 {
		origSpans := resolveWordSpans(words, origTimed, origFrames)
		userSpans := resolveWordSpans(words, userTimed, userFrames)
		cmp.StressDiffs = compareWordStress(words, origSpans, userSpans, origFrames, userFrames)
		cmp.LinkingDiffs = compareWordLinking(words, origSpans, userSpans, origFrames, userFrames)
	}

	if cmp.IntonationScore == 0 && len(cmp.Contour) == 0 && len(cmp.StressDiffs) == 0 && len(cmp.LinkingDiffs) == 0 {
		return nil
	}
	return cmp
}

func trackPitchMPM(signal []float32, sampleRate int) []pitchFrame {
	maxLag := int(float64(sampleRate) / prosodyMinFreq)
	minLag := max(2, int(float64(sampleRate)/prosodyMaxFreq))
	frameSize := maxLag * 2
	hopSize := max(1, int(math.Round(prosodyHopSec*float64(sampleRate))))
	if len(signal) < frameSize || maxLag <= minLag {
		return nil
	}
	numFrames := (len(signal)-frameSize)/hopSize + 1
	frames := make([]pitchFrame, numFrames)
	buf := make([]float64, frameSize)
	nsdf := make([]float64, maxLag+1)

	for i := range numFrames {
		start := i * hopSize
		var sumSq float64
		for k := range frameSize {
			v := float64(signal[start+k])
			buf[k] = v
			sumSq += v * v
		}
		amp := math.Sqrt(sumSq / float64(frameSize))
		t := (float64(start) + float64(frameSize)/2) / float64(sampleRate)
		if math.IsNaN(amp) || math.IsInf(amp, 0) || amp < prosodySilenceRMS {
			frames[i] = pitchFrame{time: t, rms: amp}
			continue
		}
		f0, conf := mpmDetect(buf, nsdf, sampleRate, minLag, maxLag)
		voiced := f0 > 0 && conf >= prosodyVoicingCutoff
		if !voiced {
			f0 = 0
		}
		frames[i] = pitchFrame{time: t, f0: f0, voiced: voiced, rms: amp}
	}

	correctOctaveErrors(frames)
	medianSmoothF0(frames, prosodyMedianWin)

	var voicedF0 []float64
	for _, fr := range frames {
		if fr.voiced && fr.f0 > 0 {
			voicedF0 = append(voicedF0, fr.f0)
		}
	}
	if len(voicedF0) == 0 {
		return frames
	}
	medF0 := medianFloat64(voicedF0)
	for i := range frames {
		if frames[i].voiced && frames[i].f0 > 0 && medF0 > 0 {
			frames[i].semitone = 12 * math.Log2(frames[i].f0/medF0)
		}
	}
	return frames
}

// mpmDetect implements McLeod & Wyvill's Normalized Square Difference Function
// key-maximum pitch estimator (matching ToneMirror src/core/mpm.ts).
func mpmDetect(frame, nsdf []float64, sampleRate, minLag, maxLag int) (f0, conf float64) {
	n := len(frame)
	for lag := 0; lag <= maxLag; lag++ {
		var corr, energy float64
		limit := n - lag
		for j := range limit {
			a, b := frame[j], frame[j+lag]
			corr += a * b
			energy += a*a + b*b
		}
		if energy > 0 {
			nsdf[lag] = 2 * corr / energy
		} else {
			nsdf[lag] = 0
		}
	}

	type keyMax struct {
		tau int
		val float64
	}
	var maxima []keyMax
	inPositive := false
	bestTau := -1
	bestVal := math.Inf(-1)
	for tau := 1; tau <= maxLag; tau++ {
		prev, cur := nsdf[tau-1], nsdf[tau]
		if prev <= 0 && cur > 0 {
			inPositive = true
			bestTau = -1
			bestVal = math.Inf(-1)
		}
		if inPositive {
			if cur > bestVal {
				bestVal = cur
				bestTau = tau
			}
			if prev > 0 && cur <= 0 {
				if bestTau >= minLag {
					maxima = append(maxima, keyMax{bestTau, bestVal})
				}
				inPositive = false
			}
		}
	}
	if inPositive && bestTau >= minLag {
		maxima = append(maxima, keyMax{bestTau, bestVal})
	}
	if len(maxima) == 0 {
		return 0, 0
	}
	globalMax := maxima[0].val
	for _, m := range maxima[1:] {
		if m.val > globalMax {
			globalMax = m.val
		}
	}
	if globalMax <= 0 {
		return 0, 0
	}
	threshold := prosodyMPMClarity * globalMax
	chosen := maxima[0]
	for _, m := range maxima {
		if m.val >= threshold {
			chosen = m
			break
		}
	}
	refinedTau, val := parabolicPeak(nsdf, chosen.tau, maxLag)
	if refinedTau <= 0 {
		return 0, 0
	}
	return float64(sampleRate) / refinedTau, math.Max(0, math.Min(1, val))
}

func parabolicPeak(nsdf []float64, tau, maxLag int) (float64, float64) {
	if tau <= 0 || tau >= maxLag {
		return float64(tau), nsdf[tau]
	}
	s0, s1, s2 := nsdf[tau-1], nsdf[tau], nsdf[tau+1]
	denom := 2 * (2*s1 - s2 - s0)
	if math.Abs(denom) < 1e-12 {
		return float64(tau), s1
	}
	shift := (s2 - s0) / denom
	if shift <= -1 || shift >= 1 {
		return float64(tau), s1
	}
	return float64(tau) + shift, s1 - 0.25*(s0-s2)*shift
}

func correctOctaveErrors(frames []pitchFrame) {
	orig := make([]float64, len(frames))
	for i, f := range frames {
		if f.voiced {
			orig[i] = f.f0
		}
	}
	const radius = 4
	const tol = 0.15
	var neighbors []float64
	for i := range frames {
		f0 := orig[i]
		if f0 <= 0 {
			continue
		}
		neighbors = neighbors[:0]
		lo, hi := max(0, i-radius), min(len(frames)-1, i+radius)
		for j := lo; j <= hi; j++ {
			if j != i && orig[j] > 0 {
				neighbors = append(neighbors, orig[j])
			}
		}
		if len(neighbors) < 2 {
			continue
		}
		med := medianFloat64(neighbors)
		logRatio := math.Log2(f0 / med)
		if math.Abs(logRatio-1) <= tol {
			frames[i].f0 = f0 / 2
		} else if math.Abs(logRatio+1) <= tol {
			frames[i].f0 = f0 * 2
		}
	}
}

func medianSmoothF0(frames []pitchFrame, window int) {
	if window <= 1 {
		return
	}
	radius := window / 2
	orig := make([]float64, len(frames))
	for i, f := range frames {
		if f.voiced {
			orig[i] = f.f0
		}
	}
	var vals []float64
	for i := range frames {
		if orig[i] <= 0 {
			continue
		}
		vals = vals[:0]
		lo, hi := max(0, i-radius), min(len(frames)-1, i+radius)
		for j := lo; j <= hi; j++ {
			if orig[j] > 0 {
				vals = append(vals, orig[j])
			}
		}
		frames[i].f0 = medianFloat64(vals)
	}
}

func medianFloat64(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]float64(nil), vals...)
	sort.Float64s(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 0 {
		return (cp[mid-1] + cp[mid]) / 2
	}
	return cp[mid]
}

func toDTWSamples(frames []pitchFrame) []dtwSample {
	var out []dtwSample
	for _, f := range frames {
		if !f.voiced || math.IsNaN(f.semitone) || math.IsInf(f.semitone, 0) {
			continue
		}
		// Only break the visual intonation stroke on a true pause (> 140 ms) so
		// brief unvoiced consonants (/t/, /s/, /k/) do not shatter the curve.
		gap := len(out) > 0 && f.time-out[len(out)-1].time > 0.14
		out = append(out, dtwSample{time: f.time, semitone: f.semitone, breakBefore: gap})
	}
	return out
}

func thinSamples(samples []dtwSample, limit int) []dtwSample {
	if len(samples) <= limit || limit < 2 {
		return samples
	}
	out := make([]dtwSample, 0, limit)
	prev := -1
	for i := range limit {
		idx := i * (len(samples) - 1) / (limit - 1)
		gap := false
		for j := prev + 1; j <= idx; j++ {
			if samples[j].breakBefore {
				gap = true
				break
			}
		}
		s := samples[idx]
		s.breakBefore = gap
		out = append(out, s)
		prev = idx
	}
	return out
}

func dtwAlignSemitones(ref, att []dtwSample) ([]dtwStep, float64) {
	n, m := len(ref), len(att)
	if n == 0 || m == 0 {
		return nil, 0
	}
	inf := math.Inf(1)
	above := make([]float64, m+1)
	row := make([]float64, m+1)
	for j := range above {
		above[j] = inf
	}
	above[0] = 0
	cameFrom := make([]uint8, n*m) // 0=diag, 1=up, 2=left

	for i := 1; i <= n; i++ {
		rv := ref[i-1].semitone
		row[0] = inf
		off := (i - 1) * m
		for j := 1; j <= m; j++ {
			diag := above[j-1]
			up := above[j]
			left := row[j-1]
			best := diag
			dir := uint8(0)
			if up < best {
				best = up
				dir = 1
			}
			if left < best {
				best = left
				dir = 2
			}
			row[j] = math.Abs(rv-att[j-1].semitone) + best
			cameFrom[off+j-1] = dir
		}
		above, row = row, above
	}
	totalCost := above[m]

	var rev []dtwStep
	i, j := n-1, m-1
	for i >= 0 && j >= 0 {
		rev = append(rev, dtwStep{refIdx: i, attIdx: j})
		if i == 0 && j == 0 {
			break
		}
		switch cameFrom[i*m+j] {
		case 0:
			i--
			j--
		case 1:
			i--
		default:
			j--
		}
	}
	for l, r := 0, len(rev)-1; l < r; l, r = l+1, r-1 {
		rev[l], rev[r] = rev[r], rev[l]
	}
	return rev, totalCost
}

func warpedOverlay(ref, att []dtwSample, path []dtwStep) []study.ProsodyPoint {
	if len(ref) == 0 || len(path) == 0 {
		return nil
	}
	t0 := ref[0].time
	span := ref[len(ref)-1].time - t0
	if span <= 0 {
		span = 1
	}
	var out []study.ProsodyPoint
	refIdx := -1
	prevAtt := -1
	var sum float64
	var count int
	breakBefore := false
	flush := func() {
		if count == 0 || refIdx < 0 {
			return
		}
		out = append(out, study.ProsodyPoint{
			T:            float32((ref[refIdx].time - t0) / span),
			OriginalSemi: float32(ref[refIdx].semitone),
			UserSemi:     float32(sum / float64(count)),
			BreakBefore:  breakBefore,
		})
	}
	for _, st := range path {
		refChanged := st.refIdx != refIdx
		gap := (refChanged && ref[st.refIdx].breakBefore) || (st.attIdx != prevAtt && att[st.attIdx].breakBefore)
		if refChanged || gap {
			flush()
			refIdx = st.refIdx
			sum = 0
			count = 0
			breakBefore = gap && len(out) > 0
		}
		sum += att[st.attIdx].semitone
		count++
		prevAtt = st.attIdx
	}
	flush()
	return out
}

func downsampleContour(pts []study.ProsodyPoint, maxPts int) []study.ProsodyPoint {
	if len(pts) <= maxPts || maxPts < 2 {
		return pts
	}
	out := make([]study.ProsodyPoint, 0, maxPts)
	prev := -1
	for i := range maxPts {
		idx := i * (len(pts) - 1) / (maxPts - 1)
		gap := false
		for j := prev + 1; j <= idx; j++ {
			if pts[j].BreakBefore {
				gap = true
				break
			}
		}
		p := pts[idx]
		p.BreakBefore = gap && len(out) > 0
		out = append(out, p)
		prev = idx
	}
	return out
}

func summarizePitchShape(ref, att []dtwSample, path []dtwStep) string {
	refRange := semitoneRange(ref)
	attRange := semitoneRange(att)
	if refRange >= 3.5 && attRange < refRange*0.55 {
		return "语调起伏比原声偏平，重读词可以再扬高一点"
	}
	// Check ending intonation (last quarter of the sentence).
	if len(ref) >= 8 && len(att) >= 8 {
		rSlope := ref[len(ref)-1].semitone - ref[len(ref)*3/4].semitone
		aSlope := att[len(att)-1].semitone - att[len(att)*3/4].semitone
		if rSlope > 2.0 && aSlope < 0.3 {
			return "句尾原声上扬，你的尾音偏平或偏降"
		}
		if rSlope < -2.0 && aSlope > -0.3 {
			return "句尾原声自然收降，你的尾音没有落下来"
		}
	}
	return ""
}

func semitoneRange(s []dtwSample) float64 {
	if len(s) < 2 {
		return 0
	}
	vals := make([]float64, len(s))
	for i, x := range s {
		vals[i] = x.semitone
	}
	sort.Float64s(vals)
	// Use 10th–90th percentile range so single-frame spikes don't skew it.
	lo := vals[len(vals)/10]
	hi := vals[len(vals)*9/10]
	return hi - lo
}

type wordSpan struct {
	start, end float64
}

func resolveWordSpans(words []string, timed []study.TimedWord, frames []pitchFrame) []wordSpan {
	if len(timed) == len(words) {
		out := make([]wordSpan, len(words))
		for i, tw := range timed {
			out[i] = wordSpan{start: tw.Start, end: tw.End}
		}
		return out
	}
	// Fallback: distribute proportionally by character length across the voiced
	// speech span so stress/prosody comparison still works without ONNX alignment.
	var firstT, lastT float64
	found := false
	for _, f := range frames {
		if f.rms >= prosodySilenceRMS*1.5 {
			if !found {
				firstT = f.time
				found = true
			}
			lastT = f.time
		}
	}
	if !found || lastT <= firstT {
		return nil
	}
	totalWeight := 0.0
	weights := make([]float64, len(words))
	for i, w := range words {
		weights[i] = float64(max(len(cleanToken(w)), 2))
		totalWeight += weights[i]
	}
	out := make([]wordSpan, len(words))
	cur := firstT
	span := lastT - firstT
	for i, wt := range weights {
		dur := span * wt / totalWeight
		out[i] = wordSpan{start: cur, end: cur + dur}
		cur += dur
	}
	return out
}

func wordProminence(spans []wordSpan, frames []pitchFrame) []float64 {
	if len(spans) == 0 || len(frames) == 0 {
		return nil
	}
	db := make([]float64, len(spans))
	semi := make([]float64, len(spans))
	hasSemi := make([]bool, len(spans))
	for i, sp := range spans {
		var rmsSum, semiSum float64
		var rmsN, semiN int
		for _, f := range frames {
			if f.time < sp.start || f.time > sp.end {
				continue
			}
			rmsSum += f.rms * f.rms
			rmsN++
			if f.voiced {
				semiSum += f.semitone
				semiN++
			}
		}
		if rmsN > 0 {
			r := math.Sqrt(rmsSum / float64(rmsN))
			if r < 1e-6 {
				r = 1e-6
			}
			db[i] = 20 * math.Log10(r)
		} else {
			db[i] = -60
		}
		if semiN > 0 {
			semi[i] = semiSum / float64(semiN)
			hasSemi[i] = true
		}
	}
	dbZ := zScores(db)
	semiZ := zScoresMasked(semi, hasSemi)
	out := make([]float64, len(spans))
	for i := range spans {
		if hasSemi[i] {
			out[i] = 0.6*dbZ[i] + 0.4*semiZ[i]
		} else {
			out[i] = dbZ[i]
		}
	}
	return out
}

func zScores(vals []float64) []float64 {
	n := float64(len(vals))
	if n == 0 {
		return nil
	}
	var sum float64
	for _, v := range vals {
		sum += v
	}
	mean := sum / n
	var vsum float64
	for _, v := range vals {
		d := v - mean
		vsum += d * d
	}
	sd := math.Sqrt(vsum / n)
	out := make([]float64, len(vals))
	if sd < 1e-6 {
		return out
	}
	for i, v := range vals {
		out[i] = (v - mean) / sd
	}
	return out
}

func zScoresMasked(vals []float64, mask []bool) []float64 {
	var sum, cnt float64
	for i, v := range vals {
		if mask[i] {
			sum += v
			cnt++
		}
	}
	out := make([]float64, len(vals))
	if cnt < 2 {
		return out
	}
	mean := sum / cnt
	var vsum float64
	for i, v := range vals {
		if mask[i] {
			d := v - mean
			vsum += d * d
		}
	}
	sd := math.Sqrt(vsum / cnt)
	if sd < 1e-6 {
		return out
	}
	for i, v := range vals {
		if mask[i] {
			out[i] = (v - mean) / sd
		}
	}
	return out
}

func compareWordStress(words []string, origSpans, userSpans []wordSpan, origFrames, userFrames []pitchFrame) []study.StressDiff {
	if len(origSpans) != len(words) || len(userSpans) != len(words) || len(words) < 3 {
		return nil
	}
	origP := wordProminence(origSpans, origFrames)
	userP := wordProminence(userSpans, userFrames)
	type cand struct {
		diff  study.StressDiff
		delta float64
	}
	var cands []cand
	for i, w := range words {
		clean := cleanToken(w)
		if len(clean) < 2 {
			continue
		}
		if origP[i] > 0.55 && userP[i] < -0.10 {
			cands = append(cands, cand{
				diff:  study.StressDiff{Word: strings.Trim(w, ",.;:?!\"'"), Direction: "missed"},
				delta: origP[i] - userP[i],
			})
		} else if origP[i] < -0.45 && userP[i] > 0.45 {
			cands = append(cands, cand{
				diff:  study.StressDiff{Word: strings.Trim(w, ",.;:?!\"'"), Direction: "over"},
				delta: userP[i] - origP[i],
			})
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].delta > cands[j].delta })
	if len(cands) > 3 {
		cands = cands[:3]
	}
	out := make([]study.StressDiff, len(cands))
	for i, c := range cands {
		out[i] = c.diff
	}
	return out
}

var vowelPhones = map[string]bool{
	"AA": true, "AE": true, "AH": true, "AO": true, "AW": true, "AY": true,
	"EH": true, "ER": true, "EY": true, "IH": true, "IY": true, "OW": true,
	"OY": true, "UH": true, "UW": true,
}

func linkingRule(w1, w2 string) string {
	t1 := strings.TrimSpace(w1)
	if t1 == "" || strings.ContainsAny(t1[len(t1)-1:], ",.;:?!—") {
		return ""
	}
	p1 := WordPhones(w1)
	p2 := WordPhones(w2)
	if len(p1) == 0 || len(p2) == 0 {
		return ""
	}
	last := p1[len(p1)-1]
	first := p2[0]
	if !vowelPhones[last] && vowelPhones[first] {
		return "cv"
	}
	if !vowelPhones[last] && last == first {
		return "same"
	}
	return ""
}

func measureBoundaryGapMS(a, b wordSpan, frames []pitchFrame) int {
	gap := b.start - a.end
	if gap > 0.02 {
		return int(math.Round(gap * 1000))
	}
	// Even if word spans touch, check for a silent energy valley right at the boundary.
	winStart := a.end - 0.03
	winEnd := b.start + 0.03
	if winEnd <= winStart {
		return 0
	}
	var quiet int
	for _, f := range frames {
		if f.time >= winStart && f.time <= winEnd && f.rms < prosodySilenceRMS*1.5 {
			quiet++
		}
	}
	return int(math.Round(float64(quiet) * prosodyHopSec * 1000))
}

func compareWordLinking(words []string, origSpans, userSpans []wordSpan, origFrames, userFrames []pitchFrame) []study.LinkingDiff {
	if len(origSpans) != len(words) || len(userSpans) != len(words) || len(words) < 2 {
		return nil
	}
	type cand struct {
		diff  study.LinkingDiff
		delta int
	}
	var cands []cand
	for i := 0; i < len(words)-1; i++ {
		rule := linkingRule(words[i], words[i+1])
		if rule == "" {
			continue
		}
		origGap := measureBoundaryGapMS(origSpans[i], origSpans[i+1], origFrames)
		userGap := measureBoundaryGapMS(userSpans[i], userSpans[i+1], userFrames)
		// Original linked smoothly (< 65 ms) while user inserted a break (>= 100 ms).
		if origGap < 65 && userGap >= 100 && userGap-origGap >= 60 {
			w1 := strings.Trim(words[i], ",.;:?!\"'")
			w2 := strings.Trim(words[i+1], ",.;:?!\"'")
			cands = append(cands, cand{
				diff: study.LinkingDiff{
					Pair:      w1 + " ‿ " + w2,
					Rule:      rule,
					OrigGapMS: origGap,
					UserGapMS: userGap,
				},
				delta: userGap - origGap,
			})
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].delta > cands[j].delta })
	if len(cands) > 3 {
		cands = cands[:3]
	}
	out := make([]study.LinkingDiff, len(cands))
	for i, c := range cands {
		out[i] = c.diff
	}
	return out
}
