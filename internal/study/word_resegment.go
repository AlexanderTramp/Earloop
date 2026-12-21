package study

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TimeSpan is a contiguous [Start, End] stretch of media in seconds.
type TimeSpan struct {
	Start, End float64
}

// SpeechSpans groups subtitle segments into contiguous stretches, breaking
// whenever the gap between neighbouring segments is at least gapThreshold
// seconds (so long music breaks or silent intros are skipped). Each span is
// padded on both sides by up to pad seconds without going negative or
// overlapping a neighbour.
func SpeechSpans(segments []Segment, gapThreshold, pad float64) []TimeSpan {
	if gapThreshold < 0 {
		gapThreshold = 0
	}
	if pad < 0 {
		pad = 0
	}
	var raw []TimeSpan
	for _, s := range segments {
		if s.End <= s.Start {
			continue
		}
		raw = append(raw, TimeSpan{Start: s.Start, End: s.End})
	}
	if len(raw) == 0 {
		return nil
	}
	sort.SliceStable(raw, func(i, j int) bool { return raw[i].Start < raw[j].Start })
	var merged []TimeSpan
	for _, r := range raw {
		if len(merged) == 0 || r.Start-merged[len(merged)-1].End >= gapThreshold {
			merged = append(merged, r)
		} else if r.End > merged[len(merged)-1].End {
			merged[len(merged)-1].End = r.End
		}
	}
	out := make([]TimeSpan, len(merged))
	for i, sp := range merged {
		leftPad := min(pad, sp.Start)
		rightPad := pad
		if i > 0 {
			leftPad = min(leftPad, (sp.Start-merged[i-1].End)/2)
		}
		if i+1 < len(merged) {
			rightPad = min(rightPad, (merged[i+1].Start-sp.End)/2)
		}
		out[i] = TimeSpan{
			Start: max(0, sp.Start-leftPad),
			End:   sp.End + max(0, rightPad),
		}
	}
	return out
}

// ErrWordAlignment means the recognised words matched too little of the
// transcript to be trusted as a timing reference.
var ErrWordAlignment = errors.New("语音识别结果与字幕对不上，无法据此断句")

const (
	// alignWindowSeconds widens each subtitle's time range when looking for
	// the recognised words that belong to it.
	alignWindowSeconds = 1.5
	// minAlignedShare is the share of transcript words that must be found in
	// the recognised speech for the alignment to count.
	minAlignedShare = 0.5
	// pauseBreakSeconds is a silence long enough to end a sentence even when
	// no punctuation marks it.
	pauseBreakSeconds = 1.0
	// maxSentenceWords bounds a sentence; longer ones are cut at their
	// longest pause.
	maxSentenceWords = 36
	// minPartWords is the fewest words a bounded cut may leave on a side.
	minPartWords = 6
	// minSentenceSeconds keeps a rebuilt sentence playable.
	minSentenceSeconds = 0.1
)

// abbreviations end in a period without ending a sentence.
var abbreviations = map[string]bool{
	"mr.": true, "mrs.": true, "ms.": true, "dr.": true, "st.": true, "vs.": true,
	"prof.": true, "sr.": true, "jr.": true, "etc.": true, "u.s.": true, "e.g.": true, "i.e.": true,
}

// wordToken is one whitespace-separated word of the transcript with the time
// it was said at.
type wordToken struct {
	text       string
	norm       string
	start, end float64
	seg        int
	firstOfSeg bool
	lastOfSeg  bool
	matched    bool
	terminal   bool
}

// ResegmentByWords rebuilds the sentences of a transcript from when its words
// were really said. heard is a speech recogniser's word-by-word timing of the
// same audio. The transcript's own words and punctuation are kept; a sentence
// ends at sentence-final punctuation or a long pause, so blocks that were cut
// mid-sentence are merged and blocks that hold several sentences are split.
//
// ResegmentByWords builds sentences from source using recognised word times.
//
// A sentence made of whole source blocks keeps their identity, times and
// translation. A sentence that cuts into a block gets times from the words and
// no translation. oldToNew maps every source ID to the sentence its first word
// ended up in.
func ResegmentByWords(source []Segment, heard []TimedWord) (segments []Segment, oldToNew map[string]string, err error) {
	tokens := tokenizeSegments(source)
	if len(tokens) == 0 {
		return nil, nil, ErrWordAlignment
	}
	heard = sortedWords(heard)
	if alignTokens(tokens, source, heard) < int(float64(len(tokens))*minAlignedShare) {
		return nil, nil, ErrWordAlignment
	}
	interpolateTimes(tokens, source)
	chunks := boundChunks(tokens, sentenceChunks(tokens))
	return buildSentences(source, tokens, chunks)
}

// AlignWordsOntoSegments populates Segment.Words on segments that do not have
// word-level timestamps yet, preserving every segment's text, ID, boundaries,
// translation and metadata unchanged. It returns the number of segments filled.
func AlignWordsOntoSegments(segments []Segment, heard []TimedWord) (filled int, err error) {
	tokens := tokenizeSegments(segments)
	if len(tokens) == 0 {
		return 0, ErrWordAlignment
	}
	heard = sortedWords(heard)
	if alignTokens(tokens, segments, heard) < int(float64(len(tokens))*minAlignedShare) {
		return 0, ErrWordAlignment
	}
	interpolateTimes(tokens, segments)
	grouped := make([][]TimedWord, len(segments))
	spans := make([][][2]float64, len(segments))
	matchedCount := make([]int, len(segments))
	totalCount := make([]int, len(segments))
	for _, tok := range tokens {
		totalCount[tok.seg]++
		if tok.matched {
			matchedCount[tok.seg]++
		}
		start := max(segments[tok.seg].Start, min(segments[tok.seg].End, tok.start))
		end := max(start, min(segments[tok.seg].End, tok.end))
		grouped[tok.seg] = append(grouped[tok.seg], TimedWord{Text: tok.text, Start: start, End: end})
		spans[tok.seg] = append(spans[tok.seg], [2]float64{start, end})
	}
	for i := range segments {
		if len(segments[i].Words) != 0 || len(grouped[i]) == 0 {
			continue
		}
		// Skip segments where recognition matched too few words or collapsed
		// timestamps onto zero-duration points (e.g. drift across music).
		if matchedCount[i] == 0 || matchedCount[i]*5 < totalCount[i]*3 {
			continue
		}
		if wordTimesCollapsed(spans[i], segments[i].Start, segments[i].End) {
			continue
		}
		segments[i].Words = grouped[i]
		filled++
	}
	return filled, nil
}

func tokenizeSegments(source []Segment) []wordToken {
	var tokens []wordToken
	for si, segment := range source {
		fields := strings.Fields(segment.Text)
		for i, field := range fields {
			tokens = append(tokens, wordToken{
				text: field, norm: normalizeWord(field), seg: si,
				firstOfSeg: i == 0, lastOfSeg: i == len(fields)-1,
				terminal: endsSentence(field),
			})
		}
	}
	return tokens
}

func sortedWords(heard []TimedWord) []TimedWord {
	words := make([]TimedWord, 0, len(heard))
	for _, w := range heard {
		if strings.TrimSpace(w.Text) != "" {
			w.Text = strings.TrimSpace(w.Text)
			words = append(words, w)
		}
	}
	sort.SliceStable(words, func(i, j int) bool { return words[i].Start < words[j].Start })
	return words
}

// normalizeWord lower-cases a word and keeps only letters, digits and
// apostrophes, so "Don’t," and "don't" compare equal.
func normalizeWord(word string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(word) {
		switch {
		case r == '’':
			b.WriteByte('\'')
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'':
			b.WriteRune(r)
		}
	}
	return b.String()
}

// endsSentence reports whether a word closes a sentence: it ends in . ? or !,
// ignoring closing quotes and brackets, and is neither an abbreviation, an
// initial nor an ellipsis.
func endsSentence(word string) bool {
	trimmed := strings.TrimRight(word, `"'”’)]}`)
	if trimmed == "" {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(trimmed)
	switch last {
	case '?', '!', '？', '！':
		return true
	case '.', '。':
	default:
		return false
	}
	if strings.HasSuffix(trimmed, "..") || strings.HasSuffix(trimmed, "…") {
		return false
	}
	lower := strings.ToLower(trimmed)
	if abbreviations[lower] {
		return false
	}
	// A single capital with a period is an initial, as in "J. K. Rowling".
	if utf8.RuneCountInString(trimmed) == 2 && unicode.IsUpper([]rune(trimmed)[0]) {
		return false
	}
	return true
}

// alignTokens gives each transcript word the time of the recognised word it
// matches, block by block, and returns how many words matched. Matching is
// limited to the recognised words near the block's own time, which keeps the
// work small and stops a repeated phrase from matching somewhere far away.
func alignTokens(tokens []wordToken, source []Segment, heard []TimedWord) int {
	matched := 0
	first := 0
	for si, segment := range source {
		last := first
		for last < len(tokens) && tokens[last].seg == si {
			last++
		}
		own := tokens[first:last]
		lo, hi := segment.Start-alignWindowSeconds, segment.End+alignWindowSeconds
		from := sort.Search(len(heard), func(i int) bool { return heard[i].Start >= lo })
		to := from
		for to < len(heard) && heard[to].Start <= hi {
			to++
		}
		matched += matchBlock(own, heard[from:to])
		first = last
	}
	return matched
}

// matchBlock aligns one block's words with a window of recognised words by
// longest common subsequence of their normalised forms.
func matchBlock(own []wordToken, window []TimedWord) int {
	if len(own) == 0 || len(window) == 0 {
		return 0
	}
	norms := make([]string, len(window))
	for i, w := range window {
		norms[i] = normalizeWord(w.Text)
	}
	n, m := len(own), len(window)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			switch {
			case own[i].norm != "" && own[i].norm == norms[j]:
				lcs[i][j] = lcs[i+1][j+1] + 1
			case lcs[i+1][j] >= lcs[i][j+1]:
				lcs[i][j] = lcs[i+1][j]
			default:
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}
	count := 0
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case own[i].norm != "" && own[i].norm == norms[j]:
			own[i].start, own[i].end, own[i].matched = window[j].Start, window[j].End, true
			own[i].terminal = own[i].terminal || endsSentence(window[j].Text)
			count++
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			i++
		default:
			j++
		}
	}
	return count
}

// interpolateTimes times the words that found no match by spreading them over
// the gap between their matched neighbours (or the block's edge), weighted by
// length, and makes the times of the whole transcript non-decreasing.
func interpolateTimes(tokens []wordToken, source []Segment) {
	for i := 0; i < len(tokens); {
		if tokens[i].matched {
			i++
			continue
		}
		j := i
		for j < len(tokens) && !tokens[j].matched && tokens[j].seg == tokens[i].seg {
			j++
		}
		segment := source[tokens[i].seg]
		from, to := segment.Start, segment.End
		if i > 0 && tokens[i-1].seg == tokens[i].seg {
			from = tokens[i-1].end
		}
		if j < len(tokens) && tokens[j].seg == tokens[i].seg {
			to = tokens[j].start
		}
		if to < from {
			to = from
		}
		total := 0
		for k := i; k < j; k++ {
			total += max(utf8.RuneCountInString(tokens[k].text), 1)
		}
		at := from
		for k := i; k < j; k++ {
			share := (to - from) * float64(max(utf8.RuneCountInString(tokens[k].text), 1)) / float64(total)
			tokens[k].start, tokens[k].end = at, at+share
			at += share
		}
		i = j
	}
	for i := range tokens {
		if i > 0 && tokens[i].start < tokens[i-1].start {
			tokens[i].start = tokens[i-1].start
		}
		if tokens[i].end < tokens[i].start {
			tokens[i].end = tokens[i].start
		}
	}
}

// sentenceChunks cuts the words into sentences after sentence-final
// punctuation, or after a long pause that follows at least two words.
func sentenceChunks(tokens []wordToken) [][2]int {
	var chunks [][2]int
	start := 0
	for i := 0; i < len(tokens)-1; i++ {
		gap := tokens[i+1].start - tokens[i].end
		if tokens[i].terminal || (gap >= pauseBreakSeconds && i-start >= 1) {
			chunks = append(chunks, [2]int{start, i})
			start = i + 1
		}
	}
	return append(chunks, [2]int{start, len(tokens) - 1})
}

// boundChunks cuts sentences longer than maxSentenceWords at their longest
// pause, preferring a place after a comma.
func boundChunks(tokens []wordToken, chunks [][2]int) [][2]int {
	var out [][2]int
	for _, chunk := range chunks {
		out = append(out, splitLong(tokens, chunk)...)
	}
	return out
}

func splitLong(tokens []wordToken, chunk [2]int) [][2]int {
	size := chunk[1] - chunk[0] + 1
	if size <= maxSentenceWords {
		return [][2]int{chunk}
	}
	best, bestScore := -1, -1.0
	for i := chunk[0] + minPartWords - 1; i <= chunk[1]-minPartWords; i++ {
		score := tokens[i+1].start - tokens[i].end
		if strings.HasSuffix(tokens[i].text, ",") {
			score += 0.3
		}
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	if best < 0 {
		return [][2]int{chunk}
	}
	return append(splitLong(tokens, [2]int{chunk[0], best}), splitLong(tokens, [2]int{best + 1, chunk[1]})...)
}

// buildSentences turns word ranges into segments. A range of whole source
// blocks is merged from them, so it keeps their identity and translation; any
// other range is built from its words.
func buildSentences(source []Segment, tokens []wordToken, chunks [][2]int) ([]Segment, map[string]string, error) {
	segments := make([]Segment, 0, len(chunks))
	exact := make([]bool, 0, len(chunks))
	chunkOf := make(map[int]int, len(source))
	cutsIn := make(map[int]int)
	for ci, chunk := range chunks {
		a, b := tokens[chunk[0]], tokens[chunk[1]]
		for i := chunk[0]; i <= chunk[1]; i++ {
			if tokens[i].firstOfSeg {
				chunkOf[tokens[i].seg] = ci
			}
		}
		segWords := make([]TimedWord, 0, chunk[1]-chunk[0]+1)
		for i := chunk[0]; i <= chunk[1]; i++ {
			segWords = append(segWords, TimedWord{Text: tokens[i].text, Start: tokens[i].start, End: max(tokens[i].end, tokens[i].start)})
		}
		if a.firstOfSeg && b.lastOfSeg {
			merged := MergeSegmentRange(source, a.seg, b.seg)
			merged.Words = segWords
			segments = append(segments, merged)
			exact = append(exact, true)
			continue
		}
		words := make([]string, 0, chunk[1]-chunk[0]+1)
		for i := chunk[0]; i <= chunk[1]; i++ {
			words = append(words, tokens[i].text)
		}
		id := source[a.seg].ID
		if !a.firstOfSeg {
			cutsIn[a.seg]++
			id = fmt.Sprintf("%s-w%d", id, cutsIn[a.seg])
		}
		segments = append(segments, Segment{
			ID: id, Start: a.start, End: max(b.end, a.start+minSentenceSeconds),
			Text: strings.Join(words, " "), Speaker: source[a.seg].Speaker,
			Words: segWords,
		})
		exact = append(exact, false)
	}
	settleOverlaps(segments, exact)
	oldToNew := make(map[string]string, len(source))
	for si, segment := range source {
		if ci, ok := chunkOf[si]; ok {
			oldToNew[segment.ID] = segments[ci].ID
		}
	}
	return segments, oldToNew, nil
}

// settleOverlaps removes overlap between neighbouring sentences by moving the
// edge of whichever one was rebuilt from words, never an original block's time.
func settleOverlaps(segments []Segment, exact []bool) {
	for i := 0; i+1 < len(segments); i++ {
		if segments[i].End <= segments[i+1].Start {
			continue
		}
		switch {
		case !exact[i]:
			segments[i].End = max(segments[i+1].Start, segments[i].Start+minSentenceSeconds)
		case !exact[i+1]:
			segments[i+1].Start = min(segments[i].End, segments[i+1].End-minSentenceSeconds)
		}
	}
}

// SentencesFromWords builds sentences from recognised words alone, for audio
// that has no transcript yet. Sentences end where ResegmentByWords would end
// them: at sentence-final punctuation or a long pause. final says the words
// reach the end of the audio. When they do not, the last sentence may be cut
// off, so an unfinished one is held back: restart is the time its first word
// was said at, where the next stretch of audio has to begin, and held is true.
func SentencesFromWords(heard []TimedWord, final bool) (sentences []Segment, restart float64, held bool) {
	words := sortedWords(heard)
	if len(words) == 0 {
		return nil, 0, false
	}
	tokens := make([]wordToken, len(words))
	for i, w := range words {
		tokens[i] = wordToken{text: w.Text, start: w.Start, end: max(w.End, w.Start), terminal: endsSentence(w.Text)}
	}
	chunks := boundChunks(tokens, sentenceChunks(tokens))
	if last := chunks[len(chunks)-1]; !final && len(chunks) > 1 && !tokens[last[1]].terminal {
		chunks, restart, held = chunks[:len(chunks)-1], tokens[last[0]].start, true
	}
	for _, chunk := range chunks {
		texts := make([]string, 0, chunk[1]-chunk[0]+1)
		segWords := make([]TimedWord, 0, chunk[1]-chunk[0]+1)
		for i := chunk[0]; i <= chunk[1]; i++ {
			texts = append(texts, tokens[i].text)
			segWords = append(segWords, TimedWord{Text: tokens[i].text, Start: tokens[i].start, End: tokens[i].end})
		}
		a, b := tokens[chunk[0]], tokens[chunk[1]]
		sentences = append(sentences, Segment{
			Start: a.start, End: max(b.end, a.start+minSentenceSeconds),
			Text: joinTokens(texts), Words: segWords,
		})
	}
	return sentences, restart, held
}

// joinTokens joins recognised word tokens: Latin words keep a space, while
// Chinese words and punctuation are written together without one.
func joinTokens(words []string) string {
	var b strings.Builder
	for i, word := range words {
		if i > 0 && needsTokenSpace(words[i-1], word) {
			b.WriteByte(' ')
		}
		b.WriteString(word)
	}
	return b.String()
}

func needsTokenSpace(left, right string) bool {
	l, _ := utf8.DecodeLastRuneInString(left)
	r, _ := utf8.DecodeRuneInString(right)
	return !isCJK(l) && !isCJK(r)
}

func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) || strings.ContainsRune("，。！？；：、（）【】《》「」『』…—“”‘’", r)
}

// FormatSRT writes segments as an SRT file.
func FormatSRT(segments []Segment) []byte {
	var b strings.Builder
	for i, s := range segments {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, srtClock(s.Start), srtClock(s.End), s.Text)
	}
	return []byte(b.String())
}
