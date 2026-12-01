package study

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	ttmlParagraph = regexp.MustCompile(`(?s)<p\b([^>]*)>(.*?)</p>`)
	ttmlBreak     = regexp.MustCompile(`<br\s*/?>`)
	ttmlBegin     = regexp.MustCompile(`\bbegin="([^"]*)"`)
	ttmlEnd       = regexp.MustCompile(`\bend="([^"]*)"`)
)

// isTTML reports whether text is a TTML document, the subtitle format some
// broadcasters, the BBC among them, publish.
func isTTML(text string) bool {
	head := text[:min(len(text), 2048)]
	return strings.Contains(head, "<tt ") || strings.Contains(head, "<tt:tt")
}

// ttmlToSRT rewrites the timed paragraphs of a TTML document as SRT, which
// parseCues reads. Times are clock times ("00:00:01.500") or offsets in
// seconds ("1.5s"); a paragraph with neither is left out.
func ttmlToSRT(text string) string {
	var out strings.Builder
	n := 0
	for _, m := range ttmlParagraph.FindAllStringSubmatch(text, -1) {
		begin, end := ttmlBegin.FindStringSubmatch(m[1]), ttmlEnd.FindStringSubmatch(m[1])
		if begin == nil || end == nil {
			continue
		}
		start, ok1 := ttmlSeconds(begin[1])
		stop, ok2 := ttmlSeconds(end[1])
		if !ok1 || !ok2 {
			continue
		}
		n++
		fmt.Fprintf(&out, "%d\n%s --> %s\n%s\n\n", n, srtClock(start), srtClock(stop), ttmlBreak.ReplaceAllString(m[2], "\n"))
	}
	return out.String()
}

// ttmlSeconds reads a TTML time expression.
func ttmlSeconds(raw string) (float64, bool) {
	raw = strings.TrimSpace(raw)
	if secs, ok := strings.CutSuffix(raw, "s"); ok {
		v, err := strconv.ParseFloat(secs, 64)
		return v, err == nil && v >= 0
	}
	v, err := parseTime(raw)
	return v, err == nil
}

// srtClock formats seconds as an SRT time.
func srtClock(seconds float64) string {
	ms := int64(seconds*1000 + 0.5)
	return fmt.Sprintf("%02d:%02d:%02d,%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}
