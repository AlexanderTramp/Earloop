package study

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func practiceTestSegments(times ...[2]float64) []Segment {
	segments := make([]Segment, len(times))
	for i, span := range times {
		segments[i] = Segment{
			ID: fmt.Sprintf("source-unit-%d", i), Start: span[0], End: span[1],
			Text: fmt.Sprintf("Original sentence %d", i), Translation: "原文译文",
		}
	}
	return segments
}

func TestSelectPracticeRange(t *testing.T) {
	cases := []struct {
		name  string
		times [][2]float64
		start int
		end   int
	}{
		{"exact120", [][2]float64{{30, 90}, {90, 150}, {150, 175}}, 0, 1},
		{"nearestAfterTarget", [][2]float64{{0, 60}, {60, 100}, {101, 125}, {126, 149}}, 0, 2},
		{"nearestBeforeTarget", [][2]float64{{0, 60}, {60, 115}, {116, 135}}, 0, 1},
		{"nearestTieEarlier", [][2]float64{{0, 50}, {52, 110}, {111, 130}}, 0, 1},
		{"inclusive150", [][2]float64{{0, 80}, {80, 150}, {150, 160}}, 0, 1},
		{"shortRemainder", [][2]float64{{8, 30}, {33, 55}}, 0, 1},
		{"longFirstWhole", [][2]float64{{5, 205}, {205, 210}}, 0, 0},
		{"gapAtThreshold", [][2]float64{{0, 30}, {40, 120}}, 0, 0},
		{"longGap", [][2]float64{{0, 50}, {80, 120}}, 0, 0},
		{"ordinaryPauseIncluded", [][2]float64{{0, 60}, {69, 120}}, 0, 1},
		{"targetUnavailable", [][2]float64{{0, 80}, {80, 151}}, 0, 0},
		{"startLater", [][2]float64{{0, 30}, {100, 160}, {161, 220}, {220, 250}}, 1, 2},
		{"notReady", [][2]float64{{15, 19}}, 0, 0},
		{"overlapUsesCoveredExtentForGap", [][2]float64{{0, 100}, {1, 20}, {25, 120}, {125, 140}}, 0, 2},
		{"overlapCannotShrinkDuration", [][2]float64{{0, 145}, {1, 20}, {25, 160}}, 0, 0},
		{"empty", nil, 0, -1},
		{"negativeStart", [][2]float64{{0, 30}}, -1, -1},
		{"startAtEnd", [][2]float64{{0, 30}}, 1, -1},
		{"startBeyondEnd", [][2]float64{{0, 30}}, 20, -1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			segments := practiceTestSegments(c.times...)
			before := append([]Segment{}, segments...)
			practice := SelectPracticeRange(segments, c.start)
			if !reflect.DeepEqual(segments, before) {
				t.Fatal("selection changed source units")
			}
			if c.end == -1 {
				if practice != nil {
					t.Fatalf("got %+v, want nil", practice)
				}
				return
			}
			want := &PracticeRange{StartID: segments[c.start].ID, EndID: segments[c.end].ID}
			if !reflect.DeepEqual(practice, want) {
				t.Fatalf("got %+v, want %+v", practice, want)
			}
			if again := SelectPracticeRange(segments, c.start); !reflect.DeepEqual(again, practice) {
				t.Fatalf("selection is nondeterministic: %+v then %+v", practice, again)
			}
			start, end, ok := PracticeIndices(segments, practice)
			if !ok || start != c.start || end != c.end {
				t.Fatalf("resolved (%d, %d, %v), want (%d, %d, true)", start, end, ok, c.start, c.end)
			}
		})
	}
}

func TestPracticeIndices(t *testing.T) {
	segments := practiceTestSegments([2]float64{0, 10}, [2]float64{10, 20}, [2]float64{20, 30})
	cases := []struct {
		name     string
		segments []Segment
		practice *PracticeRange
		start    int
		end      int
		ok       bool
	}{
		{"wholeEpisode", segments, nil, 0, 2, true},
		{"emptyWholeEpisode", nil, nil, -1, -1, false},
		{"emptyRange", nil, &PracticeRange{StartID: "a", EndID: "b"}, -1, -1, false},
		{"single", segments, &PracticeRange{StartID: segments[1].ID, EndID: segments[1].ID}, 1, 1, true},
		{"subset", segments, &PracticeRange{StartID: segments[1].ID, EndID: segments[2].ID}, 1, 2, true},
		{"missingStart", segments, &PracticeRange{StartID: "missing", EndID: segments[2].ID}, -1, -1, false},
		{"missingEnd", segments, &PracticeRange{StartID: segments[1].ID, EndID: "missing"}, -1, -1, false},
		{"reversed", segments, &PracticeRange{StartID: segments[2].ID, EndID: segments[0].ID}, -1, -1, false},
		{"uninitialized", segments, &PracticeRange{}, -1, -1, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			start, end, ok := PracticeIndices(c.segments, c.practice)
			if start != c.start || end != c.end || ok != c.ok {
				t.Fatalf("got (%d, %d, %v), want (%d, %d, %v)", start, end, ok, c.start, c.end, c.ok)
			}
		})
	}
}

func TestPracticeSessionJSONRoundTrip(t *testing.T) {
	for _, completed := range []bool{false, true} {
		session := Session{
			SegmentID: "unit-b", Position: 43, Mode: Dictation, Rate: 0.8, Loop: true,
			Drafts:   map[string]string{"unit-b": "unfinished answer"},
			Practice: &PracticeRange{StartID: "unit-a", EndID: "unit-c", Started: true, Completed: completed},
		}
		data, err := json.Marshal(session)
		if err != nil {
			t.Fatal(err)
		}
		var restored Session
		if err := json.Unmarshal(data, &restored); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(session, restored) {
			t.Fatalf("session changed: got %+v, want %+v", restored, session)
		}
	}
	var legacy Session
	if err := json.Unmarshal([]byte(`{"segmentId":"unit-b","position":43,"mode":"watch"}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.Practice != nil {
		t.Fatal("legacy session acquired a practice range")
	}
}

func TestPracticeRangeFrozenAcrossAppend(t *testing.T) {
	segments := practiceTestSegments([2]float64{10, 40}, [2]float64{42, 60})
	practice := SelectPracticeRange(segments, 0)
	data, err := json.Marshal(Session{SegmentID: segments[0].ID, Practice: practice})
	if err != nil {
		t.Fatal(err)
	}
	segments = append(segments, Segment{ID: "later-unit", Start: 61, End: 130, Text: "Later text"})
	var restored Session
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	for _, frozen := range []*PracticeRange{practice, restored.Practice} {
		start, end, ok := PracticeIndices(segments, frozen)
		if !ok || start != 0 || end != 1 || frozen.EndID != segments[1].ID {
			t.Fatalf("append changed frozen boundary: %+v (%d, %d, %v)", frozen, start, end, ok)
		}
	}
	if fresh := SelectPracticeRange(segments, 0); fresh.EndID != "later-unit" {
		t.Fatalf("fixture should offer a longer new selection: %+v", fresh)
	}
}

func TestPracticeRangesContinueWithoutSkippingOrRepeating(t *testing.T) {
	segments := practiceTestSegments(
		[2]float64{0, 60}, [2]float64{60, 120}, [2]float64{121, 180},
		[2]float64{181, 240}, [2]float64{260, 280}, [2]float64{280, 500},
		[2]float64{501, 510}, [2]float64{511, 530},
	)
	var visited []string
	for next := 0; next < len(segments); {
		practice := SelectPracticeRange(segments, next)
		start, end, ok := PracticeIndices(segments, practice)
		if !ok || start != next || end < start {
			t.Fatalf("invalid next range: %+v (%d, %d, %v)", practice, start, end, ok)
		}
		for i := start; i <= end; i++ {
			visited = append(visited, segments[i].ID)
		}
		next = end + 1
	}
	if len(visited) != len(segments) {
		t.Fatalf("visited %d units, want %d", len(visited), len(segments))
	}
	for i, id := range visited {
		if id != segments[i].ID {
			t.Fatalf("unit %d: visited %q, want %q", i, id, segments[i].ID)
		}
	}
}
