package desktop

import (
	"fmt"

	"earloop/internal/study"

	"github.com/egoist/mygo/ui"
)

// workbenchPracticeActive reports whether the study page's right workbench is
// open on the 练习 tab, giving dictation, shadowing and round completion a
// full-height column beside the media stage.
func (a *app) workbenchPracticeActive() bool {
	if a.item() == nil || !isEnglish(a.item().Episode) {
		return false
	}
	return a.sidebarTab == tabPractice
}

// practicePane is the right-hand 练习 workbench (expanded state): mode switch at the
// top, then a spacious card holding the method menu, underline dictation /
// shadowing / round completion, and a bottom action bar that never fights the
// video for vertical height.
func (a *app) practicePane(c *ui.Context) {
	mode := a.item().Session.Mode
	roundEnd := a.practice.RoundEnd
	finished := a.practiceFinished()

	panelWidth := a.sidePanel.width
	if panelWidth == 0 {
		panelWidth = a.prefs.SidePanelWidth
	}
	if panelWidth == 0 {
		panelWidth = sentencePanelWidth
	}
	captionWidth := max(panelWidth-76, 120)
	ui.Column(c.Key("workbench-practice")).FillWidth().Grow(1).MinHeight(0).Gap(space3).Padding(0, 0, space3, 0).Children(func() {
		card := softCard(ui.Column(c.Key("workbench-task-card")).FillWidth().Grow(1).MinHeight(0).Padding(space4).Gap(space3).Radius(radiusCard))
		card.Children(func() {
			if !roundEnd && !finished {
				headKey := "workbench-head-" + string(mode)
				if mode == study.Watch && a.blindListeningActive() {
					headKey += "-blind"
				}
				ui.Row(c.Key(headKey)).FillWidth().Shrink(0).Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(space2).Transition(practiceSwap).Children(func() {
					a.practiceMethodMenu(c, secondaryButton, 28)
					if mode != study.Watch {
						replayLabel := "重听"
						if combo, ok := a.comboFor(scReplay); ok {
							replayLabel = "重听 · " + comboText(combo)
						}
						if a.withShortcut(button(c, "workbench-replay", replayLabel, "replay", secondaryButton).Label("重听本句").Height(28).Padding(0, space2).Disabled(a.player == nil || a.item().Session.Loop), scReplay, "重听本句").Clicked() {
							a.seek(a.index(), true)
						}
					} else if a.blindListeningActive() {
						label := "查看原句"
						if a.listening.BlindReveal {
							label = "重新隐藏原句"
						}
						if a.withShortcut(button(c, "workbench-reveal", label, "eye", secondaryButton).Height(28).Padding(0, space2), scReveal, label).Clicked() {
							a.toggleBlindReveal()
						}
					}
				})
			}

			ui.Scroll(c.Key("workbench-task-scroll")).FillWidth().Grow(1).MinHeight(0).Children(func() {
				ui.Column(c.Key("workbench-task-body")).FillWidth().Padding(space2, 0, space2, 0).Gap(space3).AlignItems(ui.Center).Children(func() {
					key := "workbench-view-" + string(mode)
					if mode == study.Shadow && a.listening.ShadowMethod == shadowRepeat {
						key += "-repeat"
					}
					switch {
					case roundEnd:
						key = "workbench-round-end"
					case finished:
						key = "workbench-finished"
					}
					ui.Column(c.Key(key)).FillWidth().AlignItems(ui.Center).Gap(space3).Transition(practiceSwap).Children(func() {
						if roundEnd {
							a.roundCompletion(c)
							return
						}
						if finished {
							a.practiceCompletion(c)
							return
						}
						if label := a.mergedUnitLabel(); label != "" {
							ui.Text(c.Key("merged-unit-badge"), label).FontSize(fontSmall).TextColor(muted).
								Padding(2, space2).Background(well).Radius(999)
						}
						switch mode {
						case study.Dictation:
							a.dictationPrompt(c)
							a.dictationFeedback(c)
						case study.Shadow:
							// The media lane already renders the live sentence and
							// translation in shadowing; keep this card focused on
							// the recording controls, status and score.
							if sh := a.shadowOf(a.segment()); (sh.stage == shadowIdle || sh.stage == shadowListening) && sh.speech == nil && a.listening.ShadowMethod == shadowContinuous {
								note(c, "听原声，然后点「开始跟读」。").FillWidth().FontSize(fontTitle).TextAlign(ui.Center)
							}
							a.shadowPanel(c, vibrantOn)
						default:
							a.listeningPrompt(c, func() { a.captionArea(c, captionWidth) })
						}
					})
				})
			})

			if vibrantOn && !roundEnd && !finished && mode == study.Shadow {
				sh := a.shadowOf(a.segment())
				ui.Column(c.Key("shadow-actions")).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(space4).Padding(space2, 0, space1, 0).Children(func() {
					a.shadowButtons(c, sh, true)
					ui.Row(c).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Wrap().Gap(space3).Children(func() {
						a.shadowNext(c, sh, secondaryButton)
						a.studyReviewAction(c)
					})
				})
			}
			if !roundEnd && !finished && mode == study.Dictation {
				secondary := func() {
					a.dictationSecondary(c)
					a.studyReviewAction(c)
				}
				if vibrantOn && !a.fillActive() {
					ui.Column(c.Key("dictation-actions")).FillWidth().Shrink(0).Gap(space4).Padding(space2, 0, space1, 0).Children(func() {
						a.dictationPrimary(c)
						ui.Row(c).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Wrap().Gap(space3).Children(secondary)
					})
				} else {
					ui.Row(c.Key("dictation-actions")).FillWidth().Shrink(0).Wrap().Justify(ui.Center).Gap(space3).AlignItems(ui.Center).Padding(space2, 0, space1, 0).Children(func() {
						a.dictationPrimary(c)
						secondary()
					})
				}
			}
		})
	})
}

// mergedUnitLabel summarizes when multiple subtitle cues were merged into the
// current practice sentence.
func (a *app) mergedUnitLabel() string {
	unit, ok := a.practiceUnitAt(a.index())
	if !ok || unit.First == unit.Last {
		return ""
	}
	return fmt.Sprintf("合并 %d 句 · %s–%s", unit.Last-unit.First+1, clock(unit.Segment.Start), clock(unit.Segment.End))
}

var modeDockSwap = ui.ElementTransition{
	Animation: &ui.Smooth,
	Position:  true,
	Size:      true,
	Enter:     &ui.Motion{Y: 12, Scale: 0.96},
	Exit:      &ui.Motion{Y: 12, Scale: 0.96},
}

var dockMethodSwap = ui.ElementTransition{
	Animation: &ui.Smooth,
	Enter:     &ui.Motion{X: -6},
	Exit:      &ui.Motion{X: -6},
}

// floatingModeDock is the bottom capsule dock anchored under the media stage,
// so switching between 观看聆听, 口语跟读 and 听写练习 never jumps vertically
// across the window.
func (a *app) floatingModeDock(c *ui.Context) {
	if vibrantOn || a.item() == nil || !isEnglish(a.item().Episode) {
		return
	}
	dock := ui.Row(c.Key("floating-mode-dock")).Shrink(0).AlignSelf(ui.Center).Padding(space1+2, space2+2).Gap(space1).AlignItems(ui.Center).Radius(999).Background(surface).Transition(modeDockSwap)
	if appDark {
		dock.Border(1, withAlpha(ui.Hex("#FFFFFF"), .16))
	} else if vibrantOn {
		dock.Border(1, vibrantLightBorder).Shadow(0, 10, 28, 0, withAlpha(ui.Hex("#4C1D95"), .10))
	} else {
		dock.Border(1, line).Shadow(0, 6, 20, 0, shadowOf(.08))
	}
	dock.Children(func() {
		a.modeSwitch(c)
		if a.item().Session.Mode == study.Watch {
			ui.Row(c.Key("dock-method-wrap")).Shrink(0).Gap(space1).AlignItems(ui.Center).Transition(dockMethodSwap).Children(func() {
				groupDivider(c, "dock-sep")
				a.practiceMethodMenu(c, secondaryButton, 28)
			})
		}
	})
}
