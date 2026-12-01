package study

import (
	"strings"
	"testing"
)

func TestSubtitleFormatsAndVersionIdentity(t *testing.T) {
	for _, data := range []string{
		"\ufeff1\r\n00:00:01,500 --> 00:00:03,000\r\nHello <i>world</i>.\r\n你好，世界。\r\n\r\n2\r\n00:00:04,000 --> 00:00:05,000\r\nNext line.",
		"WEBVTT\n\nNOTE metadata\nignore this\n\ncue-1\n00:01.500 --> 00:03.000 align:start\nHello <i>world</i>.\n你好，世界。\n\n00:04.000 --> 00:05.000\nNext line.",
	} {
		s, v, err := ParseSubtitles([]byte(data))
		if err != nil {
			t.Fatal(err)
		}
		if len(s) != 2 || s[0].Start != 1.5 || s[0].Text != "Hello world." || s[0].Translation != "你好，世界。" {
			t.Fatalf("bad transcript: %+v", s)
		}
		repeat, version, _ := ParseSubtitles([]byte(data))
		if version != v || repeat[0].ID != s[0].ID {
			t.Fatal("identity is unstable")
		}
		changed, _, _ := ParseSubtitles([]byte(data + "\n"))
		if changed[0].ID == s[0].ID {
			t.Fatal("new source version reused segment identity")
		}
		if SegmentAt(s, 0) != 0 || SegmentAt(s, 3.5) != 0 || SegmentAt(s, 4) != 1 || SegmentAt(s, 90) != 1 {
			t.Fatal("navigation boundaries")
		}
	}
}

func TestInvalidTranscript(t *testing.T) {
	for _, s := range []string{"nothing", "1\n00:00:03,000 --> 00:00:02,000\nHello", "00:61:00.000 --> 00:62:00.000\nHello"} {
		if _, _, err := ParseSubtitles([]byte(s)); err == nil {
			t.Fatalf("accepted %q", s)
		}
	}
	for _, s := range []string{"00:NaN --> 00:10.000\nHello", "00:01.000 --> 00:NaN\nHello"} {
		if _, _, err := ParseSubtitles([]byte(s)); err == nil {
			t.Fatal("non-finite timestamp accepted")
		}
	}
}

// TestTranscribedChunksRepairBadTiming: a recogniser can emit a cue whose end
// is not after its start. The chunk keeps the text with a short duration
// instead of failing, while a picked subtitle file is still rejected.
func TestTranscribedChunksRepairBadTiming(t *testing.T) {
	data := []byte("1\n00:02:32,460 --> 00:02:32,460\nHello there.\n\n2\n00:18:03,870 --> 00:18:03,000\nAnd again.\n")
	segments, err := ParseChunk(data, "v", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(segments) != 2 || segments[0].Text != "Hello there." || segments[1].Text != "And again." {
		t.Fatalf("segments: %+v", segments)
	}
	for _, s := range segments {
		if s.End <= s.Start || s.End-s.Start < minSegmentSeconds*0.9 {
			t.Fatalf("cue was not repaired: %+v", s)
		}
	}
	if _, _, err := ParseSubtitles(data); err == nil {
		t.Fatal("an imported subtitle with broken timing should still be reported")
	}
}

func TestLongDictationIsNotSilentlyTruncated(t *testing.T) {
	answer := strings.Repeat("word ", 512)
	if g := GradeDictation(answer, answer+"extra"); !g.Limited || g.Accuracy == 100 {
		t.Fatal("truncation hid an extra word")
	}
}

func TestDictationAlignment(t *testing.T) {
	cases := []struct {
		expected, typed string
		score           int
		missing, extra  string
	}{
		{"I'm glad you didn't go.", "I am glad you did not go", 100, "", ""},
		{"fill me in", "fill in", 66, "me", ""},
		{"fill me in", "fill me right in", 66, "", "right"},
		{"the cat sat", "the dog sat", 66, "cat", "dog"},
		{"hello", "hello many extra words", 0, "", "many"},
	}
	for _, c := range cases {
		g := GradeDictation(c.expected, c.typed)
		if g.Accuracy != c.score {
			t.Errorf("%q: got %d want %d", c.typed, g.Accuracy, c.score)
		}
		for kind, word := range map[string]string{"missing": c.missing, "extra": c.extra} {
			if word == "" {
				continue
			}
			found := false
			for _, d := range g.Changes {
				found = found || (d.Kind == kind && d.Text == word)
			}
			if !found {
				t.Errorf("missing %s %q: %+v", kind, word, g)
			}
		}
	}
}
