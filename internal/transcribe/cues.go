package transcribe

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// cue is one timed sentence of an SRT file.
type cue struct {
	start, end float64
	text       string
}

var cueTimes = regexp.MustCompile(`(\d+):(\d+):(\d+)[,.](\d+)\s*-->\s*(\d+):(\d+):(\d+)[,.](\d+)`)

func srtSeconds(h, m, s, ms string) float64 {
	hours, _ := strconv.Atoi(h)
	minutes, _ := strconv.Atoi(m)
	seconds, _ := strconv.Atoi(s)
	millis, _ := strconv.Atoi((ms + "000")[:3])
	return float64(hours*3600+minutes*60+seconds) + float64(millis)/1000
}

// parseCues reads the cues of the SRT that CrispASR writes: blocks of a number,
// the times and the text, apart by blank lines.
func parseCues(srt []byte) []cue {
	var cues []cue
	var current *cue
	for _, line := range strings.Split(strings.ReplaceAll(string(srt), "\r\n", "\n"), "\n") {
		text := strings.TrimSpace(line)
		switch m := cueTimes.FindStringSubmatch(line); {
		case m != nil:
			cues = append(cues, cue{start: srtSeconds(m[1], m[2], m[3], m[4]), end: srtSeconds(m[5], m[6], m[7], m[8])})
			current = &cues[len(cues)-1]
		case text == "":
			current = nil
		case current != nil:
			current.text = strings.TrimSpace(current.text + " " + text)
		}
	}
	return cues
}

// minCueSeconds is the shortest cue the recogniser's output is allowed to
// carry. CrispASR sometimes emits a word with the same start and end.
const minCueSeconds = 0.1

// normalizeCues gives a cue whose end is not after its start a short duration,
// without running into the next cue, so the SRT handed on has valid timing.
func normalizeCues(cues []cue) []cue {
	for i := range cues {
		if cues[i].end > cues[i].start {
			continue
		}
		end := cues[i].start + minCueSeconds
		if i+1 < len(cues) && cues[i+1].start > cues[i].start && cues[i+1].start < end {
			end = cues[i+1].start
		}
		cues[i].end = end
	}
	return cues
}

// shiftCues moves cues later by offset seconds and drops those with no text.
func shiftCues(cues []cue, offset float64) []cue {
	var out []cue
	for _, c := range cues {
		if c.text == "" {
			continue
		}
		out = append(out, cue{start: c.start + offset, end: c.end + offset, text: c.text})
	}
	return out
}

func srtClock(v float64) string {
	ms := int(v*1000 + .5)
	return fmt.Sprintf("%02d:%02d:%02d,%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

// renderCues writes cues as SRT; no cues give nothing.
func renderCues(cues []cue) []byte {
	var b strings.Builder
	for i, c := range cues {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, srtClock(c.start), srtClock(c.end), c.text)
	}
	return []byte(b.String())
}
