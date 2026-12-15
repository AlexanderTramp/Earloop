package desktop

import (
	"strings"
	"time"

	"earloop/internal/playback"
	"earloop/internal/progress"
	"earloop/internal/study"
)

const (
	shadowContinuous = iota
	shadowRepeat
)

// A passage follows the player's clock without seeking at sentence boundaries.
type shadowPassage struct {
	player *playback.Player
	units  []study.PracticeUnit
	cursor int
	rate   float64
	tail   time.Time
}

func (sh *shadow) runningPassage() bool {
	return sh.passage != nil && (sh.stage == shadowRecording || sh.stage == shadowComparing)
}

func (a *app) validPassage() bool {
	p := a.shadow.passage
	item := a.item()
	if a.page != pageStudy || item == nil || item.Session.Mode != study.Shadow || a.review.open || a.practiceFinished() || p.player != a.player || !p.player.Ready() || a.media != mediaUsable {
		return false
	}
	for _, u := range p.units {
		current, ok := a.practiceUnitAt(u.First)
		if !ok || current.Segment.ID != u.Segment.ID {
			return false
		}
	}
	return a.segment().ID == p.units[p.cursor].Segment.ID
}

func (a *app) startContinuousShadow() {
	if a.player == nil || !a.player.Ready() || a.media != mediaUsable || a.item() == nil {
		return
	}
	units := a.practiceUnits()
	start := unitIndexAt(units, a.index())
	if p := a.shadow.passage; p != nil && a.shadow.stage == shadowDone {
		start = unitIndexAt(units, p.units[0].First)
	}
	size := a.roundSize()
	if _, span, ok := a.activeRound(); ok && span.inside() {
		size = span.last - start + 1
	}
	if p := a.shadow.passage; p != nil && a.shadow.stage == shadowDone {
		size = min(size, len(p.units))
	}
	if a.item().Session.Loop {
		size = 1
	}
	_, last, ok := study.RoundSpan(units, start, size)
	if !ok {
		return
	}
	rate := a.item().Session.Rate
	if rate <= 0 {
		rate = 1
	}
	// Leave room for the final words within the recogniser's two-minute window.
	for last > start && units[last].Segment.End-units[start].Segment.Start > 115*rate {
		last--
	}
	a.resetShadow()
	a.stopWordAudio()
	a.seek(units[start].First, false)
	a.celebration = time.Time{}
	sh := a.shadowOf(a.segment())
	sh.passage = &shadowPassage{player: a.player, units: units[start : last+1], rate: rate}
	a.beginRecording()
}

func (a *app) tickPassage(schedule func(time.Duration)) {
	sh := &a.shadow
	p := sh.passage
	player := p.player
	schedule(30 * time.Millisecond)
	if sh.stage == shadowRecording {
		if err := sh.rec.failure(); err != nil {
			sh.rec.Abort()
			a.recordingFailed(err)
			return
		}
		if time.Since(sh.started) >= sh.limit || !p.tail.IsZero() && time.Since(p.tail) >= time.Second {
			a.finishRecording()
			return
		}
		if !p.tail.IsZero() {
			return
		}
	}
	if time.Now().Before(a.seekSettles) {
		return
	}
	a.followPassage(player.Position(), player.Ended(), player.Playing())
}

func (a *app) followPassage(position time.Duration, ended, playing bool) {
	sh := &a.shadow
	p := sh.passage
	player := p.player
	pos := position.Seconds()
	item := a.item()
	for p.cursor+1 < len(p.units) && pos >= p.units[p.cursor+1].Segment.Start {
		a.noteRoundHeard(sh.segmentID)
		a.saveDraft()
		p.cursor++
		next := p.units[p.cursor]
		item.Session.SegmentID = item.Episode.Segments[next.First].ID
		item.Session.Position = pos
		a.loadDraft()
		sh.segmentID = next.Segment.ID
		a.forceFollow = true
	}
	end := p.units[len(p.units)-1].Segment.End
	if !ended && position < seconds(end) {
		if !playing {
			if sh.stage == shadowRecording {
				a.finishRecording()
			} else {
				a.stopComparing()
			}
		}
		return
	}
	player.Pause()
	if p.cursor+1 < len(p.units) {
		p.units = p.units[:p.cursor+1]
	}
	if pos > end {
		player.Seek(seconds(end))
	}
	item.Session.Position = min(pos, end)
	a.noteRoundHeard(sh.segmentID)
	if sh.stage == shadowComparing {
		a.playRecording()
		return
	}
	p.tail = time.Now()
}

// Marks follow the original whitespace tokens, including punctuation-only tokens.
// A strong score on one sentence cannot earn credit for a skipped neighbour.
func (a *app) notePassage(p *shadowPassage, speech study.Speech) {
	marks := speech.Marks
	for _, u := range p.units {
		correct, total := 0, 0
		for range strings.Fields(u.Segment.Text) {
			if marks[0].State == study.WordCorrect {
				correct++
			}
			if marks[0].State != study.WordPlain {
				total++
			}
			marks = marks[1:]
		}
		if total > 0 {
			score := 100 * correct / total
			a.recordOutcomeShadow(u.Segment.ID, score >= progress.PassScore)
			a.noteSentence(study.Shadow, u.Segment.ID, score)
		}
	}
}
