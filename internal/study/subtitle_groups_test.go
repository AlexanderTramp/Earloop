package study

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestGroupSubtitlesBoundaries(t *testing.T) {
	cases := []struct {
		name, left, right string
		merge             bool
	}{
		{"infinitive", "I wanted to", "tell you the truth.", true},
		{"sentence initial pronoun", "We need to", "finish this sentence.", true},
		{"cleft", "What I really wanted", "was a chance to explain.", true},
		{"article", "We found the", "missing letter.", true},
		{"dependent comma", "When we arrived,", "the room was empty.", true},
		{"comma then linking word", "and then decide,", "but I need to go.", true},
		{"comma then relative clause", "We left the room,", "which was cold and dark.", true},
		{"comma then new clause", "It was late,", "the shop was closed.", false},
		{"comma then non English linking word", "Je voulais partir,", "et je suis parti.", false},
		{"title", "I spoke to Dr.", "Jones yesterday.", true},
		{"decimal continuation", "It was about", "3.14 meters long.", true},
		{"ordinary colon", "The ratio is 3:2 and", "the total is five.", true},
		{"prose heading", "Note: I wanted to", "explain this carefully.", true},
		{"object pronoun complement", "I spoke to", "you yesterday.", true},
		{"stranded relative preposition", "That's what I came for", "the meeting starts now.", false},
		{"stranded embedded preposition", "I know what you are talking about", "the next topic is travel.", false},
		{"stranded interrogative preposition", "Who were you speaking with", "the guide has left.", false},
		{"stranded which construction", "I know which room you came from", "the doors are closed.", false},
		{"independent finite clause", "I wanted to", "you already did.", false},
		{"independent copula", "I spoke to", "you are mistaken.", false},
		{"independent lexical predicate", "We need to", "you know the answer.", false},
		{"independent contraction", "I wanted to", "you're already finished.", false},
		{"independent typographic contraction", "I wanted to", "you’re already finished.", false},
		{"independent negated predicate", "I wanted to", "you cannot do that.", false},
		{"independent past predicate", "We need to", "they finished yesterday.", false},
		{"prepositional complement", "I came for", "the afternoon meeting.", true},
		{"topic complement", "We were talking about", "the next trip.", true},
		{"short answers", "Yes", "no", false},
		{"complete auxiliary answer", "I can", "you cannot", false},
		{"missing punctuation", "I agree", "you are right", false},
		{"complete sentence", "I wanted to explain.", "you already knew.", false},
		{"question", "What did you want?", "a chance to explain.", false},
		{"abbreviation", "We bought bread etc.", "the shop was closing.", false},
		{"acronym", "I live in the U.S.", "the weather is warm.", false},
		{"decimal not a fragment", "The answer is 3.14", "the next answer is two.", false},
		{"ellipsis", "I wanted to...", "tell you the truth.", false},
		{"unicode ellipsis", "I wanted to…", "tell you the truth.", false},
		{"next ellipsis", "I wanted to", "tell you…", false},
		{"dash dialogue", "- I wanted to", "- tell you the truth.", false},
		{"speaker label", "Alice: I wanted to", "Bob: Tell me later.", false},
		{"multiline dialogue", "I wanted to\n- No, stop.", "tell you the truth.", false},
		{"rolling prefix", "I wanted to", "I wanted to explain.", false},
		{"rolling suffix", "I wanted to", "wanted to explain.", false},
		{"non English", "Je voulais aller au", "cinema demain.", false},
		{"non Latin", "私は", "説明したかった。", false},
		{"bilingual", "I wanted to\n我想", "tell you the truth.\n告诉你真相。", true},
		{"translation missing right", "I wanted to\n我想", "tell you the truth.", false},
		{"translation missing left", "I wanted to", "tell you the truth.\n告诉你真相。", false},
	}
	for _, format := range []string{"srt", "vtt", "ttml"} {
		for _, tc := range cases {
			t.Run(format+"/"+tc.name, func(t *testing.T) {
				raw := parseGroupingFixture(t, groupingFixture(format, []string{tc.left, tc.right}, nil))
				before, _ := json.Marshal(raw)
				got := GroupSubtitles(raw)
				want := 2
				if tc.merge {
					want = 1
				}
				if len(got) != want {
					t.Fatalf("got %+v; want %d units", got, want)
				}
				assertGroupingSources(t, raw, got)
				after, _ := json.Marshal(raw)
				if string(before) != string(after) {
					t.Fatal("grouping mutated its input")
				}
				if !tc.merge && &raw[0] != &got[0] {
					t.Fatal("no-merge path copied the slice")
				}
			})
		}
	}
}

// A BBC Real Easy English passage: one sentence cut into three cues at its
// commas, followed by a separate question.
func TestGroupSubtitlesBBCCommaChain(t *testing.T) {
	raw := parseGroupingFixture(t, groupingFixture("ttml", []string{
		"and then decide,",
		"but unfortunately,\nI really like them all,",
		"so I need to make a decision.",
		"OK. So, your plan was to return two\nof the dresses?",
	}, [][2]float64{{62.2, 63.88}, {63.88, 66.8}, {66.8, 69.68}, {69.68, 73.96}}))
	got := GroupSubtitles(raw)
	if len(got) != 2 || len(got[0].SourceCues) != 3 {
		t.Fatalf("got %+v; want the first three cues joined and the question kept apart", got)
	}
	assertGroupingSources(t, raw, got)
}

func TestGroupSubtitlesTimingAndBounds(t *testing.T) {
	cases := []struct {
		name   string
		texts  []string
		times  [][2]float64
		widths []int
	}{
		{"pause", []string{"I wanted to", "tell you."}, [][2]float64{{0, 1}, {1.6, 3}}, []int{1, 1}},
		{"overlap", []string{"I wanted to", "tell you."}, [][2]float64{{0, 2}, {1.5, 3}}, []int{1, 1}},
		{"surrounding overlap", []string{"Background speech.", "I wanted to", "tell you."}, [][2]float64{{0, 5}, {1, 2}, {2.1, 3}}, []int{1, 1, 1}},
		{"next overlap", []string{"I wanted to", "tell you.", "Background speech."}, [][2]float64{{0, 1}, {1.1, 3}, {2, 4}}, []int{1, 1, 1}},
		{"duration bound", []string{"I wanted to", "tell you."}, [][2]float64{{0, 8}, {8.1, 13}}, []int{1, 1}},
		{"word bound", []string{"I " + strings.Repeat("really ", 35) + "wanted to", "tell you the whole truth today."}, nil, []int{1, 1}},
		{"chain bound", []string{"I wanted the", "the story of the", "the history of the", "the life of the", "the people of the", "the village."}, nil, []int{4, 2}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := parseGroupingFixture(t, groupingFixture("srt", tc.texts, tc.times))
			got := GroupSubtitles(raw)
			var widths []int
			for _, segment := range got {
				widths = append(widths, max(1, len(segment.SourceCues)))
			}
			if !reflect.DeepEqual(widths, tc.widths) {
				t.Fatalf("widths %v, want %v", widths, tc.widths)
			}
			assertGroupingSources(t, raw, got)
		})
	}
}

func TestGroupSubtitlesVoices(t *testing.T) {
	for _, tc := range []struct {
		name, left, right, speaker string
		merge                      bool
	}{
		{"same voice", "<v Alice>I wanted to</v>", "<v Alice>tell you.</v>", "Alice", true},
		{"switch", "<v Alice>I wanted to</v>", "<v Bob>tell you.</v>", "Alice", false},
		{"unknown voice", "<v Alice>I wanted to</v>", "tell you.", "Alice", false},
		{"multiple voices", "<v Alice>I wanted to</v><v Bob> stop</v>", "<v Alice>tell you.</v>", "Alice\nBob", false},
		{"escaped name", "<v.class Alice &amp; Bob>I wanted to</v>", "<v.class Alice &amp; Bob>tell you.</v>", "Alice & Bob", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := "WEBVTT\n\n00:00.000 --> 00:01.000\n" + tc.left + "\n\n00:01.100 --> 00:02.000\n" + tc.right + "\n"
			raw := parseGroupingFixture(t, data)
			if raw[0].Speaker != tc.speaker {
				t.Fatalf("speaker %q", raw[0].Speaker)
			}
			got := GroupSubtitles(raw)
			if (len(got) == 1) != tc.merge {
				t.Fatalf("grouped %+v", got)
			}
			assertGroupingSources(t, raw, got)
			dataJSON, err := json.Marshal(raw)
			if err != nil {
				t.Fatal(err)
			}
			var restored []Segment
			if err := json.Unmarshal(dataJSON, &restored); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(GroupSubtitles(restored), got) {
				t.Fatal("JSON lost a voice boundary")
			}
		})
	}
}

func TestGroupSubtitlesIdentityAndRoundtrip(t *testing.T) {
	raw := parseGroupingFixture(t, groupingFixture("srt", []string{"Yes.", "What I really wanted\n我真正想要的", "was a chance to explain.\n是解释的机会。", "Thank you."}, nil))
	got := GroupSubtitles(raw)
	if len(got) != 3 || got[0].ID != raw[0].ID || got[2].ID != raw[3].ID {
		t.Fatalf("identities %+v", got)
	}
	if got[1].ID == raw[1].ID || got[1].ID == raw[2].ID {
		t.Fatal("merged identity reused a raw cue ID")
	}
	if !reflect.DeepEqual(got, GroupSubtitles(raw)) {
		t.Fatal("nondeterministic grouping")
	}
	if !reflect.DeepEqual(got, GroupSubtitles(got)) {
		t.Fatal("grouping is not idempotent")
	}
	changed := append([]Segment(nil), raw...)
	changed[2].ID = "another-source-id"
	if GroupSubtitles(changed)[1].ID == got[1].ID {
		t.Fatal("source identity was not hashed")
	}
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var restored []Segment
	if err := json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(restored, got) {
		t.Fatal("JSON roundtrip changed source metadata")
	}
	assertGroupingSources(t, raw, restored)
	got[1].SourceCues[0].Text = "edited source reference"
	if raw[1].Text != "What I really wanted" {
		t.Fatal("source references alias input")
	}
}

func TestGroupSubtitlesRawParserUnchanged(t *testing.T) {
	plain := "1\n00:00:01,000 --> 00:00:02,000\nI wanted to\n\n2\n00:00:02,100 --> 00:00:03,000\ntell you.\n"
	raw, version, err := ParseSubtitles([]byte(plain))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 2 || version != Digest([]byte(plain)) {
		t.Fatal("parser grouped or changed version")
	}
	for i, segment := range raw {
		want := Digest([]byte(fmt.Sprintf("%s|%d|%.3f|%.3f|%s", version, i, segment.Start, segment.End, segment.Text)))[:24]
		if segment.ID != want || segment.SourceCues != nil {
			t.Fatalf("raw cue changed: %+v", segment)
		}
	}
	chunk, err := ParseChunk([]byte("1\n00:00:01,000 --> 00:00:01,000\nI wanted to\n\n2\n00:00:01,100 --> 00:00:02,000\ntell you."), "asr", 7)
	if err != nil || len(chunk) != 2 || chunk[0].End != 1.1 || chunk[0].SourceCues != nil {
		t.Fatalf("raw repair changed: %+v %v", chunk, err)
	}
}

// Fixed, independently written scenarios with hand-annotated unit boundaries;
// these are realistic text examples, not transcriptions verified against audio.
func TestGroupSubtitlesAnnotatedFixtures(t *testing.T) {
	for _, tc := range []struct {
		file   string
		texts  []string
		widths []int
	}{
		{"interview.srt", []string{"Thank you for coming.", "What I really wanted was a chance to explain.", "I understand", "you had a difficult week", "Yes."}, []int{1, 2, 1, 1, 1}},
		{"workshop.vtt", []string{"I wanted to show you the first sketch.", "I can", "We measured about 3.14 meters.", "The estimate was in the U.S.", "the final plan came later."}, []int{2, 1, 2, 1, 1}},
		{"journey.ttml", []string{"When we arrived, the station was already closed.", "I agree", "you should call tomorrow", "We waited…", "the lights went out."}, []int{2, 1, 1, 1, 1}},
	} {
		t.Run(tc.file, func(t *testing.T) {
			data, err := os.ReadFile("testdata/subtitle_groups/" + tc.file)
			if err != nil {
				t.Fatal(err)
			}
			raw := parseGroupingFixture(t, string(data))
			got := GroupSubtitles(raw)
			var texts []string
			var widths []int
			for _, segment := range got {
				texts = append(texts, segment.Text)
				widths = append(widths, max(1, len(segment.SourceCues)))
			}
			if !reflect.DeepEqual(texts, tc.texts) || !reflect.DeepEqual(widths, tc.widths) {
				t.Fatalf("texts %q widths %v", texts, widths)
			}
			assertGroupingSources(t, raw, got)
		})
	}
}

func parseGroupingFixture(t *testing.T, data string) []Segment {
	t.Helper()
	segments, _, err := ParseSubtitles([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return segments
}

func groupingFixture(format string, texts []string, times [][2]float64) string {
	var out strings.Builder
	if format == "vtt" {
		out.WriteString("WEBVTT\n\n")
	}
	if format == "ttml" {
		out.WriteString(`<tt xmlns="http://www.w3.org/ns/ttml"><body><div>`)
	}
	for i, text := range texts {
		start, end := float64(i)*1.1, float64(i)*1.1+1
		if times != nil {
			start, end = times[i][0], times[i][1]
		}
		if format == "ttml" {
			fmt.Fprintf(&out, `<p begin="%.3fs" end="%.3fs">%s</p>`, start, end, strings.ReplaceAll(html.EscapeString(text), "\n", "<br/>"))
		} else {
			fmt.Fprintf(&out, "%d\n%s --> %s\n%s\n\n", i+1, srtClock(start), srtClock(end), text)
		}
	}
	if format == "ttml" {
		out.WriteString("</div></body></tt>")
	}
	return out.String()
}

func assertGroupingSources(t *testing.T, raw, grouped []Segment) {
	t.Helper()
	var reconstructed []Segment
	for _, segment := range grouped {
		if len(segment.SourceCues) == 0 {
			reconstructed = append(reconstructed, segment)
			continue
		}
		var texts, translations []string
		for _, cue := range segment.SourceCues {
			reconstructed = append(reconstructed, Segment{ID: cue.ID, Start: cue.Start, End: cue.End, Text: cue.Text, Translation: cue.Translation, Speaker: cue.Speaker})
			texts = append(texts, cue.Text)
			if cue.Translation != "" {
				translations = append(translations, cue.Translation)
			}
		}
		if segment.Text != strings.Join(texts, " ") || segment.Translation != strings.Join(translations, " ") || segment.Start != segment.SourceCues[0].Start || segment.End != segment.SourceCues[len(segment.SourceCues)-1].End {
			t.Fatalf("merged content/times lost: %+v", segment)
		}
	}
	if !reflect.DeepEqual(reconstructed, raw) {
		t.Fatalf("source reconstruction differs\n got %+v\nwant %+v", reconstructed, raw)
	}
}

func TestGroupSentencesBoundaries(t *testing.T) {
	cases := []struct {
		name, left, right string
		merge             bool
	}{
		{"comma", "and then decide,", "I really like them all.", true},
		{"no punctuation lower case", "I wanted to go home", "because it was late.", true},
		{"no punctuation capital", "That is fine", "Thank you very much.", false},
		{"no punctuation I", "I think that", "I should go.", true},
		{"full stop", "That is the plan.", "and then we leave.", false},
		{"question", "Was it you?", "and then who?", false},
		{"ellipsis then lower case", "It was online...", "so I did.", true},
		{"ellipsis then capital", "I can't...", "I can't keep all three.", false},
		{"title", "I spoke to Dr.", "Jones yesterday.", true},
		{"aside dash", "at the same time online – olive oil,", "cleaning products and things", true},
		{"leading dash", "I wanted to", "- tell you the truth.", false},
		{"speaker label", "Alice: I wanted to", "Bob: Tell me later.", false},
		{"non English", "Je voulais aller au", "cinema demain.", false},
		{"rolling", "I wanted to", "I wanted to explain.", false},
	}
	for _, format := range []string{"srt", "vtt", "ttml"} {
		for _, tc := range cases {
			t.Run(format+"/"+tc.name, func(t *testing.T) {
				raw := parseGroupingFixture(t, groupingFixture(format, []string{tc.left, tc.right}, nil))
				got := GroupSentences(raw)
				want := 2
				if tc.merge {
					want = 1
				}
				if len(got) != want {
					t.Fatalf("got %+v; want %d units", got, want)
				}
				assertGroupingSources(t, raw, got)
				if !tc.merge && &raw[0] != &got[0] {
					t.Fatal("no-merge path copied the slice")
				}
			})
		}
	}
}

// A BBC sentence of 46 words arrives as five cues; it is cut after a comma
// rather than leaving a short tail, and the cues of a sentence that fits stay
// together.
func TestGroupSentencesCutsLongSentenceAtComma(t *testing.T) {
	texts := []string{
		"Well, I only need one, but I bought a few options",
		"so that I could try them on at home and then decide,",
		"but unfortunately,\nI really like them all,",
		"so I need to make a decision.",
		"OK. So, your plan was to return two\nof the dresses?",
	}
	times := [][2]float64{{55.2, 59.0}, {59.0, 62.2}, {62.2, 66.8}, {66.8, 69.7}, {69.7, 74.0}}
	raw := parseGroupingFixture(t, groupingFixture("ttml", texts, times))
	got := GroupSentences(raw)
	if len(got) != 3 || len(got[0].SourceCues) != 2 || len(got[1].SourceCues) != 2 || len(got[2].SourceCues) != 0 {
		t.Fatalf("got %+v", got)
	}
	if !strings.HasSuffix(got[0].Text, "and then decide,") {
		t.Fatalf("cut in the wrong place: %q", got[0].Text)
	}
	assertGroupingSources(t, raw, got)
	if !reflect.DeepEqual(got, GroupSentences(raw)) {
		t.Fatal("grouping is not deterministic")
	}
}
