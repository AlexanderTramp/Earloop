package desktop

import (
	"fmt"
	"math"
	"regexp"
	"time"
	"unicode/utf8"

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
	if a.shortcutPressed(c, scBack) && !a.anyMenuOpen() {
		if a.phrase.active {
			a.clearPhraseLoop()
		} else {
			a.leaveStudy()
		}
	}
	if a.opening != nil {
		a.openingPage(c)
		return
	}
	if a.item() == nil {
		a.empty(c)
		return
	}
	if !isEnglish(a.item().Episode) || a.item().Session.Mode == study.Shadow && !shadowSupported || !a.modeUnlocked(a.item().Session.Mode) {
		// The mode is not offered or not unlocked yet, so an episode left in it comes back.
		a.setMode(study.Watch)
	}
	a.handlePlaybackShortcuts(c)
	a.watchCoverage()
	a.watchWordAlignment()
	a.watchTranslation()
	a.watchTranslationNeed()
	a.studyBody(c)
	a.subtitleFixModal(c)
	a.retranscribeModal(c)
	a.sentenceEditModal(c)
	a.boundaryFixModal(c)
}

// studyHeader is the single-row top bar of the study page: back button,
// single-line episode title + source side by side, and trailing actions.
// When the workbench is folded it spans the full canvas width with the
// workbench toggle; when expanded it aligns with the media stage column.
func (a *app) studyHeader(c *ui.Context) {
	ep := a.item().Episode
	ui.Row(c.Key("study-header")).FillWidth().Height(topBarHeight).Shrink(0).Gap(space2 + 2).AlignItems(ui.Center).DragWindow().Children(func() {
		if vibrantOn {
			bk := ui.ButtonBase(c.Key("back")).Label("返回").Height(32).Padding(0, 14).Gap(6).Radius(999).
				Background(surface).Border(1, vibrantBorder()).TextColor(ink).Shrink(0)
			if bk.Hovered() {
				bk.Background(well)
			}
			pressFeedback(bk, bk.Pressed())
			if a.withShortcut(bk, scBack, "返回").Children(func() {
				icon(c, "back", 14)
				ui.Text(c, "大厅").FontSize(13).Bold().SingleLine()
			}).Clicked() {
				a.leaveStudy()
			}
		} else {
			back := a.withShortcut(quietBackButton(c, "back", "返回"), scBack, "返回")
			if back.Clicked() {
				a.leaveStudy()
			}
		}
		ui.Row(c).Grow(1).MinWidth(0).Gap(space2 + 2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, ep.Title).FontSize(fontTitle).Bold().SingleLine().Shrink(1).MinWidth(0).Tooltip(ep.Title)
			caption(c, sourceLabel(ep)).FontSize(fontBody).SingleLine().Shrink(0).MaxWidth(240)
			a.episodeStarRow(c, "study-stars", ep.ID, 14)
		})
		if a.hideSidebar {
			ui.Row(c.Key("minimal-top-actions")).Shrink(0).Gap(space2).AlignItems(ui.Center).Children(func() {
				a.roundMenu(c)
				a.foldToggle(c)
				a.studyMoreMenu(c)
			})
		}
	})
}

// studyMinimalTopBar spans the full canvas top when the right workbench is
// folded (immersive state), sharing the vertical centre line of the window controls.
func (a *app) studyMinimalTopBar(c *ui.Context) {
	ui.Row(c.Key("study-top-bar")).FillWidth().Height(topBarHeight).Shrink(0).
		Padding(0, space5+c.TitleBar().Right, 0, space5).AlignItems(ui.Center).DragWindow().Children(func() {
		a.studyHeader(c)
	})
}

// foldToggle folds or expands the right study workbench. When folded it is a
// gray-filled pill reading 工作台 in the minimal top bar; when expanded it is a
// compact icon button at the trailing end of the workbench header.
func (a *app) foldToggle(c *ui.Context) {
	label := "收起句子列表"
	tipText := "收起工作台"
	if a.hideSidebar {
		label = "展开句子列表"
		tipText = "展开工作台"
	}
	var b ui.Element
	if vibrantOn {
		bg, bd, lip, fg := ui.Hex("#FAF8FF"), ui.Hex("#E2DCFA"), ui.Hex("#E4DDF9"), ui.Hex("#4F46E5")
		if appDark {
			bg, bd, lip, fg = withAlpha(ui.Hex("#FFFFFF"), .09), withAlpha(ui.Hex("#FFFFFF"), .16), withAlpha(ui.Hex("#000000"), .35), ui.Hex("#C4B5FD")
		}
		if a.hideSidebar {
			b = ui.ButtonBase(c.Key("toggle-sentences")).Label(label).Height(36).Padding(0, 14).Gap(6).Radius(999).
				Background(bg).Border(1, bd).TextColor(fg).Shadow(0, 2, 0, 0, lip).Shrink(0).Transition(colorTransition)
			if b.Hovered() {
				b.Background(mix(bg, fg, .10))
			}
			pressFeedback(b, b.Pressed())
			b.Children(func() {
				ui.Icon(c, icons["sidebar"]).Size(15, 15).TextColor(fg)
				ui.Text(c, "工作台").FontSize(13).Bold().TextColor(fg).SingleLine()
			})
		} else {
			b = ui.ButtonBase(c.Key("toggle-sentences")).Label(label).Size(36, 36).Radius(999).
				Background(bg).Border(1, bd).TextColor(fg).Shadow(0, 2, 0, 0, lip).Shrink(0).Transition(colorTransition)
			if b.Hovered() {
				b.Background(mix(bg, fg, .10))
			}
			pressFeedback(b, b.Pressed())
			b.Children(func() {
				ui.Icon(c, icons["sidebar"]).Size(16, 16).TextColor(fg)
			})
		}
	} else if a.hideSidebar {
		b = ui.ButtonBase(c.Key("toggle-sentences")).Label(label).Height(30).Padding(0, space3).Gap(space1 + 2).Radius(radiusControl).Background(well).TextColor(ink).Shrink(0).Transition(colorTransition)
		if b.Hovered() {
			b.Background(pressed)
		}
		if b.Pressed() {
			b.Background(mix(pressed, ink, .08))
		}
		b.Children(func() {
			icon(c, "sidebar", 15)
			ui.Text(c, "工作台").FontSize(fontSmall).SingleLine()
		})
	} else {
		tone := onCanvas()
		b = ui.ButtonBase(c.Key("toggle-sentences")).Label(label).Size(30, 30).Radius(radiusControl).TextColor(tone.rest).Shrink(0).Transition(colorTransition)
		if b.Hovered() {
			b.Background(tone.hoverFill).TextColor(tone.hover)
		}
		b.Children(func() {
			icon(c, "sidebar", 16)
		})
	}
	b.Description(tipText)
	ui.TooltipBase(c, b, func(tip ui.Element) {
		tip.MaxWidth(320).Padding(space1+1, space2).Radius(space1 + 1).Background(ink).TextColor(onInk).FontSize(fontSmall)
		tip.Shadow(0, 2, 8, 0, shadowOf(.2))
		tip.Children(func() { ui.Text(c, tipText) })
		tip.AttachTo(b, ui.AnchorBottom, ui.AnchorTop).Margin(space1+2, 0, 0, 0)
	})
	if b.Clicked() {
		if a.hideSidebar {
			a.workbenchOpenSeq++
		}
		a.hideSidebar = !a.hideSidebar
	}
}

// studyTopInset is the top padding of the study pane. The study top bar sits
// directly on the window's top band (aligned with the traffic lights).
const studyTopInset float32 = 0

func studyHeaderInset(c *ui.Context) float32 {
	return studyTopInset
}

// roundSegments is the round as one segment per sentence, those the learner
// has reached filled with the accent, the rest on a quiet track.
func roundSegments(c *ui.Context, filled, size int) {
	h := float32(3)
	rad := float32(2)
	gap := space1
	if vibrantOn {
		h = 10
		rad = 999
		gap = 6
	}
	ui.Row(c.Key("round-segments")).FillWidth().Height(h).Shrink(0).Gap(gap).Children(func() {
		for i := range size {
			seg := ui.Box(c.Key(i)).Grow(1).Height(h).Radius(rad)
			if i < filled {
				if vibrantOn {
					seg.LinearGradient(vibrantPrimaryGrad(90))
				} else {
					seg.Background(accent)
				}
			} else {
				seg.Background(pressed)
			}
		}
	})
}

// roundProgress is the round's segments under the panel's tools: the place of
// the learner in the round while one is on, all of them when it is done, and
// nothing in free practice.
func (a *app) roundProgress(c *ui.Context) {
	r := a.item().Session.Round
	if r == nil {
		return
	}
	if a.practice.RoundEnd || r.Done {
		roundSegments(c, r.Size, r.Size)
		return
	}
	if _, span, ok := a.activeRound(); ok && span.inside() {
		roundSegments(c, span.cur-span.first+1, span.last-span.first+1)
	}
}

// showStudy opens the study page and remembers where it was opened from, so
// that the video's corner button can return there.
func (a *app) showStudy() {
	if a.page != pageStudy {
		a.studyFrom = a.page
		a.studySidebarOpen = false
	}
	a.pageSwapped = true
	a.practice.Finished, a.practice.RoundEnd = false, false
	a.saveDraft()
	a.page = pageStudy
	if a.item() != nil {
		a.item().Session.Opened = true
		// The page practises by whole sentences in some modes, which have
		// drafts of their own.
		a.loadDraft()
		a.keepCursorInUnits()
	}
}

// leaveStudy goes back to the page the study page was opened from. The episode
// goes on playing in the player bar.
func (a *app) leaveStudy() {
	a.clearTemporaryPlayback()
	a.pageSwapped = true
	a.practice.Finished, a.practice.RoundEnd = false, false
	a.page = a.studyFrom
	if a.page == pageStudy {
		a.page = pageHome
	}
}

// The audio lane gets more room on wide windows. Its parent still limits it
// to the space left by the sidebar and sentence panel.
func studyAudioLaneWidth(viewport float32) float32 {
	return max(760, viewport*0.66)
}

// studyLaneWidth is the width of the practice column: the title band, the
// picture, the controls and the task all share it, so their edges line up. It
// is the picture's own width, which the height of the window caps, but never
// less than the controls need.
func (a *app) studyLaneWidth(viewport, window float32) float32 {
	if a.vinylStage() {
		return studyAudioLaneWidth(viewport)
	}
	ratio, ok := a.pictureRatio()
	if !ok {
		ratio = stageRatio
	}
	if a.foldedWatchPicture() {
		// In short windows allow the controls to extend past the picture
		// to keep the quick actions on one line and the translation visible.
		return max(a.pictureHeightLimit(window)*ratio, 640)
	}
	return pictureLaneWidth(window, ratio)
}

// pictureLaneWidth is the width of the practice column of a picture with this
// ratio in a window of this height.
func pictureLaneWidth(window, ratio float32) float32 {
	return max(videoStageMaxHeight(window)*ratio, studyControlsMinWidth)
}

// studyCard is the practice column: the title band, the transport and the
// options above a scrollable area for the current task, all of the width of
// the picture.
func (a *app) studyCard(c *ui.Context) {
	viewport, height := c.Size()
	height -= studyHeaderInset(c) - studyTopInset
	mode := a.item().Session.Mode
	a.watchReserve = 0
	if a.foldedWatchPicture() {
		a.watchReserve = a.foldedWatchReserve(c, height)
	}
	// Keep the editor and its actions visible even when the controls use two rows.
	taskMinHeight := float32(150)
	if mode != study.Watch {
		taskMinHeight = studyTaskMinHeight
	}
	// The sentence list has its own edge. With the list folded the column is
	// centred in the room left of the rail, matching the opening page and
	// keeping clear of the round menu and unfold button in the top band.
	top, right := float32(0), float32(0)
	if a.hideSidebar {
		top, right = space3, space5
	}
	practiceColumn(c, a.studyLaneWidth(viewport, height), top, right, space4, func() {
		a.studyLane(c, height, mode, taskMinHeight)
	})
}

// listClearance is the width the sentence list and its divider take at the right
// of the study page, or what the folded list's tools take: the room a page
// that stands in for the study page keeps free, so that its lane lies where
// the study page's does.
func (a *app) listClearance(c *ui.Context) float32 {
	if a.hideSidebar {
		return space5
	}
	viewport, _ := c.Size()
	width := a.sidePanel.width
	if width == 0 {
		width = a.prefs.SidePanelWidth
	}
	if width == 0 {
		width = sentencePanelWidth
	}
	return min(width, viewport*0.4) + studySplitGap
}

// practiceColumn is the practice lane of the study page and of the page that
// stands in for it while an episode is prepared: a column of the given width
// centred in the room it has, flush with the top of the page, so that the
// title band, the stage and what follows share one left and right edge and one
// top margin (studyTopInset). right and bottom are the room the page keeps
// clear.
func practiceColumn(c *ui.Context, width, top, right, bottom float32, body func()) {
	ui.Column(c.Key("study-card")).Grow(1).MinWidth(0).MinHeight(0).FillHeight().Padding(studyHeaderInset(c)+top, right, bottom, space5).Children(func() {
		ui.Column(c.Key("practice-lane")).Grow(1).FillWidth().MinWidth(0).MinHeight(0).MaxWidth(width).AlignSelf(ui.Center).Gap(space3).Children(body)
	})
}

// studyLane fills the practice column.
func (a *app) studyLane(c *ui.Context, height float32, mode study.Mode, taskMinHeight float32) {
	if !a.hideSidebar && !vibrantOn {
		a.studyHeader(c)
	}
	window := height + studyHeaderInset(c) - studyTopInset
	foldedAudio := a.audioFoldedPlayback()
	if foldedAudio {
		a.audioPlayerStage(c, window, mode == study.Watch)
	} else if a.vinylStage() && mode == study.Watch {
		// Share the extra height of tall windows between the record and the
		// reading area. The compact layout keeps its original spacing.
		extra := max(window-760, 0)
		ui.Box(c.Key("stage")).FillWidth().Shrink(0).
			Padding(space2+extra/3, 0, space2+extra/6, 0).
			Center().Children(func() { a.audioStage(c, vinylDiameter(window)) })
	} else if a.vinylStage() {
		// The practice modes put the task in the middle: the record shrinks to a header.
		ui.Row(c.Key("stage")).FillWidth().Height(compactDiscBox+space3).Shrink(0).Padding(space1, 0, space2, 0).Justify(ui.Center).AlignItems(ui.Center).Children(func() { a.compactAudioHeader(c) })
	} else {
		a.pictureStage(c, height)
	}
	stageBar := ui.Column(c.Key("stage-bar")).FillWidth().Shrink(0).Gap(space2).Transition(studyBarGlide)
	if vibrantOn {
		stageBar.Padding(space3, space4).Radius(24).Background(surface).Border(1, vibrantBorder()).Shadow(0, 12, 30, 0, withAlpha(ui.Hex("#4C1D95"), .08))
		if appDark {
			stageBar.Background(withAlpha(ui.Hex("#FFFFFF"), .08)).Border(1, withAlpha(ui.Hex("#FFFFFF"), .16))
		}
	}
	stageBar.Children(func() {
		if !foldedAudio {
			a.stageControls(c)
		}
		if vibrantOn && !a.practice.RoundEnd {
			a.vibrantQuickControls(c)
		}
		a.studyAuxControls(c)
	})
	// The task fills the area under the controls, so a task that fits sits
	// cleanly anchored below the bar; a taller one scrolls as before.
	area := a.studyTask.Bounds(c).H
	if area != a.studyTaskUsed || area == 0 {
		a.studyTaskUsed = area
		c.Invalidate()
	}
	workbench := a.workbenchPracticeActive()
	justify, top, fit := ui.Center, float32(0), min(area, studyTaskStageMax)
	if workbench {
		justify, top, fit = ui.Start, space3, area
	} else if mode == study.Watch && !a.practice.RoundEnd && !a.practiceFinished() {
		// Anchor the current sentence comfortably below the controls instead
		// of floating in the middle of empty bottom space.
		if foldedAudio {
			justify, top, fit = ui.Start, space5*2, area
		} else {
			justify, top, fit = ui.Start, space4, area
		}
	} else if mode == study.Dictation && !a.practice.RoundEnd && !a.practiceFinished() {
		justify, top, fit = ui.Start, space3, area
	}
	ui.Scroll(c.Key("study-task")).Bind(&a.studyTask).Grow(1).MinHeight(0).FillWidth().Children(func() {
		ui.Column(c).FillWidth().MinHeight(fit).Padding(top, space2, space3, space2).Gap(space3).AlignItems(ui.Center).Justify(justify).Children(func() {
			if workbench {
				if a.concealsPracticeAnswer() || mode == study.Dictation {
					a.blindReadingZone(c, mode)
				} else {
					readingZone(c, func() { a.captionArea(c) })
				}
				return
			}
			key, finished := "study-task-view-"+string(mode), a.practiceFinished()
			if mode == study.Shadow && a.listening.ShadowMethod == shadowRepeat {
				key += "-repeat"
			}
			roundEnd := a.practice.RoundEnd
			switch {
			case roundEnd:
				key = "study-task-round-end"
			case finished:
				key = "study-task-finished"
			}
			view := ui.Column(c.Key(key)).FillWidth().AlignItems(ui.Center).Gap(space3).Transition(practiceSwap)
			view.Children(func() {
				if roundEnd {
					a.roundCompletion(c)
					return
				}
				if finished {
					a.practiceCompletion(c)
					return
				}
				switch mode {
				case study.Dictation:
					a.dictationPrompt(c)
					a.dictationFeedback(c)
					// The actions stay at the foot of the visible task while a long
					// sentence scrolls under them.
					ui.Row(c.Key("dictation-actions")).FillWidth().Wrap().Justify(ui.Center).Gap(space2).AlignItems(ui.Center).Padding(space2, 0).Background(canvas).Sticky().Bottom(0).Children(func() {
						a.dictationPrimary(c)
						a.dictationSecondary(c)
						a.studyReviewAction(c)
					})
				case study.Shadow:
					a.captionsWithZone(c, func() { a.captionArea(c) })
					a.shadowPanel(c, false)
				default:
					a.captionsWithZone(c, func() { a.listeningPrompt(c, func() { a.captionArea(c) }) })
				}
			})
		})
	})
	a.floatingModeDock(c)
}

type studyStageMatch struct{ id string }

func studyStageTransition(episodeID string) ui.ElementTransition {
	return ui.ElementTransition{
		Animation:    &ui.Smooth,
		Match:        studyStageMatch{id: episodeID},
		Fly:          true,
		ScaleContent: true,
	}
}

var (
	studyBarGlide   = ui.ElementTransition{Animation: &ui.Smooth, Position: true, Size: true}
	workbenchSlideX = []ui.Keyframe{
		{Value: 20},
		{At: 260 * time.Millisecond, Value: 0, Ease: ui.EaseOut},
	}
	workbenchSlideOpacity = []ui.Keyframe{
		{Value: 0},
		{At: 220 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
	}
)

// pictureStage is the box of a video, or of the stage that stands in for one
// while it loads or cannot play, with the corner button that leaves the page.
func (a *app) pictureStage(c *ui.Context, height float32) {
	stage := ui.Box(c.Key("stage")).Radius(radiusCard).Clip().Transition(studyStageTransition(a.item().Episode.ID))
	ratio, ok := a.pictureRatio()
	fill := canvas
	if !ok {
		// A stage that stands in for a picture has the ratio of a video, so
		// that it is as wide as the picture will be.
		ratio, fill = stageRatio, ink
	}
	// The stage is the picture's own size, so no empty band is left above
	// or below it.
	stage.FillWidth().MaxWidth(a.pictureHeightLimit(height) * ratio).AspectRatio(ratio).AlignSelf(ui.Center).MinHeight(0).Shrink(0).Background(fill)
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
// takes: the title band, the controls under the picture, the option row and
// the shortest task area (studyTaskMinHeight), with the gaps between them. The
// picture is capped by the rest, so a tall one narrows the practice column
// instead of pushing the task out of the window.
const studyStageReserve float32 = 352 + studyTopInset

// studyTaskStageMax is the most room under the controls that a short task is
// centred in. A taller area leaves the rest empty at its foot, so that the
// sentence stays close to the controls in a tall window instead of floating
// in the middle of a large blank.
const studyTaskStageMax float32 = 320

// studyTaskMinHeight is the least height of the task area of a practice mode:
// the prompt, one line of the answer and the sticky row of actions.
const studyTaskMinHeight float32 = 170

// stageMaxHeight is the tallest the picture of a window of this height may be:
// what is left once studyStageReserve is kept.
func stageMaxHeight(window float32) float32 {
	reserve := studyStageReserve
	if vibrantOn {
		// Account for the taller vibrant top bar and floating control island.
		reserve += 108
	}
	return max(window-reserve, 120)
}

func (a *app) foldedWatchPicture() bool {
	return vibrantOn && a.hideSidebar && a.item().Session.Mode == study.Watch
}

// In folded Watch the caption replaces the editor and its feedback. The
// picture gives the caption the room its words wrap to, so the task under it
// never shows a scroll bar; the transport keeps the same width budget.
func (a *app) pictureHeightLimit(window float32) float32 {
	if !a.foldedWatchPicture() {
		return videoStageMaxHeight(window)
	}
	reserve := a.watchReserve
	if reserve == 0 {
		reserve = foldedWatchChrome
	}
	return max(window-reserve, 120)
}

// foldedWatchChrome is the room the folded Watch page keeps outside the
// caption and the picture: the header, the two control rows under the picture
// and the gaps between them.
const foldedWatchChrome float32 = 260

// foldedWatchReserve is the height the picture and everything above and below
// it outside the caption take, leaving the stacked bilingual caption exactly
// the room it needs at the lane width that picture height gives.
func (a *app) foldedWatchReserve(c *ui.Context, window float32) float32 {
	ratio, ok := a.pictureRatio()
	if !ok {
		ratio = stageRatio
	}
	extra := float32(0)
	if a.blindListeningActive() || recognitionLabel(a.item().Episode, a.recognizing(a.item().Episode.ID)) != "" {
		extra = 28 + space2
	}
	room := float32(0)
	for range 3 {
		lane := max(max(window-(foldedWatchChrome+extra+room), 120)*ratio, 640)
		next := a.foldedWatchCaptionRoom(c, lane)
		if math.Abs(float64(next-room)) <= .5 {
			room = next
			break
		}
		room = next
	}
	return foldedWatchChrome + extra + room + 6
}

// foldedWatchCaptionRoom is the height the caption under the picture takes:
// the English line, the Chinese line when shown, the gap between them and the
// task's own padding.
func (a *app) foldedWatchCaptionRoom(c *ui.Context, lane float32) float32 {
	room := space4 + space3 + 2*space4
	if a.blindListeningActive() && !a.listening.BlindReveal {
		return room + fontHeading*lineHeight
	}
	s := a.segment()
	width := lane - 2*space5
	english, translated := a.cinemaCaptionSizes(s.Text, width)
	room += textBlockHeight(c, s.Text, english, 500, 1.35, width)
	if (a.subtitleView == 0 || a.subtitleView == 2) && s.Translation != "" {
		room += space2 + textBlockHeight(c, s.Translation, translated, 400, lineHeight, width)
	}
	return room
}

// textBlockHeight is how tall a text of this size takes wrapped at width,
// with the line height given.
func textBlockHeight(c *ui.Context, text string, size float32, weight int, height, width float32) float32 {
	if text == "" || width <= 0 {
		return 0
	}
	span := ui.Span{Text: text, Size: size, Weight: weight}
	_, single := c.MeasureText(0, span)
	_, wrapped := c.MeasureText(width, span)
	lines := float32(1)
	if single > 0 {
		lines = max(1, float32(math.Round(float64(wrapped/single))))
	}
	return lines * size * height
}

// Reserve space for compact answer feedback above the sticky actions in every
// video mode, so neither switching modes nor checking an answer moves the picture.
func videoStageMaxHeight(window float32) float32 {
	return stageMaxHeight(window - 4*space3)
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

// captionsWithZone puts the sentence in the reading zone card under a
// picture; the folded audio stage keeps its captions on the lane itself.
func (a *app) captionsWithZone(c *ui.Context, body func()) {
	if a.audioFoldedPlayback() {
		body()
		return
	}
	readingZone(c, body)
}

// readingZone is the card under the picture that holds the sentence: the
// same card, padding and rounded edge in watching and shadowing, whether the
// page shows the workbench or a practice task.
func readingZone(c *ui.Context, body func()) {
	ui.Column(c.Key("reading-zone")).FillWidth().Padding(space4, space5).Gap(space2).AlignItems(ui.Center).Radius(radiusCard).Background(sidebarBg).Transition(practiceSwap).Children(body)
}

// blindReadingZone is the quiet masked card shown under the video while the
// workbench hides the sentence (dictation or blind listening), so the layout
// holds steady and fades smoothly into reading-zone when revealed.
func (a *app) blindReadingZone(c *ui.Context, mode study.Mode) {
	title := "当前句已隐藏 · 听完在右侧输入"
	if mode != study.Dictation {
		title = "当前句已隐藏 · 专注听原声"
	}
	playKey := "空格"
	if combo, ok := a.comboFor(scPlay); ok {
		playKey = comboText(combo)
	}
	replayKey := "Shift+R"
	if combo, ok := a.comboFor(scReplay); ok {
		replayKey = comboText(combo)
	}
	hint := fmt.Sprintf("%s 播放 / 暂停  ·  %s 重听本句", playKey, replayKey)
	if mode == study.Dictation {
		hint += "  ·  Tab 切换词槽"
	}
	ui.Column(c.Key("reading-zone-blind")).FillWidth().Padding(space4, space5).Gap(space2).AlignItems(ui.Center).Radius(radiusCard).Background(sidebarBg).Transition(practiceSwap).Children(func() {
		ui.Text(c, title).FontSize(fontBody).FontWeight(500).TextColor(muted)
		ui.Text(c, hint).FontSize(fontSmall).TextColor(muted).Opacity(0.78)
	})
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
	showTranslation := a.subtitleView == 0 || a.subtitleView == 2 || shadow
	translation := showTranslation && s.Translation != ""
	align := ui.Center
	cinema := a.foldedWatchPicture() && !a.vinylStage()
	englishSize, translationSize := captionSize(s.Text, shadow), float32(fontTitle)
	if cinema {
		// Size against the actual reading width inside the reading zone.
		englishSize, translationSize = a.cinemaCaptionSizes(s.Text, a.studyTask.Bounds(c).W-2*space5)
	}
	if a.audioFoldedPlayback() {
		align = ui.Start
	}
	ui.Column(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		if original {
			a.englishLine(c, "caption", s, func(line ui.Element) {
				size := englishSize
				if a.audioFoldedPlayback() {
					if !shadow {
						_, h := c.Size()
						size = min(30, max(26, 26+(h-760)/35))
						if utf8.RuneCountInString(s.Text) > 100 {
							size = 24
						}
					}
					line.LineHeight(1.4)
				} else if cinema {
					line.LineHeight(1.35)
				} else {
					line.LineHeight(lineHeight).Balance()
				}
				line.FillWidth().FontWeight(500).FontSize(size).LetterSpacing(trackingFor(size, s.Text)).TextAlign(align)
			})
		}
		switch {
		case translation:
			// The Chinese fades in where its state line was, so that the layout
			// holds when it arrives.
			ui.Box(c.Key("translation-" + s.ID)).FillWidth().MinHeight(translationLineHeight).Transition(practiceSwap).Children(func() {
				ui.Text(c, s.Translation).FillWidth().FontSize(translationSize).LineHeight(lineHeight).TextColor(muted).TextAlign(align)
			})
		case showTranslation && needsTranslation(s) && !a.concealsPracticeAnswer():
			a.translationStateLine(c, s)
		}
		if a.subtitleView == 3 && !shadow {
			ui.Text(c, "字幕已隐藏，专注听原声。").FontSize(fontTitle).TextColor(muted)
		}
		a.phraseLoopBar(c, s)
	})
}

// cinemaCaptionSizes are the English and Chinese sizes of the stacked caption
// of folded Watch for a reading lane of the given width.
func (a *app) cinemaCaptionSizes(text string, lane float32) (english, translated float32) {
	english, translated = captionSize(text, false), fontTitle
	english = min(36, max(english, lane/26))
	if utf8.RuneCountInString(text) > 110 {
		english = min(english, max(22, lane/32))
	}
	translated = min(20, max(fontTitle, lane/46))
	return english, translated
}

// captionSize is the size of the English line under the picture: the same in
// watching and shadowing, so the sentence reads as one subtitle style in both
// modes. The folded watching page scales it up to its lane in
// cinemaCaptionSizes.
func captionSize(string, bool) float32 {
	return fontHeading
}

// studyCardMinWidth is the width the video, its controls and the task keep
// beside the sentence list.
const studyCardMinWidth float32 = 484

// studyBody is the task and, beside it, the sentence list, with a divider the
// learner drags to give one or the other more room. The list is folded away
// on request, and then the task has the page.
func (a *app) studyBody(c *ui.Context) {
	body := ui.Column(c.Key("study-body")).Grow(1).FillWidth()
	body.Children(func() {
		if vibrantOn {
			if a.practice.RoundEnd && a.item().Session.Round != nil {
				a.vibrantRoundResult(c)
				return
			}
			a.vibrantStudyTopBar(c)
			if a.hideSidebar {
				a.studyCard(c)
			} else {
				a.studySplit(c, body)
			}
			return
		}
		if a.hideSidebar {
			a.studyMinimalTopBar(c)
			a.studyCard(c)
		} else {
			a.studySplit(c, body)
		}
	})
}

// vibrantTaskPill renders the background tasks pill in the vibrant study top
// bar (shared by the study page and the opening page).
func (a *app) vibrantTaskPill(c *ui.Context) {
	if groups := a.taskGroups(); len(groups) > 0 {
		tLabel := fmt.Sprintf("后台任务，%d 项", len(groups))
		bg, bd, lip, fg := ui.Hex("#FAF8FF"), ui.Hex("#E2DCFA"), ui.Hex("#E4DDF9"), ui.Hex("#4F46E5")
		if appDark {
			bg, bd, lip, fg = withAlpha(ui.Hex("#FFFFFF"), .09), withAlpha(ui.Hex("#FFFFFF"), .16), withAlpha(ui.Hex("#000000"), .35), ui.Hex("#C4B5FD")
		}
		tb := ui.ButtonBase(c.Key("open-tasks")).Label(tLabel).Tooltip(tLabel).
			Height(36).Padding(0, 12).Gap(6).Radius(999).
			Background(bg).Border(1, bd).TextColor(fg).Shadow(0, 2, 0, 0, lip).Shrink(0).Transition(colorTransition)
		if a.tasksOpen {
			tb.LinearGradient(vibrantPrimaryGrad(135)).Border(0, ui.Transparent).TextColor(ui.Hex("#FFFFFF"))
		}
		pressFeedback(tb, tb.Pressed())
		if tb.Children(func() {
			icon(c, "tasks", 15)
			countPill(c, len(groups))
		}).Clicked() {
			a.tasksOpen = !a.tasksOpen
		}
		ui.Popover(c.Key("tasks-popover"), tb, &a.tasksOpen, func() {
			a.taskPanel(c, groups)
		})
	} else {
		a.tasksOpen = false
	}
}

// Keep the study header on the native window buttons’ centre line.
func (a *app) vibrantStudyTopBar(c *ui.Context) {
	ep := a.item().Episode
	WindowChrome(c.Key("study-top-bar"), studyChrome, func() {
		// Left: Crisp white "← 大厅" pill + Bold Episode Title
		ui.Row(c.Key("study-header")).Grow(1).Basis(0).MinWidth(0).Gap(space3).AlignItems(ui.Center).Children(func() {
			bk := ui.ButtonBase(c.Key("back")).Label("返回").Height(34).Padding(0, 14).Gap(6).Radius(999).
				Background(surface).Border(1, vibrantBorder()).TextColor(ink).Shrink(0).
				Shadow(0, 4, 12, 0, withAlpha(ui.Hex("#4C1D95"), .05))
			if bk.Hovered() {
				bk.Background(well)
			}
			pressFeedback(bk, bk.Pressed())
			if a.withShortcut(bk, scBack, "返回").Children(func() {
				icon(c, "back", 14)
				ui.Text(c, "大厅").FontSize(13).Bold().SingleLine()
			}).Clicked() {
				a.leaveStudy()
			}
			ui.Text(c, ep.Title).FontSize(16).Bold().SingleLine().Grow(1).MinWidth(0).Tooltip(ep.Title)
		})

		// Center: Floating white pill mode switcher (观看聆听 / 口语跟读 / 听写练习)
		if isEnglish(ep) {
			a.modeSwitch(c)
		}

		// Right: Optional Live Background Tasks Pill + High-Energy Round Status Pill + Tactile Workbench Toggle + Tactile More Button
		ui.Row(c.Key("minimal-top-actions")).Grow(1).Basis(0).MinWidth(0).Justify(ui.End).Gap(space2).AlignItems(ui.Center).Children(func() {
			a.vibrantTaskPill(c)
			if st := a.roundStatus(); st != "" || a.practice.RoundEnd {
				roundBg, roundBd, roundLip := ui.Hex("#ECFDF5"), ui.Hex("#A7F3D0"), ui.Hex("#A7F3D0")
				if st == "已离开本轮" {
					roundBg, roundBd, roundLip = ui.Hex("#FFF7ED"), ui.Hex("#FED7AA"), ui.Hex("#FED7AA")
				}
				if appDark {
					roundBg = withAlpha(vibrantMint, .18)
					roundBd = withAlpha(vibrantMint, .34)
					roundLip = withAlpha(ui.Hex("#000000"), .35)
				}
				ui.Row(c).Height(36).Padding(0, 8).Radius(999).Background(roundBg).Border(1.5, roundBd).
					Shadow(0, 2, 0, 0, roundLip).AlignItems(ui.Center).Shrink(0).Children(func() {
					a.roundMenu(c)
				})
			}
			a.foldToggle(c)
			a.studyMoreMenu(c)
		})
	})
}

func (a *app) studySplit(c *ui.Context, body ui.Element) {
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
	var list ui.Element
	split := ui.Split(c.Key("study-split"), &s.width, func() { a.studyCard(c) }, func() {
		list = ui.Column(c.Key("sentence-pane")).FillWidth().FillHeight()
		if vibrantOn {
			list.Padding(space1, space2-1, space4, 0)
		}
		if a.workbenchOpenSeq > 0 {
			dx := list.Keyframes("workbench-slide-x", workbenchSlideX, ui.KeyframeOptions{Run: a.workbenchOpenSeq})
			op := list.Keyframes("workbench-slide-op", workbenchSlideOpacity, ui.KeyframeOptions{Run: a.workbenchOpenSeq})
			list.Translate(dx, 0).Opacity(op)
		}
		list.Children(func() { a.sentencePanel(c) })
	})
	split.SplitSecond().SplitGap(studySplitGap).SplitReset(sentencePanelWidth).SplitLimits(ui.SplitLimits{
		FirstMin: studyCardMinWidth, SecondMin: 320, SecondMax: sidePanelMaxWidth,
	}).Grow(1).FillWidth()
	if split.Changed() {
		s.moved(c.Now())
	}
	if listBounds := list.Bounds(); listBounds.W > 0 {
		splitGrip(c, listBounds.X-body.Bounds().X-(studySplitGap+splitGripWidth)/2)
	}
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

// stageControls is the single-row control bar cleanly placed below the video
// (never covering the picture or burned-in subtitles): previous, 36px accent
// play disc, next, current time, seek bar, duration, loop, optional AB range,
// speed menu and bilingual display menu.
func (a *app) stageControls(c *ui.Context) {
	item, p := a.item(), a.player
	if item == nil {
		return
	}
	ready := p != nil && p.Ready() && a.media == mediaUsable
	pos, dur := a.playbackClock()
	end := "—"
	if dur > 0 {
		end = clock(dur)
	}
	width := timecodeWidth(clock(max(dur, pos)))
	ui.Row(c.Key("seek-row")).FillWidth().Padding(0, space1).Gap(space2 + 2).AlignItems(ui.Center).Children(func() {
		a.stepButton(c, false)
		a.stagePlayAction(c, ready)
		a.stepButton(c, true)
		timecode(c, clock(max(0, pos))).Width(width)
		ui.Box(c.Key("seek-box")).Grow(1).MinWidth(80).Children(func() {
			var slider ui.Element
			if vibrantOn {
				slider = stageSeek(c.Key("seek"), &pos, max(dur, .001))
			} else {
				slider = ui.Slider(c.Key("seek"), &pos, 0, max(dur, .001))
			}
			slider.FillWidth().Label("播放位置").Disabled(!ready)
			changed := slider.Changed()
			if ready && p.Video() == nil {
				a.updateAudioSeek(c, slider, pos, changed)
			} else if changed {
				a.seekToPosition(pos)
			}
			a.coverageLine(c, item.Episode, dur)
		})
		timecode(c, end).Width(width)
		if !vibrantOn {
			a.loopButton(c)
			if !a.workbenchPracticeActive() && item.Session.Mode != study.Watch {
				if a.withShortcut(iconAction(c, "replay", "重听本句", "replay"), scReplay, "重听本句").Size(28, 28).Radius(14).Disabled(p == nil || item.Session.Loop).Clicked() {
					a.seek(a.index(), true)
				}
			}
			if !a.audioFoldedPlayback() {
				if item.Session.Mode == study.Watch && !a.blindListeningActive() && a.rng.state != rangeOff {
					a.rangeButton(c)
				}
				if item.Session.Mode == study.Watch {
					a.difficultyButton(c, item.Episode)
				}
				a.speedMenuButton(c)
				if !a.concealsPracticeAnswer() && item.Session.Mode != study.Dictation {
					a.subtitleDisplayMenu(c)
				}
			}
		}
	})
}

func stageSeek(c *ui.Context, pos *float64, duration float64) ui.Element {
	progress := float32(min(1, max(0, *pos/duration)))
	return ui.SliderBase(c, pos, 0, duration).Height(48).Draw(func(p *ui.Painter, r ui.Rect) {
		paintWaveform(p, r, progress)
	})
}

func (a *app) playbackClock() (pos, dur float64) {
	item, p := a.item(), a.player
	pos = item.Session.Position
	if p != nil {
		if a.pendingSeek == nil && time.Now().After(a.seekSettles) {
			pos = p.Position().Seconds()
		}
		dur = p.Duration().Seconds()
	}
	if drag := a.audioSeek; drag.player != nil && drag.player == p {
		pos = drag.position
	}
	return pos, dur
}

// studyAuxControls renders secondary controls only when needed (blind reveal,
// pending transcription, non-workbench replay, or folded audio menus) so
// normal playback stays a clean single row.
func (a *app) studyAuxControls(c *ui.Context) {
	item := a.item()
	recLabel := recognitionLabel(item.Episode, a.recognizing(item.Episode.ID))
	needBlind := a.blindListeningActive() && !a.workbenchPracticeActive()
	needAudioMenus := a.audioFoldedPlayback()
	if recLabel == "" && !needBlind && !needAudioMenus {
		return
	}
	ui.Row(c.Key("study-controls")).FillWidth().Shrink(0).Wrap().Justify(ui.SpaceBetween).Padding(0, space1).Gap(space1).AlignItems(ui.Center).Children(func() {
		ui.Row(c.Key("playback-buttons")).Shrink(0).MinHeight(28).Gap(space1).AlignItems(ui.Center).Children(func() {
			if needBlind {
				label := "查看原句"
				if a.listening.BlindReveal {
					label = "重新隐藏原句"
				}
				if a.withShortcut(iconAction(c, "blind-reveal", label, "eye"), scReveal, label).Size(28, 28).Radius(14).Clicked() {
					a.toggleBlindReveal()
				}
			}
			if needAudioMenus {
				a.rangeButton(c)
			}
		})
		ui.Row(c.Key("option-buttons")).Shrink(0).MinHeight(28).Gap(space1).AlignItems(ui.Center).Children(func() {
			if recLabel != "" {
				busy := a.recognizing(item.Episode.ID)
				if a.withShortcut(button(c, "recognize-rest", recognitionShortLabel(busy), "", groupedButton).Height(28).Padding(0, space2).Label(recLabel).Tooltip(recLabel).Disabled(busy), scRecognize, recLabel).Clicked() {
					a.queueRecognition(item.Episode.ID)
				}
			}
			if needAudioMenus {
				a.difficultyButton(c, item.Episode)
				a.speedMenuButton(c)
				if !a.concealsPracticeAnswer() {
					a.subtitleDisplayMenu(c)
				}
			}
		})
	})
}

// stepButton is the previous or the next sentence button on either side of the
// play button. Both start playing the sentence they move to. In dictation the
// task has its own next action, so the bar keeps only the previous one.
func (a *app) stepButton(c *ui.Context, next bool) {
	if !next {
		first, _ := a.sentenceBounds()
		if a.withShortcut(iconAction(c, "previous", "上一句", "previous"), scPrevious, "上一句").Size(28, 28).Radius(14).Disabled(first <= 0).Clicked() {
			a.seek(first-1, true)
		}
		return
	}
	if a.dictationHasNextAction() {
		return
	}
	if a.withShortcut(iconAction(c, "next", "下一句", "next"), scNext, "下一句").Size(28, 28).Radius(14).Disabled(!a.canAdvanceSentence()).Clicked() {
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
	btn := a.withShortcut(ui.ButtonBase(c.Key("play")).Label(label).Size(46, 46).Radius(23).Disabled(!ready), scPlay, "")
	if vibrantOn {
		pressFeedback(btn, btn.Pressed())
	}
	if btn.Children(func() {
		disc := ui.Box(c).Size(40, 40).Radius(20).TextColor(onAccent).Center()
		if vibrantOn {
			disc.LinearGradient(vibrantPrimaryGrad(135)).Shadow(0, 3, 0, 0, vibrantRoseLip)
		} else {
			disc.Size(36, 36).Radius(18).Background(accent)
		}
		disc.Children(func() {
			icon(c, name, 16)
		})
	}).Clicked() {
		a.togglePlay()
	}
}

// vibrantQuickControls draws the second row of the Figma 01C / 01B Floating
// Control Island: the mint-green Loop pill and the Watch method menu, with the
// aids (range, difficulty, speed, subtitles) at the end.
func (a *app) vibrantQuickControls(c *ui.Context) {
	item := a.item()
	if item == nil {
		return
	}
	// Leave room for difficulty, speed and subtitles even with wider CJK fonts.
	width, height := c.Size()
	compact := min(width-a.listClearance(c), a.studyLaneWidth(width, height)) < 810
	pad, gap := float32(14), float32(space2)
	if compact {
		pad, gap = 7, 4
	}
	ui.Row(c.Key("vibrant-quick-controls")).FillWidth().Padding(space1, space1, 0, space1).Gap(gap).AlignItems(ui.Center).Wrap().Children(func() {
		// Left group: 单句循环 and the Watch method menu
		loopOn := item.Session.Loop
		loopLabel := "单句循环"
		if loopOn {
			loopLabel = "单句循环开"
		}
		lBtn := ui.ButtonBase(c.Key("quick-loop")).Label("循环本句").Height(32).Padding(0, pad).Gap(6).Radius(999)
		if loopOn {
			lBtn.LinearGradient(ui.LinearGradient{
				Angle: 135,
				Stops: []ui.GradientStop{{Color: ui.Hex("#10B981"), At: 0}, {Color: ui.Hex("#059669"), At: 1}},
			}).TextColor(ui.Hex("#FFFFFF")).Shadow(0, 4, 12, 0, withAlpha(ui.Hex("#059669"), .30))
		} else {
			applyVibrantSecondary(lBtn, lBtn.Hovered(), lBtn.Pressed())
		}
		pressFeedback(lBtn, lBtn.Pressed())
		if lBtn.Children(func() {
			if !compact {
				icon(c, "repeat-one", 14)
			}
			ui.Text(c, loopLabel).FontSize(12).Bold().SingleLine()
		}).Clicked() {
			a.toggleLoop()
		}

		if item.Session.Mode == study.Watch {
			a.practiceMethodMenu(c, secondaryButton, 32)
		}

		ui.Box(c).Grow(1)

		// Right group: the aids as vibrant pills matching the loop and method pills
		if !a.audioFoldedPlayback() {
			if item.Session.Mode == study.Watch && !a.blindListeningActive() && a.rng.state != rangeOff {
				a.rangePill(c)
			}
			if item.Session.Mode == study.Watch {
				if verdict, ok := a.difficultyOf(item.Episode); ok {
					a.difficultyMenuButton(c, item.Episode, verdict, secondaryButton)
				}
			}
			a.speedMenuButtonIn(c, secondaryButton)
			if !a.concealsPracticeAnswer() && item.Session.Mode != study.Dictation {
				a.subtitleDisplayMenuIn(c, secondaryButton)
			}
		}
	})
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
			a.diagHookResetPlaySample()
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
	a.diagHookResetPlaySample()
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

// toggleLoop turns the single-sentence loop on or off: the blind-listening
// loop while the sentence is hidden, the session's loop otherwise.
func (a *app) toggleLoop() {
	a.diagHookResetPlaySample()
	if a.blindListeningActive() {
		a.listening.BlindLoop = !a.listening.BlindLoop
		return
	}
	item := a.item()
	item.Session.Loop = !item.Session.Loop
	if item.Session.Loop {
		a.clearRange()
	}
}

// loopButton repeats the sentence: the blind-listening loop while the sentence
// is hidden, the session's loop otherwise.
func (a *app) loopButton(c *ui.Context) {
	item := a.item()
	if a.blindListeningActive() {
		loop := a.withShortcut(toneIconAction(c, "blind-loop", "循环本句", "repeat-one", onCanvas()), scLoop, "循环本句").Size(28, 28).Radius(14)
		if a.listening.BlindLoop {
			loop.Background(accent).TextColor(onAccent)
		}
		if loop.Clicked() {
			a.toggleLoop()
		}
		return
	}
	loop := a.withShortcut(toneIconAction(c, "loop", "单句循环", "repeat-one", onCanvas()), scLoop, "单句循环").Size(28, 28).Radius(14)
	if item.Session.Loop {
		loop.Background(accent).TextColor(onAccent)
	}
	if loop.Clicked() {
		a.toggleLoop()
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
	if p != nil && item != nil && a.media == mediaUsable && p.Ready() && p.Playing() {
		a.diagHookPlayPause()
		p.Pause()
		return
	}
	id := a.diagHookPlayClick()
	if p == nil || item == nil || a.media != mediaUsable {
		a.diagHookPlayFail(diagHookCodePlayFail, diagHookDepDisk)
		return
	}
	if !p.Ready() {
		a.diagHookPlayWait(id)
		a.playWhenReady = true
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

func (a *app) speedMenuButton(c *ui.Context) {
	a.speedMenuButtonIn(c, groupedButton)
}

func (a *app) speedMenuButtonIn(c *ui.Context, style buttonStyle) {
	label := fmt.Sprintf("%g×", a.effectiveRate())
	b := selectButtonIn(c, "speed", label, style).Disabled(a.player == nil)
	if style == groupedButton {
		b.Height(28).Padding(0, space2)
	} else {
		b.Height(32)
	}
	if a.isTempSlowActive() {
		b.Background(accentSoft).TextColor(accent)
	}
	a.withShortcut(b, scRate, "").PopoverMenuButton(a.rateMenu, ui.PopoverMenuButtonOptions{Open: a.menuOpen("rate")})
}

// subtitleViews are the ways the subtitles are shown, in the order of
// app.subtitleView.
var subtitleViews = []string{"双语", "原文", "译文", "隐藏"}

// subtitleDisplayMenu is the menu of what the subtitles show, with the choice
// made on its button.
func (a *app) subtitleDisplayMenu(c *ui.Context) {
	a.subtitleDisplayMenuIn(c, groupedButton)
}

func (a *app) subtitleDisplayMenuIn(c *ui.Context, style buttonStyle) {
	b := buttonFull(c, "subtitle-display", subtitleViews[a.subtitleView], "captions", style, false, "chevron-down")
	if style == groupedButton {
		b.Height(28).Padding(0, space2)
	} else {
		b.Height(32)
	}
	a.withShortcut(b, scSubtitles, "").PopoverMenuButton(func(m *ui.Menu) {
		for i, view := range subtitleViews {
			if m.Item(view).Radio(a.subtitleView == i).Chosen() {
				a.subtitleView = i
			}
		}
		a.translationMenu(m)
	}, ui.PopoverMenuButtonOptions{Open: a.menuOpen("subtitle-display")})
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
	a.slowReplay = slowReplayState{}
	a.phrase.slow = false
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
	a.clearTemporaryPlayback()
	a.diagHookResetPlaySample()
	i := study.SegmentAt(item.Episode.Segments, pos)
	if a.blindListeningActive() || item.Session.Mode != study.Watch || item.Session.Loop {
		a.seek(i, false)
		return
	}
	before := a.segment().ID
	seg := item.Episode.Segments[i]
	if before != seg.ID {
		a.saveDraft()
		a.listening.hideRevealedAnswers()
		item.Session.SegmentID = seg.ID
		a.loadDraft()
		a.grade = nil
		a.revealed = false
	} else {
		item.Session.SegmentID = seg.ID
	}
	a.practice.RoundEnd = false
	a.player.Seek(seconds(pos))
	item.Session.Position = pos
}
