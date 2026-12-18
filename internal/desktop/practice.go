package desktop

import (
	"fmt"
	"path/filepath"
	"strings"

	"earloop/internal/speech"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// narrationPlaybackRate is the default speed of synthesized narration. Its
// text has no native speaker timing to refer to, so it opens slower than a
// recording.
const narrationPlaybackRate = 0.75

// narrationRateMigrationKey marks the one-time move of existing narration
// sessions from the old 1× default to narrationPlaybackRate.
const narrationRateMigrationKey = "narrationRate075"

// isSynthesizedNarration reports whether an episode was made by reading a
// document aloud.
func isSynthesizedNarration(ep study.Episode) bool {
	return ep.Source == speech.NarrationSource
}

// episodeHasVideo reports whether the imported media carries a picture, so
// practice shows that video rather than the audio artwork.
func episodeHasVideo(ep study.Episode) bool {
	return videoExts[strings.ToLower(filepath.Ext(ep.MediaPath))]
}

// practicePositionLabel names where the learner is: the sentence of the
// whole-sentence practice, or the subtitle block.
func (a *app) practicePositionLabel() string {
	current, total, sentences := a.practicePosition()
	if sentences {
		return fmt.Sprintf("第 %d / %d 句", current, total)
	}
	return fmt.Sprintf("%d / %d", current, total)
}

// practicePosition is the place the learner is at and how many there are:
// whole sentences while they are practised, caption blocks otherwise.
func (a *app) practicePosition() (current, total int, sentences bool) {
	index := a.index()
	if units := a.practiceUnits(); len(units) > 0 {
		if i := unitIndexAt(units, index); i >= 0 {
			return i + 1, len(units), true
		}
	}
	if item := a.item(); item != nil {
		return index + 1, len(item.Episode.Segments), false
	}
	return 0, 0, false
}

func (a *app) playMedia() {
	p := a.player
	if p == nil || a.item() == nil || a.media != mediaUsable || !p.Ready() {
		return
	}
	p.Play()
	a.diagHookPlayRequested()
}

// replayPractice starts the episode again from its first sentence.
func (a *app) replayPractice() {
	if !a.practiceUnitsActive() {
		return
	}
	a.resetShadow()
	a.grade = nil
	a.revealed = false
	a.listening.hideRevealedAnswers()
	a.practice.Finished = false
	a.item().Session.Loop = false
	a.seek(0, true)
	a.persistPractice()
}

// initialSession is where a newly imported episode opens: at its first
// sentence, in the watching mode.
func initialSession(ep study.Episode) study.Session {
	rate := 1.0
	if isSynthesizedNarration(ep) {
		rate = narrationPlaybackRate
	}
	session := study.Session{Mode: study.Watch, Rate: rate}
	if len(ep.Segments) > 0 {
		session.SegmentID = ep.Segments[0].ID
		session.Position = ep.Segments[0].Start
	}
	return session
}

// migrateNarrationRates moves existing synthesized narration sessions once
// from the old 1× default to narrationPlaybackRate. A speed chosen later by
// the learner is kept.
func (a *app) migrateNarrationRates() {
	if a.store == nil {
		return
	}
	if done, err := a.store.Get(narrationRateMigrationKey); err != nil || done != "" {
		return
	}
	for i := range a.items {
		item := &a.items[i]
		if !isSynthesizedNarration(item.Episode) || item.Session.Rate != 1 {
			continue
		}
		item.Session.Rate = narrationPlaybackRate
		if err := a.store.SaveSession(item.Episode.ID, item.Session); err != nil {
			a.reportError("朗读语速未保存：" + err.Error())
			return
		}
	}
	_ = a.store.Set(narrationRateMigrationKey, "1")
}

func (a *app) persistPractice() {
	if a.store == nil {
		return
	}
	if err := a.save(); err != nil {
		a.reportError("学习进度未保存：" + err.Error())
	}
}

// finishPractice ends the episode: the last sentence has been practised. It
// records nothing; it only shows the end screen, which offers to hear the
// episode again, review its mistakes or go on.
func (a *app) finishPractice() {
	units := a.practiceUnits()
	if len(units) == 0 {
		return
	}
	last := units[len(units)-1].Last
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
	a.practice.Finished = true
	item.Session.Finishes++
	a.persistPractice()
}

// practiceFinished says that the end screen is on show.
func (a *app) practiceFinished() bool {
	return a.practice.Finished && a.practiceUnitsActive()
}

// canAdvanceSentence says that there is a next sentence to go to; in the
// whole-sentence practice the last sentence still can, as going on there ends
// the episode.
func (a *app) canAdvanceSentence() bool {
	item := a.item()
	if item == nil {
		return false
	}
	if len(a.practiceUnits()) > 0 || a.atRoundEnd() {
		return true
	}
	_, last := a.sentenceBounds()
	return last < len(item.Episode.Segments)-1
}

// advanceSentence is the only forward practice action. At the last sentence
// of a round it ends the round, and at the last sentence of the
// whole-sentence practice it ends the episode, instead.
func (a *app) advanceSentence(play bool) bool {
	if a.atRoundEnd() {
		a.completeRound()
		return false
	}
	_, last := a.sentenceBounds()
	if units := a.practiceUnits(); len(units) > 0 && units[len(units)-1].Last <= last || a.atGeneratedEdge() {
		a.finishPractice()
		return false
	}
	if !a.canAdvanceSentence() {
		return false
	}
	a.seek(last+1, play)
	return true
}

// practiceCompletion is the end screen of the episode.
func (a *app) practiceCompletion(c *ui.Context) {
	title, status := "整集已听完", "可以从头再练一遍，或结束练习。"
	if a.item().Episode.Pending != nil {
		title, status = "已练完现有字幕", "后面的字幕还在准备，准备好后可以继续练习。"
	}
	ui.Text(c, title).FillWidth().FontSize(fontHeading).Bold().TextAlign(ui.Center)
	caption(c, status).FillWidth().TextAlign(ui.Center)
	ui.Row(c.Key("practice-completion-actions")).FillWidth().Wrap().Gap(space3).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		if keys := a.episodeReviewKeys(); len(keys) > 0 {
			label := fmt.Sprintf("重听错句（%d）", len(keys))
			button(c, "practice-review-range", label, "headphones", secondaryButton).Height(heightLarge).FontSize(fontTitle).OnClick(func() {
				a.startReview(keys, false, false)
			})
		}
		if button(c, "practice-repeat-range", "再听一遍", "replay", primaryButton).MinWidth(128).Height(heightLarge).FontSize(fontTitle).Disabled(!a.mediaReady()).Clicked() {
			a.replayPractice()
		}
		if button(c, "practice-finish", "结束练习", "", secondaryButton).MinWidth(128).Height(heightLarge).FontSize(fontTitle).Clicked() {
			a.practice.Finished = false
		}
	})
}

// mediaReady says that the episode's media can be played.
func (a *app) mediaReady() bool {
	return a.player != nil && a.player.Ready() && a.media == mediaUsable
}

// atGeneratedEdge says that the sentence the learner is on is the last before
// a stretch whose subtitles are not made yet, which is not the end of the
// episode.
func (a *app) atGeneratedEdge() bool {
	unit, ok := a.practiceUnitAt(a.index())
	return ok && unit.GapAfter
}
