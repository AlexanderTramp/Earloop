package desktop

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"earloop/internal/playback"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// mediaStage fills the box of a picture: a video, or the poster of one still
// arriving. An episode without a picture has no box; see vinylStage.
func (a *app) mediaStage(c *ui.Context) {
	if a.media != mediaUsable {
		a.mediaProblemCard(c)
		return
	}
	p := a.player
	if p != nil && p.Video() != nil {
		if a.page == pageStudy {
			a.studyVideo(c, p.Video(), p.Ready(), p.Playing())
		} else {
			videoPicture(c, p.Video(), "英语原声媒体")
		}
	} else if poster := a.posterOf(a.item().Episode); poster != nil {
		a.posterStage(c, poster, p != nil && p.Ready(), p != nil && p.Playing())
	} else if a.hasIllustration(a.item().Episode) {
		pic, scene := a.illustrationOf(a.item().Episode)
		a.illustrationStage(c, pic, scene, p != nil && p.Ready(), p != nil && p.Playing())
	} else {
		// A video's episode with no picture to show yet still offers to fetch it.
		a.posterNotice(c)
	}
	if p != nil && p.Err() != nil {
		ui.Text(c, p.Err().Error()).Absolute().Left(space4).Right(space4).Bottom(space4).TextColor(ink)
	} else if p != nil && !p.Ready() {
		ui.Spinner(c).Absolute().Top(18).Right(18)
	} else if p == nil && a.converting == a.item().Episode.ID {
		ui.Spinner(c).Absolute().Top(18).Right(18)
		ui.Text(c, "正在转换音频格式，完成后即可播放…").FontSize(fontCaption).TextColor(onInkMuted).Absolute().Left(space5).Right(space5).Bottom(52)
	}
}

func (a *app) studyVideo(c *ui.Context, picture *ui.VideoPlayer, ready, playing bool) {
	label := "点击视频播放"
	if playing {
		label = "点击视频暂停"
	}
	ui.ButtonBase(c.Key("stage-video-play")).Fill().Label(label).Disabled(!ready).Children(func() {
		videoPicture(c, picture, "英语原声媒体")
	}).OnClick(a.togglePlay)
}

// posterMaxSide is the longest side a poster is decoded at.
const posterMaxSide = 1280

// posterOf is the video's own picture, for an episode that has only the sound
// of a video (see videoOwed), or nil: the video is still being downloaded, or
// could not be and waits for a retry. The stage shows it so that the learner
// meets the video, never the audio artwork.
func (a *app) posterOf(ep study.Episode) *ui.Bitmap {
	video, owed := a.videoOwed(ep)
	if !owed {
		return nil
	}
	if video.IsYouTube() {
		id := video.ID
		if bmp := a.thumbImageAt("https://i.ytimg.com/vi/"+id+"/maxresdefault.jpg", posterMaxSide); bmp != nil {
			return bmp
		}
		return a.thumbImageAt("https://i.ytimg.com/vi/"+id+"/mqdefault.jpg", posterMaxSide)
	}
	thumb := a.imported[ep.ID].Item.Thumb
	if thumb == "" {
		return nil
	}
	if bmp := a.thumbImageAt(largerListingThumb(thumb), posterMaxSide); bmp != nil {
		return bmp
	}
	return a.thumbImageAt(thumb, posterMaxSide)
}

// largerListingThumb asks BBC's image server for the large size of a listing's
// small picture; any other address stays as it is.
func largerListingThumb(thumb string) string {
	return bbcSmallThumb.ReplaceAllString(thumb, "/ic/976xn/")
}

var bbcSmallThumb = regexp.MustCompile(`/ic/\d+xn/`)

// posterStage is the stage of a video that is still arriving: its picture,
// with how far the download is, and playing and pausing the sound it began
// with, as on a video that has loaded.
func (a *app) posterStage(c *ui.Context, poster *ui.Bitmap, ready, playing bool) {
	label := "点击播放"
	if playing {
		label = "点击暂停"
	}
	frame := func() {
		ui.Image(c, poster).Fill().Fit(ui.Contain)
		a.posterNotice(c)
	}
	if a.page != pageStudy {
		ui.Box(c).Fill().Children(frame)
		return
	}
	ui.ButtonBase(c.Key("stage-poster-play")).Fill().Label(label).Disabled(!ready).Children(frame).OnClick(a.togglePlay)
}

// posterNotice tells how the video of a poster stands: how far its download
// is or, once it failed, a button to fetch it again.
func (a *app) posterNotice(c *ui.Context) {
	ep := a.item().Episode
	if status := a.pictures.status[ep.ID]; status != "" {
		ui.Text(c, "视频画面下载中 · "+status).FontSize(fontCaption).TextColor(onInk).SingleLine().Padding(space1, space3).
			Absolute().Left(space3).Bottom(space3).Background(ui.RGBA(0, 0, 0, .6)).Radius(radiusControl)
		return
	}
	if _, owed := a.videoOwed(ep); !owed || a.pictures.ready[ep.ID].path != "" {
		return
	}
	ui.Box(c.Key("poster-retry")).Absolute().Left(space3).Bottom(space3).Background(surface).Radius(radiusControl).Children(func() {
		if button(c, "retry-picture", "重新获取视频画面", "download", secondaryButton).Clicked() {
			a.retryPicture()
		}
	})
}

// studyPage follows the layout of a video page: a title bar, the video with
// its controls laid over it and the caption below, and a sentence list.
func (a *app) studyPage(c *ui.Context) {
	if a.item() == nil {
		a.empty(c)
		return
	}
	if !isEnglish(a.item().Episode) || a.item().Session.Mode == study.Shadow && !shadowSupported || !a.modeUnlocked(a.item().Session.Mode) {
		// The mode is not offered or not unlocked yet, so an episode left in it comes back.
		a.setMode(study.Watch)
	}
	if a.player != nil && a.player.Ready() && a.media == mediaUsable && !c.FocusTakesText() && c.Shortcut(0, ui.KeySpace) && !c.ShortcutRepeated() {
		a.togglePlay()
	}
	a.studyBar(c)
	a.translationProgress(c, a.item().Episode.ID)
	a.studyBody(c)
	a.subtitleFixModal(c)
	a.boundaryFixModal(c)
}

// studyBar holds the way back, the episode title, the mode switch and the
// page-level actions.
func (a *app) studyBar(c *ui.Context) {
	ep := a.item().Episode
	ui.Row(c).FillWidth().Height(topBarHeight).Shrink(0).Gap(space3).AlignItems(ui.Center).DragWindow().Children(func() {
		if topBarAction(c, "back", "返回", "back").Clicked() {
			a.leaveStudy()
		}
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, ep.Title).FontSize(fontTitle).Bold().SingleLine()
			ui.Row(c).Gap(space3).AlignItems(ui.Center).Children(func() {
				caption(c, sourceLabel(ep))
				a.episodeStarRow(c, "study-stars", ep.ID, 14)
			})
		})
		// The button of the sentence list is at the end of the bar, over the
		// list, whose right edge is its own.
		ui.Row(c.Key("study-tools")).Shrink(0).Gap(space3).AlignItems(ui.Center).Children(func() {
			toggle := "收起句子列表"
			if a.hideSidebar {
				toggle = "展开句子列表"
			}
			if topBarAction(c, "toggle-sentences", toggle, "sidebar").Clicked() {
				a.hideSidebar = !a.hideSidebar
			}
		})
	})
}

// showStudy opens the study page and remembers where it was opened from, so
// that the video's corner button can return there.
func (a *app) showStudy() {
	if a.page != pageStudy {
		a.studyFrom = a.page
	}
	a.pageSwapped = true
	a.practice.Finished = false
	a.saveDraft()
	a.page = pageStudy
	if a.item() != nil {
		// The page practises by whole sentences in some modes, which have
		// drafts of their own.
		a.loadDraft()
		a.keepCursorInUnits()
	}
}

// leaveStudy goes back to the page the study page was opened from. The episode
// goes on playing in the player bar.
func (a *app) leaveStudy() {
	a.pageSwapped = true
	a.practice.Finished = false
	a.page = a.studyFrom
	if a.page == pageStudy {
		a.page = pageHome
	}
}

// studyCard keeps the transport above a scrollable area for the current task.
func (a *app) studyCard(c *ui.Context) {
	_, height := c.Size()
	mode := a.item().Session.Mode
	// Keep the editor and its actions visible even when the controls use two rows.
	taskMinHeight := float32(150)
	if mode != study.Watch {
		taskMinHeight = 260
	}
	ui.Column(c).Grow(1).MinWidth(0).FillHeight().Gap(space3).Children(func() {
		if a.vinylStage() {
			// The record sits on the page, with no box of its own.
			ui.Box(c.Key("stage")).FillWidth().Shrink(0).Padding(space3, 0).Center().Children(func() { a.audioStage(c) })
		} else {
			a.pictureStage(c, height)
		}
		// The controls under the picture are no wider than the picture, so
		// that their edges are its edges when the window is wider than the
		// picture is tall enough for.
		bar := ui.Column(c.Key("stage-bar")).FillWidth().Shrink(0).Gap(space3).AlignSelf(ui.Center)
		if ratio, ok := a.pictureRatio(); ok && !a.vinylStage() {
			bar.MaxWidth(max(stageMaxHeight(height)*ratio, studyControlsMinWidth))
		}
		bar.Children(func() {
			a.stageControls(c)
			// One bar holds what plays and what is shown, the first at its
			// start and the second at its end; when the width does not hold
			// both, the second goes on a line of its own inside the bar.
			ui.Row(c.Key("study-controls")).FillWidth().Shrink(0).Wrap().Justify(ui.SpaceBetween).Padding(2, space1).Gap(space1).AlignItems(ui.Center).Border(1, line).Radius(heightControl / 2).Children(func() {
				a.playbackButtons(c)
				a.optionPills(c)
			})
		})
		// The task fills the area under the controls, so a task that fits sits
		// in the middle of it; a taller one scrolls as before. The area's
		// height is the committed one, a frame behind the layout.
		area := a.studyTask.Bounds(c).H
		if area != a.studyTaskUsed || area == 0 {
			a.studyTaskUsed = area
			c.Invalidate()
		}
		ui.Scroll(c.Key("study-task")).Bind(&a.studyTask).Grow(1).MinHeight(taskMinHeight).FillWidth().Children(func() {
			ui.Column(c).FillWidth().MinHeight(max(taskMinHeight, area)).Padding(0, space2, space3, space2).Gap(space3).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				key, finished := "study-task-view-"+string(mode), a.practiceFinished()
				if finished {
					key = "study-task-finished"
				}
				view := ui.Box(c.Key(key)).FillWidth().Gap(space3).Transition(practiceSwap)
				view.Children(func() {
					if finished {
						a.practiceCompletion(c)
						return
					}
					switch mode {
					case study.Dictation:
						a.dictationPrompt(c)
						ui.Row(c).FillWidth().Wrap().Justify(ui.Center).Gap(space2).AlignItems(ui.Center).Children(func() {
							a.dictationPrimary(c)
							a.dictationSecondary(c)
							a.studyReviewAction(c)
						})
						a.dictationFeedback(c)
					case study.Shadow:
						a.captionArea(c)
						a.shadowPanel(c)
					default:
						a.listeningPrompt(c, func() { a.captionArea(c) })
					}
				})
			})
		})
	})
}

// pictureStage is the box of a video, or of the stage that stands in for one
// while it loads or cannot play, with the corner button that leaves the page.
func (a *app) pictureStage(c *ui.Context, height float32) {
	stage := ui.Box(c.Key("stage")).Radius(radiusCard).Clip()
	if ratio, ok := a.pictureRatio(); ok {
		// The stage is the picture's own size, so no empty band is left above
		// or below it.
		stage.FillWidth().MaxWidth(stageMaxHeight(height) * ratio).AspectRatio(ratio).AlignSelf(ui.Center).MinHeight(0).Shrink(0).Background(canvas)
	} else {
		stage.Height(height / 2).MinHeight(0).Shrink(1).FillWidth().Background(ink)
	}
	hovered := stage.Hovered()
	stage.Children(func() {
		a.mediaStage(c)
		a.collapseButton(c, hovered)
	})
}

// studyControlsMinWidth is the width under which the controls below the picture
// would not fit on their two lines of buttons; a picture narrower than this
// does not narrow them.
const studyControlsMinWidth float32 = 560

// pictureRatio is the ratio of the picture the stage shows, a video's or an
// illustration's, and false when the stage holds neither.
func (a *app) pictureRatio() (float32, bool) {
	if a.player != nil && a.player.Video() != nil {
		return videoRatio(a.player.Video()), true
	}
	if a.hasIllustration(a.item().Episode) {
		return sceneRatio, true
	}
	return 0, false
}

// studyStageReserve is the height of the study page that the picture never
// takes: the title band, the controls under the picture, the option rows and
// the shortest task area of the practice modes (260). The picture is capped by
// the rest, so it has the same size in every mode and never shrinks to a box
// of another ratio when the window is short.
const studyStageReserve float32 = 488

// stageMaxHeight is the tallest the picture of a window of this height may be:
// half of the window, and what is left once studyStageReserve is kept.
func stageMaxHeight(window float32) float32 {
	return max(min(window/2, window-studyStageReserve), 120)
}

// coveredVideo keeps a native video, which must be built once to become ready,
// alive behind a cover while its picture is not on show.
func coveredVideo(c *ui.Context, picture *ui.VideoPlayer, label string) {
	ui.Box(c).Absolute().Left(0).Top(0).Size(1, 1).Clip().Children(func() {
		videoPicture(c, picture, label)
		ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Background(canvas)
	})
}

// videoRatio is the width over the height of the decoded picture, or the
// stage's ratio while there is none.
func videoRatio(picture *ui.VideoPlayer) float32 {
	if picture != nil {
		if w, h := picture.Size(); w > 0 && h > 0 {
			return float32(w) / float32(h)
		}
	}
	return stageRatio
}

// collapseButton is the corner button that leaves the study page for the page
// before it, where the player bar goes on playing. It shows while the pointer
// is over the video.
func (a *app) collapseButton(c *ui.Context, show bool) {
	if !show {
		return
	}
	b := ui.ButtonBase(c.Key("stage-collapse")).Label("收起到播放栏").Absolute().Top(space3).Right(space3).Size(32, 32).Radius(radiusControl).Background(ui.RGBA(0, 0, 0, .55)).TextColor(onInk)
	if b.Children(func() { icon(c, "shrink", 16) }).Clicked() {
		a.leaveStudy()
	}
}

// captionArea shows the current sentence the way the mode needs it. Dictation
// shows nothing here: the sentence is the answer.
func (a *app) captionArea(c *ui.Context) {
	item := a.item()
	if item.Session.Mode == study.Dictation {
		return
	}
	s := a.segment()
	shadow := item.Session.Mode == study.Shadow
	original := a.subtitleView == 0 || a.subtitleView == 1 || shadow
	translation := (a.subtitleView == 0 || a.subtitleView == 2 || shadow) && s.Translation != ""
	if original {
		a.englishLine(c, "caption", s, func(line ui.Element) {
			line.FillWidth().FontSize(fontHeading).LineHeight(1.4).Bold().TextAlign(ui.Center)
		})
	}
	if translation {
		ui.Text(c, s.Translation).FillWidth().FontSize(fontTitle).LineHeight(lineHeight).TextColor(muted).TextAlign(ui.Center)
	}
	if a.subtitleView == 3 && !shadow {
		ui.Text(c, "字幕已隐藏，专注听原声。").FontSize(fontTitle).TextColor(muted)
	}
}

// studyCardMinWidth is the width the video, its controls and the task keep
// beside the sentence list.
const studyCardMinWidth float32 = 484

// studyBody is the task and, beside it, the sentence list, with a divider the
// learner drags to give one or the other more room. The list is folded away
// on request, and then the task has the page.
func (a *app) studyBody(c *ui.Context) {
	if a.hideSidebar {
		ui.Row(c).Grow(1).FillWidth().Gap(space4).Children(func() { a.studyCard(c) })
		return
	}
	viewport, _ := c.Size()
	s := &a.sidePanel
	if s.width == 0 {
		s.width = a.prefs.SidePanelWidth
	}
	if s.width == 0 {
		s.width = sentencePanelWidth
	}
	s.follow(a.sidebarTab == tabGrammar && a.grammarPossible(), max(sentencePanelWidth, min(grammarPanelWidth, viewport*0.30)))
	// The grip is laid over the split, not inside a pane, which would cut it
	// at its edge; it sits in the gap before the list, found from the list's
	// bounds of the frame before.
	body := ui.Column(c.Key("study-body")).Grow(1).FillWidth()
	body.Children(func() {
		var list ui.Element
		split := ui.Split(c.Key("study-split"), &s.width, func() { a.studyCard(c) }, func() {
			list = ui.Column(c).FillWidth().FillHeight()
			list.Children(func() { a.sentencePanel(c) })
		})
		split.SplitSecond().SplitGap(studySplitGap).SplitReset(sentencePanelWidth).SplitLimits(ui.SplitLimits{
			FirstMin: studyCardMinWidth, SecondMin: sentencePanelWidth, SecondMax: sidePanelMaxWidth,
		}).Grow(1).FillWidth()
		if split.Changed() {
			s.moved(c.Now())
		}
		if listBounds := list.Bounds(); listBounds.W > 0 {
			splitGrip(c, listBounds.X-body.Bounds().X-(studySplitGap+splitGripWidth)/2)
		}
	})

}

// studySplitGap is the room between the task and the sentence list, where the
// divider sits; splitGripWidth is the pill of arrows in it, which leaves the
// rest as clear space on either side.
const (
	studySplitGap  = space4 + space2
	splitGripWidth = 14
)

// splitGrip is the pair of arrows on the divider of the study page: a small
// pill in the gap between the task and the sentence list, centred on the
// list's height, at x from the left of the body. It only draws; the divider
// under it takes the drag.
func splitGrip(c *ui.Context, x float32) {
	ui.Column(c.Key("split-grip")).Absolute().Left(x).Width(splitGripWidth).Top(0).Bottom(0).Justify(ui.Center).AlignItems(ui.Center).IgnoreInput(true).Children(func() {
		ui.Box(c).Size(splitGripWidth, 36).Radius(splitGripWidth/2).Background(surface).Border(1, line).Center().Children(func() {
			ui.Icon(c, icons["resize-width"]).Size(12, 12).TextColor(muted)
		})
	})
}

// stageControls is the bar under the video: previous, play and next, the time,
// the seek bar, the time left and the loop of the sentence.
func (a *app) stageControls(c *ui.Context) {
	item, p := a.item(), a.player
	if item == nil {
		return
	}
	ready := p != nil && p.Ready() && a.media == mediaUsable
	pos, dur := item.Session.Position, 0.
	if p != nil {
		if a.pendingSeek == nil && time.Now().After(a.seekSettles) {
			pos = p.Position().Seconds()
		}
		dur = p.Duration().Seconds()
	}
	if drag := a.audioSeek; drag.player != nil && drag.player == p {
		pos = drag.position
	}
	end := "—"
	if dur > 0 {
		end = clock(dur)
	}
	width := timecodeWidth(clock(max(dur, pos)))
	ui.Row(c).FillWidth().Padding(space2, space3).Gap(space3).AlignItems(ui.Center).Background(surface).Border(1, line).Radius(radiusCard).Children(func() {
		a.stepButton(c, false)
		a.stagePlayAction(c, ready)
		a.stepButton(c, true)
		timecode(c, clock(max(0, pos))).Width(width)
		slider := ui.Slider(c.Key("seek"), &pos, 0, max(dur, .001)).Grow(1).Label("播放位置").Disabled(!ready)
		changed := slider.Changed()
		if ready && p.Video() == nil {
			a.updateAudioSeek(c, slider, pos, changed)
		} else if changed {
			a.seekToPosition(pos)
		}
		timecode(c, end).Width(width)
		a.loopButton(c)
	})
}

// stepButton is the previous or the next sentence button on either side of the
// play button. Both start playing the sentence they move to. In dictation the
// task has its own next action, so the bar keeps only the previous one.
func (a *app) stepButton(c *ui.Context, next bool) {
	if !next {
		first, _ := a.sentenceBounds()
		if iconAction(c, "previous", "上一句", "previous").Size(28, 28).Radius(14).Disabled(first <= 0).Clicked() {
			a.seek(first-1, true)
		}
		return
	}
	if a.dictationHasNextAction() {
		return
	}
	if iconAction(c, "next", "下一句", "next").Size(28, 28).Radius(14).Disabled(!a.canAdvanceSentence()).Clicked() {
		a.advanceSentence(true)
	}
}

// stagePlayAction is the play button of the bar under the video.
func (a *app) stagePlayAction(c *ui.Context, ready bool) {
	p := a.player
	label, name := "播放", "play"
	if a.blindListeningActive() {
		label = "听本句"
	}
	if p != nil && p.Playing() {
		label, name = "暂停", "pause"
	}
	if ui.ButtonBase(c.Key("play")).Label(label).Size(32, 32).Radius(16).Background(accent).TextColor(onAccent).Disabled(!ready).KeyShortcuts(0, ui.KeySpace).Children(func() { icon(c, name, 14) }).Clicked() {
		a.togglePlay()
	}
}

type audioSeekDrag struct {
	player   *playback.Player
	position float64
	resume   bool
}

func (a *app) updateAudioSeek(c *ui.Context, slider ui.Element, pos float64, changed bool) {
	button, pressed := slider.PressedButton()
	switch {
	case slider.PressCanceled():
		a.finishAudioSeek(false)
	case pressed && button == 0:
		if a.audioSeek.player == nil {
			a.audioSeek = audioSeekDrag{player: a.player, resume: a.player.Playing()}
			a.player.Pause()
		}
		a.audioSeek.position = pos
	case a.audioSeek.player != nil:
		a.audioSeek.position = pos
		a.finishAudioSeek(true)
		c.After(0)
	case changed:
		a.seekToPosition(pos)
	}
}

func (a *app) finishAudioSeek(commit bool) {
	drag := a.audioSeek
	a.audioSeek = audioSeekDrag{}
	if drag.player == nil || drag.player != a.player {
		return
	}
	if commit {
		a.seekToPosition(drag.position)
		a.seekSettles = time.Now().Add(180 * time.Millisecond)
	}
	if drag.resume && drag.player.Position() < drag.player.Duration() {
		a.playMedia()
	}
}

// playbackButtons are the left group of the control bar: the sentence
// controls that are not in the seek bar (replay, reveal, the range pill), a
// hairline, and the two menus that say how the learner studies.
func (a *app) playbackButtons(c *ui.Context) {
	item, p := a.item(), a.player
	ui.Row(c.Key("playback-buttons")).Shrink(0).MinHeight(28).Gap(space1).AlignItems(ui.Center).Children(func() {
		// Watching has the loop, the range and the sentence list for hearing a
		// line again; replay is only for the practice modes, and is no use
		// while the loop already repeats the sentence.
		if item.Session.Mode != study.Watch && iconAction(c, "replay", "重听本句", "replay").Size(28, 28).Radius(14).Disabled(p == nil || item.Session.Loop).Clicked() {
			a.seek(a.index(), true)
		}
		if a.blindListeningActive() {
			label := "查看原句"
			if a.listening.BlindReveal {
				label = "重新隐藏原句"
			}
			if iconAction(c, "blind-reveal", label, "eye").Size(28, 28).Radius(14).Clicked() {
				a.toggleBlindReveal()
			}
		}
		if item.Session.Mode == study.Watch && !a.blindListeningActive() {
			a.rangeButton(c)
		}
		groupDivider(c, "playback-divider")
		if isEnglish(item.Episode) {
			a.modeSwitch(c, groupedButton, 28)
		}
		a.practiceMethodMenu(c, groupedButton, 28)
	})
}

// loopButton repeats the sentence: the blind-listening loop while the sentence
// is hidden, the session's loop otherwise.
func (a *app) loopButton(c *ui.Context) {
	item := a.item()
	if a.blindListeningActive() {
		loop := toneIconAction(c, "blind-loop", "循环本句", "repeat-one", onCanvas()).Size(28, 28).Radius(14)
		if a.listening.BlindLoop {
			loop.Background(accent).TextColor(onAccent)
		}
		if loop.Clicked() {
			a.listening.BlindLoop = !a.listening.BlindLoop
		}
		return
	}
	loop := toneIconAction(c, "loop", "单句循环", "repeat-one", onCanvas()).Size(28, 28).Radius(14)
	if item.Session.Loop {
		loop.Background(accent).TextColor(onAccent)
	}
	if loop.Clicked() {
		item.Session.Loop = !item.Session.Loop
		if item.Session.Loop {
			a.clearRange()
		}
	}
}

// groupDivider is the hairline between two groups of the control bar.
func groupDivider(c *ui.Context, key string) {
	ui.Box(c.Key(key)).Width(1).Height(16).Background(line)
}

// togglePlay pauses, or plays from the sentence start when the practice mode
// confines playback to the current sentence.
func (a *app) togglePlay() {
	a.stopWordAudio()
	p, item := a.player, a.item()
	if p == nil || item == nil || a.media != mediaUsable {
		return
	}
	if !p.Ready() {
		a.playWhenReady = true
		return
	}
	if p.Playing() {
		p.Pause()
		return
	}
	s := a.segment()
	current := p.Position()
	if (a.blindListeningActive() || item.Session.Mode != study.Watch || item.Session.Loop) && (current < seconds(s.Start) || current >= seconds(s.End)) {
		a.seek(a.index(), true)
	} else if a.practiceFinished() {
		a.replayPractice()
	} else {
		a.playMedia()
	}
}

// optionPills is the right group of the control bar: the menus of difficulty,
// speed and subtitle display, which all end with a chevron. The grammar
// analysis is not here: it starts from a sentence of the subtitle list.
func (a *app) optionPills(c *ui.Context) {
	item := a.item()
	ui.Row(c.Key("option-buttons")).Shrink(0).MinHeight(28).Gap(space1).AlignItems(ui.Center).Children(func() {
		if label := recognitionLabel(item.Episode, a.recognizing(item.Episode.ID)); label != "" {
			busy := a.recognizing(item.Episode.ID)
			if button(c, "recognize-rest", recognitionShortLabel(busy), "", groupedButton).Height(28).Padding(0, space2).Label(label).Tooltip(label).Disabled(busy).Clicked() {
				a.queueRecognition(item.Episode.ID)
			}
		}
		if busy := a.translating(item.Episode.ID); busy || untranslated(item.Episode) > 0 {
			if button(c, "translate-episode", "翻译", "", groupedButton).Height(28).Padding(0, space2).Label("翻译成中文").Tooltip("翻译成中文").Disabled(busy).Clicked() {
				a.queueTranslation(item.Episode.ID)
			}
		}
		a.difficultyButton(c, item.Episode)
		selectButtonIn(c, "speed", fmt.Sprintf("%g×", item.Session.Rate), groupedButton).Height(28).Padding(0, space2).Disabled(a.player == nil).PopoverMenuButton(a.rateMenu)
		if !a.concealsPracticeAnswer() {
			a.subtitleDisplayMenu(c)
		}
	})
}

// subtitleViews are the ways the subtitles are shown, in the order of
// app.subtitleView.
var subtitleViews = []string{"双语", "原文", "译文", "隐藏"}

// subtitleDisplayMenu is the menu of what the subtitles show, with the choice
// made on its button.
func (a *app) subtitleDisplayMenu(c *ui.Context) {
	b := buttonFull(c, "subtitle-display", subtitleViews[a.subtitleView], "captions", groupedButton, false, "chevron-down").Height(28).Padding(0, space2)
	b.PopoverMenuButton(func(m *ui.Menu) {
		for i, view := range subtitleViews {
			if m.Item(view).Radio(a.subtitleView == i).Chosen() {
				a.subtitleView = i
			}
		}
	})
}

// toggleBookmark saves a sentence of the open episode, or takes it back, and
// says which it did.
func (a *app) toggleBookmark(segmentID string) {
	item := a.item()
	saved := a.bookmarks[segmentID]
	if err := a.store.Bookmark(item.Episode, segmentID, !saved); err != nil {
		a.reportError(err.Error())
		return
	}
	a.bookmarks[segmentID] = !saved
	text := ""
	for _, s := range item.Episode.Segments {
		if s.ID == segmentID {
			text = s.Text
		}
	}
	if r := []rune(text); len(r) > 40 {
		text = string(r[:40]) + "…"
	}
	if saved {
		a.notice = "已取消标记：" + text
	} else {
		a.notice = "已标记：" + text + "（在面板菜单「标记的句子」里查看）"
	}
}

// playbackRates are the speeds offered, slowest first.
var playbackRates = []float64{.75, 1, 1.25, 1.5}

// rateMenu lists the playback speeds, the current one marked, so that a speed
// is chosen with one click instead of stepping through the others.
func (a *app) rateMenu(m *ui.Menu) {
	for _, rate := range playbackRates {
		if m.Item(fmt.Sprintf("%g×", rate)).Radio(a.item().Session.Rate == rate).Chosen() {
			a.setRate(rate)
		}
	}
}

// setRate changes the playback speed of the episode.
func (a *app) setRate(rate float64) {
	a.item().Session.Rate = rate
	if a.player != nil {
		a.player.SetRate(rate)
	}
}

// seekToPosition moves playback to pos in seconds, following the sentence it
// lands in. Practice modes snap to the sentence start.
func (a *app) seekToPosition(pos float64) {
	item := a.item()
	if item == nil || len(item.Episode.Segments) == 0 || a.player == nil {
		return
	}
	i := study.SegmentAt(item.Episode.Segments, pos)
	if a.blindListeningActive() || item.Session.Mode != study.Watch || item.Session.Loop {
		a.seek(i, false)
		return
	}
	a.saveDraft()
	item.Session.SegmentID = item.Episode.Segments[i].ID
	a.loadDraft()
	a.grade = nil
	a.revealed = false
	a.player.Seek(seconds(pos))
	item.Session.Position = pos
}

// dictationPassed reports whether the graded answer got every word right.
func (a *app) dictationPassed() bool { return gradePassed(a.grade) }

// gradePassed reports whether a grade has every word right.
func gradePassed(g *study.Grade) bool {
	return g != nil && g.Passed()
}

// gradeAnswer grades the typed answer, stores the attempt and reveals the key.
func (a *app) gradeAnswer() {
	s := a.segment()
	g := study.GradeDictation(s.Text, a.answer)
	if g.Limited {
		a.reportError("单句或答案超过 512 个词，请先将长段字幕拆成句子。")
		return
	}
	if !a.saveStudyAttempt(a.currentReviewCard(), g) {
		return
	}
	a.noteSentence(study.Dictation, s.ID, g.Accuracy)
	a.noteOutcome(s.ID, study.OutcomeOfAccuracy(g.Accuracy))
	if celebrated(study.Speech{Accuracy: g.Accuracy, Completeness: g.Accuracy}) {
		a.celebration = time.Now()
	}
	a.grade = &g
	a.revealed = true
	a.revealFeedback = true
	a.saveDraft()
}

// gradeDiff lists what the answer missed or got wrong.
func gradeDiff(g study.Grade) string {
	parts := []string{}
	for _, w := range g.Changes {
		switch w.Kind {
		case "missing":
			parts = append(parts, "漏写："+w.Text)
		case "extra":
			parts = append(parts, "多写 / 不匹配："+w.Text)
		}
	}
	return strings.Join(parts, " · ")
}
