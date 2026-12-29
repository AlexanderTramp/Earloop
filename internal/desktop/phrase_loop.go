package desktop

import (
	"fmt"
	"math"
	"strings"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	// microRewindSeconds is how far Z (句内微退) and X (慢速回听) step back
	// inside the current sentence.
	microRewindSeconds = 1.5

	// phraseExactPadBefore / After leave a tiny margin around persisted word
	// timestamps so onset/release consonants are not clipped without bleeding
	// into neighbouring short words (like "the", "in", "a").
	phraseExactPadBefore = 0.04
	phraseExactPadAfter  = 0.06

	// phraseEstPadBefore / After keep padding conservative for estimated word
	// boundaries so selecting two words does not pull in the preceding word.
	phraseEstPadBefore = 0.05
	phraseEstPadAfter  = 0.08

	phraseMinDuration = 0.30
)

// slowReplayState tracks a temporary slowed-down replay triggered by X.
// Once playback passes until, the player automatically returns to the
// episode's saved rate.
type slowReplayState struct {
	active    bool
	segmentID string
	until     float64
	rate      float64
}

// phraseLoopState tracks a word-level sub-sentence loop created by dragging
// across words on the caption line, together with its drag gesture state.
type phraseLoopState struct {
	active    bool
	segmentID string
	fromWord  int
	toWord    int
	start     float64
	end       float64
	slow      bool

	dragging    bool
	dragSegID   string
	dragAnchor  int
	dragCurrent int
	dragMods    ui.Modifiers

	rewindHint   string
	rewindHintAt time.Time

	savedKey  string
	saved     bool
	picksEpID string
	picks     []library.Pick

	card phraseCardState
}

type phraseHandles struct {
	box   ui.Handle
	words []ui.Handle
}

func tempSlowRateFor(base float64) float64 {
	if base <= 0.75 {
		return 0.5
	}
	return 0.75
}

// effectiveRate returns the playback rate currently in effect on the player,
// accounting for temporary slow replay or a slowed phrase loop.
func (a *app) effectiveRate() float64 {
	item := a.item()
	if item == nil {
		return 1
	}
	if a.slowReplay.active {
		return a.slowReplay.rate
	}
	if a.phraseLoopActive() && a.phrase.slow {
		return tempSlowRateFor(item.Session.Rate)
	}
	return item.Session.Rate
}

// isTempSlowActive reports whether playback is currently in a temporary slow
// mode (either via X slow replay or a slowed phrase loop).
func (a *app) isTempSlowActive() bool {
	return a.slowReplay.active || (a.phraseLoopActive() && a.phrase.slow)
}

func (a *app) applyEffectiveRate() {
	if a.player == nil || a.item() == nil {
		return
	}
	a.player.SetRate(a.effectiveRate())
}

// clearSlowReplay ends temporary slow replay and restores the normal rate.
func (a *app) clearSlowReplay() {
	if !a.slowReplay.active {
		return
	}
	a.slowReplay = slowReplayState{}
	a.applyEffectiveRate()
}

// clearPhraseLoop exits any active caption phrase loop and restores the normal
// playback rate.
func (a *app) clearPhraseLoop() {
	wasActive := a.phrase.active
	a.phrase.active = false
	a.phrase.segmentID = ""
	a.phrase.slow = false
	a.phrase.dragging = false
	a.phrase.dragSegID = ""
	a.phraseCardClear()
	if wasActive {
		a.applyEffectiveRate()
	}
}

// clearTemporaryPlayback resets both temporary slow replay and phrase loop
// (e.g. when changing sentences or leaving the study page).
func (a *app) clearTemporaryPlayback() {
	hadSlow := a.slowReplay.active
	hadPhrase := a.phrase.active
	a.slowReplay = slowReplayState{}
	a.phrase.active = false
	a.phrase.segmentID = ""
	a.phrase.slow = false
	a.phrase.dragging = false
	a.phrase.dragSegID = ""
	a.phraseCardClear()
	if hadSlow || hadPhrase {
		a.applyEffectiveRate()
	}
}

// phraseLoopActive reports whether a sub-sentence phrase loop is currently
// active for the current sentence.
func (a *app) phraseLoopActive() bool {
	item := a.item()
	return item != nil && a.phrase.active && a.phrase.segmentID == a.segment().ID && a.phrase.end > a.phrase.start
}

// phraseLoopActiveFor reports whether a phrase loop is active on segment id.
func (a *app) phraseLoopActiveFor(id string) bool {
	return a.phraseLoopActive() && a.phrase.segmentID == id
}

type rewindPlan struct {
	target float64
	hint   string
	slow   slowReplayState
}

// planRewind computes the pure target position, hint text, and slow-replay
// state for a Z/X micro-rewind without touching the media player or wall clock.
func planRewind(seg study.Segment, pos, baseRate float64, slow bool, prev slowReplayState) rewindPlan {
	if pos < seg.Start {
		pos = seg.Start
	} else if pos > seg.End {
		pos = seg.End
	}
	target := max(seg.Start, pos-microRewindSeconds)
	plan := rewindPlan{target: target}
	if !slow {
		if target <= seg.Start+0.01 {
			plan.hint = "已到句首"
		} else {
			plan.hint = "↺ -1.5s"
		}
		return plan
	}
	rate := tempSlowRateFor(baseRate)
	if prev.active && prev.segmentID == seg.ID {
		prev.rate = rate
		plan.slow = prev
		return plan
	}
	until := pos
	if until <= target+0.2 {
		until = min(seg.End, target+microRewindSeconds)
	}
	plan.slow = slowReplayState{
		active:    true,
		segmentID: seg.ID,
		until:     until,
		rate:      rate,
	}
	return plan
}

// rewindInSentence steps back microRewindSeconds (1.5 s) inside the current
// sentence, clamped to the sentence start. When slow is true (X), playback
// temporarily drops to tempSlowRateFor(base) until it reaches the original
// trigger position, then automatically restores the episode's rate.
func (a *app) rewindInSentence(slow bool) {
	item := a.item()
	if item == nil || a.player == nil || !a.player.Ready() || a.media != mediaUsable {
		return
	}
	seg := a.segment()
	if seg.ID == "" || seg.End <= seg.Start {
		return
	}
	if a.phrase.active {
		a.clearPhraseLoop()
	}
	pos, _ := a.playbackClock()
	plan := planRewind(seg, pos, item.Session.Rate, slow, a.slowReplay)
	if !slow {
		a.phrase.rewindHint = plan.hint
		a.phrase.rewindHintAt = time.Time{}
		mygo.Haptics.Selection()
	}
	if slow {
		a.slowReplay = plan.slow
		a.player.SetRate(a.slowReplay.rate)
	} else if a.slowReplay.active {
		a.clearSlowReplay()
	}
	a.practice.RoundEnd = false
	a.stopAfterCaption = false
	a.player.Seek(seconds(plan.target))
	a.seekSettles = time.Now().Add(180 * time.Millisecond)
	item.Session.Position = plan.target
	if !a.player.Playing() {
		a.playMedia()
	}
}

// tickSlowReplay restores the episode's normal rate once a temporary slow
// replay finishes its window or leaves the sentence.
func (a *app) tickSlowReplay(pos float64) {
	if !a.slowReplay.active {
		return
	}
	if a.segment().ID != a.slowReplay.segmentID || pos >= a.slowReplay.until {
		a.clearSlowReplay()
	}
}

// startPhraseLoop activates a sub-sentence loop covering word spans [from..to]
// of seg, with breathing padding so connected speech is not clipped.
func (a *app) startPhraseLoop(seg study.Segment, from, to int) {
	item := a.item()
	if item == nil || a.player == nil || !a.player.Ready() || a.media != mediaUsable || seg.ID == "" {
		return
	}
	if from > to {
		from, to = to, from
	}
	start, end, exact := study.WordSpanRange(seg, from, to)
	padBefore, padAfter := phraseEstPadBefore, phraseEstPadAfter
	if exact {
		padBefore, padAfter = phraseExactPadBefore, phraseExactPadAfter
	}
	start = max(seg.Start, start-padBefore)
	end = min(seg.End, end+padAfter)
	if end-start < phraseMinDuration {
		end = min(seg.End, start+phraseMinDuration)
		if end-start < phraseMinDuration {
			start = max(seg.Start, end-phraseMinDuration)
		}
	}
	if end <= start {
		return
	}
	a.clearSlowReplay()
	a.lookup.target = nil
	a.practice.RoundEnd = false
	a.stopAfterCaption = false
	a.phrase.active = true
	a.phrase.segmentID = seg.ID
	a.phrase.fromWord = from
	a.phrase.toWord = to
	a.phrase.start = start
	a.phrase.end = end
	mygo.Haptics.Light()
	a.applyEffectiveRate()
	a.player.Seek(seconds(start))
	a.seekSettles = time.Now().Add(80 * time.Millisecond)
	item.Session.Position = start
	if !a.player.Playing() {
		a.playMedia()
	}
}

// togglePhraseSlow switches temporary slow speed on or off for the active
// phrase loop.
func (a *app) togglePhraseSlow() {
	if !a.phraseLoopActive() {
		return
	}
	a.phrase.slow = !a.phrase.slow
	a.applyEffectiveRate()
}

// wrapPhraseLoop keeps playback looping inside the selected phrase range.
// It returns true when it wrapped (or while the phrase loop owns playback end).
func (a *app) wrapPhraseLoop(pos float64) bool {
	if !a.phraseLoopActive() || a.player == nil {
		return false
	}
	if pos >= a.phrase.end || pos < a.phrase.start-0.5 {
		a.player.Seek(seconds(a.phrase.start))
		a.seekSettles = time.Now().Add(80 * time.Millisecond)
		a.item().Session.Position = a.phrase.start
		return true
	}
	return false
}

// seekToWord jumps playback directly to word index inside seg and starts
// playing (used by Option+Click on a caption word).
func (a *app) seekToWord(seg study.Segment, wordIndex int) {
	item := a.item()
	if item == nil || a.player == nil || !a.player.Ready() || a.media != mediaUsable || seg.ID == "" {
		return
	}
	start, _, exact := study.WordSpanRange(seg, wordIndex, wordIndex)
	pad := phraseEstPadBefore
	if exact {
		pad = phraseExactPadBefore
	}
	target := max(seg.Start, start-pad)
	a.clearTemporaryPlayback()
	a.lookup.target = nil
	a.practice.RoundEnd = false
	a.stopAfterCaption = false
	a.player.Seek(seconds(target))
	a.seekSettles = time.Now().Add(180 * time.Millisecond)
	item.Session.Position = target
	if !a.player.Playing() {
		a.playMedia()
	}
}

// phraseWordSelected reports whether word index is inside the active phrase
// loop or the live drag selection on seg.
func (a *app) phraseWordSelected(segID string, index int) bool {
	if a.phrase.dragging && a.phrase.dragSegID == segID && a.phrase.dragCurrent != a.phrase.dragAnchor {
		lo, hi := min(a.phrase.dragAnchor, a.phrase.dragCurrent), max(a.phrase.dragAnchor, a.phrase.dragCurrent)
		return index >= lo && index <= hi
	}
	if a.phrase.card.open && a.phrase.card.segID == segID {
		return index >= a.phrase.card.from && index <= a.phrase.card.to
	}
	if a.phraseLoopActiveFor(segID) {
		return index >= a.phrase.fromWord && index <= a.phrase.toWord
	}
	return false
}

// hitWordRects returns the word index whose rect contains (x, y), or -1 if
// none directly contains it. When nearest is true, it picks the closest word
// on the closest line so releasing slightly past a word edge still selects it.
func hitWordRects(rects []ui.Rect, x, y float32, nearest bool) int {
	for i, r := range rects {
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		if x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H {
			return i
		}
	}
	if !nearest {
		return -1
	}
	best := -1
	bestDist := float64(math.MaxFloat64)
	for i, r := range rects {
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		var dx, dy float32
		switch {
		case x < r.X:
			dx = r.X - x
		case x > r.X+r.W:
			dx = x - (r.X + r.W)
		}
		switch {
		case y < r.Y:
			dy = r.Y - y
		case y > r.Y+r.H:
			dy = y - (r.Y + r.H)
		}
		// Weight vertical distance higher so we stay on the intended line.
		dist := float64(dx)*float64(dx) + float64(dy)*float64(dy)*16
		if dist < bestDist {
			bestDist = dist
			best = i
		}
	}
	return best
}

// phraseSelectionColors returns the background wash and foreground color for the
// phrase loop control pill, distinct from the rose-pink accent used by the karaoke
// reading capsule.
func phraseSelectionColors() (bg, fg ui.Color) {
	blue := ui.Hex("#1D63ED")
	if appDark {
		blue = ui.Hex("#60A5FA")
	}
	return withAlpha(blue, 0.14), blue
}

// phraseSelectionBandColors returns the solid highlight fill and text color drawn
// directly behind drag-selected phrase words on the caption line.
func phraseSelectionBandColors() (bg, fg ui.Color) {
	return ui.Hex("#1D63ED"), ui.Hex("#FFFFFF")
}

// phraseLoopSpanText returns the original text substring covering the inclusive
// word indices [from..to] of seg.
func phraseLoopSpanText(seg study.Segment, from, to int) string {
	spans := study.SpokenWordSpans(seg.Text)
	if len(spans) == 0 {
		return ""
	}
	if from > to {
		from, to = to, from
	}
	if from < 0 || to >= len(spans) {
		return ""
	}
	return strings.TrimSpace(seg.Text[spans[from][0]:spans[to][1]])
}

// episodeExpressionPicks returns cached saved expression picks for epID so
// subtitle rendering never queries SQLite on every frame.
func (a *app) episodeExpressionPicks(epID string) []library.Pick {
	if a.store == nil || epID == "" {
		return nil
	}
	if a.phrase.picksEpID == epID {
		return a.phrase.picks
	}
	picks, err := a.store.Picks(epID)
	if err != nil {
		return nil
	}
	a.phrase.picksEpID = epID
	a.phrase.picks = picks
	return picks
}

func (a *app) phraseLoopSaved(epID, text string) bool {
	if a.store == nil || epID == "" || text == "" {
		return false
	}
	key := epID + "|" + text
	if a.phrase.savedKey == key {
		return a.phrase.saved
	}
	saved := false
	for _, p := range a.episodeExpressionPicks(epID) {
		if p.Kind == "expressions" && p.Text == text {
			saved = true
			break
		}
	}
	a.phrase.savedKey, a.phrase.saved = key, saved
	return saved
}

func (a *app) togglePhraseExpression(seg study.Segment, text, meaning string) {
	item := a.item()
	if item == nil || a.store == nil || text == "" {
		return
	}
	ep := item.Episode
	saved := a.phraseLoopSaved(ep.ID, text)
	source := seg
	source.SourceCues = nil
	pick := library.Pick{
		EpisodeID: ep.ID,
		Kind:      "expressions",
		Text:      text,
		Note:      strings.TrimSpace(meaning),
		SegmentID: seg.ID,
		Source:    &source,
	}
	if err := a.store.SetPick(pick, !saved); err != nil {
		a.reportError("收藏未保存：" + err.Error())
		return
	}
	a.phrase.savedKey, a.phrase.saved = ep.ID+"|"+text, !saved
	if picks, err := a.store.Picks(ep.ID); err == nil {
		a.phrase.picksEpID = ep.ID
		a.phrase.picks = picks
		if a.overview.key == overviewKey(ep) {
			a.overview.picks = picks
		}
	} else {
		a.phrase.picksEpID = ""
		a.phrase.picks = nil
	}
}

// phraseLoopBar renders the compact floating control pill when a word-level
// phrase loop is active on the current caption, or a brief quiet rewind hint
// right after pressing Z.
func (a *app) phraseLoopBar(c *ui.Context, seg study.Segment) {
	if !a.phraseLoopActiveFor(seg.ID) {
		if a.phrase.rewindHint != "" {
			if a.phrase.rewindHintAt.IsZero() {
				a.phrase.rewindHintAt = c.Now()
			}
			if rem := 700*time.Millisecond - c.Now().Sub(a.phrase.rewindHintAt); rem > 0 {
				ui.Row(c.Key("rewind-hint")).AlignItems(ui.Center).Padding(space1/2, space2).Radius(12).Background(well).Transition(practiceSwap).Children(func() {
					ui.Text(c, a.phrase.rewindHint).FontSize(fontSmall).TextColor(muted)
				})
				c.After(rem + 20*time.Millisecond)
			} else {
				a.phrase.rewindHint = ""
				a.phrase.rewindHintAt = time.Time{}
			}
		}
		return
	}
	item := a.item()
	if item == nil {
		return
	}
	bg, fg := phraseSelectionColors()
	slowRate := tempSlowRateFor(item.Session.Rate)
	slowLabel := fmt.Sprintf("%g× 慢听", slowRate)
	ui.Row(c.Key("phrase-loop-bar")).AlignItems(ui.Center).Gap(space1).Padding(space1/2, space2).Radius(14).Background(bg).TextColor(fg).Transition(practiceSwap).Children(func() {
		icon(c, "repeat-one", 14)
		ui.Text(c, "局部循环").FontSize(fontSmall).FontWeight(500).TextColor(fg)
		ui.Box(c).Width(1).Height(12).Background(withAlpha(fg, 0.25))
		slowBtn := ui.ButtonBase(c.Key("phrase-loop-slow")).Label(slowLabel).Height(24).Padding(0, space2).Radius(12).AlignItems(ui.Center).Justify(ui.Center).Transition(colorTransition)
		if a.phrase.slow {
			slowBtn.Background(fg).TextColor(onAccent)
		} else {
			slowBtn.TextColor(fg)
			if slowBtn.Hovered() {
				slowBtn.Background(withAlpha(fg, 0.12))
			}
		}
		slowBtn.Children(func() {
			ui.Text(c, slowLabel).FontSize(fontSmall).FontWeight(500)
		})
		if slowBtn.Clicked() {
			a.togglePhraseSlow()
		}
		closeBtn := ui.ButtonBase(c.Key("phrase-loop-close")).Label("退出局部循环").Tooltip("退出局部循环 · Esc").Size(24, 24).Radius(12).TextColor(fg).AlignItems(ui.Center).Justify(ui.Center).Transition(colorTransition)
		if closeBtn.Hovered() {
			closeBtn.Background(withAlpha(fg, 0.12))
		}
		closeBtn.Children(func() {
			icon(c, "close", 13)
		})
		if closeBtn.Clicked() {
			a.clearPhraseLoop()
		}
	})
}
