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
	ui.Row(c).Grow(1).FillWidth().Gap(space4).Children(func() {
		a.studyCard(c)
		a.studySide(c)
	})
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
		// The controls are one group: the sentence list below is as wide as
		// the group, so that its edges are the group's (see studySide).
		ui.Row(c.Key("study-tools")).Bind(&a.studyTools).Shrink(0).MinWidth(sentencePanelWidth).Justify(ui.SpaceBetween).Gap(space3).AlignItems(ui.Center).Children(func() {
			toggle := "收起句子列表"
			if a.hideSidebar {
				toggle = "展开句子列表"
			}
			if topBarAction(c, "toggle-sentences", toggle, "sidebar").Clicked() {
				a.hideSidebar = !a.hideSidebar
			}
			if isEnglish(ep) {
				a.modeSwitch(c)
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
		a.stageControls(c)
		ui.Row(c).FillWidth().Shrink(0).Wrap().Justify(ui.SpaceBetween).Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Shrink(0).Gap(space2).AlignItems(ui.Center).Children(func() {
				a.playbackButtons(c)
			})
			a.optionPills(c)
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
	if a.player != nil && a.player.Video() != nil {
		// The stage is the picture's own size, so no empty band is left above
		// or below it.
		ratio := videoRatio(a.player.Video())
		stage.FillWidth().MaxWidth(stageMaxHeight(height) * ratio).AspectRatio(ratio).AlignSelf(ui.Center).MinHeight(0).Shrink(0).Background(canvas)
	} else if a.hasIllustration(a.item().Episode) {
		// An illustration has its own ratio as well, and no band either.
		stage.FillWidth().MaxWidth(stageMaxHeight(height) * sceneRatio).AspectRatio(sceneRatio).AlignSelf(ui.Center).MinHeight(0).Shrink(0).Background(canvas)
	} else {
		stage.Height(height / 2).MinHeight(0).Shrink(1).FillWidth().Background(ink)
	}
	hovered := stage.Hovered()
	stage.Children(func() {
		a.mediaStage(c)
		a.collapseButton(c, hovered)
	})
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

// studyToolsGuess is the width of the page bar's controls at the default
// fonts, used until they have been laid out once. They are never narrower
// than the sentence list.
const studyToolsGuess = sentencePanelWidth

// studyCardMinWidth is the width the video, its controls and the task keep
// beside the sentence list; the controls above the list stay the longer of
// the two only while there is room for it.
const studyCardMinWidth float32 = 484

// studySide holds the independently scrollable sentence list. It is as wide
// as the page bar's controls above it, which are the longer of the two, so
// that the list and the controls share their edges. In a window too narrow
// to give the task its width it keeps its own.
func (a *app) studySide(c *ui.Context) {
	if a.hideSidebar {
		return
	}
	tools := a.studyTools.Bounds(c).W
	if tools == 0 {
		// Not laid out yet. A wrong first guess leaves the text of the page
		// beside it laid out too wide, so the guess is the usual width.
		tools = studyToolsGuess
	}
	if tools != a.studyToolsUsed {
		// The group's committed width is one frame behind the layout.
		a.studyToolsUsed = tools
		c.Invalidate()
	}
	viewport, _ := c.Size()
	rail := sidebarWidth
	if a.prefs.CompactSidebar {
		rail = railWidth
	}
	room := viewport - rail - 2*space5 - space4 - studyCardMinWidth
	width := max(sentencePanelWidth, min(tools, room))
	if a.sidebarTab == tabGrammar && a.grammarPossible() {
		// At the minimum window size, leave the playback options the same
		// width as on the subtitle tab. Give wider windows to the analysis.
		width = max(width, min(grammarPanelWidth, max(sentencePanelWidth, viewport*0.30)))
	}
	ui.Column(c).Width(width).FillHeight().Children(func() { a.sentencePanel(c) })
}

// stageControls is the bar under the video: the play button, the time, the
// seek bar and the time left.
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
		a.stagePlayAction(c, ready)
		timecode(c, clock(max(0, pos))).Width(width)
		slider := ui.Slider(c.Key("seek"), &pos, 0, max(dur, .001)).Grow(1).Label("播放位置").Disabled(!ready)
		changed := slider.Changed()
		if ready && p.Video() == nil {
			a.updateAudioSeek(c, slider, pos, changed)
		} else if changed {
			a.seekToPosition(pos)
		}
		timecode(c, end).Width(width)
	})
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

// playbackButtons are the sentence controls under the video: loop, previous,
// next, replay and the range loop.
func (a *app) playbackButtons(c *ui.Context) {
	item, p := a.item(), a.player
	// One outlined group, as optionPills on the right is.
	ui.Row(c).Shrink(0).MinHeight(heightControl).Padding(2, space1).Gap(space1).AlignItems(ui.Center).Border(1, line).Radius(heightControl / 2).Children(func() {
		if a.blindListeningActive() {
			loop := toneIconAction(c, "blind-loop", "循环本句", "repeat", onCanvas()).Size(28, 28).Radius(14)
			if a.listening.BlindLoop {
				loop.Background(accent).TextColor(onAccent)
			}
			if loop.Clicked() {
				a.listening.BlindLoop = !a.listening.BlindLoop
			}
		} else {
			loop := toneIconAction(c, "loop", "单句循环", "repeat", onCanvas()).Size(28, 28).Radius(14)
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
		first, _ := a.sentenceBounds()
		if iconAction(c, "previous", "上一句", "previous").Size(28, 28).Radius(14).Disabled(first <= 0).Clicked() {
			a.seek(first-1, false)
		}
		if !a.dictationHasNextAction() && iconAction(c, "next", "下一句", "next").Size(28, 28).Radius(14).Disabled(!a.canAdvanceSentence()).Clicked() {
			a.advanceSentence(false)
		}
		if !a.blindListeningActive() && item.Session.Mode != study.Dictation && iconAction(c, "replay", "重听本句", "replay").Size(28, 28).Radius(14).Disabled(p == nil).Clicked() {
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
		current, total, _ := a.practicePosition()
		timecode(c, fmt.Sprintf("%d / %d", current, total)).Label(a.practicePositionLabel()).Padding(2, space2).Background(well).Radius(radiusControl)
		if item.Session.Mode == study.Watch && !a.blindListeningActive() {
			a.rangeButton(c)
		}
		a.practiceMethodMenu(c, groupedButton, 28)
	})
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

// optionPills is the group of playback options on the right of the controls row.
func (a *app) optionPills(c *ui.Context) {
	item := a.item()
	ui.Row(c).Shrink(0).MinHeight(heightControl).Padding(2, space1).Gap(space1).AlignItems(ui.Center).Border(1, line).Radius(heightControl / 2).Children(func() {
		button(c, "speed", fmt.Sprintf("%g×", item.Session.Rate), "", groupedButton).Height(28).Padding(0, space2).Disabled(a.player == nil).PopoverMenuButton(a.rateMenu)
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
		a.grammarSwitch(c)
		a.difficultyButton(c, item.Episode)
		if !a.concealsPracticeAnswer() && button(c, "subtitle-display", []string{"双语", "原文", "译文", "隐藏"}[a.subtitleView], "captions", groupedButton).Height(28).Padding(0, space2).Clicked() {
			a.subtitleView = (a.subtitleView + 1) % 4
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
		a.notice = "已取消收藏：" + text
	} else {
		a.notice = "已收藏：" + text + "（在句子列表的「收藏」里查看）"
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
