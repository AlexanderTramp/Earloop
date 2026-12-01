package desktop

import (
	"strings"

	"earloop/internal/study"
)

// Focus keeps a source cursor, not a second transcript. Every exercise consumer
// gets its prompt/audio span here; raw context browsing deliberately bypasses it.
func (a *app) focusUnit(index int) (study.PracticeUnit, bool) {
	if !a.practiceActive() || a.practiceContext {
		return study.PracticeUnit{}, false
	}
	for _, unit := range a.focus.units {
		if index >= unit.First && index <= unit.Last {
			return unit, true
		}
	}
	return study.PracticeUnit{}, false
}

func (a *app) sentenceBounds() (int, int) {
	index := a.index()
	if unit, ok := a.focusUnit(index); ok {
		return unit.First, unit.Last
	}
	return index, index
}

func (a *app) focusSpans(units []study.PracticeUnit) {
	item := a.item()
	a.focus.units = units
	item.Session.FocusSpans = make([]study.PracticeSpan, len(units))
	for i, unit := range units {
		item.Session.FocusSpans[i] = study.PracticeSpan{
			StartID: item.Episode.Segments[unit.First].ID,
			EndID:   item.Episode.Segments[unit.Last].ID,
		}
	}
}

// Called only on explicit entry, never in a playback tick or an ASR callback.
// Legacy range ends expand to complete available sentences without moving the
// saved raw cursor, erasing drafts or changing any Episode identity.
func (a *app) prepareFocusUnits() {
	item := a.item()
	start, end, ok := a.practiceBounds()
	if !ok {
		return
	}
	source := item.Episode.Segments
	if units, valid := study.ResolvePracticeSpans(source, item.Session.FocusSpans); valid && units[0].First == start && units[len(units)-1].Last == end {
		a.focus.units = units
		return
	}
	all := study.PracticeUnits(source)
	var units []study.PracticeUnit
	for _, unit := range all {
		if unit.Last >= start && unit.First <= end {
			units = append(units, unit)
		}
	}
	if len(units) == 0 {
		return
	}
	item.Session.Practice.StartID = source[units[0].First].ID
	item.Session.Practice.EndID = source[units[len(units)-1].Last].ID
	a.focusSpans(units)
	if last := units[len(units)-1]; item.Episode.Pending != nil && last.Last == len(source)-1 && !study.PracticeTailReady(last) {
		a.notice = "本句转写尚未结束，暂时保留已有原文；后续字幕准备好后可重新选段。"
	}
}

// selectFocusRange chooses the duration using complete derived units, then
// stores only their existing raw bounds and explicit source-span references.
func selectFocusRange(ep study.Episode, from int) (*study.PracticeRange, []study.PracticeUnit) {
	units := study.PracticeUnits(ep.Segments)
	if ep.Pending != nil && len(units) > 0 && !study.PracticeTailReady(units[len(units)-1]) {
		units = units[:len(units)-1]
	}
	first := -1
	prompts := make([]study.Segment, len(units))
	for i, unit := range units {
		prompts[i] = unit.Segment
		if from >= unit.First && from <= unit.Last {
			first = i
		}
	}
	practice := study.SelectPracticeRange(prompts, first)
	start, end, ok := study.PracticeIndices(prompts, practice)
	if practice == nil || !ok {
		return nil, nil
	}
	selected := units[start : end+1]
	practice.StartID = ep.Segments[selected[0].First].ID
	practice.EndID = ep.Segments[selected[len(selected)-1].Last].ID
	return practice, selected
}

func (a *app) exerciseSourceIDs(id string) []string {
	for _, unit := range a.focus.units {
		if unit.Segment.ID == id {
			ids := make([]string, 0, unit.Last-unit.First+1)
			for _, source := range a.item().Episode.Segments[unit.First : unit.Last+1] {
				ids = append(ids, source.ID)
			}
			return ids
		}
	}
	return []string{id}
}

func (a *app) focusBookmarked() bool {
	item := a.item()
	if unit, ok := a.focusUnit(a.index()); ok {
		for _, source := range item.Episode.Segments[unit.First : unit.Last+1] {
			if a.bookmarks[source.ID] {
				return true
			}
		}
		return false
	}
	return a.bookmarks[a.segment().ID]
}

func (a *app) toggleFocusBookmark() {
	saved := a.focusBookmarked()
	for _, id := range a.exerciseSourceIDs(a.segment().ID) {
		if a.bookmarks[id] != saved {
			continue
		}
		a.toggleBookmark(id)
	}
}

// Translation may arrive after a prompt was frozen. Refresh only that field;
// the selected words, identities and audio boundaries never change here.
func (a *app) refreshFocusTranslations(changed map[string]string) {
	source := a.item().Episode.Segments
	for i := range a.focus.units {
		unit := &a.focus.units[i]
		affected, complete, size := false, true, 0
		for _, segment := range source[unit.First : unit.Last+1] {
			if _, ok := changed[segment.ID]; ok {
				affected = true
			}
			complete = complete && strings.TrimSpace(segment.Translation) != ""
			size += len(segment.Translation)
		}
		if !affected {
			continue
		}
		if !complete {
			unit.Segment.Translation = ""
			continue
		}
		if unit.First == unit.Last {
			unit.Segment.Translation = source[unit.First].Translation
			continue
		}
		var translation strings.Builder
		translation.Grow(size + unit.Last - unit.First)
		for index := unit.First; index <= unit.Last; index++ {
			if index > unit.First {
				translation.WriteByte(' ')
			}
			translation.WriteString(source[index].Translation)
		}
		unit.Segment.Translation = translation.String()
	}
}
