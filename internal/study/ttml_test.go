package study

import "testing"

func TestParseSubtitlesReadsTTML(t *testing.T) {
	data := []byte(`<?xml version="1.0" encoding="UTF-8"?><tt xmlns="http://www.w3.org/ns/ttml" xml:lang="en"><body><div>` +
		`<p begin="00:00:00.250" end="00:00:01.543" xml:id="s1"><span>Hi Becca.</span><br/></p>` +
		`<p begin="00:00:02.794" end="00:00:06.757" xml:id="s3"><span>Neil, when was</span><br/><span>the last time you didn&apos;t care?</span></p>` +
		`<p begin="7.5s" end="9s"><span>Offset times work.</span></p>` +
		`<p><span>No times, no cue.</span></p></div></body></tt>`)
	got, _, err := ParseSubtitles(data)
	if err != nil || len(got) != 3 {
		t.Fatalf("segments %+v, err %v", got, err)
	}
	if got[0].Text != "Hi Becca." || got[0].Start != 0.25 || got[0].End != 1.543 {
		t.Fatalf("first cue: %+v", got[0])
	}
	if got[1].Text != "Neil, when was the last time you didn't care?" || got[1].Start != 2.794 {
		t.Fatalf("second cue: %+v", got[1])
	}
	if got[2].Text != "Offset times work." || got[2].Start != 7.5 || got[2].End != 9 {
		t.Fatalf("third cue: %+v", got[2])
	}
}
