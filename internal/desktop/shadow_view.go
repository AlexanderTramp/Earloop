package desktop

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"earloop/internal/dict"
	"earloop/internal/pronounce"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// shadowSteps are the three things shadowing asks of the learner, in order.
var shadowSteps = []string{"听原句", "开口复述", "看结果"}

// step is the position in shadowSteps of the step a stage belongs to, or -1.
func (st shadowStage) step() int {
	switch st {
	case shadowListening, shadowComparing:
		return 0
	case shadowStarting, shadowRecording:
		return 1
	case shadowScoring, shadowDone:
		return 2
	}
	return -1
}

// shadowPanel is what shadowing adds under the sentence: the steps, the
// button that runs them, and the result of the last try.
func (a *app) shadowPanel(c *ui.Context, pinned bool) {
	s := a.segment()
	sh := a.shadowOf(s)
	ui.Column(c.Key("shadow-panel")).FillWidth().Gap(space3).AlignItems(ui.Center).Padding(space2, 0, 0, 0).Children(func() {
		// The expanded workbench keeps the controls outside its scroll view.
		actions := ui.Row(c.Key("shadow-steps-row")).FillWidth().Gap(space3).AlignItems(ui.Center).Wrap().Justify(ui.Center).Padding(space2, 0)
		if !pinned {
			actions.Sticky().Bottom(0)
			if !vibrantOn {
				actions.Background(canvas)
			}
		}
		actions.Children(func() {
			if a.listening.ShadowMethod == shadowRepeat {
				a.shadowStepLine(c, sh.stage)
			} else if p := sh.passage; p != nil {
				caption(c, fmt.Sprintf("第 %d / %d 句", p.cursor+1, len(p.units)))
			}
			if !pinned {
				a.shadowButtons(c, sh, false)
			}
		})
		if sh.stage == shadowRecording {
			shadowRecordingStatus(c, sh)
		}
		if sh.stage == shadowStarting {
			caption(c, "正在打开麦克风…")
		}
		if sh.stage == shadowScoring {
			caption(c, "正在识别你的录音…")
		}
		if sh.speech != nil {
			a.shadowResult(c, sh)
		}
	})
}

const recordingWavePeriod = 640 * time.Millisecond

var recordingWaveFrames = []ui.Keyframe{
	{Value: 0.35},
	{At: recordingWavePeriod / 2, Value: 1, Ease: ui.EaseInOut},
	{At: recordingWavePeriod, Value: 0.35, Ease: ui.EaseInOut},
}

func shadowRecordingStatus(c *ui.Context, sh *shadow) {
	left := max(sh.limit-time.Since(sh.started), 0)
	ui.Column(c.Key("shadow-recording-status")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		ui.Row(c.Key("recording-wave")).Height(space5).Gap(space1).AlignItems(ui.Center).Children(func() {
			reduceMotion := c.Preferences().ReduceMotion
			for i, height := range [...]float32{6, 10, 7, 15, 22, 16, 9, 6, 12, 8, 18, 24, 14, 9, 6, 12, 7, 16, 21, 11, 7} {
				bar := ui.Box(c.Key(i)).Size(2, height).Radius(1).Background(accent)
				if !reduceMotion {
					scale := bar.Keyframes("pulse", recordingWaveFrames, ui.KeyframeOptions{
						Run: uint64(sh.started.UnixNano()), Repeat: ui.RepeatForever,
						Delay: time.Duration(i%7) * recordingWavePeriod / 10,
					})
					bar.Scale(1, scale)
				}
			}
		})
		if p := sh.passage; p != nil {
			status := "正在同步录音"
			if !p.tail.IsZero() {
				status = "正在收录末句"
			}
			caption(c, status)
			return
		}
		caption(c, fmt.Sprintf("正在录音，读完点「停止录音」（%d 秒后自动结束）", int(left.Seconds())+1)).FillWidth().TextAlign(ui.Center)
	})
}

func (a *app) microphoneDialog(c *ui.Context) {
	sh := &a.shadow
	if sh.micError == nil {
		return
	}
	title := "无法使用麦克风"
	msg := "请检查麦克风权限和声音输入，再点「跟读本句」重试。"
	label, url, settings := "打开麦克风设置", microphoneSettingsURL, microphoneSettingsName
	switch {
	case errors.Is(sh.micError, errNoMicrophone):
		title = "未检测到麦克风"
		msg = "请连接麦克风，在声音输入设置中选中它，再点「跟读本句」重试。"
		label, url, settings = "打开声音输入设置", soundInputURL, "声音 → 输入"
	case errors.Is(sh.micError, errMicrophoneDenied):
		title = "需要麦克风权限"
		msg = "请在麦克风设置中允许应用使用麦克风，再回来点「跟读本句」。"
	}
	if a.listening.ShadowMethod == shadowContinuous {
		msg = strings.ReplaceAll(msg, "跟读本句", "开始跟读")
	}
	open := true
	appDialog(c.Key("microphone-dialog"), &open, func() {
		ui.Column(c).Width(360).Gap(space3).Children(func() {
			ui.Text(c, title).Bold()
			note(c, msg).FillWidth()
			ui.Row(c).Gap(space3).Justify(ui.End).Children(func() {
				if button(c, "close-microphone-dialog", "关闭", "", secondaryButton).Clicked() {
					open = false
				}
				if button(c, "open-microphone-settings", label, "settings", primaryButton).Clicked() {
					open = false
					c.OpenURLThen(url, func(err error) {
						if err != nil {
							a.reportError("无法打开系统设置，请手动前往「系统设置 → " + settings + "」。")
						}
					})
				}
			})
		})
	}).Label(title)
	if !open {
		sh.micError = nil
	}
}

// shadowStepLine shows the three steps, the current one in dark.
func (a *app) shadowStepLine(c *ui.Context, stage shadowStage) {
	ui.Row(c.Key("shadow-steps")).Gap(space2).AlignItems(ui.Center).Children(func() {
		for i, name := range shadowSteps {
			color, weight := muted, false
			if i == stage.step() {
				color, weight = accentText(), true
			}
			if i > 0 {
				ui.Text(c.Key(fmt.Sprintf("arrow-%d", i)), "→").FontSize(fontSmall).TextColor(muted)
			}
			t := ui.Text(c.Key(fmt.Sprintf("step-%d", i)), name).FontSize(fontBody).TextColor(color)
			if weight {
				t.Bold()
			}
		}
	})
}

func (a *app) shadowButtons(c *ui.Context, sh *shadow, pinned bool) {
	primary := func(key, label, glyph string) ui.Element {
		b := button(c, key, label, glyph, primaryButton)
		if pinned {
			b.FillWidth().Height(48)
		}
		return b
	}
	switch sh.stage {
	case shadowRecording:
		stop := primary("shadow-stop", "停止录音", "stop").KeyShortcuts(0, ui.KeyR).Tooltip("停止录音 · R")
		if stop.Clicked() || shadowKey(c, ui.KeyR, true) {
			a.finishRecording()
		}
	case shadowListening, shadowStarting, shadowScoring, shadowComparing:
		busy := map[shadowStage]string{shadowListening: "正在播放原句…", shadowStarting: "正在打开麦克风…", shadowScoring: "正在评分…", shadowComparing: "对比播放中…"}[sh.stage]
		primary("shadow-busy", busy, "").Disabled(true)
	default:
		label := "跟读本句"
		if a.listening.ShadowMethod == shadowContinuous {
			label = "开始跟读"
		}
		if sh.stage == shadowDone {
			label = "再读一遍"
		}
		ready := a.player != nil && (a.listening.ShadowMethod == shadowRepeat || a.player.Ready() && a.media == mediaUsable)
		start := primary("shadow-start", label, "mic").Disabled(!ready).KeyShortcuts(0, ui.KeyR).Tooltip(label + " · R")
		if start.Clicked() || shadowKey(c, ui.KeyR, ready) {
			if a.listening.ShadowMethod == shadowContinuous {
				a.startContinuousShadow()
			} else {
				a.startShadow()
			}
		}
	}
	if !pinned {
		a.shadowNext(c, sh, secondaryButton)
	}
}

func (a *app) shadowNext(c *ui.Context, sh *shadow, style buttonStyle) {
	if sh.stage != shadowDone || sh.speech == nil || sh.passage == nil && !gradePassed(&sh.speech.Grade) {
		return
	}
	label := "读对了，跟读下一句"
	if sh.passage != nil {
		label = "下一段"
	}
	button(c, "shadow-next", a.nextLabel(label), a.nextIcon(), style).AlignSelf(ui.Center).
		Disabled(!a.canAdvanceSentence()).OnClick(func() {
		if continuous := sh.passage != nil; a.advanceSentence(false) && !continuous {
			a.startShadow()
		}
	})
}

// shadowGuideColors holds the shared High-Energy Vibrant palette used by both
// the left-stage spoken guide and the right-pane word breakdown so stressed,
// weak, linked, paused and mispronounced cues share one unmistakable language.
type shadowGuidePalette struct {
	stressFg, stressBg ui.Color
	weakFg, weakBg     ui.Color
	linkFg, linkLine   ui.Color
	linkBg             ui.Color
	pauseFg, pauseBg   ui.Color
	wrongFg, wrongBg   ui.Color
	activeBg, activeFg ui.Color
}

func shadowGuideColors() shadowGuidePalette {
	if appDark {
		return shadowGuidePalette{
			stressFg: ui.Hex("#FB923C"), stressBg: withAlpha(ui.Hex("#EA580C"), .22),
			weakFg: ui.Hex("#5EEAD4"), weakBg: withAlpha(ui.Hex("#0D9488"), .20),
			linkFg: ui.Hex("#38BDF8"), linkLine: ui.Hex("#38BDF8"), linkBg: withAlpha(ui.Hex("#0284C7"), .22),
			pauseFg: ui.Hex("#C4B5FD"), pauseBg: withAlpha(ui.Hex("#7C3AED"), .22),
			wrongFg: ui.Hex("#FB7185"), wrongBg: withAlpha(ui.Hex("#E11D48"), .22),
			activeBg: withAlpha(vibrantViolet, .34), activeFg: ui.Hex("#EDE9FE"),
		}
	}
	return shadowGuidePalette{
		stressFg: ui.Hex("#EA580C"), stressBg: ui.Hex("#FFF7ED"),
		weakFg: ui.Hex("#0D9488"), weakBg: ui.Hex("#ECFDF5"),
		linkFg: ui.Hex("#0284C7"), linkLine: ui.Hex("#38BDF8"), linkBg: ui.Hex("#EFF6FF"),
		pauseFg: ui.Hex("#7C3AED"), pauseBg: ui.Hex("#F3E8FF"),
		wrongFg: ui.Hex("#E11D48"), wrongBg: ui.Hex("#FFF1F2"),
		activeBg: vibrantLavender, activeFg: vibrantViolet,
	}
}

func shadowScores(c *ui.Context, speech *study.Speech) {
	ui.Row(c.Key("shadow-scores")).FillWidth().Gap(space2).Children(func() {
		scoreTile(c, "准确度", speech.Accuracy)
		scoreTile(c, "流利度", speech.Fluency)
		if speech.Compare != nil && speech.Compare.IntonationScore > 0 {
			scoreTile(c, "语调", speech.Compare.IntonationScore)
		}
		scoreTile(c, "完整度", speech.Completeness)
	})
}

// shadowResult renders the shadowing evaluation directly inside the workbench
// card without a second nested card, separating zones by whitespace and 1px
// hairlines (90/8/2 color restraint, proximity, and unified alignment).
func (a *app) shadowResult(c *ui.Context, sh *shadow) {
	sp := sh.speech
	content := func() {
		shadowScores(c, sp)
		if sh.passage != nil {
			a.youSaid(c, sh)
			a.shadowCompareCurve(c, sp.Compare)
			divider(c)
			a.spokenWords(c, sp)
		} else {
			a.spokenWords(c, sp)
			divider(c)
			a.youSaid(c, sh)
			a.shadowCompareCurve(c, sp.Compare)
		}
		a.shadowCoachSection(c, sh)
	}
	if vibrantOn {
		ui.Column(c.Key("shadow-feedback")).FillWidth().Gap(space4).Padding(space1, 0, 0, 0).Children(content)
		return
	}
	softCard(ui.Column(c.Key("shadow-feedback")).FillWidth().Gap(space4).Padding(space3, space4).Radius(radiusCard)).Children(content)
}

// shadowCompareCurve draws the ToneMirror DTW-aligned original vs learner
// pitch/stress contour (Tier 2 mygo-drawing: draw-only, no state mutations).
func (a *app) shadowCompareCurve(c *ui.Context, cmp *study.SpeechCompare) {
	if cmp == nil || len(cmp.Contour) < 2 {
		return
	}
	pts := cmp.Contour
	origColor := withAlpha(ui.Hex("#475569"), .55)
	if appDark {
		origColor = withAlpha(ui.Hex("#94A3B8"), .70)
	}
	userColor := accent
	midColor := line

	ui.Column(c.Key("shadow-compare-curve")).FillWidth().Gap(space1).Children(func() {
		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "原声与我的语调对比").FontSize(fontCaption).TextColor(muted)
			ui.Row(c).Gap(space3).AlignItems(ui.Center).Children(func() {
				contourLegendDot(c, "原声", origColor)
				contourLegendDot(c, "我的", userColor)
			})
		})
		ui.Box(c.Key("shadow-contour-canvas")).FillWidth().Height(56).Background(well).Radius(radiusControl).Draw(func(p *ui.Painter, r ui.Rect) {
			const padX, padY float32 = 10, 8
			w := r.W - 2*padX
			h := r.H - 2*padY
			if w <= 4 || h <= 4 {
				return
			}
			// Find a symmetric vertical range (at least +-6 semitones) so small
			// jitter is not exaggerated and large stress peaks stay inside bounds.
			maxAbs := float32(6.0)
			for _, pt := range pts {
				if v := abs32(pt.OriginalSemi); v > maxAbs {
					maxAbs = v
				}
				if v := abs32(pt.UserSemi); v > maxAbs {
					maxAbs = v
				}
			}
			if maxAbs > 14 {
				maxAbs = 14
			}
			midY := r.Y + padY + h/2
			p.Line(r.X+padX, midY, r.X+padX+w, midY, 1, midColor)

			toPoint := func(t, semi float32) ui.Point {
				if semi > maxAbs {
					semi = maxAbs
				} else if semi < -maxAbs {
					semi = -maxAbs
				}
				x := r.X + padX + t*w
				y := midY - (semi/maxAbs)*(h/2)
				return ui.Point{X: x, Y: y}
			}
			strokeSeries := func(pick func(study.ProsodyPoint) float32, width float32, col ui.Color) {
				var path ui.Path
				started := false
				for _, pt := range pts {
					xy := toPoint(pt.T, pick(pt))
					if !started || pt.BreakBefore {
						path.MoveTo(xy.X, xy.Y)
						started = true
					} else {
						path.LineTo(xy.X, xy.Y)
					}
				}
				if started {
					p.StrokePath(&path, width, col)
				}
			}
			strokeSeries(func(pt study.ProsodyPoint) float32 { return pt.OriginalSemi }, 2.6, origColor)
			strokeSeries(func(pt study.ProsodyPoint) float32 { return pt.UserSemi }, 2.2, userColor)
		})
	})
}

func contourLegendDot(c *ui.Context, label string, col ui.Color) {
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(10, 2.5).Radius(1.25).Background(col)
		ui.Text(c, label).FontSize(fontCaption).TextColor(muted)
	})
}

// shadowCoachSection renders categorized pronunciation, stress and linking
// improvements cleanly on the card surface without technical jargon or extra boxes.
func (a *app) shadowCoachSection(c *ui.Context, sh *shadow) {
	if (sh.stage != shadowDone && sh.stage != shadowComparing) || sh.speech == nil {
		return
	}
	hasLocalDiffs := sh.speech.Compare != nil && (len(sh.speech.Compare.StressDiffs) > 0 || len(sh.speech.Compare.LinkingDiffs) > 0 || sh.speech.Compare.PitchNote != "")
	if !sh.coachLoading && sh.coach == nil && sh.coachErr == "" && !sh.coachNoAI && !hasLocalDiffs && a.prefs.ShadowCoachAI {
		return
	}
	divider(c)
	stateKey := "shadow-coach-idle"
	switch {
	case sh.coachLoading:
		stateKey = "shadow-coach-loading"
	case sh.coach != nil:
		stateKey = fmt.Sprintf("shadow-coach-ready-%d", sh.coachGen)
	case sh.coachErr != "":
		stateKey = "shadow-coach-err"
	case sh.coachNoAI:
		stateKey = "shadow-coach-noai"
	}
	ui.Column(c.Key(stateKey)).FillWidth().Gap(space3).Transition(practiceSwap).Children(func() {
		switch {
		case sh.coachLoading:
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c)
				caption(c, "正在对比原声并生成建议…")
			})
		case sh.coach != nil:
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Row(c).Gap(space1).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icons["spark"]).Size(14, 14).TextColor(accentText())
					ui.Text(c, "改进建议").FontSize(fontSmall).Bold().TextColor(ink)
				})
				if button(c, "shadow-coach-refresh", "重新分析", "refresh", secondaryButton).Height(28).Padding(0, space2).Clicked() {
					a.requestShadowCoach(true)
				}
			})
			if sh.coach.Summary != "" {
				ui.Text(c, sh.coach.Summary).FillWidth().FontSize(fontBody).TextColor(ink).LineHeight(lineHeight)
			}
			for i, tip := range sh.coach.Tips {
				ui.Column(c.Key(fmt.Sprintf("shadow-tip-%d", i))).FillWidth().Gap(space1).Children(func() {
					ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Wrap().Children(func() {
						shadowTipKindBadge(c, tip.Kind)
						if tip.Target != "" {
							a.shadowTipAudioPill(c, i, tip.Target)
						}
						if tip.Cue != "" {
							ui.Text(c, tip.Cue).FontSize(fontSmall).Bold().TextColor(shadowTipCueColor(tip.Kind)).Font("monospace")
						}
					})
					if tip.Contrast != "" && tip.How != "" {
						ui.RichText(c,
							ui.Span{Text: tip.Contrast, Color: muted},
							ui.Span{Text: " · ", Color: muted},
							ui.Span{Text: tip.How, Color: ink},
						).FillWidth().FontSize(fontSmall).LineHeight(lineHeight)
					} else {
						text := tip.How
						if text == "" {
							text = tip.Contrast
						}
						if text == "" {
							text = tip.Issue
						}
						if text != "" {
							ui.Text(c, text).FillWidth().FontSize(fontSmall).TextColor(muted).LineHeight(lineHeight)
						}
					}
				})
			}
		case sh.coachErr != "":
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				caption(c, sh.coachErr).Grow(1)
				if button(c, "shadow-coach-retry", "重试", "refresh", secondaryButton).Height(28).Padding(0, space2).Clicked() {
					a.requestShadowCoach(true)
				}
			})
		case sh.coachNoAI:
			a.localCompareDiffRows(c, sh.speech.Compare)
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				caption(c, "配置 AI 或本机模型可获得更具体的改法").Grow(1)
				if button(c, "shadow-coach-setup", "AI 设置", "settings", secondaryButton).Height(28).Padding(0, space2).Clicked() {
					a.openSettings(settingsAI)
				}
			})
		default:
			a.localCompareDiffRows(c, sh.speech.Compare)
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				if button(c, "shadow-coach-ask", "AI 发音建议", "spark", secondaryButton).Height(28).Padding(0, space2).Clicked() {
					a.requestShadowCoach(true)
				}
			})
		}
	})
}

func shadowTipKindBadge(c *ui.Context, kind string) {
	pal := shadowGuideColors()
	label := "发音"
	bg, fg := pal.wrongBg, pal.wrongFg
	switch kind {
	case "stress":
		label = "重音"
		bg, fg = pal.stressBg, pal.stressFg
	case "linking":
		label = "连读"
		bg, fg = pal.linkBg, pal.linkFg
	}
	ui.Text(c, label).FontSize(fontCaption).Bold().TextColor(fg).
		Padding(2, 8).Background(bg).Radius(999).Shrink(0)
}

func shadowTipCueColor(kind string) ui.Color {
	pal := shadowGuideColors()
	switch kind {
	case "stress":
		return pal.stressFg
	case "linking":
		return pal.linkFg
	default:
		if vibrantOn && !appDark {
			return vibrantViolet
		}
		return accentText()
	}
}

// localCompareDiffRows surfaces locally detected stress and linking differences
// directly when AI coaching is disabled or unconfigured.
func (a *app) localCompareDiffRows(c *ui.Context, cmp *study.SpeechCompare) {
	if cmp == nil {
		return
	}
	for i, s := range cmp.StressDiffs {
		msg := "原声重读了这个词，可以再抬高加重"
		if s.Direction == "over" {
			msg = "原声轻读带过，不用太重"
		}
		ui.Row(c.Key(fmt.Sprintf("local-stress-%d", i))).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			shadowTipKindBadge(c, "stress")
			ui.Text(c, s.Word).FontSize(fontSmall).Bold().TextColor(ink)
			ui.Text(c, msg).Grow(1).FontSize(fontSmall).TextColor(muted)
		})
	}
	for i, l := range cmp.LinkingDiffs {
		ui.Row(c.Key(fmt.Sprintf("local-link-%d", i))).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			shadowTipKindBadge(c, "linking")
			ui.Text(c, l.Pair).FontSize(fontSmall).Bold().TextColor(ink)
			ui.Text(c, "原声连读滑过，这里中间断开了").Grow(1).FontSize(fontSmall).TextColor(muted)
		})
	}
	if cmp.PitchNote != "" && len(cmp.StressDiffs) == 0 && len(cmp.LinkingDiffs) == 0 {
		caption(c, cmp.PitchNote).FillWidth()
	}
}

// shadowTipAudioPill renders a standard secondaryButton target word/phrase pill
// that plays a clear demonstration right inside the coaching list (matching
// Earloop's two-button-look spec, never introducing a third button style).
func (a *app) shadowTipAudioPill(c *ui.Context, index int, target string) {
	audioID := "shadow-tip:" + strings.ToLower(strings.TrimSpace(target))
	loading, playing := a.wordAudioState(audioID, false)
	playable := a.canSpeak()
	if !playable {
		ui.Text(c, target).FontSize(fontSmall).Bold().TextColor(ink).
			Padding(2, space2).Background(well).Radius(vibrantPillRadius())
		return
	}
	b := ui.ButtonBase(c.Key(fmt.Sprintf("shadow-tip-play-%d", index))).
		Label("听 "+target+" 示范读音").Tooltip("点听示范读音").
		Height(28).Padding(0, space2+2).Gap(space1).Radius(vibrantPillRadius()).
		TextColor(ink).Transition(colorTransition)
	switch {
	case playing:
		if vibrantOn {
			applyVibrantPrimary(b, b.Hovered(), b.Pressed())
		} else {
			b.Background(accent).TextColor(onAccent)
		}
	case vibrantOn:
		applyVibrantSecondary(b, b.Hovered(), b.Pressed())
	case b.Pressed(), b.Hovered():
		b.Background(pressed)
	default:
		b.Background(well)
	}
	pressFeedback(b, b.Pressed())
	b.Children(func() {
		if loading {
			ui.Spinner(c)
		} else {
			icon(c, "volume-one", 13)
		}
		ui.Text(c, target).FontSize(fontSmall).Bold().SingleLine()
	}).OnClick(func() {
		if strings.ContainsRune(strings.TrimSpace(target), ' ') {
			a.speakPhrase(audioID, target)
		} else {
			a.speakWordOver(audioID, target)
		}
	})
}

func scoreTile(c *ui.Context, name string, value int) {
	if vibrantOn {
		fg, bg := accentText(), withAlpha(accent, .09)
		if vibrantDefaultTheme {
			switch name {
			case "准确度":
				if appDark {
					fg, bg = ui.Hex("#34D399"), withAlpha(ui.Hex("#047857"), .22)
				} else {
					fg, bg = vibrantMintLip, ui.Hex("#ECFDF5")
				}
			case "流利度":
				if appDark {
					fg, bg = ui.Hex("#38BDF8"), withAlpha(ui.Hex("#0284C7"), .22)
				} else {
					fg, bg = ui.Hex("#0284C7"), ui.Hex("#EFF6FF")
				}
			case "语调":
				if appDark {
					fg, bg = ui.Hex("#FB923C"), withAlpha(ui.Hex("#EA580C"), .22)
				} else {
					fg, bg = ui.Hex("#EA580C"), ui.Hex("#FFF7ED")
				}
			case "完整度":
				if appDark {
					fg, bg = ui.Hex("#C4B5FD"), withAlpha(vibrantViolet, .22)
				} else {
					fg, bg = vibrantViolet, ui.Hex("#F3E8FF")
				}
			}
		}
		ui.Column(c.Key("score-"+name)).Grow(1).Basis(0).Padding(space2, space1).Gap(2).AlignItems(ui.Center).
			Background(bg).Radius(radiusControl).Children(func() {
			ui.Text(c, strconv.Itoa(value)+"%").FontSize(fontHeading).Bold().TextColor(fg)
			ui.Text(c, name).FontSize(fontCaption).TextColor(muted).SingleLine()
		})
		return
	}
	valColor := ink
	if value < 60 {
		valColor = accentText()
	}
	ui.Column(c.Key("score-"+name)).Grow(1).Basis(0).Padding(space2, space1).Gap(2).AlignItems(ui.Center).
		Background(well).Radius(radiusControl).Children(func() {
		ui.Text(c, strconv.Itoa(value)+"%").FontSize(fontHeading).Bold().TextColor(valColor)
		ui.Text(c, name).FontSize(fontCaption).TextColor(muted).SingleLine()
	})
}

// spokenWords renders the sentence word by word with IPA, mispronunciation
// states AND the same vibrant spoken-guide cues (stress, weak form, linking ‿
// and breath /) as the left stage so both panes share one colorful visual language.
func (a *app) spokenWords(c *ui.Context, sp *study.Speech) {
	d := a.dictionary()
	pal := shadowGuideColors()
	var sentenceParts []string
	for _, m := range sp.Marks {
		sentenceParts = append(sentenceParts, m.Text)
	}
	guide := pronounce.BuildSpokenGuide(strings.Join(sentenceParts, " "))

	ui.Column(c.Key("spoken-words-block")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		ui.Row(c.Key("spoken-words")).FillWidth().Wrap().Justify(ui.Center).AlignItems(ui.Start).Gap(space2).Children(func() {
			for i, mark := range sp.Marks {
				var tok pronounce.SpokenToken
				if i < len(guide) {
					tok = guide[i]
				}
				linkedHere := !a.listening.HideShadowGuide && (tok.LinkNext != "" || (i > 0 && i-1 < len(guide) && guide[i-1].LinkNext != ""))
				ui.Column(c.Key(fmt.Sprintf("spoken-%d", i))).AlignItems(ui.Center).Padding(0, 2, space1, 2).Children(func() {
					word := ui.Text(c, mark.Text).FontSize(fontHeading).TextColor(ink)
					switch mark.State {
					case study.WordCorrect:
						switch {
						case !a.listening.HideShadowGuide && tok.Stressed:
							word.Bold().TextColor(pal.stressFg)
						case !a.listening.HideShadowGuide && tok.Weak:
							word.FontWeight(400).TextColor(pal.weakFg)
						default:
							word.Bold()
						}
						if linkedHere {
							word.Underline().DecorationColor(pal.linkLine).DecorationThickness(2).UnderlineOffset(3)
						}
					case study.WordWrong:
						word.Bold().TextColor(pal.wrongFg).WavyUnderline().
							Background(pal.wrongBg).Radius(6).Padding(0, 4)
					case study.WordMissing:
						word.TextColor(muted).Strikethrough()
					case study.WordPlain:
						word.TextColor(muted)
					}
					if ipa := pronunciation(d, mark.Text); ipa != "" {
						ui.Text(c, ipa).FontSize(fontCaption).TextColor(muted).Font("monospace")
					}
				})
				if !a.listening.HideShadowGuide && i+1 < len(sp.Marks) {
					if tok.LinkNext != "" {
						ui.Text(c.Key(fmt.Sprintf("spoken-link-%d", i)), "‿").
							FontSize(fontTitle).Bold().TextColor(pal.linkFg).Padding(2, 0, 0, 0)
					} else if tok.PauseAfter {
						ui.Text(c.Key(fmt.Sprintf("spoken-pause-%d", i)), "/").
							FontSize(fontTitle).Bold().TextColor(pal.pauseFg).Padding(2, 2, 0, 2)
					}
				}
			}
		})
		if len(sp.Extra) > 0 {
			caption(c, "多读："+strings.Join(sp.Extra, " "))
		}
	})
}

// pronunciation is the exact-form phonetic spelling of a written word, or "".
// Exact dictionary headwords come first; inflections (such as "is", "seems",
// "experts") use CMUdict exact pronunciations so they never inherit a different
// lemma's IPA (e.g. "is" -> /bi/).
func pronunciation(d *dict.Dict, written string) string {
	token := strings.ToLower(strings.TrimFunc(written, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' }))
	if token == "" {
		return ""
	}
	if d != nil {
		if entry, ok := d.LookupExact(token); ok && entry.IPA != "" {
			return "/" + entry.IPA + "/"
		}
	}
	if ipa := pronounce.WordIPA(token); ipa != "" {
		return "/" + ipa + "/"
	}
	return ""
}

// youSaid renders one unified audio comparison strip (Original | My Recording |
// Back-to-back Compare) plus the recognized transcript cleanly underneath.
func (a *app) youSaid(c *ui.Context, sh *shadow) {
	playing := sh.play != nil
	comparing := sh.stage == shadowComparing
	origPlaying := !comparing && a.player != nil && a.player.Playing()

	ui.Column(c.Key("you-said-block")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		track := ui.Row(c.Key("you-said")).FillWidth().Padding(4).Gap(4).Radius(vibrantPillRadius()).AlignItems(ui.Center)
		if vibrantOn && !appDark {
			track.Background(ui.Hex("#F3F0FA")).Border(1, vibrantBorder())
		} else if appDark {
			track.Background(withAlpha(ui.Hex("#FFFFFF"), .08)).Border(1, withAlpha(ui.Hex("#FFFFFF"), .12))
		} else {
			track.Background(well)
		}
		track.Children(func() {
			a.compareBarSegment(c, "shadow-orig", "听原句", "volume-one", origPlaying, a.player == nil || comparing, func() {
				a.stopPlayback()
				a.seek(a.index(), true)
			})
			playLabel := "回放我的录音"
			if playing {
				playLabel = "停止回放"
			}
			togglePlay := func() {
				if playing {
					a.stopPlayback()
				} else {
					a.playRecording()
				}
			}
			a.compareBarSegment(c, "shadow-play", playLabel, "play", playing, sh.file == "" || comparing, togglePlay)
			if shadowKey(c, ui.KeyT, sh.stage == shadowDone && sh.file != "") {
				togglePlay()
			}
			compareLabel := "对比播放"
			if comparing {
				compareLabel = "停止对比"
			}
			a.compareBarSegment(c, "shadow-compare", compareLabel, "volume", comparing, sh.file == "", func() {
				if comparing {
					a.stopComparing()
				} else {
					a.compareShadow()
				}
			})
		})
		switch {
		case playing:
			caption(c, "▶ 正在回放你的录音").FillWidth().TextAlign(ui.Center)
		case comparing:
			caption(c, "正在对比：先听原句，随后播放你的录音").FillWidth().TextAlign(ui.Center)
		}
		heard := sh.heard
		if heard == "" {
			heard = "没有识别出内容"
		}
		ui.Text(c, "你说的：“"+heard+"”").FillWidth().FontSize(fontSmall).TextColor(muted).LineHeight(lineHeight).TextAlign(ui.Center)
	})
}

// shadowCaptionGuide renders the current sentence under the video as a vibrant,
// scannable shadowing delivery score: coral-orange for stressed words, mint-teal
// for weak function words, sky-blue underlines + spaced ‿ for connected-speech
// links, and violet / for clause breath pauses. Karaoke highlight only moves
// while listening to the original audio and freezes during recording so it
// never fights the learner's own speaking pace.
func (a *app) shadowCaptionGuide(c *ui.Context, s study.Segment, fontSize, lineH float32, align ui.Align) {
	if a.listening.HideShadowGuide {
		ui.Column(c.Key("shadow-caption-plain")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			a.englishLine(c, "caption", s, func(line ui.Element) {
				line.LineHeight(lineH).Balance()
				line.FillWidth().FontWeight(500).FontSize(fontSize).LetterSpacing(trackingFor(fontSize, s.Text)).TextAlign(align)
			})
			if button(c, "shadow-guide-show", "显示朗读谱", "spark", secondaryButton).Height(26).Padding(0, space2).Clicked() {
				a.listening.HideShadowGuide = false
			}
		})
		return
	}
	tokens := pronounce.BuildSpokenGuide(s.Text)
	if len(tokens) == 0 {
		a.englishLine(c, "caption", s, func(line ui.Element) {
			line.LineHeight(lineH).Balance()
			line.FillWidth().FontWeight(500).FontSize(fontSize).LetterSpacing(trackingFor(fontSize, s.Text)).TextAlign(align)
		})
		return
	}

	pal := shadowGuideColors()

	// Follow the speaker's pace only while the original audio is actively playing
	// (never while the learner is recording at their own pace).
	karaoke := -1
	if a.shadow.stage != shadowRecording && a.player != nil && a.player.Playing() {
		karaoke = a.karaokeWordIndex(s)
	}

	spans := make([]ui.Span, 0, len(tokens)*2)
	hasLink := false
	hasPause := false
	for i, tok := range tokens {
		linkedHere := tok.LinkNext != "" || (i > 0 && tokens[i-1].LinkNext != "")
		span := ui.Span{Text: tok.Text, Color: ink}
		switch {
		case tok.Stressed:
			span.Color = pal.stressFg
			span.Weight = 700
		case tok.Weak:
			span.Color = pal.weakFg
			span.Weight = 400
		default:
			span.Weight = 500
		}
		if linkedHere {
			span.Underline = true
			span.DecorationColor = pal.linkLine
			span.DecorationThickness = 2
			span.UnderlineOffset = 3
		}
		if karaoke >= 0 && i == karaoke {
			span.Background = pal.activeBg
			span.Color = pal.activeFg
			span.Radius = 6
			span.PaddingX = 3
			span.PaddingY = 1
		}
		spans = append(spans, span)
		if i+1 >= len(tokens) {
			continue
		}
		switch {
		case tok.LinkNext != "":
			hasLink = true
			// Keep breathing space around ‿ so adjacent words never jam together while reading.
			spans = append(spans, ui.Span{Text: " ‿ ", Color: pal.linkFg, Weight: 700})
		case tok.PauseAfter:
			hasPause = true
			spans = append(spans, ui.Span{Text: "  /  ", Color: pal.pauseFg, Weight: 700})
		default:
			spans = append(spans, ui.Span{Text: " "})
		}
	}
	ui.Column(c.Key("shadow-caption-guide")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		ui.RichText(c, spans...).FillWidth().FontSize(fontSize).LineHeight(lineH).
			LetterSpacing(trackingFor(fontSize, s.Text)).TextAlign(align).Balance()
		ui.Row(c).Gap(space2).AlignItems(ui.Center).Justify(ui.Center).Wrap().Children(func() {
			shadowGuideBadge(c, "重读", pal.stressBg, pal.stressFg)
			shadowGuideBadge(c, "轻读", pal.weakBg, pal.weakFg)
			if hasLink {
				shadowGuideBadge(c, "‿ 连读", pal.linkBg, pal.linkFg)
			}
			if hasPause {
				shadowGuideBadge(c, "/ 换气", pal.pauseBg, pal.pauseFg)
			}
			if button(c, "shadow-guide-hide", "纯净原文", "", secondaryButton).Height(24).Padding(0, space2).Clicked() {
				a.listening.HideShadowGuide = true
			}
		})
	})
}

func shadowGuideBadge(c *ui.Context, label string, bg, fg ui.Color) {
	ui.Text(c, label).FontSize(fontCaption).Bold().TextColor(fg).
		Padding(2, 8).Background(bg).Radius(999).SingleLine()
}

// shadowKey says that the learner pressed key to run a shadowing action that
// is enabled, unless a text field has the keyboard or the key is held down.
func shadowKey(c *ui.Context, key ui.Key, enabled bool) bool {
	return enabled && !c.FocusTakesText() && c.Shortcut(0, key) && !c.ShortcutRepeated()
}

// compareBarSegment is one equal-width groupedButton control inside the
// outlined comparison capsule (matching summary-tabs / modeSwitch).
func (a *app) compareBarSegment(c *ui.Context, key, label, glyph string, active, disabled bool, run func()) {
	control := ui.ButtonBase(c.Key(key)).Grow(1).Basis(0).Label(label).Tooltip(label).Height(32).
		Padding(0, space2).Gap(space1).Radius(vibrantPillRadius()).TextColor(muted).Transition(colorTransition)
	switch {
	case active:
		if vibrantOn {
			control.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF"))
		} else {
			control.Background(accent).TextColor(onAccent)
		}
	case control.Pressed():
		control.Background(pressed).TextColor(ink)
	case control.Hovered():
		control.Background(surface).TextColor(ink)
	default:
		control.TextColor(ink)
	}
	pressFeedback(control, control.Pressed())
	control.Disabled(disabled).Children(func() {
		icon(c, glyph, 14)
		ui.Text(c, label).FontSize(fontSmall).Bold().SingleLine()
	}).OnClick(run)
}
