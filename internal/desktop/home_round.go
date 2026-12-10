package desktop

import (
	"fmt"

	"earloop/internal/library"
	"earloop/internal/study"
)

// roundStanding says how the cursor of a session stands to its round.
type roundStanding int

const (
	// roundFree: no round is going on.
	roundFree roundStanding = iota
	// roundOn: a round is going on and the cursor is on one of its sentences.
	roundOn
	// roundAway: a round is going on and the cursor has left it.
	roundAway
)

// homeCardModel is what the main card of the home page says: the source and
// the way of practising, where the learner is, and the action that goes on.
type homeCardModel struct {
	source, progress, action string
	standing                 roundStanding
	// free is set when the card also offers practising without a round.
	free bool
	// roundDone and roundSize place the learner in the round (the sentence they
	// are on, of the sentences it has); both are 0 without a round on it.
	roundDone, roundSize int
	// fraction is how far the learner is through the whole episode, 0 to 1.
	fraction float32
}

// homeCardOf describes the main card for a suggested episode. Positions are
// counted in whole sentences, as the study page counts them.
func (a *app) homeCardOf(s homePractice) homeCardModel {
	item := a.items[s.index]
	segments := item.Episode.Segments
	units := a.homeUnitsOf(item.Episode)
	standing, done, size := roundStandingOf(segments, units, item.Session.Round, s.segment)
	cur := max(0, unitIndexAt(units, s.segment))
	m := homeCardModel{standing: standing, source: sourceLabel(item.Episode)}
	if len(units) > 0 {
		m.fraction = float32(cur+1) / float32(len(units))
	}
	if s.resume {
		m.source += " · " + a.methodNameOf(item.Session.Mode)
	}
	at := clock(s.position)
	switch standing {
	case roundOn:
		m.progress = fmt.Sprintf("本轮第 %d / %d 句 · 全篇第 %d 句 · %s", done, size, cur+1, at)
		m.action = "继续本轮"
		m.roundDone, m.roundSize = done, size
		return m
	case roundAway:
		m.progress = fmt.Sprintf("已离开本轮 · 全篇第 %d 句 · %s", cur+1, at)
		m.action, m.free = "回到本轮", true
		m.roundSize = size
		return m
	}
	if awaitsSubtitles(item.Episode, units, item.Session.Round, s.segment) {
		m.progress = "后续字幕准备中"
		if len(units) > 0 {
			m.progress = fmt.Sprintf("全篇第 %d / %d 句 · 后续字幕准备中", min(cur+1, len(units)), len(units))
		}
		m.action = "返回播放"
		return m
	}
	m.progress = fmt.Sprintf("全篇第 %d / %d 句 · %s", cur+1, len(units), at)
	m.free = true
	first, count := nextRound(segments, units, item.Session.Round, s.segment, a.homeRoundSize(item))
	switch {
	case first == cur && s.resume:
		m.action = fmt.Sprintf("从这里练 %d 句", count)
	case first == cur:
		m.action = fmt.Sprintf("开始练习 %d 句", count)
	case first == 0:
		m.action = fmt.Sprintf("从头练 %d 句", count)
	default:
		m.action = fmt.Sprintf("接着练 %d 句", count)
	}
	return m
}

// homeStartLabel is the main action of the home card: go on with the round
// being practised, go back to it, or begin a round of the sentences that can
// really be practised.
func (a *app) homeStartLabel(s homePractice) string { return a.homeCardOf(s).action }

// homeRoundSize is the length of the round the home card offers for an
// episode: the lesson of a new learner is a short one, the others follow the
// size last chosen.
func (a *app) homeRoundSize(item library.Item) int {
	if a.isFirstLesson(item) && !studied(item) {
		return firstLessonSize
	}
	return a.roundSize()
}

// studied says that the learner has opened the episode to practise it. Stored
// sessions from before the mark was kept are told by what they hold.
func studied(item library.Item) bool {
	s, segments := item.Session, item.Episode.Segments
	if s.Opened || s.Round != nil || s.Rounds > 0 || s.Finishes > 0 || len(s.Drafts) > 0 || len(s.FillAttempts) > 0 || len(s.WordAttempts) > 0 {
		return true
	}
	return len(segments) > 0 && (s.SegmentID != segments[0].ID && s.SegmentID != "" || s.Position > segments[0].Start+0.5)
}

// methodNameOf is the way of practising a mode was left in: the choice of the
// listening or dictation menu, or the name of the mode.
func (a *app) methodNameOf(mode study.Mode) string {
	switch mode {
	case study.Watch:
		return []string{"带字幕听", "关键词盲听", "完全盲听"}[min(max(a.listening.Blind, 0), 2)]
	case study.Dictation:
		return []string{"整句听写", "听音填空", "听音选词"}[min(max(a.listening.AnswerMode, 0), 2)]
	}
	return modeName(mode)
}

// roundStandingOf says how a cursor on the subtitle block cursor stands to the
// unfinished round r of an episode, with the sentence it is on in the round and
// the round's length when it is on it.
func roundStandingOf(segments []study.Segment, units []study.PracticeUnit, r *study.Round, cursor int) (standing roundStanding, done, size int) {
	if r == nil || r.Done {
		return roundFree, 0, 0
	}
	span, ok := roundSpanIn(segments, units, r, cursor)
	switch {
	case !ok:
		return roundFree, 0, 0
	case !span.inside():
		return roundAway, 0, span.last - span.first + 1
	}
	return roundOn, span.cur - span.first + 1, span.last - span.first + 1
}

// homeUnitsOf are the sentences of an episode for the home page, derived once
// per transcript.
func (a *app) homeUnitsOf(ep study.Episode) []study.PracticeUnit {
	if a.homeUnits == nil {
		a.homeUnits = map[string]unitCache{}
	}
	pending := ep.Pending != nil
	cache, ok := a.homeUnits[ep.ID]
	if !ok || !cache.valid || cache.version != ep.TranscriptVersion || cache.count != len(ep.Segments) || cache.pending != pending || cache.gaps != gapsOf(ep) {
		cache = unitCache{valid: true, episode: ep.ID, version: ep.TranscriptVersion, count: len(ep.Segments), pending: pending, gaps: gapsOf(ep), units: practiceUnitsOf(ep)}
		a.homeUnits[ep.ID] = cache
	}
	return cache.units
}

// startHomeRound opens the suggested episode and goes on with its round, goes
// back to it, or begins one of the sentences that can really be practised.
func (a *app) startHomeRound(s homePractice) {
	item := a.items[s.index]
	size := a.homeRoundSize(item)
	a.openHomePractice(s)
	if a.page != pageStudy || a.item() == nil {
		return
	}
	if _, span, ok := a.activeRound(); ok {
		// A round left half way is gone back to, never dropped for a new one.
		if !span.inside() {
			a.returnToRound()
		}
		return
	}
	if awaitsSubtitles(item.Episode, a.sentenceUnits(), item.Session.Round, a.index()) {
		// Nothing to practise yet: the episode only plays on.
		return
	}
	a.beginRound(size, false)
}

// openFreePractice opens the suggested episode where it was left, without a
// round.
func (a *app) openFreePractice(s homePractice) { a.openHomePractice(s) }
