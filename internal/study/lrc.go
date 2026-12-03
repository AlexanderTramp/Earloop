package study

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	// lrcStamp is a time tag at the head of a line, "[01:23.45]".
	lrcStamp = regexp.MustCompile(`^\[(\d{1,3}):(\d{2}(?:\.\d{1,3})?)\]`)
	// lrcHead finds a time tag at the start of any line of a document.
	lrcHead = regexp.MustCompile(`(?m)^\s*\[\d{1,3}:\d{2}(?:\.\d{1,3})?\]`)
)

// lastLyricSeconds is how long the last line of an LRC file lasts: the file
// does not say, as every line ends where the next one starts.
const lastLyricSeconds = 5.0

// isLRC reports whether text is an LRC file, the timed-lyrics format some
// course publishers use for subtitles. SRT and WebVTT carry "-->" instead.
func isLRC(text string) bool {
	return !strings.Contains(text, "-->") && lrcHead.MatchString(text)
}

type lrcLine struct {
	start float64
	text  string
}

// lrcToSRT rewrites the timed lines of an LRC file as SRT, which parseCues
// reads. A line ends where the next one starts. "English | 中文" becomes two
// lines, the sentence and its translation; tags such as "[ti:Title]" and lines
// with no words are left out.
func lrcToSRT(text string) string {
	var lines []lrcLine
	for _, raw := range strings.Split(text, "\n") {
		raw = strings.TrimSpace(raw)
		var starts []float64
		for {
			m := lrcStamp.FindStringSubmatch(raw)
			if m == nil {
				break
			}
			minutes, _ := strconv.Atoi(m[1])
			seconds, _ := strconv.ParseFloat(m[2], 64)
			starts = append(starts, float64(minutes*60)+seconds)
			raw = raw[len(m[0]):]
		}
		body := strings.TrimSpace(strings.ReplaceAll(raw, "|", "\n"))
		if len(starts) == 0 || body == "" {
			continue
		}
		for _, start := range starts {
			lines = append(lines, lrcLine{start: start, text: body})
		}
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].start < lines[j].start })
	var out strings.Builder
	for i, line := range lines {
		end := line.start + lastLyricSeconds
		if i+1 < len(lines) {
			end = max(lines[i+1].start, line.start+minSegmentSeconds)
		}
		var parts []string
		for _, part := range strings.Split(line.text, "\n") {
			if part = strings.TrimSpace(part); part != "" {
				parts = append(parts, part)
			}
		}
		fmt.Fprintf(&out, "%d\n%s --> %s\n%s\n\n", i+1, srtClock(line.start), srtClock(end), strings.Join(parts, "\n"))
	}
	return out.String()
}
