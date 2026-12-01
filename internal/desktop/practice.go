package desktop

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"earloop/internal/study"
)

// practiceBounds resolves persisted IDs against the current transcript. Appending
// recognition results cannot move the chosen end.
func (a *app) practiceBounds() (start, end int, ok bool) {
	item := a.item()
	if item == nil || item.Session.Practice == nil {
		return -1, -1, false
	}
	return study.PracticeIndices(item.Episode.Segments, item.Session.Practice)
}

// Saved ranges are data; only the explicitly entered page constrains playback.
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
	a.focus = focusViewState{Video: episodeHasVideo(item.Episode) || a.player != nil && a.player.Video() != nil}
	a.listening.hideRevealedAnswers()
	a.practiceTranscriptAll = false
	a.practiceContext = false
	a.page = pageFocus
	a.prepareFocusUnits()
	start, end, ok := a.practiceBounds()
	if !ok || fromPlayback && (cursor < start || cursor > end || item.Session.Practice.Completed) {
		if !a.startPractice(cursor) {
			a.page = pageStudy
			return
		}
	} else {
		if fromPlayback {
			item.Session.SegmentID = item.Episode.Segments[cursor].ID
		}
		from, until := a.practiceTimes(start, end)
		if a.index() < start || a.index() > end || item.Session.Position < from || item.Session.Position > until {
			a.seek(start, false)
		}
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
	a.practiceContext = false
	a.practiceTranscriptAll = false
	a.practiceReturnID = ""
	a.practiceReturnPosition = 0
	a.forceFollow = true
	a.persistPractice()
}

func (a *app) practiceTimes(start, end int) (float64, float64) {
	segments := a.item().Episode.Segments
	until := segments[start].End
	for i := start + 1; i <= end; i++ {
		until = max(until, segments[i].End)
	}
	return segments[start].Start, until
}

func (a *app) practiceOutside() bool {
	start, end, ok := a.practiceBounds()
	index := a.index()
	return a.practiceActive() && ok && (a.practiceContext || index < start || index > end)
}

func (a *app) practicePositionLabel() string {
	start, end, ok := a.practiceBounds()
	index := a.index()
	if a.practiceActive() && ok {
		if a.practiceContext || index < start || index > end {
			return "正在听上下文"
		}
		if len(a.focus.units) > 0 {
			for i, unit := range a.focus.units {
				if index >= unit.First && index <= unit.Last {
					return fmt.Sprintf("本段第 %d / %d 句", i+1, len(a.focus.units))
				}
			}
		}
		return fmt.Sprintf("本段第 %d / %d 句", index-start+1, end-start+1)
	}
	if item := a.item(); item != nil {
		return fmt.Sprintf("%d / %d", index+1, len(item.Episode.Segments))
	}
	return "0 / 0"
}

// Older sessions predate Started; a moved position is enough to offer resume,
// without rewriting a saved session merely because the episode was opened.
func (a *app) practiceStarted() bool {
	item := a.item()
	if item == nil || item.Session.Practice == nil {
		return false
	}
	if item.Session.Practice.Started || item.Session.Practice.Completed {
		return true
	}
	start, end, ok := a.practiceBounds()
	index := a.index()
	return ok && !a.practiceContext && index >= start && index <= end &&
		(index != start || item.Session.Position > item.Episode.Segments[start].Start)
}

// Capture the in-range place before explicit context browsing changes the
// session. Drafts remain attached to their sentence IDs, including on return.
func (a *app) updatePracticeContext(index int, position float64) {
	start, end, ok := a.practiceBounds()
	if !a.practiceActive() || !ok {
		a.practiceContext = false
		return
	}
	from, until := a.practiceTimes(start, end)
	outside := index < start || index > end || position < from || position > until
	indexBefore := a.index()
	if outside && !a.practiceContext && indexBefore >= start && indexBefore <= end {
		item := a.item()
		pos := item.Session.Position
		if p := a.player; p != nil && p.Ready() && a.pendingSeek == nil && time.Now().After(a.seekSettles) {
			if current := p.Position().Seconds(); current >= from && current <= until {
				pos = current
			}
		}
		a.practiceReturnID = item.Session.SegmentID
		a.practiceReturnPosition = min(max(pos, from), until)
	}
	a.practiceContext = outside
}

func (a *app) returnToPractice() {
	start, end, ok := a.practiceBounds()
	if !a.practiceActive() || !ok {
		return
	}
	item := a.item()
	index := start
	position := item.Episode.Segments[start].Start
	for i := start; i <= end; i++ {
		if item.Episode.Segments[i].ID == a.practiceReturnID {
			index, position = i, a.practiceReturnPosition
			break
		}
	}
	a.seek(index, false)
	item.Session.SegmentID = item.Episode.Segments[index].ID
	item.Session.Position = position
	a.practiceContext = false
	if a.player != nil {
		if a.player.Ready() {
			a.player.Seek(seconds(position))
		} else {
			a.pendingSeek = &position
		}
	}
	a.persistPractice()
}

// Only the transition into actual in-range playback writes Started. The tick
// path also calls this for playback requested before the native player is ready.
func (a *app) markPracticeStarted() {
	item := a.item()
	if !a.practiceActive() || item == nil || item.Session.Practice == nil {
		return
	}
	practice := item.Session.Practice
	if practice.Started && !practice.Completed {
		return
	}
	start, end, ok := a.practiceBounds()
	index := a.index()
	if !ok || a.practiceContext || index < start || index > end {
		return
	}
	practice.Started = true
	practice.Completed = false
	a.persistPractice()
}

func (a *app) playMedia() {
	p := a.player
	if p == nil || a.item() == nil || a.media != mediaUsable || !p.Ready() {
		return
	}
	p.Play()
	if p.Playing() {
		a.markPracticeStarted()
	}
}

func (a *app) replayPractice() {
	start, _, ok := a.practiceBounds()
	if !a.practiceActive() || !ok {
		return
	}
	a.resetShadow()
	item := a.item()
	item.Session.Practice.Completed = false
	item.Session.Loop = false
	a.seek(start, true)
	a.persistPractice()
}

func initialPracticeSession(ep study.Episode) study.Session {
	practice, units := selectFocusRange(ep, 0)
	session := study.Session{Mode: study.Watch, Rate: 1, Practice: practice}
	if start, _, ok := study.PracticeIndices(ep.Segments, practice); practice != nil && ok {
		session.SegmentID = ep.Segments[start].ID
		session.Position = ep.Segments[start].Start
		for _, unit := range units {
			session.FocusSpans = append(session.FocusSpans, study.PracticeSpan{StartID: ep.Segments[unit.First].ID, EndID: ep.Segments[unit.Last].ID})
		}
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

func (a *app) startPractice(from int) bool {
	item := a.item()
	if item == nil {
		return false
	}
	practice, units := selectFocusRange(item.Episode, from)
	start, _, ok := study.PracticeIndices(item.Episode.Segments, practice)
	if practice == nil || !ok {
		if item.Episode.Pending != nil {
			a.notice = "本句转写尚未结束，字幕准备好后即可练习；已有原文保留在整集字幕中。"
		}
		return false
	}
	a.resetSegmentation()
	a.saveDraft()
	a.resetShadow()
	a.clearRange()
	item.Session.Practice = practice
	item.Session.Loop = false
	a.focus = focusViewState{Translation: a.focus.Translation}
	a.focusSpans(units)
	a.practiceTranscriptAll = false
	a.practiceReturnID = ""
	a.practiceReturnPosition = 0
	a.seek(start, false)
	a.persistPractice()
	return true
}

// completePractice is shared by natural watching and all next-sentence actions.
// It records listening completion, never mastery or episode-wide progress.
func (a *app) completePractice() bool {
	start, end, ok := a.practiceBounds()
	if !a.practiceActive() || !ok || a.practiceContext {
		return false
	}
	_, until := a.practiceTimes(start, end)
	a.seek(end, false)
	item := a.item()
	item.Session.SegmentID = item.Episode.Segments[end].ID
	item.Session.Position = until
	if a.player != nil {
		if a.player.Ready() {
			a.player.Seek(seconds(until))
		} else {
			a.pendingSeek = &until
		}
	}
	item.Session.Practice.Completed = true
	a.persistPractice()
	return true
}

func (a *app) finishPracticeAt(pos float64) bool {
	item := a.item()
	if !a.practiceActive() || item == nil || item.Session.Mode != study.Watch || item.Session.Loop || a.practiceContext {
		return false
	}
	start, end, ok := a.practiceBounds()
	if !ok || a.index() < start || a.index() > end {
		return false
	}
	_, until := a.practiceTimes(start, end)
	if seconds(pos) < seconds(until) {
		return false
	}
	if !item.Session.Practice.Completed || a.player != nil && a.player.Playing() {
		a.completePractice()
	}
	return true
}

func (a *app) canAdvanceSentence() bool {
	item := a.item()
	if item == nil {
		return false
	}
	_, end, ok := a.practiceBounds()
	_, last := a.sentenceBounds()
	return a.practiceActive() && ok && !a.practiceContext && last >= end || last < len(item.Episode.Segments)-1
}

// advanceSentence is the only forward practice action. Explicit transcript
// browsing still uses seek, so context remains reachable without reselecting.
func (a *app) advanceSentence(play bool) bool {
	_, end, ok := a.practiceBounds()
	_, last := a.sentenceBounds()
	if a.practiceActive() && ok && !a.practiceContext && last >= end {
		a.completePractice()
		return false
	}
	if !a.canAdvanceSentence() {
		return false
	}
	a.seek(last+1, play)
	return true
}

func (a *app) nextPractice() bool {
	_, end, ok := a.practiceBounds()
	if !a.practiceActive() || !ok {
		return false
	}
	item := a.item()
	if end+1 >= len(item.Episode.Segments) {
		if item.Episode.Pending != nil {
			a.notice = "下一段字幕准备中，本段和当前位置已保留。"
		} else {
			a.notice = "已到整集末尾。"
		}
		return false
	}
	return a.startPractice(end + 1)
}
