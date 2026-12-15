package desktop

import (
	"fmt"
	"time"

	"earloop/internal/library"
	"earloop/internal/playback"
	"earloop/internal/progress"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// maxPlayStep is the longest stretch of media between two playback ticks that
// still counts as played through; a longer one is a seek.
const maxPlayStep = 1.5

// dayFormat is how a day is written in the star ledger.
const dayFormat = "2006-01-02"

// learning is what the learner has done in the open episode.
type learning struct {
	episodeID string
	record    progress.Record
	// lastPos is where the previous tick found the playback, or -1 when it was
	// not playing.
	lastPos float64
	dirty   bool
}

// starBook is every star earned, summed up for the pages that show them.
type starBook struct {
	loaded    bool
	byEpisode map[string]progress.Earned
	byDay     map[string]int
	list      []library.Star
	total     int
}

// loadStars reads the star ledger once; it is kept up to date by award.
func (a *app) loadStars() {
	if a.stars.loaded {
		return
	}
	a.stars = starBook{loaded: true, byEpisode: map[string]progress.Earned{}, byDay: map[string]int{}}
	if a.store == nil {
		return
	}
	stars, err := a.store.Stars()
	if err != nil {
		a.reportError("星星记录无法读取：" + err.Error())
		return
	}
	for _, s := range stars {
		a.stars.add(s)
	}
}

func (b *starBook) add(s library.Star) {
	if b.byEpisode[s.EpisodeID] == nil {
		b.byEpisode[s.EpisodeID] = progress.Earned{}
	}
	b.byEpisode[s.EpisodeID][s.Ability] = true
	b.byDay[s.Day]++
	b.list = append(b.list, s)
	b.total++
}

// earnedOf is the stars an episode has.
func (a *app) earnedOf(episodeID string) progress.Earned {
	a.loadStars()
	return a.stars.byEpisode[episodeID]
}

// totalStars is every star the learner has earned.
func (a *app) totalStars() int {
	a.loadStars()
	return a.stars.total
}

// offeredFor are the abilities that can be practised on an episode, in the
// order they unlock: only watching, unless the episode is in English.
func (a *app) offeredFor(ep study.Episode) []study.Mode {
	if !isEnglish(ep) {
		return []study.Mode{study.Watch}
	}
	modes := offeredModes()
	offered := make([]study.Mode, len(modes))
	for i, m := range modes {
		offered[i] = m.value
	}
	return offered
}

// modeUnlocked reports whether the open episode may be practised in mode.
func (a *app) modeUnlocked(mode study.Mode) bool {
	item := a.item()
	if item == nil {
		return false
	}
	if !a.prefs.StarMode {
		return true
	}
	return progress.Unlocked(mode, a.earnedOf(item.Episode.ID), a.offeredFor(item.Episode))
}

// episodeStarRow shows the stars of an episode, when star mode is on.
func (a *app) episodeStarRow(c *ui.Context, key, episodeID string, size float32) {
	if a.prefs.StarMode {
		episodeStars(c, key, a.earnedOf(episodeID), size)
	}
}

// openLearning is the progress of the open episode, read from the store the
// first time it is needed and again when another episode is opened.
func (a *app) openLearning() *learning {
	item := a.item()
	if item == nil {
		return nil
	}
	if a.learn.episodeID != item.Episode.ID {
		a.saveLearning()
		rec, err := a.store.Record(item.Episode.ID)
		if err != nil {
			a.reportError(err.Error())
		}
		a.learn = learning{episodeID: item.Episode.ID, record: rec, lastPos: -1}
	}
	return &a.learn
}

// saveLearning stores the progress of the open episode when it changed.
func (a *app) saveLearning() {
	l := &a.learn
	if !l.dirty || l.episodeID == "" {
		return
	}
	if err := a.store.SaveRecord(l.episodeID, l.record); err != nil {
		a.reportError("学习记录未保存：" + err.Error())
		return
	}
	l.dirty = false
}

// fractionOf is how far the learner is in an ability of the open episode.
func (a *app) fractionOf(mode study.Mode) float64 {
	l := a.openLearning()
	if l == nil {
		return 0
	}
	return l.record.Fraction(mode, a.item().Episode.Segments)
}

// trackWatching adds what the player has just played to the episode's progress.
// Only playing counts: a seek is told from it by the size of the step.
func (a *app) trackWatching(p *playback.Player) {
	if !a.prefs.StarMode {
		return
	}
	l := a.openLearning()
	if l == nil {
		return
	}
	if !p.Ready() || !p.Playing() || time.Now().Before(a.seekSettles) {
		l.lastPos = -1
		return
	}
	if length := p.Duration().Seconds(); length > 0 && length != l.record.Length {
		l.record.Length, l.dirty = length, true
	}
	pos := p.Position().Seconds()
	if step := pos - l.lastPos; l.lastPos >= 0 && step > 0 && step <= maxPlayStep {
		l.record.AddWatched(l.lastPos, pos)
		l.dirty = true
		a.awardWhenDone(study.Watch)
	}
	l.lastPos = pos
}

// noteSentence records that a sentence was done well in a practice mode, if
// score is high enough.
func (a *app) noteSentence(mode study.Mode, segmentID string, score int) {
	if !a.prefs.StarMode || score < progress.PassScore {
		return
	}
	if l := a.openLearning(); l != nil {
		fresh := false
		for _, id := range a.exerciseSourceIDs(segmentID) {
			if l.record.MarkSentence(mode, id) {
				l.dirty = true
				fresh = true
			}
		}
		if fresh {
			a.awardWhenDone(mode)
		}
	}
}

// awardWhenDone gives the open episode the star of an ability once the learner
// has done enough of it. A transcript that speech recognition is still writing
// is not the whole episode yet, so its sentences do not count.
func (a *app) awardWhenDone(mode study.Mode) {
	item := a.item()
	if item == nil || !a.prefs.StarMode {
		return
	}
	earned := a.earnedOf(item.Episode.ID)
	if earned[mode] || mode != study.Watch && item.Episode.Pending != nil {
		return
	}
	if !progress.Reached(mode, a.fractionOf(mode)) {
		return
	}
	before := a.totalStars()
	fresh, err := a.store.AwardStar(item.Episode.ID, mode, time.Now().Format(dayFormat))
	if err != nil {
		a.reportError("星星未保存：" + err.Error())
		return
	}
	if !fresh {
		return
	}
	a.stars.add(library.Star{EpisodeID: item.Episode.ID, Ability: mode, Day: time.Now().Format(dayFormat)})
	a.saveLearning()
	a.notice = a.starNotice(mode, before)
	if before < progress.LoopLevel && a.stars.total >= progress.LoopLevel {
		a.egg.start = time.Now()
		a.setRainbowTheme(true)
	}
}

// starNotice tells of a new star, and of what it opened or turned the rank into.
func (a *app) starNotice(mode study.Mode, before int) string {
	text := fmt.Sprintf("获得 1 颗星星：%s（累计 %d 颗）", modeName(mode), a.stars.total)
	if next := nextMode(mode, a.offeredFor(a.item().Episode)); next != "" {
		text += fmt.Sprintf("，已解锁「%s」", modeName(next))
	}
	was, now := progress.RankOf(before), progress.RankOf(a.stars.total)
	switch {
	case now.Loops > was.Loops:
		text += "，获得黄金声环！"
	case now.Suns > was.Suns:
		text += "，升级为太阳"
	case now.Moons > was.Moons:
		text += "，升级为月亮"
	}
	return text
}

// nextMode is the ability that follows mode among those offered, or empty.
func nextMode(mode study.Mode, offered []study.Mode) study.Mode {
	for i, m := range offered {
		if m == mode && i+1 < len(offered) {
			return offered[i+1]
		}
	}
	return ""
}

// modeName is how an ability is called on the page.
func modeName(mode study.Mode) string {
	for _, m := range studyModes {
		if m.value == mode {
			return m.name
		}
	}
	return string(mode)
}
