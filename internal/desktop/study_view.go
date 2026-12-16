package desktop

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	outcomepkg "earloop/internal/outcome"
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
	if a.player != nil && a.player.Ready() && a.media == mediaUsable && !c.FocusTakesText() && c.Shortcut(0, ui.KeySpace) && !c.ShortcutRepeated() {
		a.togglePlay()
	}
	a.watchCoverage()
	a.watchTranslation()
	a.watchTranslationNeed()
	a.studyBody(c)
	a.subtitleFixModal(c)
	a.retranscribeModal(c)
	a.boundaryFixModal(c)
}

// studyHeader is the head of the practice column: the way back, the episode
// title and source, and the mode switch, whose right edge is the right edge of
// the picture under it.
func (a *app) studyHeader(c *ui.Context) {
	ep := a.item().Episode
	ui.Row(c.Key("study-header")).FillWidth().Height(topBarHeight).Shrink(0).Gap(space3).AlignItems(ui.Center).DragWindow().Children(func() {
		if backButton(c, "back", "返回").Clicked() {
			a.leaveStudy()
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, ep.Title).FontSize(fontTitle).Bold().SingleLine().Tooltip(ep.Title)
			ui.Row(c).Gap(space3).AlignItems(ui.Center).Children(func() {
				caption(c, sourceLabel(ep)).SingleLine()
				a.episodeStarRow(c, "study-stars", ep.ID, 14)
			})
		})
		a.studyMoreMenu(c)
		if isEnglish(ep) {
			a.modeSwitch(c)
		}
	})
}

// foldToggle is the button that folds the sentence list away and brings it
// back.
func (a *app) foldToggle(c *ui.Context) {
	label := "收起句子列表"
	if a.hideSidebar {
		label = "展开句子列表"
	}
	if topBarAction(c, "toggle-sentences", label, "sidebar").Clicked() {
		a.hideSidebar = !a.hideSidebar
	}
}

// studyTopInset is the room between the top edge of the window and the title
// band of the study page, and the round menu on the list's side: the band is
// not on the centre line of the window controls, which only the sidebar's
// actions share, so that the title has air above it.
const studyTopInset = space4

func studyHeaderInset(c *ui.Context) float32 {
	bar := c.TitleBar()
	if bar.Right > 0 {
		return max(studyTopInset, max(bar.Height, bar.Bottom)+space2)
	}
	return studyTopInset
}

// studyPanelHead heads the sentence list: the round menu and the button that
// folds the list on the band's centre line, and under them the round's
// segments.
func (a *app) studyPanelHead(c *ui.Context) {
	ui.Column(c.Key("panel-top")).FillWidth().Shrink(0).Gap(space1).Padding(studyHeaderInset(c), 0, 0, 0).Children(func() {
		ui.Row(c.Key("panel-tools")).FillWidth().Height(topBarHeight).Shrink(0).AlignItems(ui.Center).DragWindow().Children(func() {
			a.roundMenu(c)
			ui.Box(c).Grow(1)
			a.foldToggle(c)
		})
		a.roundProgress(c)
	})
}

// foldedToolsClearance is the width the practice column leaves at the right
// of the page while the sentence list is folded, for the round menu and the
// unfold button.
const foldedToolsClearance float32 = 176

// foldedPanelTools keeps the round menu and the unfold button at the top right
// of the page while the sentence list is folded.
func (a *app) foldedPanelTools(c *ui.Context) {
	ui.Row(c.Key("folded-tools")).Absolute().Top(studyHeaderInset(c)).Right(space4).Height(topBarHeight).Gap(space2).AlignItems(ui.Center).Children(func() {
		a.roundMenu(c)
		a.foldToggle(c)
	})
}

// roundSegments is the round as one segment per sentence, those the learner
// has reached filled with the accent, the rest on a quiet track.
func roundSegments(c *ui.Context, filled, size int) {
	ui.Row(c.Key("round-segments")).FillWidth().Height(3).Shrink(0).Gap(space1).Children(func() {
		for i := range size {
			fill := pressed
			if i < filled {
				fill = accent
			}
			ui.Box(c.Key(i)).Grow(1).Height(3).Radius(2).Background(fill)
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
	// Keep the editor and its actions visible even when the controls use two rows.
	taskMinHeight := float32(150)
	if mode != study.Watch {
		taskMinHeight = studyTaskMinHeight
	}
	// The sentence list has its own edge, so the column keeps clear of it
	// only when the list is folded away, and then of the round menu and the
	// unfold button that stay at the top right.
	right := float32(0)
	if a.hideSidebar {
		right = foldedToolsClearance
	}
	practiceColumn(c, a.studyLaneWidth(viewport, height), right, space4, func() {
		a.studyLane(c, height, mode, taskMinHeight)
	})
}

// listClearance is the width the sentence list and its divider take at the right
// of the study page, or what the folded list's tools take: the room a page
// that stands in for the study page keeps free, so that its lane lies where
// the study page's does.
func (a *app) listClearance(c *ui.Context) float32 {
	if a.hideSidebar {
		return foldedToolsClearance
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
func practiceColumn(c *ui.Context, width, right, bottom float32, body func()) {
	ui.Column(c.Key("study-card")).Grow(1).MinWidth(0).FillHeight().Padding(studyHeaderInset(c), right, bottom, space5).Children(func() {
		ui.Column(c.Key("practice-lane")).Grow(1).FillWidth().MinWidth(0).MaxWidth(width).AlignSelf(ui.Center).Gap(space3).Children(body)
	})
}

// studyLane fills the practice column.
func (a *app) studyLane(c *ui.Context, height float32, mode study.Mode, taskMinHeight float32) {
	a.studyHeader(c)
	if a.vinylStage() && mode == study.Watch {
		// Share the extra height of tall windows between the record and the
		// reading area. The compact layout keeps its original spacing.
		extra := max(height-760, 0)
		ui.Box(c.Key("stage")).FillWidth().Shrink(0).
			Padding(space2+extra/3, 0, space2+extra/6, 0).
			Center().Children(func() { a.audioStage(c, vinylDiameter(height)) })
	} else if a.vinylStage() {
		// The practice modes put the task in the middle: the record shrinks to a header.
		ui.Box(c.Key("stage")).FillWidth().Shrink(0).Padding(space1, 0).Center().Children(func() { a.compactAudioHeader(c) })
	} else {
		a.pictureStage(c, height)
	}
	ui.Column(c.Key("stage-bar")).FillWidth().Shrink(0).Gap(space2).Children(func() {
		a.stageControls(c)
		// One bar holds what plays and what is shown, the first at its start
		// and the second at its end; when the width does not hold both, the
		// second goes on a line of its own. A hairline under it parts it from
		// the task.
		ui.Row(c.Key("study-controls")).FillWidth().Shrink(0).Wrap().Justify(ui.SpaceBetween).Padding(0, space1).Gap(space1).AlignItems(ui.Center).Children(func() {
			a.playbackButtons(c)
			a.optionPills(c)
		})
		divider(c)
	})
	// The task fills the area under the controls, so a task that fits sits
	// in the middle of it; a taller one scrolls as before. The area's
	// height is the committed one, a frame behind the layout.
	area := a.studyTask.Bounds(c).H
	if area != a.studyTaskUsed || area == 0 {
		a.studyTaskUsed = area
		c.Invalidate()
	}
	// A dictation hangs from a fixed distance under the controls, so
	// that the feedback growing under the prompt does not move it, and
	// a long sentence does not start under the bar; the other tasks sit
	// in the middle of the area.
	justify, top, fit := ui.Center, float32(0), min(area, studyTaskStageMax)
	if mode == study.Dictation && !a.practice.RoundEnd && !a.practiceFinished() {
		justify, top, fit = ui.Start, space3, area
	}
	ui.Scroll(c.Key("study-task")).Bind(&a.studyTask).Grow(1).MinHeight(taskMinHeight).FillWidth().Children(func() {
		ui.Column(c).FillWidth().MinHeight(max(taskMinHeight, fit)).Padding(top, space2, space3, space2).Gap(space3).AlignItems(ui.Center).Justify(justify).Children(func() {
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
			view := ui.Box(c.Key(key)).FillWidth().Gap(space3).Transition(practiceSwap)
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
					a.captionArea(c)
					a.shadowPanel(c)
				default:
					a.listeningPrompt(c, func() { a.captionArea(c) })
				}
			})
		})
	})
}

// pictureStage is the box of a video, or of the stage that stands in for one
// while it loads or cannot play, with the corner button that leaves the page.
func (a *app) pictureStage(c *ui.Context, height float32) {
	stage := ui.Box(c.Key("stage")).Radius(radiusCard).Clip()
	ratio, ok := a.pictureRatio()
	fill := canvas
	if !ok {
		// A stage that stands in for a picture has the ratio of a video, so
		// that it is as wide as the picture will be.
		ratio, fill = stageRatio, ink
	}
	// The stage is the picture's own size, so no empty band is left above
	// or below it.
	stage.FillWidth().MaxWidth(videoStageMaxHeight(height) * ratio).AspectRatio(ratio).AlignSelf(ui.Center).MinHeight(0).Shrink(0).Background(fill)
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
	return max(window-studyStageReserve, 120)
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
	if original {
		a.englishLine(c, "caption", s, func(line ui.Element) {
			size := captionSize(s.Text, shadow)
			line.FillWidth().FontSize(size).LetterSpacing(trackingFor(size, s.Text)).LineHeight(1.4).Bold().TextAlign(ui.Center)
		})
	}
	switch {
	case translation:
		// The Chinese fades in where its state line was, so that the layout
		// holds when it arrives.
		ui.Box(c.Key("translation-" + s.ID)).FillWidth().MinHeight(translationLineHeight).Transition(practiceSwap).Children(func() {
			ui.Text(c, s.Translation).FillWidth().FontSize(fontTitle).LineHeight(lineHeight).TextColor(muted).TextAlign(ui.Center)
		})
	case showTranslation && needsTranslation(s) && !a.concealsPracticeAnswer():
		a.translationStateLine(c, s)
	}
	if a.subtitleView == 3 && !shadow {
		ui.Text(c, "字幕已隐藏，专注听原声。").FontSize(fontTitle).TextColor(muted)
	}
}

// captionSize is the size of the English line under the picture: the line is
// the point of watching, so a short one is large, and a long one steps down
// until it fits the task area without crowding the picture. Shadowing shows
// the line as the thing to say and the result under it, so it stays smaller.
func captionSize(text string, shadow bool) float32 {
	n := utf8.RuneCountInString(text)
	switch {
	case shadow || n > 110:
		return fontHeading
	case n > 60:
		return fontHeading + 4
	}
	return fontDisplay
}

// studyCardMinWidth is the width the video, its controls and the task keep
// beside the sentence list.
const studyCardMinWidth float32 = 484

// studyBody is the task and, beside it, the sentence list, with a divider the
// learner drags to give one or the other more room. The list is folded away
// on request, and then the task has the page.
func (a *app) studyBody(c *ui.Context) {
	if a.hideSidebar {
		ui.Row(c.Key("study-body")).Grow(1).FillWidth().Children(func() {
			a.studyCard(c)
			a.foldedPanelTools(c)
		})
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
	ui.Row(c.Key("seek-row")).FillWidth().Padding(0, space1).Gap(space3).AlignItems(ui.Center).Children(func() {
		a.stepButton(c, false)
		a.stagePlayAction(c, ready)
		a.stepButton(c, true)
		timecode(c, clock(max(0, pos))).Width(width)
		ui.Box(c.Key("seek-box")).Grow(1).MinWidth(0).Children(func() {
			slider := ui.Slider(c.Key("seek"), &pos, 0, max(dur, .001)).FillWidth().Label("播放位置").Disabled(!ready)
			changed := slider.Changed()
			if ready && p.Video() == nil {
				a.updateAudioSeek(c, slider, pos, changed)
			} else if changed {
				a.seekToPosition(pos)
			}
			a.coverageLine(c, item.Episode, dur)
		})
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
	if ui.ButtonBase(c.Key("play")).Label(label).Size(44, 44).Radius(22).Disabled(!ready).KeyShortcuts(0, ui.KeySpace).Children(func() {
		ui.Box(c).Size(36, 36).Radius(18).Background(accent).TextColor(onAccent).Center().Children(func() {
			icon(c, name, 15)
		})
	}).Clicked() {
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
			a.diagHookResetPlaySample()
		}
		return
	}
	loop := toneIconAction(c, "loop", "单句循环", "repeat-one", onCanvas()).Size(28, 28).Radius(14)
	if item.Session.Loop {
		loop.Background(accent).TextColor(onAccent)
	}
	if loop.Clicked() {
		item.Session.Loop = !item.Session.Loop
		a.diagHookResetPlaySample()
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
		a.translationMenu(m)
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
	a.diagHookResetPlaySample()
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
	a.practice.RoundEnd = false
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
	if a.grade != nil {
		// The answer is checked: a second click, or Enter, does not check it
		// again. Editing a box clears the grade.
		return
	}
	s := a.segment()
	g := study.GradeDictation(s.Text, a.answer)
	if g.Limited {
		a.reportError("单句或答案超过 512 个词，请先将长段字幕拆成句子。")
		return
	}
	if !a.saveStudyAttempt(a.currentReviewCard(), g) {
		return
	}
	independence := outcomepkg.IndependenceIndependent
	if a.revealed || a.lookedInRound(s.ID) {
		independence = outcomepkg.IndependenceAssisted
	}
	a.recordOutcomeUnit(outcomepkg.KindDictation, s.ID, independence, g.Passed())
	a.noteSentence(study.Dictation, s.ID, g.Accuracy)
	a.noteOutcome(s.ID, study.OutcomeOfAccuracy(g.Accuracy))
	if celebrated(study.Speech{Accuracy: g.Accuracy, Completeness: g.Accuracy}) {
		a.celebration = time.Now()
	}
	// Only the first answer of a sentence counts for the round, and only one
	// given without looking at the original.
	a.noteRoundAnswer(s.ID, g.Passed() && !a.revealed)
	a.gradeHelped = a.revealed || a.lookedInRound(s.ID)
	a.grade = &g
	a.revealed = true
	a.revealFeedback = true
	a.newResult()
	if g.Passed() {
		a.resultCue(soundCorrect)
	} else {
		a.resultCue(soundMissed)
	}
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
