package desktop

import (
	"strings"

	"earloop/internal/study"
)

// Focus keeps a source cursor, not a second transcript. Every exercise consumer
// gets its prompt/audio span here.
func (a *app) focusUnit(index int) (study.PracticeUnit, bool) {
	if !a.practiceActive() {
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

// focusUnitsOf derives the sentences of the focus page from a whole
// transcript. A last sentence that a transcription still being written has
// not ended is left out until it has. The source transcript, its identities
// and the saved cursor are never changed.
func focusUnitsOf(ep study.Episode) []study.PracticeUnit {
	units := study.PracticeUnits(ep.Segments)
	if ep.Pending != nil && len(units) > 0 && !study.PracticeTailReady(units[len(units)-1]) {
		units = units[:len(units)-1]
	}
	return units
}

// prepareFocusUnits sets the sentences of the focus page on entering it. It
// reports whether there is a sentence to practise.
func (a *app) prepareFocusUnits() bool {
	a.focus.units = focusUnitsOf(a.item().Episode)
	if len(a.focus.units) == 0 {
		a.notice = "本句转写尚未结束，字幕准备好后即可练习；已有原文保留在整集字幕中。"
		return false
	}
	return true
}

// refreshFocusUnits lets sentences that a transcription has just delivered
// join the page that is open on that episode.
func (a *app) refreshFocusUnits(id string) {
	if item := a.item(); a.practiceActive() && item != nil && item.Episode.ID == id {
		if units := focusUnitsOf(item.Episode); len(units) > 0 {
			a.focus.units = units
		}
	}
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
