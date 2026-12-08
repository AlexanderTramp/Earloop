package study

// Regroup rebuilds the units of an already imported transcript with group,
// starting again from the original cues that merged units keep. Units that come
// out unchanged are returned as they were, translation included. A unit made
// of different cues keeps a translation only when the subtitle file supplied
// one for every cue; the translation the app wrote for a former unit does not
// fit the new boundaries. oldToNew maps every source ID to the unit that holds
// its first cue.
func Regroup(segments []Segment, group func([]Segment) []Segment) (regrouped []Segment, oldToNew map[string]string) {
	var cues []Segment
	for _, segment := range segments {
		if len(segment.SourceCues) == 0 {
			segment.Translation = ""
			cues = append(cues, segment)
			continue
		}
		for _, cue := range segment.SourceCues {
			cues = append(cues, Segment{ID: cue.ID, Start: cue.Start, End: cue.End, Text: cue.Text, Translation: cue.Translation, Speaker: cue.Speaker})
		}
	}
	grouped := group(cues)

	previous := make(map[string]Segment, len(segments))
	for _, segment := range segments {
		previous[segment.ID] = segment
	}
	unitOfCue := make(map[string]string, len(cues))
	regrouped = make([]Segment, 0, len(grouped))
	for _, unit := range grouped {
		switch old, kept := previous[unit.ID]; {
		case kept && sameUnit(old, unit):
			unit = old
		case len(unit.SourceCues) > 1 && !allCuesTranslated(unit.SourceCues):
			unit.Translation = ""
		}
		regrouped = append(regrouped, unit)
		if len(unit.SourceCues) == 0 {
			unitOfCue[unit.ID] = unit.ID
		}
		for _, cue := range unit.SourceCues {
			unitOfCue[cue.ID] = unit.ID
		}
	}
	oldToNew = make(map[string]string, len(segments))
	for _, segment := range segments {
		first := segment.ID
		if len(segment.SourceCues) != 0 {
			first = segment.SourceCues[0].ID
		}
		if id, ok := unitOfCue[first]; ok {
			oldToNew[segment.ID] = id
		}
	}
	return regrouped, oldToNew
}

// sameUnit reports whether two segments hold the same cues in the same times.
func sameUnit(a, b Segment) bool {
	if a.Start != b.Start || a.End != b.End || a.Speaker != b.Speaker || len(a.SourceCues) != len(b.SourceCues) {
		return false
	}
	for i := range a.SourceCues {
		if a.SourceCues[i].ID != b.SourceCues[i].ID {
			return false
		}
	}
	return true
}

func allCuesTranslated(cues []SubtitleCue) bool {
	for _, cue := range cues {
		if cue.Translation == "" {
			return false
		}
	}
	return true
}
