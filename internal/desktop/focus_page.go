package desktop

import (
	"fmt"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// focusViewState contains presentation only. The episode's existing session owns
// the cursor, drafts and progress, including while an auxiliary view is open.
type focusViewState struct {
	Video       bool
	Translation bool
	Auxiliary   string
	// Finished is set once the last sentence has been heard; the page then
	// shows the end screen until the learner goes on from it.
	Finished bool

	units []study.PracticeUnit
}

const (
	focusTaskMaxWidth   float32 = 1200
	focusPromptMaxWidth float32 = 880
)

func (a *app) focusPage(c *ui.Context) {
	item := a.item()
	if item == nil {
		a.empty(c)
		return
	}
	if !isEnglish(item.Episode) || item.Session.Mode == study.Shadow && !shadowSupported {
		a.setMode(study.Watch)
	}
	completed := a.focus.Finished
	// A native video must be built once to become ready. Keep its existing
	// transport alive behind a covered host while its picture is collapsed.
	concealed := a.concealsPracticeAnswer()
	if p := a.player; p != nil && p.Video() != nil && (!a.focus.Video || completed || a.focus.Auxiliary != "") {
		coveredVideo(c.Key("focus-hidden-video"), p.Video(), "专注媒体载入")
	}
	auxiliary := a.focus.Auxiliary
	title := "专注练习"
	if auxiliary != "" {
		switch auxiliary {
		case "grammar":
			title = "语法分析"
		}
	}
	ui.Row(c.Key("focus-header")).FillWidth().Height(topBarHeight).Shrink(0).Gap(space4).Padding(0, 0, 0, headerInset(c)).AlignItems(ui.Center).DragWindow().Children(func() {
		// The scope switch is the way out of focus practice; only an open
		// auxiliary view needs a way back of its own.
		if auxiliary != "" && button(c, "focus-back", "返回练习", "back", secondaryButton).Clicked() {
			a.closeFocusAuxiliary()
		}
		ui.Text(c, title).FontSize(fontTitle).Bold()
		ui.Box(c).Grow(1)
		if auxiliary == "" {
			a.focusMethods(c)
		}
		timecode(c, a.practicePositionLabel())
		a.scopeSwitch(c)
	})
	if auxiliary == "" && !completed {
		ui.Box(c.Key("focus-progress")).FillWidth().Height(3).Shrink(0).Radius(2).Clip().Children(func() {
			ui.Progress(c, a.focusProgress()).FillWidth().Height(3).Label("整集进度")
		})
	}
	_, viewport := c.Size()
	ui.Scroll(c.Key("focus-scroll")).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().MinHeight(viewport-topBarHeight-space5*3).Padding(space5, space4).Gap(space4).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Column(c.Key("focus-task")).FillWidth().MaxWidth(focusTaskMaxWidth).Gap(space4).Padding(space5).Background(surface).Border(1, line).Radius(radiusCard).Clip().Children(func() {
				if a.focus.Finished {
					a.focusCompletion(c)
					return
				}
				if a.focus.Auxiliary != "" {
					a.focusAuxiliary(c)
					return
				}
				if a.focus.Video {
					a.focusVideo(c)
				}
				ui.Column(c.Key("focus-content")).FillWidth().MaxWidth(focusPromptMaxWidth).AlignSelf(ui.Center).Gap(space3).Children(func() {
					view := ui.Box(c.Key("focus-mode-view-" + string(item.Session.Mode))).FillWidth().Gap(space3).Transition(practiceSwap)
					view.Children(func() {
						switch item.Session.Mode {
						case study.Dictation:
							a.dictationPrompt(c)
							a.dictationFeedback(c)
						case study.Shadow:
							a.focusShadow(c)
						default:
							a.listeningPrompt(c, func() { a.practiceSentence(c) })
						}
					})
					if a.focus.Translation && !concealed {
						if translation := a.segment().Translation; translation != "" {
							ui.Text(c, translation).FillWidth().FontSize(fontTitle).LineHeight(lineHeight).TextColor(muted).TextAlign(ui.Center)
						} else {
							caption(c, "本句暂无译文").FillWidth().TextAlign(ui.Center)
						}
					}
				})
				if item.Session.Mode == study.Shadow {
					a.shadowNext(c, &a.shadow, secondaryButton)
				}
				a.focusControls(c)
			})
		})
	})
}

func coveredVideo(c *ui.Context, picture *ui.VideoPlayer, label string) {
	ui.Box(c).Absolute().Left(0).Top(0).Size(1, 1).Clip().Children(func() {
		videoPicture(c, picture, label)
		ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Background(canvas)
	})
}

func (a *app) focusVideo(c *ui.Context) {
	var picture *ui.VideoPlayer
	if a.player != nil {
		picture = a.player.Video()
	}
	focusVideoFrame(c, picture).Children(func() { a.mediaStage(c) })
}

// Video owns fitting and playback. Its host follows the decoded source ratio,
// with a viewport height budget that leaves the sentence and controls visible.
func focusVideoFrame(c *ui.Context, picture *ui.VideoPlayer) ui.Element {
	ratio := videoRatio(picture)
	const maxVideoHeight float32 = 320
	_, height := c.Size()
	videoHeight := min(maxVideoHeight, height*0.32)
	return ui.Box(c.Key("focus-video")).FillWidth().MaxWidth(videoHeight * ratio).AspectRatio(ratio).AlignSelf(ui.Center).
		Background(well).Radius(radiusControl).Clip()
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

func (a *app) focusMethods(c *ui.Context) {
	if !isEnglish(a.item().Episode) {
		caption(c, "观看聆听")
		return
	}
	ui.Row(c.Key("focus-methods")).Gap(space1).Padding(2).Background(well).Radius(radiusControl).Children(func() {
		for _, mode := range offeredModes() {
			b := button(c, "focus-mode-"+string(mode.value), mode.name, "", groupedButton)
			if a.item().Session.Mode == mode.value {
				b.Background(canvas).Border(1, line).TextColor(ink)
			}
			if b.Clicked() {
				if a.focus.Auxiliary != "" {
					a.closeFocusAuxiliary()
				}
				a.setMode(mode.value)
			}
		}
	})
}

func (a *app) focusReady() bool {
	return a.player != nil && a.player.Ready() && a.media == mediaUsable
}

func (a *app) focusShadowBusy() bool {
	return a.item().Session.Mode == study.Shadow && a.shadow.stage != shadowIdle && a.shadow.stage != shadowDone
}

func (a *app) focusShadow(c *ui.Context) {
	sh := a.shadowOf(a.segment())
	if sh.speech == nil {
		a.practiceSentence(c)
	} else {
		// Feedback replaces the prompt; the existing recorder and grader own it.
		a.spokenWords(c, sh.speech)
		shadowScores(c, sh.speech)
		caption(c, shadowLegend(sh.speech)).FillWidth().TextAlign(ui.Center)
	}
	switch sh.stage {
	case shadowRecording:
		shadowRecordingStatus(c, sh)
	case shadowStarting:
		caption(c, "正在打开麦克风…").FillWidth().TextAlign(ui.Center)
	case shadowScoring:
		caption(c, "正在识别你的录音…").FillWidth().TextAlign(ui.Center)
	case shadowListening:
		caption(c, "正在播放原句…").FillWidth().TextAlign(ui.Center)
	case shadowComparing:
		caption(c, "对比播放中…").FillWidth().TextAlign(ui.Center)
	}
}

// The primary action stays between previous/next in the shared control bar.
func (a *app) focusActions(c *ui.Context) {
	switch a.item().Session.Mode {
	case study.Dictation:
		a.dictationPlayback(c)
		a.dictationPrimary(c)
	case study.Shadow:
		a.focusShadowActions(c)
	default:
		label, name := "开始练习", "play"
		if a.blindListeningActive() {
			label = "听本句"
		}
		if a.player != nil && a.player.Playing() {
			label, name = "暂停", "pause"
		} else if !a.blindListeningActive() && a.practiceStarted() {
			label = "继续练习"
		}
		if button(c, "play", label, name, primaryButton).MinWidth(96).Height(heightLarge).FontSize(fontTitle).Disabled(!a.focusReady()).Clicked() {
			a.togglePlay()
		}
	}
}

func (a *app) focusShadowActions(c *ui.Context) {
	sh := a.shadowOf(a.segment())
	busy := a.focusShadowBusy()
	ready := a.focusReady()
	label, glyph := "播放原音", "play"
	if a.player != nil && a.player.Playing() && !busy {
		label, glyph = "暂停原音", "pause"
	}
	a.shadowControl(c, "focus-shadow-original", label, glyph, "空格", ui.KeySpace, false, busy || !ready, func() {
		if a.player.Playing() {
			a.player.Pause()
		} else {
			a.seek(a.index(), true)
		}
	})
	label, glyph = "跟读本句", "mic"
	record := a.startShadow
	disabled := busy || !ready
	if sh.stage == shadowRecording {
		label, glyph, record, disabled = "停止录音", "stop", a.finishRecording, false
	} else if sh.stage == shadowDone {
		label = "再读一遍"
	}
	a.shadowControl(c, "focus-shadow-main", label, glyph, "R", ui.KeyR, true, disabled, record)
	canReplay := sh.stage == shadowDone && sh.file != ""
	a.shadowControl(c, "focus-recording-play", "回放我的录音", "volume", "S", ui.KeyS, false, !canReplay, a.playRecording)
	if sh.file != "" && sh.speech != nil {
		a.shadowControl(c, "focus-recording-compare", "对比播放", "repeat", "", ui.KeyUnknown, false, !canReplay || !ready, a.compareShadow)
	}
}

func (a *app) shadowControl(c *ui.Context, id, label, glyph, hint string, key ui.Key, primary, disabled bool, run func()) {
	control := toneIconAction(c, id, label, glyph, onCanvas()).Size(heightLarge, heightLarge).Radius(radiusControl).Background(well).Disabled(disabled)
	if primary {
		control.Background(ink).TextColor(onInk)
	}
	if hint != "" {
		control.KeyShortcuts(0, key).Tooltip(label + " · " + hint)
		if !disabled && !c.FocusTakesText() && c.Shortcut(0, key) && !c.ShortcutRepeated() {
			run()
		}
	}
	control.OnClick(run)
}

func (a *app) focusControls(c *ui.Context) {
	busy := a.focusShadowBusy()
	concealed := a.concealsPracticeAnswer()
	ui.Row(c.Key("focus-controls")).FillWidth().Gap(space2).Height(heightLarge).Role(ui.RoleToolbar).Label("练习控制").Children(func() {
		ui.Row(c.Key("focus-tools-start")).Grow(1).Basis(0).MinWidth(0).Gap(space2).AlignItems(ui.Center).Children(func() {
			if !concealed {
				ui.Toggle(c.Key("focus-translation"), &a.focus.Translation, "").Size(heightLarge, heightLarge).Border(1, line).
					Padding(0).Justify(ui.Center).AlignItems(ui.Center).Label("显示译文").Tooltip("显示译文").Children(func() {
					ui.Icon(c, icons["translate"]).Size(16, 16)
				})
			}
			if a.player != nil && a.player.Video() != nil {
				label := "展开视频"
				if a.focus.Video {
					label = "收起视频"
				}
				ui.Toggle(c.Key("focus-video-toggle"), &a.focus.Video, "").Size(heightLarge, heightLarge).
					Padding(0).Justify(ui.Center).AlignItems(ui.Center).Label(label).Tooltip(label).Children(func() {
					ui.Icon(c, icons["video"]).Size(16, 16)
				})
			}
			if a.item().Session.Mode == study.Watch && !a.blindListeningActive() && boxedIconAction(c, "focus-replay-sentence", "重听本句", "replay").Size(heightLarge, heightLarge).Disabled(!a.focusReady()).Clicked() {
				a.seek(a.index(), true)
			}
			saved := a.focusBookmarked()
			label, name := "收藏本句", "bookmark"
			if saved {
				label, name = "取消收藏", "bookmark-on"
			}
			ui.Toggle(c.Key("focus-bookmark"), &saved, "").Size(heightLarge, heightLarge).Border(1, line).
				Padding(0).Justify(ui.Center).AlignItems(ui.Center).Label(label).Tooltip(label).Children(func() {
				ui.Icon(c, icons[name]).Size(16, 16)
			}).OnClick(a.toggleFocusBookmark)
			// A hidden dictation key must not leak through grammar analysis.
			if !concealed && isEnglish(a.item().Episode) && (a.item().Session.Mode != study.Dictation || a.revealed) {
				if boxedIconAction(c, "focus-grammar", "语法分析", "g-tree").Size(heightLarge, heightLarge).Disabled(busy).Clicked() {
					a.openFocusAuxiliary("grammar")
				}
			}
			a.dictationSecondary(c, true)
		})
		ui.Row(c.Key("focus-transport")).Shrink(0).Gap(space2).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			first, _ := a.sentenceBounds()
			previous := first > 0
			if boxedIconAction(c, "focus-previous", "上一句", "previous").Size(heightLarge, heightLarge).Disabled(!previous || busy).Clicked() {
				a.seek(first-1, false)
			}
			a.focusActions(c)
			if a.dictationHasNextAction() {
				ui.Spacer(c).Width(heightLarge)
			} else if boxedIconAction(c, "focus-next", "下一句", "next").Size(heightLarge, heightLarge).Disabled(!a.canAdvanceSentence() || busy).Clicked() {
				a.advanceSentence(false)
			}
		})
		ui.Row(c.Key("focus-tools-end")).Grow(1).Basis(0).MinWidth(0).Gap(space2).Justify(ui.End).AlignItems(ui.Center).Children(func() {
			if a.item().Session.Mode == study.Dictation {
				a.studyReviewAction(c)
			}
			if a.blindListeningActive() {
				a.blindLoopToggle(c)
				a.blindRevealButton(c)
			}
			a.practiceMethodMenu(c, secondaryButton, heightLarge)
			rate := a.item().Session.Rate
			rateLabel := fmt.Sprintf("播放速度 %g×", rate)
			button(c, "focus-rate", fmt.Sprintf("%g×", rate), "", secondaryButton).Height(heightLarge).FontSize(fontTitle).Label(rateLabel).Tooltip(rateLabel).Disabled(a.player == nil).PopoverMenuButton(a.rateMenu)
		})
	})
}

func (a *app) openFocusAuxiliary(kind string) {
	a.saveDraft()
	if p := a.player; p != nil {
		p.Pause()
	}
	a.playWhenReady = false
	a.focus.Auxiliary = kind
}

func (a *app) closeFocusAuxiliary() {
	a.stopWordAudio()
	a.lookup.target = nil
	a.focus.Auxiliary = ""
}

func (a *app) focusAuxiliary(c *ui.Context) {
	switch a.focus.Auxiliary {
	case "grammar":
		a.requestGrammar(a.segment(), false)
		a.grammarBody(c, a.segment())
	}
}

// focusCompletion is the end screen of the episode.
func (a *app) focusCompletion(c *ui.Context) {
	ui.Text(c, "整集已听完").FillWidth().FontSize(fontHeading).Bold().TextAlign(ui.Center)
	status := "可以从头再练一遍，或回到整集。"
	if a.item().Episode.Pending != nil {
		status = "后面的字幕还在准备，准备好后可以继续练习。"
	}
	caption(c, status).FillWidth().TextAlign(ui.Center)
	ui.Row(c.Key("focus-completion-actions")).FillWidth().Wrap().Gap(space3).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		if keys := a.episodeReviewKeys(); len(keys) > 0 {
			label := fmt.Sprintf("重听错句（%d）", len(keys))
			button(c, "focus-review-range", label, "headphones", secondaryButton).Height(heightLarge).FontSize(fontTitle).OnClick(func() {
				a.startReview(keys, false, false)
			})
		}
		if button(c, "focus-repeat-range", "再听一遍", "replay", primaryButton).MinWidth(128).Height(heightLarge).FontSize(fontTitle).Disabled(!a.focusReady()).Clicked() {
			a.replayPractice()
		}
		if button(c, "focus-finish", "结束练习", "", secondaryButton).MinWidth(128).Height(heightLarge).FontSize(fontTitle).Clicked() {
			a.exitFocus()
		}
	})
}

// focusProgress is how far through the episode the current sentence is.
func (a *app) focusProgress() float64 {
	units := a.focus.units
	if len(units) == 0 {
		return 0
	}
	index := a.index()
	done := 0
	for i, unit := range units {
		if index >= unit.First && index <= unit.Last {
			done = i + 1
			break
		}
	}
	return float64(done) / float64(len(units))
}
