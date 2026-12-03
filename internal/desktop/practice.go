package desktop

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"earloop/internal/study"
)

// practiceActive says that the focus page, which practises the whole episode
// one sentence at a time, is the page on screen.
func (a *app) practiceActive() bool { return a.page == pageFocus }

// episodeHasVideo reports whether the imported media carries a picture, so
// practice shows that video rather than the audio artwork.
func episodeHasVideo(ep study.Episode) bool {
	return videoExts[strings.ToLower(filepath.Ext(ep.MediaPath))]
}

func (a *app) enterFocus() {
	a.openFocus(false)
}

func (a *app) openFocus(fromPlayback bool) {
	item := a.item()
	if item == nil || len(item.Episode.Segments) == 0 || a.practiceActive() {
		return
	}
	a.scopeSwitched = true
	a.saveDraft()
	cursor := a.index()
	a.finishAudioSeek(false)
	a.stopWordAudio()
	a.resetShadow()
	a.playWhenReady = false
	if a.player != nil {
		playing := a.player.Playing()
		a.player.Pause()
		if a.player.Ready() && a.pendingSeek == nil && time.Now().After(a.seekSettles) {
			item.Session.Position = a.player.Position().Seconds()
			if fromPlayback && playing {
				cursor = study.SegmentAt(item.Episode.Segments, item.Session.Position)
			}
		}
	}
	a.clearRange()
	item.Session.Loop = false
	_, owed := a.videoOwed(item.Episode)
	a.focus = focusViewState{Video: episodeHasVideo(item.Episode) || owed || a.player != nil && a.player.Video() != nil || a.hasIllustration(item.Episode)}
	a.listening.hideRevealedAnswers()
	a.page = pageFocus
	if !a.prepareFocusUnits() {
		a.page = pageStudy
		return
	}
	if fromPlayback {
		item.Session.SegmentID = item.Episode.Segments[cursor].ID
	}
	if _, ok := a.focusUnit(a.index()); !ok {
		// The saved place lies in a sentence whose transcription has not
		// ended: practise from the last finished one instead.
		a.seek(a.focus.units[len(a.focus.units)-1].First, false)
		a.notice = "本句转写尚未结束，暂时从上一句练习；字幕准备好后会加入练习。"
	}
	a.loadDraft()
	a.grade, a.revealed = nil, false
	a.persistPractice()
}

func (a *app) exitFocus() {
	if !a.practiceActive() {
		return
	}
	a.scopeSwitched = true
	a.resetSegmentation()
	if a.focus.Auxiliary != "" && a.item() != nil {
		a.closeFocusAuxiliary()
	}
	a.saveDraft()
	a.finishAudioSeek(false)
	a.stopWordAudio()
	a.resetShadow()
	a.playWhenReady = false
	if a.player != nil {
		a.player.Pause()
		if a.item() != nil && a.player.Ready() && a.pendingSeek == nil && time.Now().After(a.seekSettles) {
			a.item().Session.Position = a.player.Position().Seconds()
		}
	}
	a.page = pageStudy
	a.focus = focusViewState{}
	a.listening.hideRevealedAnswers()
	if item := a.item(); item != nil {
		a.loadDraft()
	}
	a.forceFollow = true
	a.persistPractice()
}

// practicePositionLabel names where the learner is: the sentence of the focus
// page, or the subtitle block of the playback page.
func (a *app) practicePositionLabel() string {
	index := a.index()
	if a.practiceActive() && len(a.focus.units) > 0 {
		for i, unit := range a.focus.units {
			if index >= unit.First && index <= unit.Last {
				return fmt.Sprintf("第 %d / %d 句", i+1, len(a.focus.units))
			}
		}
	}
	if item := a.item(); item != nil {
		return fmt.Sprintf("%d / %d", index+1, len(item.Episode.Segments))
	}
	return "0 / 0"
}

// practiceStarted says that the learner has gone past the first sentence, so
// the page offers to continue rather than to begin. It is read from the
// saved place, so opening an episode never rewrites its session.
func (a *app) practiceStarted() bool {
	item := a.item()
	if item == nil || len(item.Episode.Segments) == 0 {
		return false
	}
	return a.index() > 0 || item.Session.Position > item.Episode.Segments[0].Start
}

func (a *app) playMedia() {
	p := a.player
	if p == nil || a.item() == nil || a.media != mediaUsable || !p.Ready() {
		return
	}
	p.Play()
}

// replayPractice starts the episode again from its first sentence.
func (a *app) replayPractice() {
	if !a.practiceActive() {
		return
	}
	a.resetShadow()
	a.focus.Finished = false
	a.item().Session.Loop = false
	a.seek(0, true)
	a.persistPractice()
}

// initialSession is where a newly imported episode opens: at its first
// sentence, in the watching mode.
func initialSession(ep study.Episode) study.Session {
	session := study.Session{Mode: study.Watch, Rate: 1}
	if len(ep.Segments) > 0 {
		session.SegmentID = ep.Segments[0].ID
		session.Position = ep.Segments[0].Start
	}
	return session
}

func (a *app) persistPractice() {
	if a.store == nil {
		return
	}
	if err := a.save(); err != nil {
		a.reportError("学习进度未保存：" + err.Error())
	}
}

// finishPractice ends the episode: the last sentence has been heard. It
// records nothing; it only shows the end screen, which offers to hear the
// episode again, review its mistakes or leave.
func (a *app) finishPractice() {
	if !a.practiceActive() || len(a.focus.units) == 0 {
		return
	}
	last := a.focus.units[len(a.focus.units)-1].Last
	item := a.item()
	until := item.Episode.Segments[last].End
	a.seek(last, false)
	item.Session.Position = until
	if a.player != nil {
		if a.player.Ready() {
			a.player.Seek(seconds(until))
		} else {
			a.pendingSeek = &until
		}
	}
	a.focus.Finished = true
	a.persistPractice()
}

// finishPracticeAt ends the episode when watching has played the last
// sentence to its end. It reports whether the episode was over at pos.
func (a *app) finishPracticeAt(pos float64) bool {
	item := a.item()
	if !a.practiceActive() || item == nil || item.Session.Mode != study.Watch || item.Session.Loop || len(a.focus.units) == 0 {
		return false
	}
	last := a.focus.units[len(a.focus.units)-1].Last
	if seconds(pos) < seconds(item.Episode.Segments[last].End) {
		return false
	}
	if !a.focus.Finished || a.player != nil && a.player.Playing() {
		a.finishPractice()
	}
	return true
}

// canAdvanceSentence says that there is a next sentence to go to; on the
// focus page the last sentence still can, as going on there ends the episode.
func (a *app) canAdvanceSentence() bool {
	item := a.item()
	if item == nil {
		return false
	}
	if a.practiceActive() && len(a.focus.units) > 0 {
		return true
	}
	_, last := a.sentenceBounds()
	return last < len(item.Episode.Segments)-1
}

// advanceSentence is the only forward practice action. At the last sentence
// of the focus page it ends the episode instead.
func (a *app) advanceSentence(play bool) bool {
	_, last := a.sentenceBounds()
	if a.practiceActive() && len(a.focus.units) > 0 && a.focus.units[len(a.focus.units)-1].Last <= last {
		a.finishPractice()
		return false
	}
	if !a.canAdvanceSentence() {
		return false
	}
	a.seek(last+1, play)
	return true
}
