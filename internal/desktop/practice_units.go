package desktop

import (
	"sort"

	"earloop/internal/study"
)

// practiceState holds what the study page derives for practising by whole
// sentences. The episode's session owns the cursor, drafts and progress.
type practiceState struct {
	// Finished is set once the last sentence has been practised; the task
	// area then shows the end screen until the learner goes on from it.
	Finished bool
	// RoundEnd is set when a round is done; the task area then shows what the
	// round came to until the learner chooses another round or stops.
	RoundEnd bool

	cache unitCache
	// sentences are the units that rounds count, in every mode.
	sentences unitCache
}

// unitCache remembers the sentences derived from one transcript, so that the
// many reads of a frame do not derive them again.
type unitCache struct {
	valid   bool
	episode string
	version string
	count   int
	pending bool
	gaps    int
	units   []study.PracticeUnit
}

// gapsOf is how many stretches of an episode's transcript are still to be
// made, which change the sentences around them.
func gapsOf(ep study.Episode) int {
	if ep.Pending == nil {
		return 0
	}
	return len(ep.Pending.Skipped)
}

// practiceUnitsActive says that the study page practises by whole sentences:
// in every mode except watching with captions, which follows the subtitle
// blocks as they are played.
func (a *app) practiceUnitsActive() bool {
	item := a.item()
	return a.page == pageStudy && item != nil && (item.Session.Mode != study.Watch || a.blindListeningActive())
}

// practiceUnits returns the sentences to practise, or nil while the page
// follows subtitle blocks. A last sentence that a transcription still being
// written has not ended is left out until it has. The source transcript, its
// identities and the saved cursor are never changed.
func (a *app) practiceUnits() []study.PracticeUnit {
	if !a.practiceUnitsActive() {
		return nil
	}
	ep := a.item().Episode
	cache := &a.practice.cache
	pending := ep.Pending != nil
	if !cache.valid || cache.episode != ep.ID || cache.version != ep.TranscriptVersion || cache.count != len(ep.Segments) || cache.pending != pending || cache.gaps != gapsOf(ep) {
		*cache = unitCache{valid: true, episode: ep.ID, version: ep.TranscriptVersion, count: len(ep.Segments), pending: pending, gaps: gapsOf(ep), units: practiceUnitsOf(ep)}
	}
	return cache.units
}

// invalidatePracticeUnits makes the next read derive the sentences again, as
// after translations arrive, which the sentences carry.
func (a *app) invalidatePracticeUnits() {
	a.practice.cache = unitCache{}
	a.practice.sentences = unitCache{}
}

func practiceUnitsOf(ep study.Episode) []study.PracticeUnit {
	var gaps []study.Span
	if ep.Pending != nil {
		gaps = ep.Pending.Skipped
	}
	units := study.PracticeUnitsAround(ep.Segments, gaps)
	if ep.Pending != nil && len(units) > 0 && !study.PracticeTailReady(units[len(units)-1]) {
		units = units[:len(units)-1]
	}
	return units
}

// unitIndexAt is the position in units of the sentence that holds the
// subtitle block index, or -1.
func unitIndexAt(units []study.PracticeUnit, index int) int {
	i := sort.Search(len(units), func(i int) bool { return units[i].Last >= index })
	if i < len(units) && units[i].First <= index {
		return i
	}
	return -1
}

// practiceUnitAt is the sentence that holds the subtitle block index.
func (a *app) practiceUnitAt(index int) (study.PracticeUnit, bool) {
	units := a.practiceUnits()
	if i := unitIndexAt(units, index); i >= 0 {
		return units[i], true
	}
	return study.PracticeUnit{}, false
}

// keepCursorInUnits moves a cursor that lies in a sentence whose transcription
// has not ended to the last finished sentence, where practice goes on until
// the rest arrives.
func (a *app) keepCursorInUnits() {
	units := a.practiceUnits()
	if len(units) == 0 || unitIndexAt(units, a.index()) >= 0 {
		return
	}
	a.seek(units[len(units)-1].First, false)
	a.notice = "本句转写尚未结束，暂时从上一句练习；字幕准备好后会加入练习。"
}

// sentenceBounds are the first and last subtitle block of the sentence the
// learner is on.
func (a *app) sentenceBounds() (int, int) {
	index := a.index()
	if unit, ok := a.practiceUnitAt(index); ok {
		return unit.First, unit.Last
	}
	return index, index
}

// exerciseSourceIDs are the subtitle blocks that the prompt segment id stands
// for: its own, or those of the sentence it was merged from.
func (a *app) exerciseSourceIDs(id string) []string {
	for _, unit := range a.practiceUnits() {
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
