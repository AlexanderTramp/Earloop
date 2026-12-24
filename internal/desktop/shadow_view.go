package desktop

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"earloop/internal/dict"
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
			ui.Row(c).Gap(space2).Justify(ui.End).Children(func() {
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

func shadowScores(c *ui.Context, speech *study.Speech) {
	ui.Row(c).FillWidth().Gap(space2).Children(func() {
		scoreTile(c, "准确度", speech.Accuracy)
		scoreTile(c, "流利度", speech.Fluency)
		scoreTile(c, "完整度", speech.Completeness)
	})
}

// shadowResult shows how the recording went in one card: the scores, the
// sentence word by word as it was said, and what the recogniser heard with the
// means to play it. It is kept short, for it shares the page with the video.
func (a *app) shadowResult(c *ui.Context, sh *shadow) {
	sp := sh.speech
	softCard(ui.Column(c.Key("shadow-feedback")).FillWidth().Gap(space3).Padding(space3, space4).Radius(radiusCard)).Children(func() {
		shadowScores(c, sp)
		if sh.passage != nil {
			a.youSaid(c, sh)
			a.spokenWords(c, sp)
		} else {
			a.spokenWords(c, sp)
			a.youSaid(c, sh)
		}
		caption(c, fmt.Sprintf("%d 个词中 %d 个清晰 · %s", sp.Grade.Expected, sp.Clear(), shadowLegend(sp)))
	})
}

// shadowLegend explains the marks on the words, and lists the extra words.
func shadowLegend(sp *study.Speech) string {
	legend := "加粗 = 读对，波浪线 = 读错，划掉 = 漏读"
	if len(sp.Extra) > 0 {
		legend += "；多读：" + strings.Join(sp.Extra, " ")
	}
	return legend
}

func scoreTile(c *ui.Context, name string, value int) {
	if vibrantOn {
		tone := accentText()
		if vibrantDefaultTheme && !appDark {
			switch name {
			case "准确度":
				tone = vibrantMintLip
			case "流利度":
				tone = ui.Hex("#0369A1")
			case "完整度":
				tone = vibrantViolet
			}
		}
		ui.Column(c.Key("score-"+name)).Grow(1).Basis(0).Padding(space2, 0).Gap(2).AlignItems(ui.Center).Background(withAlpha(tone, .08)).Radius(radiusControl).Children(func() {
			ui.Text(c, strconv.Itoa(value)+"%").FontSize(fontHeading).Bold().TextColor(tone)
			ui.Text(c, name).FontSize(fontCaption).TextColor(muted)
		})
		return
	}
	ui.Row(c.Key("score-"+name)).Grow(1).Gap(space2).AlignItems(ui.Center).Padding(space2, space2).Background(well).Radius(radiusControl).Children(func() {
		ui.Text(c, name).FontSize(fontCaption).TextColor(muted).SingleLine()
		ui.Text(c, strconv.Itoa(value)).FontSize(fontTitle).Bold()
	})
}

// spokenWords is the sentence with each word marked as it was said, and its
// pronunciation under it.
func (a *app) spokenWords(c *ui.Context, sp *study.Speech) {
	d := a.dictionary()
	ui.Row(c.Key("spoken-words")).FillWidth().Wrap().Justify(ui.Center).Gap(space3).Children(func() {
		for i, mark := range sp.Marks {
			ui.Column(c.Key(fmt.Sprintf("spoken-%d", i))).AlignItems(ui.Center).Margin(0, 0, space2, 0).Children(func() {
				word := ui.Text(c, mark.Text).FontSize(fontHeading).TextColor(ink)
				switch mark.State {
				case study.WordCorrect:
					word.Bold()
				case study.WordWrong:
					word.WavyUnderline()
				case study.WordMissing:
					word.TextColor(muted).Strikethrough()
				case study.WordPlain:
					word.TextColor(muted)
				}
				if ipa := pronunciation(d, mark.Text); ipa != "" {
					ui.Text(c, ipa).FontSize(fontCaption).TextColor(muted).Font("monospace")
				}
			})
		}
	})
}

// pronunciation is the phonetic spelling of a written word, or "".
func pronunciation(d *dict.Dict, written string) string {
	if d == nil {
		return ""
	}
	token := strings.ToLower(strings.TrimFunc(written, func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' }))
	if token == "" {
		return ""
	}
	if entry, ok := d.Lookup(token); ok && entry.IPA != "" {
		return "/" + entry.IPA + "/"
	}
	return ""
}

// youSaid is what the recogniser heard, with the buttons that play the
// recording and the original against it.
func (a *app) youSaid(c *ui.Context, sh *shadow) {
	playing := sh.play != nil
	comparing := sh.stage == shadowComparing
	ui.Column(c.Key("you-said-block")).FillWidth().Gap(space2).Children(func() {
		ui.Row(c.Key("you-said")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			playLabel, compareLabel := "回放我的录音", "对比播放"
			if playing {
				playLabel = "停止回放"
			}
			if comparing {
				compareLabel = "停止对比"
			}
			togglePlay := func() {
				if playing {
					a.stopPlayback()
				} else {
					a.playRecording()
				}
			}
			a.saidAction(c, "shadow-play", playLabel, "play", playing, sh.file == "" || comparing, togglePlay)
			if shadowKey(c, ui.KeyS, sh.stage == shadowDone && sh.file != "") {
				togglePlay()
			}
			a.saidAction(c, "shadow-compare", compareLabel, "volume", comparing, sh.file == "", func() {
				if comparing {
					a.stopComparing()
				} else {
					a.compareShadow()
				}
			})
			heard := sh.heard
			if heard == "" {
				heard = "没有识别出内容"
			}
			ui.Text(c, "你说的：“"+heard+"”").Grow(1).FontSize(fontBody).TextColor(muted).LineHeight(lineHeight)
		})
		switch {
		case playing:
			caption(c, "▶ 正在回放你的录音").FillWidth()
		case comparing:
			caption(c, "正在对比：先听原句，随后播放你的录音").FillWidth()
		}
	})
}

// shadowKey says that the learner pressed key to run a shadowing action that
// is enabled, unless a text field has the keyboard or the key is held down.
func shadowKey(c *ui.Context, key ui.Key, enabled bool) bool {
	return enabled && !c.FocusTakesText() && c.Shortcut(0, key) && !c.ShortcutRepeated()
}

// saidAction is a labelled result action that darkens while pressed, or while
// what it started is under way, so a click never looks like it did nothing.
func (a *app) saidAction(c *ui.Context, key, label, glyph string, active, disabled bool, run func()) {
	control := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).Height(heightControl).
		Padding(0, space3).Gap(space2).Radius(vibrantPillRadius()).TextColor(ink).Transition(colorTransition)
	switch {
	case active || control.Pressed():
		if vibrantOn {
			applyVibrantPrimary(control, control.Hovered(), control.Pressed())
		} else {
			control.Background(accent).TextColor(onAccent)
		}
	case vibrantOn:
		applyVibrantSecondary(control, control.Hovered(), control.Pressed())
	case control.Hovered():
		control.Background(pressed).TextColor(ink)
	default:
		control.Background(well)
	}
	pressFeedback(control, control.Pressed())
	control.Disabled(disabled).Children(func() {
		icon(c, glyph, 15)
		ui.Text(c, label).FontSize(fontSmall).SingleLine()
	}).OnClick(run)
}
