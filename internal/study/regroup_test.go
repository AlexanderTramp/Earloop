package study

import (
	"reflect"
	"testing"
)

func TestRegroupJoinsCuesAndMapsOldIDs(t *testing.T) {
	raw := parseGroupingFixture(t, groupingFixture("ttml", []string{
		"and then decide,", "but I need to go.", "Is that fine?", "Yes.",
	}, nil))
	for i := range raw {
		raw[i].Translation = "旧译文"
	}
	got, mapping := Regroup(raw, GroupSentences)
	if len(got) != 3 || len(got[0].SourceCues) != 2 || got[1].ID != raw[2].ID || got[2].ID != raw[3].ID {
		t.Fatalf("regrouped = %+v", got)
	}
	if got[0].Translation != "" {
		t.Fatalf("a unit with new boundaries kept a translation that does not fit: %q", got[0].Translation)
	}
	if got[1].Translation != "旧译文" || got[2].Translation != "旧译文" {
		t.Fatalf("units that did not change lost their translation: %+v", got)
	}
	for i, want := range []string{got[0].ID, got[0].ID, got[1].ID, got[2].ID} {
		if mapping[raw[i].ID] != want {
			t.Fatalf("mapping[%d] = %q, want %q", i, mapping[raw[i].ID], want)
		}
	}
}

func TestRegroupIsStableAndUndoesOldGroups(t *testing.T) {
	raw := parseGroupingFixture(t, groupingFixture("srt", []string{
		"We need to", "finish this sentence.", "Another sentence.",
	}, nil))
	old := GroupSubtitles(raw)
	again, mapping := Regroup(old, GroupSubtitles)
	if !reflect.DeepEqual(again, old) {
		t.Fatalf("regrouping with the same rules changed units: %+v", again)
	}
	if mapping[old[0].ID] != old[0].ID || mapping[old[1].ID] != old[1].ID {
		t.Fatalf("mapping = %v", mapping)
	}
	// Rules that join nothing split the old group back into its cues.
	split, mapping := Regroup(old, func(s []Segment) []Segment { return s })
	if len(split) != 3 || split[0].ID != raw[0].ID || mapping[old[0].ID] != raw[0].ID {
		t.Fatalf("split = %+v, mapping %v", split, mapping)
	}
}

func TestRegroupKeepsTranslationsOfTheFile(t *testing.T) {
	raw := parseGroupingFixture(t, groupingFixture("srt", []string{
		"I wanted to\n我想", "tell you the truth.\n告诉你真相。",
	}, nil))
	old := GroupSubtitles(raw)
	if len(old) != 1 || old[0].Translation == "" {
		t.Fatalf("bilingual cues were not joined: %+v", old)
	}
	// The same rules leave the unit alone; rules that join nothing give each
	// cue back the translation the file had for it.
	if same, _ := Regroup(old, GroupSubtitles); !reflect.DeepEqual(same, old) {
		t.Fatalf("an unchanged unit lost its translation: %+v", same)
	}
	split, _ := Regroup(old, func(s []Segment) []Segment { return s })
	if len(split) != 2 || split[0].Translation != "我想" || split[1].Translation != "告诉你真相。" {
		t.Fatalf("cues lost the file's translation: %+v", split)
	}
}
