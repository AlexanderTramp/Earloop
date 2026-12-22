package desktop

import (
	"encoding/json"
	"fmt"
	"strings"

	"earloop/internal/dict"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// commonRank is the frequency rank up to which a word counts as everyday; the
// words above it, and the ones the dictionary does not know, count as rare.
const commonRank = 3000

// difficultyBook is what the app knows about how hard its episodes are: the
// estimates it worked out and the verdicts the learner gave. Each is kept per
// episode (or show) and read or computed on first use.
type difficultyBook struct {
	estimates map[string]estimateEntry
	verdicts  map[string]study.Difficulty
	// shows is the subscription each episode came from, and showVerdicts the
	// learner's verdict on each subscription.
	shows        map[string]showRef
	showVerdicts map[string]study.Difficulty
	// trail is how the latest verdicts compared with the estimates.
	trail       []trailEntry
	trailLoaded bool
}

// showRef is the subscription an episode came from; id is "" for an episode
// that came from elsewhere.
type showRef struct{ id, title string }

// trailEntry is one verdict set against its estimate: 0 when they agree, 1
// when the learner found the episode harder than estimated, -1 when easier.
type trailEntry struct {
	Episode string `json:"e"`
	Delta   int    `json:"d"`
}

// estimateEntry is an estimate with the transcript it was worked out from, so
// that it is redone when sentences are added or the transcript is replaced.
type estimateEntry struct {
	version   string
	sentences int
	estimate  study.Estimate
	ok        bool
}

// verdictSource says whose word the level is.
type verdictSource int

const (
	fromEstimate verdictSource = iota
	fromEpisode                // the learner judged this episode
	fromShow                   // the learner judged its whole show
)

// difficultyVerdict is what the app says about an episode's difficulty.
type difficultyVerdict struct {
	level  study.Difficulty
	source verdictSource
	// show is the subscription behind a fromShow verdict.
	show showRef
	// reason is the estimate's numbers, shown when there are any.
	reason string
}

// difficultyOf is the difficulty shown for an episode: the learner's verdict
// on it, else on its show, else the estimate. ok is false for an episode that
// has none of these: not in English, too short, or the dictionary is still
// loading.
func (a *app) difficultyOf(ep study.Episode) (difficultyVerdict, bool) {
	est, hasEstimate := a.estimateOf(ep)
	v := difficultyVerdict{}
	if hasEstimate {
		v.reason = est.Reason
	}
	if own := a.verdictOf(ep.ID); own != "" {
		v.level, v.source = own, fromEpisode
		return v, true
	}
	if level, show := a.showVerdictOf(ep.ID); level != "" {
		v.level, v.source, v.show = level, fromShow, show
		return v, true
	}
	if !hasEstimate {
		return difficultyVerdict{}, false
	}
	v.level = est.Level
	return v, true
}

// estimateOf works the estimate out once for each state of the transcript.
func (a *app) estimateOf(ep study.Episode) (study.Estimate, bool) {
	cached, seen := a.difficulty.estimates[ep.ID]
	if seen && cached.version == ep.TranscriptVersion && cached.sentences == len(ep.Segments) {
		return cached.estimate, cached.ok
	}
	d := a.dictionary()
	if d == nil || !isEnglish(ep) {
		return study.Estimate{}, false // the dictionary may still arrive, so no cache
	}
	rare := func(word string) bool {
		if strings.Contains(word, "'") {
			return false // contractions are made of the commonest words
		}
		entry, found := d.Lookup(word)
		return !found || entry.Rank == 0 || entry.Rank > commonRank
	}
	est, ok := study.EstimateDifficulty(ep.Segments, episodeHasVideo(ep), rare)
	if a.difficulty.estimates == nil {
		a.difficulty.estimates = map[string]estimateEntry{}
	}
	a.difficulty.estimates[ep.ID] = estimateEntry{version: ep.TranscriptVersion, sentences: len(ep.Segments), estimate: est, ok: ok}
	return est, ok
}

// verdictOf is the learner's verdict on an episode, read once from the store.
func (a *app) verdictOf(episodeID string) study.Difficulty {
	if v, seen := a.difficulty.verdicts[episodeID]; seen {
		return v
	}
	var v study.Difficulty
	if a.store != nil {
		var err error
		if v, err = a.store.Difficulty(episodeID); err != nil {
			a.reportError("难度反馈无法读取：" + err.Error())
		}
	}
	if a.difficulty.verdicts == nil {
		a.difficulty.verdicts = map[string]study.Difficulty{}
	}
	a.difficulty.verdicts[episodeID] = v
	return v
}

// showOf is the subscription an episode came from, read once.
func (a *app) showOf(episodeID string) showRef {
	if ref, seen := a.difficulty.shows[episodeID]; seen {
		return ref
	}
	var ref showRef
	if a.store != nil {
		show, ok, err := a.store.ShowOf(episodeID)
		if err != nil {
			a.reportError("订阅无法读取：" + err.Error())
		}
		if ok {
			ref = showRef{show.ID, show.Title}
		}
	}
	if a.difficulty.shows == nil {
		a.difficulty.shows = map[string]showRef{}
	}
	a.difficulty.shows[episodeID] = ref
	return ref
}

// showVerdictOf is the learner's verdict on the subscription an episode came
// from, and that subscription; "" when there is none.
func (a *app) showVerdictOf(episodeID string) (study.Difficulty, showRef) {
	ref := a.showOf(episodeID)
	if ref.id == "" {
		return "", ref
	}
	if v, seen := a.difficulty.showVerdicts[ref.id]; seen {
		return v, ref
	}
	v, err := a.store.ShowDifficulty(ref.id)
	if err != nil {
		a.reportError("难度反馈无法读取：" + err.Error())
	}
	if a.difficulty.showVerdicts == nil {
		a.difficulty.showVerdicts = map[string]study.Difficulty{}
	}
	a.difficulty.showVerdicts[ref.id] = v
	return v, ref
}

// setVerdict keeps the learner's verdict on an episode, or takes it back with
// "", which brings the estimate back. A verdict can lead to a suggestion.
func (a *app) setVerdict(ep study.Episode, level study.Difficulty) {
	if err := a.store.SetDifficulty(ep.ID, level); err != nil {
		a.reportError("难度反馈未保存：" + err.Error())
		return
	}
	if a.difficulty.verdicts == nil {
		a.difficulty.verdicts = map[string]study.Difficulty{}
	}
	a.difficulty.verdicts[ep.ID] = level
	a.recordTrail(ep, level)
	if level == "" {
		return
	}
	if !a.suggestShowVerdict(ep, level) {
		a.suggestLevelChange()
	}
}

// setShowVerdict keeps the learner's verdict on a whole subscription, or
// takes it back with "".
func (a *app) setShowVerdict(show showRef, level study.Difficulty) {
	if err := a.store.SetShowDifficulty(show.id, level); err != nil {
		a.reportError("难度反馈未保存：" + err.Error())
		return
	}
	if a.difficulty.showVerdicts == nil {
		a.difficulty.showVerdicts = map[string]study.Difficulty{}
	}
	a.difficulty.showVerdicts[show.id] = level
}

// difficultyLevels are the verdicts offered, hardest first.
var difficultyLevels = []study.Difficulty{study.Hard, study.Fitting, study.Easy}

// iconName is the drawing of a level: three bars, one more lit for each step.
func iconName(level study.Difficulty) string {
	switch level {
	case study.Easy:
		return "level-easy"
	case study.Hard:
		return "level-hard"
	}
	return "level-fit"
}

// text is the short line of a card: the level, and whose word it is.
func (v difficultyVerdict) text() string {
	switch v.source {
	case fromEpisode:
		return "难度：" + v.level.Label() + "（你的判断）"
	case fromShow:
		return "难度：" + v.level.Label() + "（按节目）"
	}
	return "难度：" + v.level.Label() + "（估计）"
}

// difficultyMenu lets the learner say how hard the episode is, and take the
// verdict back.
func (a *app) difficultyMenu(ep study.Episode, v difficultyVerdict) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		for _, level := range difficultyLevels {
			if m.Item(level.Label()).Radio(v.level == level).Chosen() {
				a.setVerdict(ep, level)
			}
		}
		m.Separator()
		if m.Item("按估计显示").Disabled(v.source != fromEpisode).Chosen() {
			a.setVerdict(ep, "")
		}
		if v.source == fromShow && m.Item("取消整个节目的判断").Chosen() {
			a.setShowVerdict(v.show, "")
		}
	}
}

// difficultyButton is the button of the open episode's difficulty in the
// options of the playback page. It is absent for an episode without one.
func (a *app) difficultyButton(c *ui.Context, ep study.Episode) {
	v, ok := a.difficultyOf(ep)
	if !ok {
		return
	}
	a.difficultyVerdictButton(c, ep, v)
}

func (a *app) difficultyVerdictButton(c *ui.Context, ep study.Episode, v difficultyVerdict) {
	a.difficultyMenuButton(c, ep, v, groupedButton)
}

// difficultyMenuButton is the difficulty menu in the look of style: a
// grouped button in the classic options row, a vibrant pill in the quick
// controls row.
func (a *app) difficultyMenuButton(c *ui.Context, ep study.Episode, v difficultyVerdict, style buttonStyle) {
	tip := v.text()
	if v.reason != "" {
		tip += "。估计依据：" + v.reason
	}
	b := buttonFull(c, "difficulty", v.level.Label(), iconName(v.level), style, false, "chevron-down").Label(v.text()).Tooltip(tip)
	if style == groupedButton {
		b.Height(28).Padding(0, space2)
	} else {
		b.Height(32)
	}
	a.withShortcut(b, scDifficulty, "").PopoverMenuButton(a.difficultyMenu(ep, v), ui.PopoverMenuButtonOptions{Open: a.menuOpen("difficulty")})
}

// showSuggestionFrom is how many episodes of one show the learner has to
// judge the same way before the whole show is suggested.
const showSuggestionFrom = 2

// suggestShowVerdict offers to give a whole show the verdict that the learner
// has given several of its episodes; it reports whether it did. It does not
// ask twice about a show, answered or not, nor about one that already has a
// verdict.
func (a *app) suggestShowVerdict(ep study.Episode, level study.Difficulty) bool {
	if level == study.Fitting {
		return false
	}
	if known, show := a.showVerdictOf(ep.ID); show.id == "" || known != "" {
		return false
	}
	show := a.showOf(ep.ID)
	askedKey := "difficulty-show-asked:" + show.id
	if asked, err := a.store.Get(askedKey); err != nil || asked != "" {
		return false
	}
	ids, err := a.store.ImportedEpisodeIDs(show.id)
	if err != nil {
		a.reportError("订阅无法读取：" + err.Error())
		return false
	}
	same := 0
	for _, id := range ids {
		if a.verdictOf(id) == level {
			same++
		}
	}
	if same < showSuggestionFrom {
		return false
	}
	if err := a.store.Set(askedKey, "1"); err != nil { // asked once, answered or not
		a.reportError("难度反馈未保存：" + err.Error())
	}
	a.suggest(suggestion{
		text:   fmt.Sprintf("你把《%s》的 %d 集都标成了「%s」。要把整个节目都标成「%s」吗？没有自己判断的集会按节目显示。", show.title, same, level.Label(), level.Label()),
		action: "标整个节目", run: func() { a.setShowVerdict(show, level) },
		decline: "不用了",
	})
	return true
}

// trailLength is how many verdicts the trail remembers; trailRun is how many
// in a row, all off the estimate the same way, make a suggestion.
const (
	trailLength = 5
	trailRun    = 3
)

const trailKey = "difficulty-trail"

// loadTrail reads the trail once.
func (a *app) loadTrail() {
	if a.difficulty.trailLoaded {
		return
	}
	a.difficulty.trailLoaded = true
	if saved, err := a.store.Get(trailKey); err == nil && saved != "" {
		_ = json.Unmarshal([]byte(saved), &a.difficulty.trail)
	}
}

func (a *app) saveTrail() {
	encoded, err := json.Marshal(a.difficulty.trail)
	if err == nil {
		err = a.store.Set(trailKey, string(encoded))
	}
	if err != nil {
		a.reportError("难度反馈未保存：" + err.Error())
	}
}

// levelRank puts the levels in order of difficulty.
func levelRank(d study.Difficulty) int {
	switch d {
	case study.Easy:
		return 0
	case study.Hard:
		return 2
	}
	return 1
}

// recordTrail sets a verdict against the estimate of its episode. A verdict
// taken back, or on an episode without an estimate, leaves the trail.
func (a *app) recordTrail(ep study.Episode, level study.Difficulty) {
	a.loadTrail()
	trail := a.difficulty.trail[:0:0]
	for _, e := range a.difficulty.trail {
		if e.Episode != ep.ID {
			trail = append(trail, e)
		}
	}
	if est, ok := a.estimateOf(ep); ok && level != "" {
		trail = append(trail, trailEntry{Episode: ep.ID, Delta: max(-1, min(1, levelRank(level)-levelRank(est.Level)))})
	}
	if len(trail) > trailLength {
		trail = trail[len(trail)-trailLength:]
	}
	a.difficulty.trail = trail
	a.saveTrail()
}

// suggestLevelChange offers to move the vocabulary level when the latest
// verdicts were all harder, or all easier, than the estimates: the words
// marked as new follow that level, so it is the one thing the learner can set
// that says how much English they know.
func (a *app) suggestLevelChange() {
	a.loadTrail()
	trail := a.difficulty.trail
	if len(trail) < trailRun {
		return
	}
	direction := trail[len(trail)-1].Delta
	for _, e := range trail[len(trail)-trailRun:] {
		if e.Delta != direction || direction == 0 {
			return
		}
	}
	at := -1
	for i, l := range dict.Levels {
		if l.ID == a.level() {
			at = i
		}
	}
	to := at - direction // harder than estimated: a lower level marks more words
	if at < 0 || to < 0 || to >= len(dict.Levels) {
		return
	}
	next := dict.Levels[to]
	feeling, effect := "更难", "字幕里会标出更多生词"
	if direction < 0 {
		feeling, effect = "更容易", "字幕里标出的生词会少一些"
	}
	forget := func() {
		a.difficulty.trail = nil
		a.saveTrail()
	}
	a.suggest(suggestion{
		text:   fmt.Sprintf("最近 %d 集，你都觉得比估计的%s。把词汇水平调到「%s」，%s。", trailRun, feeling, next.Name, effect),
		action: "调到" + next.Name,
		run: func() {
			a.prefs.Level = string(next.ID)
			a.savePreferences()
			forget()
		},
		decline: "不用了", onDecline: forget,
	})
}

// startHint guides a learner who has not practised yet. It is a hint for
// everyone alike: the order of the library is not changed for anyone, since
// learners differ too much for the app to guess where one should begin.
const startHint = "刚开始练？可以先从标「简单」或「合适」的素材开始。觉得标得不准，在播放页的「难度」里改。"

// startingOut reports whether the learner has not begun any episode, so that
// the hint is of use: some episode has a difficulty to go by, and none has
// been started or judged.
func (a *app) startingOut() bool {
	labelled := false
	for _, item := range a.items {
		if practiceSuggestion(item).resume || a.verdictOf(item.Episode.ID) != "" {
			return false
		}
		if _, ok := a.difficultyOf(item.Episode); ok {
			labelled = true
		}
	}
	return labelled
}
