// Package study owns transcript identity, navigation and deterministic dictation
// grading. It has no dependency on a UI, media engine or AI provider.
package study

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

type Segment struct {
	ID          string        `json:"id"`
	Start       float64       `json:"start"`
	End         float64       `json:"end"`
	Text        string        `json:"text"`
	Translation string        `json:"translation,omitempty"`
	Highlights  []string      `json:"highlights,omitempty"`
	Speaker     string        `json:"speaker,omitempty"`
	SourceCues  []SubtitleCue `json:"sourceCues,omitempty"`
	Words       []TimedWord   `json:"words,omitempty"`
}

// AttachWords copies word-level timestamps from src onto matching segments in
// dst (paired in order by timestamp and text) when dst has no words yet.
func AttachWords(dst, src []Segment) {
	if len(dst) == 0 || len(src) == 0 {
		return
	}
	j := 0
	for i := range dst {
		if len(dst[i].Words) > 0 {
			continue
		}
		for k := j; k < len(src); k++ {
			if len(src[k].Words) == 0 {
				continue
			}
			if src[k].Text == dst[i].Text && math.Abs(src[k].Start-dst[i].Start) < 0.05 {
				dst[i].Words = append([]TimedWord(nil), src[k].Words...)
				j = k + 1
				break
			}
		}
	}
}

// SubtitleCue preserves the raw parser's cue identity and content after grouping.
type SubtitleCue struct {
	ID          string  `json:"id"`
	Start       float64 `json:"start"`
	End         float64 `json:"end"`
	Text        string  `json:"text"`
	Translation string  `json:"translation,omitempty"`
	Speaker     string  `json:"speaker,omitempty"`
}

type Episode struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	MediaPath     string `json:"mediaPath"`
	MediaSize     int64  `json:"mediaSize,omitempty"`
	MediaModified int64  `json:"mediaModified,omitempty"`
	Source        string `json:"source,omitempty"`
	// SourceURL is where the media was downloaded from, so that it can be
	// downloaded again when the file is lost.
	SourceURL string `json:"sourceUrl,omitempty"`
	// SubtitleSource says where the transcript came from, such as an official
	// subtitle file or speech recognition.
	SubtitleSource    string    `json:"subtitleSource,omitempty"`
	TranscriptVersion string    `json:"transcriptVersion"`
	Segments          []Segment `json:"segments"`
	// Pending is set while speech recognition is still adding sentences to
	// the transcript, and nil once it has covered the whole media.
	Pending *Pending `json:"pending,omitempty"`
}

// Pending is how far speech recognition has got through an episode.
type Pending struct {
	// Done and Total are seconds of media; Total is 0 when the length is not
	// known.
	Done  float64 `json:"done"`
	Total float64 `json:"total,omitempty"`
	// Language is the spoken language the recogniser was told.
	Language string `json:"language"`
	// Skipped are the stretches before Done that recognition left for later
	// because the learner jumped ahead: they are filled in once the tail has
	// been reached. Reached says the recogniser got to the end of the media.
	Skipped []Span `json:"skipped,omitempty"`
	Reached bool   `json:"reached,omitempty"`
}

// RecognizedVersion is the transcript version of an episode that speech
// recognition is writing. It does not depend on the sentences, which keep
// arriving, so progress and bookmarks stay bound to the episode meanwhile.
func RecognizedVersion(episodeID string) string {
	return Digest([]byte("recognized|" + episodeID))
}

type Mode string

const (
	Watch     Mode = "watch"
	Dictation Mode = "dictation"
	Shadow    Mode = "shadow"
)

type Session struct {
	SegmentID    string                  `json:"segmentId"`
	Position     float64                 `json:"position"`
	Mode         Mode                    `json:"mode"`
	Rate         float64                 `json:"rate"`
	Loop         bool                    `json:"loop"`
	Drafts       map[string]string       `json:"drafts,omitempty"`
	FillAttempts map[string]*FillAttempt `json:"fillAttempts,omitempty"`
	WordAttempts map[string]*FillAttempt `json:"wordAttempts,omitempty"`
	// Round is the short run of sentences being practised, or the last one
	// finished; nil when the learner practises freely.
	Round *Round `json:"round,omitempty"`
	// Rounds counts the rounds finished and Finishes the times the learner
	// went through the whole episode; the two are kept apart.
	Rounds   int `json:"rounds,omitempty"`
	Finishes int `json:"finishes,omitempty"`
	// Opened is set once the learner has opened the episode on the study page.
	Opened bool `json:"opened,omitempty"`
}

func Digest(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

var tags = regexp.MustCompile(`<[^>]*>`)
var blankLines = regexp.MustCompile(`\n[ \t]*\n+`)

// ParseSubtitles reads SRT, WebVTT and TTML without changing cue timing. Segment IDs
// include the source version, so saved practice never silently changes meaning.
func ParseSubtitles(data []byte) ([]Segment, string, error) {
	version := Digest(data)
	segments, err := parseCues(data, version, 0, false)
	if err != nil {
		return nil, "", err
	}
	if len(segments) == 0 {
		return nil, "", fmt.Errorf("没有找到有效字幕，请选择 SRT 或 VTT 文件")
	}
	return segments, version, nil
}

// ParseChunk reads the next part of a transcript that is still being written.
// The sentences get the given version, and their numbering goes on from
// firstIndex, the number of sentences before them, so a sentence keeps its ID
// whatever comes after it. A part without speech has no sentences, and that is
// no error.
func ParseChunk(data []byte, version string, firstIndex int) ([]Segment, error) {
	// A recogniser can timestamp a cue with no length. Repair it rather than
	// lose the whole piece of transcript it came in.
	return parseCues(data, version, firstIndex, true)
}

// minSegmentSeconds is the length given to a cue whose own end is not after
// its start. It keeps the recogniser's text and makes the sentence playable.
const minSegmentSeconds float64 = 0.1

// parseCues reads the cues of an SRT or WebVTT file as sentences, in time order.
// repair gives a zero-length or inverted cue a short duration; without it the
// file is rejected, as a picked subtitle with broken timing is worth telling
// the learner about.
func parseCues(data []byte, version string, firstIndex int, repair bool) ([]Segment, error) {
	if len(data) > 8<<20 {
		return nil, fmt.Errorf("字幕文件超过 8 MB")
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	switch {
	case isTTML(text):
		text = ttmlToSRT(text)
	case isLRC(text):
		text = lrcToSRT(text)
	}
	var segments []Segment
	for _, block := range blankLines.Split(strings.TrimSpace(text), -1) {
		lines := strings.Split(block, "\n")
		if len(lines) == 0 {
			continue
		}
		first := strings.TrimSpace(lines[0])
		if strings.HasPrefix(first, "NOTE") || first == "STYLE" || first == "REGION" {
			continue
		}
		ti := slices.IndexFunc(lines, func(s string) bool { return strings.Contains(s, "-->") })
		if ti < 0 {
			continue
		}
		times := strings.SplitN(lines[ti], "-->", 2)
		endFields := strings.Fields(times[1])
		if len(endFields) == 0 {
			return nil, fmt.Errorf("字幕结束时间缺失")
		}
		start, err := parseTime(strings.TrimSpace(times[0]))
		if err != nil {
			return nil, err
		}
		end, err := parseTime(endFields[0])
		if err != nil {
			return nil, err
		}
		if end <= start {
			if !repair {
				return nil, fmt.Errorf("字幕 %.2f 秒处的结束时间必须大于开始时间", start)
			}
			end = start + minSegmentSeconds
		}
		var original, translation []string
		speaker := subtitleVoice(lines[ti+1:])
		for _, line := range lines[ti+1:] {
			line = strings.TrimSpace(html.UnescapeString(tags.ReplaceAllString(line, "")))
			if line == "" {
				continue
			}
			if strings.ContainsFunc(line, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
				translation = append(translation, line)
			} else {
				original = append(original, line)
			}
		}
		if len(original) == 0 {
			original, translation = translation, nil
		}
		body := strings.Join(original, " ")
		if body == "" {
			continue
		}
		id := Digest([]byte(fmt.Sprintf("%s|%d|%.3f|%.3f|%s", version, firstIndex+len(segments), start, end, body)))[:24]
		segments = append(segments, Segment{ID: id, Start: start, End: end, Text: body, Translation: strings.Join(translation, " "), Speaker: speaker})
	}
	slices.SortStableFunc(segments, func(a, b Segment) int {
		if a.Start < b.Start {
			return -1
		}
		if a.Start > b.Start {
			return 1
		}
		return 0
	})
	return segments, nil
}

func parseTime(raw string) (float64, error) {
	parts := strings.Split(strings.ReplaceAll(raw, ",", "."), ":")
	bad := func() (float64, error) { return 0, fmt.Errorf("无法识别字幕时间：%s", raw) }
	if len(parts) != 2 && len(parts) != 3 {
		return bad()
	}
	seconds, err := strconv.ParseFloat(parts[len(parts)-1], 64)
	if err != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 || seconds >= 60 {
		return bad()
	}
	minutes, err := strconv.Atoi(parts[len(parts)-2])
	if err != nil || minutes < 0 || (len(parts) == 3 && minutes >= 60) {
		return bad()
	}
	hours := 0
	if len(parts) == 3 {
		hours, err = strconv.Atoi(parts[0])
		if err != nil || hours < 0 {
			return bad()
		}
	}
	return float64(hours*3600+minutes*60) + seconds, nil
}

func SegmentAt(segments []Segment, seconds float64) int {
	if len(segments) == 0 {
		return -1
	}
	i, _ := slices.BinarySearchFunc(segments, seconds, func(s Segment, t float64) int {
		if s.Start < t {
			return -1
		}
		if s.Start > t {
			return 1
		}
		return 0
	})
	if i == len(segments) || segments[i].Start > seconds {
		i--
	}
	if i < 0 {
		return 0
	}
	return i
}

type WordChange struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}
type Grade struct {
	Limited  bool         `json:"limited,omitempty"`
	Correct  int          `json:"correct"`
	Expected int          `json:"expected"`
	Accuracy int          `json:"accuracy"`
	Changes  []WordChange `json:"changes"`
}

var contractions = map[string]string{"i'm": "i am", "you're": "you are", "we're": "we are", "they're": "they are", "it's": "it is", "that's": "that is", "there's": "there is", "can't": "can not", "cannot": "can not", "won't": "will not", "don't": "do not", "doesn't": "does not", "didn't": "did not", "isn't": "is not", "aren't": "are not", "wasn't": "was not", "weren't": "were not", "haven't": "have not", "hasn't": "has not", "hadn't": "had not", "couldn't": "could not", "wouldn't": "would not", "shouldn't": "should not", "i've": "i have", "you've": "you have", "we've": "we have", "they've": "they have", "i'll": "i will", "you'll": "you will", "we'll": "we will", "they'll": "they will", "let's": "let us"}

// Words splits text into the lowercase words dictation is graded on:
// punctuation is dropped and known contractions are expanded.
func Words(s string) []string { return words(s) }

func words(s string) []string {
	s = strings.ToLower(strings.NewReplacer("’", "'", "‘", "'").Replace(s))
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || r == '\'' {
			return r
		}
		return ' '
	}, s)
	var out []string
	for _, w := range strings.Fields(s) {
		if expanded, ok := contractions[w]; ok {
			out = append(out, strings.Fields(expanded)...)
		} else {
			out = append(out, strings.Trim(w, "'"))
		}
	}
	return out
}

// GradeDictation uses edit-distance alignment. The score penalizes inserted
// words as well as omissions; capitalization, punctuation and known contractions
// are normalized identically on both sides.
func GradeDictation(expected, typed string) Grade {
	a, b := words(expected), words(typed)
	// Interactive input is bounded to keep an accidental paste from allocating
	// an unbounded alignment matrix.
	if len(a) > 512 || len(b) > 512 {
		return Grade{Limited: true, Expected: len(a)}
	}
	d := make([][]int, len(a)+1)
	for i := range d {
		d[i] = make([]int, len(b)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
		}
	}
	var changes []WordChange
	correct := 0
	for i, j := len(a), len(b); i > 0 || j > 0; {
		if i > 0 && j > 0 && a[i-1] == b[j-1] && d[i][j] == d[i-1][j-1] {
			changes = append(changes, WordChange{"correct", a[i-1]})
			correct++
			i--
			j--
		} else if i > 0 && j > 0 && d[i][j] == d[i-1][j-1]+1 {
			changes = append(changes, WordChange{"extra", b[j-1]}, WordChange{"missing", a[i-1]})
			i--
			j--
		} else if i > 0 && d[i][j] == d[i-1][j]+1 {
			changes = append(changes, WordChange{"missing", a[i-1]})
			i--
		} else {
			changes = append(changes, WordChange{"extra", b[j-1]})
			j--
		}
	}
	slices.Reverse(changes)
	accuracy := 0
	if len(a) > 0 {
		accuracy = max(0, 100*(len(a)-d[len(a)][len(b)])/len(a))
	}
	return Grade{Correct: correct, Expected: len(a), Accuracy: accuracy, Changes: changes}
}
