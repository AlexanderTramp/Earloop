package study

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// These fixed ASR-style phrases are hand-annotated text/timing examples, not
// claims about recognition or listening quality measured against real audio.
func practiceCaptionFixture(texts ...string) []Segment {
	source := make([]Segment, len(texts))
	for i, text := range texts {
		source[i] = Segment{ID: fmt.Sprintf("raw-%d", i), Start: float64(i) * 2.1, End: float64(i)*2.1 + 2, Text: text}
	}
	return source
}

func TestPracticeUnitsCompleteASRSentences(t *testing.T) {
	for _, tc := range []struct {
		name   string
		texts  []string
		widths []int
	}{
		{"broken phrase", []string{"Well, the thing", "about learning a language", "is that the more", "time you spend with it,", "the easier it becomes.", "Yes."}, []int{5, 1}},
		{"long dependent clause", []string{"Although the team", "had been working", "on the new design", "for nearly six months", "without a proper break,", "we still needed", "another week to finish."}, []int{7}},
		{"complement clause", []string{"The difficulty was that", "we could not find", "the original recording", "anywhere in the archive."}, []int{4}},
		{"titles", []string{"We met Dr.", "Jones near", "the station."}, []int{3}},
		{"initialism and decimal", []string{"The U.S.", "economy grew by", "3.14 percent", "last year."}, []int{4}},
		{"quoted ending", []string{"The answer was", "\"not yet.\"", "Next question."}, []int{2, 1}},
		{"short replies", []string{"Yes", "No", "I can", "you cannot", "Thank you."}, []int{1, 1, 1, 1, 1}},
		{"noun initial sentence", []string{"English is", "one of the languages", "used around the world."}, []int{3}},
		{"numeric abbreviation", []string{"The estimate was approx.", "3.14 meters", "in total."}, []int{3}},
		{"independent clauses", []string{"I agree", "you are right", "We need to", "finish soon."}, []int{1, 1, 2}},
		{"stranded relative preposition", []string{"That's what I came for", "the meeting starts now."}, []int{1, 1}},
		{"stranded embedded preposition", []string{"I know what you are talking about", "the next topic is travel."}, []int{1, 1}},
		{"stranded interrogative preposition", []string{"Who were you speaking with", "the guide has left."}, []int{1, 1}},
		{"independent predicate after infinitive", []string{"I wanted to", "you already did."}, []int{1, 1}},
		{"abbreviation ending independent clause", []string{"We bought bread etc.", "the shop was closing."}, []int{1, 1}},
		{"acronym ending independent clause", []string{"I live in the U.S.", "the weather is warm."}, []int{1, 1}},
		{"decimal ending independent clause", []string{"The answer is 3.14", "the next answer is two."}, []int{1, 1}},
		{"ellipsis", []string{"I wanted to...", "tell the story.", "We waited…", "the lights went out."}, []int{1, 1, 1, 1}},
		{"dialogue", []string{"- I wanted to", "- tell the story."}, []int{1, 1}},
		{"speaker labels", []string{"Alice: I wanted to", "Bob: Tell me later."}, []int{1, 1}},
		{"rolling captions", []string{"I wanted to", "I wanted to explain."}, []int{1, 1}},
		{"non English", []string{"Je voulais aller au", "cinema demain."}, []int{1, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := practiceCaptionFixture(tc.texts...)
			before, _ := json.Marshal(source)
			units := PracticeUnits(source)
			var widths []int
			for _, unit := range units {
				widths = append(widths, unit.Last-unit.First+1)
				var texts []string
				for _, s := range source[unit.First : unit.Last+1] {
					texts = append(texts, s.Text)
				}
				if unit.Segment.Text != strings.Join(texts, " ") || unit.Segment.Start != source[unit.First].Start || unit.Segment.End != source[unit.Last].End {
					t.Fatalf("prompt changed source words or bounds: %+v", unit)
				}
			}
			if !reflect.DeepEqual(widths, tc.widths) {
				t.Fatalf("widths %v, want %v; units %+v", widths, tc.widths, units)
			}
			after, _ := json.Marshal(source)
			if string(before) != string(after) || !reflect.DeepEqual(units, PracticeUnits(source)) {
				t.Fatal("mutated input or nondeterministic units")
			}
		})
	}
}

func TestPracticeUnitsPunctuationAndAmbiguousLimits(t *testing.T) {
	texts := []string{"Although the committee", "had been reviewing the detailed proposal", "for the new community center", "throughout the exceptionally busy summer", "with representatives from every neighborhood", "and with several independent experts,", "we still needed a little more time", "to reach a final agreement."}
	source := practiceCaptionFixture(texts...)
	if units := PracticeUnits(source); len(units) != 1 || units[0].Last != 7 || units[0].Segment.End <= 12 || len(Words(units[0].Segment.Text)) <= 40 {
		t.Fatalf("reliable long sentence was truncated: %+v", units)
	}
	for i := range source {
		source[i].Text = "the continuing description of the project"
	}
	// Different text avoids the separate rolling-caption safeguard.
	for i := range source {
		source[i].Text += fmt.Sprintf(" number %d", i)
	}
	units := PracticeUnits(source)
	if len(units) < 2 {
		t.Fatal("unpunctuated ambiguous speech must remain bounded")
	}
	covered := 0
	for _, unit := range units {
		if unit.First != covered || unit.Segment.End-unit.Segment.Start > 12 || len(Words(unit.Segment.Text)) > 40 {
			t.Fatalf("ambiguous limits or coverage: %+v", unit)
		}
		covered = unit.Last + 1
	}
	if covered != len(source) {
		t.Fatal("ambiguous limits discarded words")
	}
}

func TestPracticeUnitsAudioAndSpeakerGuards(t *testing.T) {
	for _, name := range []string{"gap", "overlap", "surrounding overlap", "following overlap", "speaker", "ambiguous voice"} {
		t.Run(name, func(t *testing.T) {
			source := practiceCaptionFixture("I wanted to", "explain the whole story.")
			switch name {
			case "gap":
				source[1].Start = source[0].End + .6
			case "overlap":
				source[1].Start = source[0].End - .1
			case "surrounding overlap":
				source = append([]Segment{{ID: "background", Start: 0, End: 10, Text: "Background voice."}}, source...)
			case "following overlap":
				source = append(source, Segment{ID: "background", Start: 3, End: 10, Text: "Background voice."})
			case "speaker":
				source[0].Speaker, source[1].Speaker = "Alice", "Bob"
			case "ambiguous voice":
				source[0].Speaker, source[1].Speaker = "Alice\nBob", "Alice\nBob"
			}
			if got := PracticeUnits(source); len(got) != len(source) {
				t.Fatalf("unsafe audio joined: %+v", got)
			}
		})
	}
}

func TestPracticeUnitsSourceMetadataAndFrozenRoundTrip(t *testing.T) {
	raw := practiceCaptionFixture("I wanted to", "describe the idea", "in more detail.")
	for i := range raw {
		raw[i].Translation = fmt.Sprintf("译文%d", i)
	}
	imported := append(GroupSubtitles(raw[:2]), raw[2])
	units := PracticeUnits(imported)
	if len(units) != 1 || units[0].First != 0 || units[0].Last != len(imported)-1 || units[0].Segment.Translation != "译文0 译文1 译文2" {
		t.Fatalf("derived metadata = %+v", units)
	}
	assertGroupingSources(t, raw, []Segment{units[0].Segment})
	span := []PracticeSpan{{StartID: imported[0].ID, EndID: imported[len(imported)-1].ID}}
	encoded, err := json.Marshal(span)
	if err != nil {
		t.Fatal(err)
	}
	var restored []PracticeSpan
	if err := json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	appended := append(append([]Segment(nil), imported...), Segment{ID: "later", Start: 6.3, End: 8, Text: "The next sentence."})
	got, ok := ResolvePracticeSpans(appended, restored)
	if !ok || !reflect.DeepEqual(got, units) {
		t.Fatalf("frozen source mapping changed: %+v, %v", got, ok)
	}
	for _, invalid := range [][]PracticeSpan{nil, {{StartID: "missing", EndID: imported[0].ID}}, {{StartID: imported[len(imported)-1].ID, EndID: imported[0].ID}}, {span[0], span[0]}} {
		if _, ok := ResolvePracticeSpans(imported, invalid); ok {
			t.Fatalf("accepted invalid mapping %+v", invalid)
		}
	}
}

func TestPracticeUnitsCrossChunkTailRetainsEveryWord(t *testing.T) {
	first, err := ParseChunk([]byte("1\n00:00:00,000 --> 00:00:02,000\nWe were looking\n\n2\n00:00:02,100 --> 00:00:04,000\nfor a place\n"), "recognized-version", 0)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(first)
	units := PracticeUnits(first)
	if len(units) != 1 || PracticeTailReady(units[0]) {
		t.Fatalf("unfinished tail marked complete: %+v", units)
	}
	next, err := ParseChunk([]byte("1\n00:00:04,100 --> 00:00:06,000\nwhere the children\n\n2\n00:00:06,100 --> 00:00:08,000\ncould play safely.\n"), "recognized-version", len(first))
	if err != nil {
		t.Fatal(err)
	}
	source := append(append([]Segment(nil), first...), next...)
	units = PracticeUnits(source)
	if len(units) != 1 || units[0].Segment.Text != "We were looking for a place where the children could play safely." || !PracticeTailReady(units[0]) {
		t.Fatalf("cross-chunk sentence fragmented or lost words: %+v", units)
	}
	after, _ := json.Marshal(source[:len(first)])
	if string(before) != string(after) {
		t.Fatal("later chunk rewrote old recognition IDs/content")
	}
}

func TestPracticeUnitsRetainPartialTranslations(t *testing.T) {
	source := practiceCaptionFixture("We were looking", "for the original", "recording.")
	source[1].Translation = "原来的"
	units := PracticeUnits(source)
	if len(units) != 1 || units[0].Segment.Translation != "" {
		t.Fatalf("partial translation presented as complete: %+v", units)
	}
	cues := units[0].Segment.SourceCues
	if len(cues) != len(source) {
		t.Fatal("source translation references lost")
	}
	for i, s := range source {
		want := SubtitleCue{ID: s.ID, Start: s.Start, End: s.End, Text: s.Text, Translation: s.Translation, Speaker: s.Speaker}
		if cues[i] != want {
			t.Fatalf("source metadata changed: %+v, want %+v", cues[i], want)
		}
	}
}
