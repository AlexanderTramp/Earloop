package study

import (
	"unicode"
	"unicode/utf8"
)

// SpokenWordSpans gives the byte ranges shared by the playback clock and
// both subtitle views, including numbers that have no dictionary entry.
func SpokenWordSpans(text string) [][]int {
	return listeningWords.FindAllStringIndex(text, -1)
}

// SpokenWordIndex estimates which word of a sentence is being read at pos.
// Imported subtitles carry sentence timing, not word timing, so the sentence's
// span is shared by its words in proportion to their length. It returns -1
// outside the sentence or when it has no words.
func SpokenWordIndex(text string, start, end, pos float64) int {
	if end <= start || pos < start || pos >= end {
		return -1
	}
	spans := SpokenWordSpans(text)
	if len(spans) == 0 {
		return -1
	}
	times := estimatedWordTimes(text, spans, start, end)
	return wordIndexAt(times, start, end, pos)
}

// SpokenWordIndexForSegment returns the word index being read at pos, using
// persisted word timestamps when available and falling back to proportional
// estimation otherwise.
func SpokenWordIndexForSegment(seg Segment, pos float64) int {
	if seg.End <= seg.Start || pos < seg.Start || pos >= seg.End {
		return -1
	}
	times, _ := AlignWordSpans(seg)
	if len(times) == 0 {
		return -1
	}
	return wordIndexAt(times, seg.Start, seg.End, pos)
}

// WordSpanRange returns the [start, end] playback range covering the inclusive
// word span indices [from..to] of seg. exact is true when persisted word-level
// timestamps were used.
func WordSpanRange(seg Segment, from, to int) (start, end float64, exact bool) {
	times, ok := AlignWordSpans(seg)
	if len(times) == 0 {
		return seg.Start, seg.End, false
	}
	if from > to {
		from, to = to, from
	}
	from = max(0, min(from, len(times)-1))
	to = max(0, min(to, len(times)-1))
	start = max(seg.Start, times[from][0])
	end = min(seg.End, max(times[to][1], start+0.05))
	return start, end, ok
}

// AlignWordSpans returns [start, end] times for each word span in
// SpokenWordSpans(seg.Text). When seg.Words aligns well with the spans, exact
// is true; otherwise proportional character-length times are returned.
func AlignWordSpans(seg Segment) (times [][2]float64, exact bool) {
	spans := SpokenWordSpans(seg.Text)
	if len(spans) == 0 || seg.End <= seg.Start {
		return nil, false
	}
	if len(seg.Words) > 0 {
		if aligned, ok := matchPersistedWords(seg, spans); ok {
			return aligned, true
		}
	}
	return estimatedWordTimes(seg.Text, spans, seg.Start, seg.End), false
}

func estimatedWordTimes(text string, spans [][]int, start, end float64) [][2]float64 {
	weight := func(span []int) float64 {
		word := text[span[0]:span[1]]
		n := utf8.RuneCountInString(word)
		// A digit sounds like a whole word. Give it time to be seen.
		if first, _ := utf8.DecodeRuneInString(word); unicode.IsDigit(first) {
			n = max(n, 4)
		}
		return float64(n)
	}
	var total float64
	for _, span := range spans {
		total += weight(span)
	}
	dur := end - start
	out := make([][2]float64, len(spans))
	elapsed := 0.0
	for i, span := range spans {
		w := weight(span)
		ws := start + elapsed/total*dur
		elapsed += w
		we := start + elapsed/total*dur
		out[i] = [2]float64{ws, we}
	}
	return out
}

func matchPersistedWords(seg Segment, spans [][]int) ([][2]float64, bool) {
	normWords := make([]string, len(seg.Words))
	for i, w := range seg.Words {
		normWords[i] = normalizeWord(w.Text)
	}
	out := make([][2]float64, len(spans))
	matched := make([]bool, len(spans))
	hits := 0
	wi := 0
	for si, span := range spans {
		target := normalizeWord(seg.Text[span[0]:span[1]])
		if target == "" {
			continue
		}
		limit := min(len(seg.Words), wi+4)
		for k := wi; k < limit; k++ {
			if normWords[k] == target {
				ws := max(seg.Start, min(seg.End, seg.Words[k].Start))
				we := max(ws, min(seg.End, seg.Words[k].End))
				out[si] = [2]float64{ws, we}
				matched[si] = true
				hits++
				wi = k + 1
				break
			}
		}
	}
	if hits == 0 || hits*5 < len(spans)*3 {
		return nil, false
	}
	// Interpolate any unmatched spans between their matched neighbours.
	for i := 0; i < len(spans); {
		if matched[i] {
			i++
			continue
		}
		j := i
		for j < len(spans) && !matched[j] {
			j++
		}
		left := seg.Start
		if i > 0 {
			left = out[i-1][1]
		}
		right := seg.End
		if j < len(spans) {
			right = out[j][0]
		}
		if right < left {
			right = left
		}
		step := (right - left) / float64(j-i)
		for k := i; k < j; k++ {
			ws := left + float64(k-i)*step
			out[k] = [2]float64{ws, ws + step}
		}
		i = j
	}
	if wordTimesCollapsed(out, seg.Start, seg.End) {
		return nil, false
	}
	return out, true
}

// wordTimesCollapsed reports whether word timestamps collapsed onto zero-length
// points (for example, when speech recognition drifted ahead of an official
// sentence start across music or silence and got clamped to seg.Start).
func wordTimesCollapsed(times [][2]float64, start, end float64) bool {
	if len(times) < 2 {
		return false
	}
	const minWordDur = 0.001
	zeroCount := 0
	leadingZero := 0
	inLeading := true
	for _, t := range times {
		if t[1]-t[0] <= minWordDur {
			zeroCount++
			if inLeading {
				leadingZero++
			}
		} else {
			inLeading = false
		}
	}
	if leadingZero >= 2 {
		return true
	}
	if len(times) >= 3 && zeroCount*3 >= len(times) {
		return true
	}
	covered := times[len(times)-1][1] - times[0][0]
	if end-start > 0.5 && covered < 0.05 {
		return true
	}
	return false
}

func wordIndexAt(times [][2]float64, start, end, pos float64) int {
	if end <= start || pos < start || pos >= end || len(times) == 0 {
		return -1
	}
	last := 0
	for i, t := range times {
		if pos < t[0] {
			return last
		}
		if pos < t[1] {
			return i
		}
		last = i
	}
	return len(times) - 1
}
