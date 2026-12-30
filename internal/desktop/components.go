package desktop

import (
	"context"
	"strings"
	"time"

	"earloop/internal/tools"
	"earloop/internal/transcribe"
	"github.com/egoist/mygo/ui"
)

type learningComponent struct {
	name, label, hint string
	status            string
	source            string
	ready             bool
	queued            bool
	fraction          float32
	err               error
	// cancel stops only this component's install when the settings or task
	// centre offers it.
	cancel func()
}

// componentSetup completes installation before automatic imports begin. A
// failed download leaves the app usable for browsing, and can be retried.
type componentSetup struct {
	steps   []learningComponent
	visible bool
	busy    bool
	full    bool
	cancel  context.CancelFunc
	after   func()
	// pendingAll is a full preparation asked for while another one runs, so
	// the two never download at once and the full request is not lost.
	pendingAll     bool
	pendingOffline bool
}

func (s componentSetup) missing() []string {
	var names []string
	for _, step := range s.steps {
		if !step.ready {
			names = append(names, step.label)
		}
	}
	return names
}

// videoDownloadHint says what the downloader is for: the sources it serves
// follow the learner's region, as the recommended shows do.
func videoDownloadHint(region string) string {
	if region == regionChina {
		return "下载节目中的音频与视频"
	}
	return "下载 YouTube 和 BBC 视频"
}

func learningComponents(model, region string) []learningComponent {
	model = normalizeASRModel(model)
	steps := []learningComponent{
		{name: tools.FFmpeg, label: "媒体处理", hint: "播放兼容与音频转换"},
		{name: tools.CrispASR, label: "语音识别", hint: "在本机将音频转成字幕"},
		{name: "model:" + model, label: "英语识别模型", hint: "Whisper " + model},
		{name: tools.YtDlp, label: "视频下载", hint: videoDownloadHint(region)},
		{name: tools.KokoroModel, label: "离线朗读模型", hint: "在本机合成语音"},
		{name: tools.PronunciationModel, label: "口语发音模型", hint: "在本机做音素级发音评分"},
	}
	if _, bundled := bundledSherpaPath(); !bundled {
		steps = append(steps, learningComponent{name: tools.SherpaRuntime, label: "朗读引擎", hint: "离线运行朗读模型"})
	}
	return steps
}

// componentSteps are the learning components this build can install here:
// steps that have no asset on this platform are left out so preparation can
// finish and the settings list stays truthful.
func (a *app) componentSteps() []learningComponent {
	steps := learningComponents(a.prefs.Model, a.prefs.Region)
	manager := a.toolbox()
	whisperX := transcribe.FindWhisperX() != ""
	known := make([]learningComponent, 0, len(steps))
	for _, step := range steps {
		if whisperX && (step.name == tools.CrispASR || strings.HasPrefix(step.name, "model:")) {
			continue
		}
		if _, ok := manager.Assets[step.name]; !ok {
			continue
		}
		known = append(known, step)
	}
	return known
}

// prepareComponents also runs on upgrade, so missing components are repaired.
// It checks existing copies first; retry never downloads a completed step.
func (a *app) prepareComponents() {
	a.startComponents(func(step learningComponent, ready bool) bool { return !ready }, true)
}

// prepareNarrationComponents prepares only the local narration model and
// runtime when they are missing. Startup uses it so the default offline
// narration works without fetching the other learning components.
func (a *app) prepareNarrationComponents() {
	a.startComponents(func(step learningComponent, ready bool) bool {
		if ready {
			return false
		}
		return step.name == tools.KokoroModel || step.name == tools.SherpaRuntime
	}, false)
}

// preparePronunciationComponents fetches the offline ONNX phoneme model and
// runtime when the learner downloads it from settings or the shadowing card.
func (a *app) preparePronunciationComponents() {
	a.startComponents(func(step learningComponent, ready bool) bool {
		if ready {
			return false
		}
		return step.name == tools.PronunciationModel || step.name == tools.SherpaRuntime
	}, false)
}

// prepareStartupComponents prepares everything when the learner chose to
// prepare ahead, and otherwise only the missing local narration components in
// the background.
func (a *app) prepareStartupComponents() {
	if a.prefs.PrepareAll {
		a.prepareAhead()
		return
	}
	a.prepareNarrationComponents()
}

// retryComponent prepares one failed component again without fetching the
// other missing ones.
func (a *app) retryComponent(name string) {
	a.startComponents(func(step learningComponent, ready bool) bool {
		return !ready && step.name == name
	}, false)
}

// dismissComponentError clears the failure kept for one component.
func (a *app) dismissComponentError(name string) {
	for i := range a.components.steps {
		step := &a.components.steps[i]
		if step.name == name && !step.ready {
			step.err, step.status, step.source, step.fraction, step.queued = nil, "", "", 0, false
		}
	}
}

// startComponents runs one preparation pass for the selected missing steps.
// A full pass requested while another pass runs waits for it to finish instead
// of starting a second download or losing the settings state.
func (a *app) startComponents(choose func(learningComponent, bool) bool, full bool) {
	s := &a.components
	if a.closed {
		return
	}
	if s.busy {
		if full && !s.full {
			s.pendingAll = true
		}
		return
	}
	s.pendingAll, s.pendingOffline, s.full = false, false, full
	previous := make(map[string]learningComponent, len(s.steps))
	for _, step := range s.steps {
		previous[step.name] = step
	}
	steps := a.componentSteps()
	manager := a.toolbox()
	queued := 0
	for i := range steps {
		if prev, ok := previous[steps[i].name]; ok {
			steps[i].err = prev.err
			steps[i].status, steps[i].source, steps[i].fraction = prev.status, prev.source, prev.fraction
		}
		_, ready := manager.Find(steps[i].name)
		steps[i].ready = ready
		steps[i].queued = false
		steps[i].cancel = nil
		if ready {
			steps[i].err, steps[i].status, steps[i].source, steps[i].fraction = nil, "", "", 0
			continue
		}
		if choose(steps[i], ready) {
			steps[i].err, steps[i].status, steps[i].source, steps[i].fraction = nil, "", "", 0
			steps[i].queued = true
			queued++
		}
	}
	// The worker reads its own copy while UI callbacks update s.steps.
	run := append([]learningComponent(nil), steps...)
	s.steps = append([]learningComponent(nil), steps...)
	if queued == 0 {
		s.full = false
		if full {
			if after := s.after; after != nil {
				s.after = nil
				after()
			}
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.busy, s.cancel = true, cancel
	stepContexts := make([]context.Context, len(run))
	for i := range run {
		if !run[i].queued {
			continue
		}
		stepCtx, stepCancel := context.WithCancel(ctx)
		stepContexts[i] = stepCtx
		run[i].cancel = stepCancel
		s.steps[i].cancel = stepCancel
	}
	a.background(func() {
		defer cancel()
		for i, step := range run {
			if ctx.Err() != nil {
				return
			}
			if !step.queued || step.ready {
				continue
			}
			stepCtx := stepContexts[i]
			if stepCtx.Err() != nil {
				a.post(func() {
					st := &s.steps[i]
					st.queued, st.err, st.status, st.source, st.fraction = false, nil, "", "", 0
				})
				continue
			}
			a.post(func() { s.steps[i].status = "正在准备…" })
			var last time.Time
			lastLabel := ""
			var meter downloadMeter
			_, err := a.ensureToolProgress(stepCtx, step.name, func(label string, done, total int64) {
				if label == lastLabel && time.Since(last) < 120*time.Millisecond && done != total {
					return
				}
				last = time.Now()
				lastLabel = label
				status := label
				fraction := float32(0)
				if done < 0 {
					meter = downloadMeter{}
				} else {
					status = meter.text(done, total, time.Now())
					if total > 0 {
						fraction = min(float32(done)/float32(total), 1)
					}
				}
				a.post(func() {
					s.steps[i].status, s.steps[i].fraction = status, fraction
					if strings.HasPrefix(label, "下载源：") {
						s.steps[i].source = label
					}
				})
			})
			if stepCtx.Err() != nil {
				a.post(func() {
					st := &s.steps[i]
					st.queued, st.err, st.status, st.source, st.fraction = false, nil, "", "", 0
				})
				continue
			}
			a.post(func() {
				st := &s.steps[i]
				st.ready, st.err = err == nil, err
				st.queued, st.cancel = false, nil
				if err == nil {
					st.status, st.source, st.fraction = "", "", 0
				} else {
					recordError(a.dataDir, "学习组件准备失败："+err.Error())
				}
			})
		}
	}, func() {
		for i := range s.steps {
			if s.steps[i].cancel != nil {
				s.steps[i].cancel()
			}
		}
		s.busy, s.cancel, s.full = false, nil, false
		for i := range s.steps {
			s.steps[i].queued, s.steps[i].cancel = false, nil
		}
		if a.closed {
			return
		}
		if s.pendingAll {
			s.pendingAll = false
			offline := s.pendingOffline
			s.pendingOffline = false
			if offline {
				a.prepareAhead()
			} else {
				a.prepareComponents()
			}
			return
		}
		// Only a full pass gates what waits for the components; a startup
		// narration preparation never blocks what runs after setup.
		if !full || len(s.missing()) > 0 {
			return
		}
		s.visible = false
		if after := s.after; after != nil {
			s.after = nil
			after()
		}
	})
}

// missingExcluding lists the missing components except the named one.
func (s componentSetup) missingExcluding(name string) []string {
	var names []string
	for _, step := range s.steps {
		if !step.ready && step.name != name {
			names = append(names, step.label)
		}
	}
	return names
}

func (a *app) componentRows(c *ui.Context) {
	for _, step := range a.components.steps {
		if step.name == tools.KokoroModel {
			continue
		}
		settingsRaw(c, func() { a.componentRow(c, step) })
	}
}

// componentRow shows one learning component with its status and progress.
func (a *app) componentRow(c *ui.Context, step learningComponent) {
	ui.Column(c.Key("component-" + step.name)).FillWidth().Children(func() {
		status := "等待下载"
		switch {
		case step.ready:
			status = "已就绪"
		case step.err != nil:
			status = "准备失败"
		case step.status != "":
			status = step.status
		}
		settingLine(c).Children(func() {
			ui.Column(c).Grow(1).Basis(0).Children(func() { settingLabel(c, step.label, "") })
			if !step.ready && step.err == nil && step.status != "" && a.components.busy {
				ui.Spinner(c)
			}
			note(c, status)
		})
		if step.err != nil || (!step.ready && step.fraction > 0) {
			ui.Column(c).FillWidth().Padding(0, space4, space2, space4).Children(func() {
				if step.err != nil {
					note(c, step.err.Error()).FillWidth().MaxLines(3)
				} else {
					progressBar(c, step.fraction)
				}
			})
		}
	})
}

func (a *app) componentSettings(c *ui.Context) {
	if len(a.components.steps) == 0 {
		return
	}
	settingsSection(c, "学习组件", func() {
		if settingCheck(c, "prepare-all", "提前准备全部组件", &a.prefs.PrepareAll) {
			a.savePreferences()
			if a.prefs.PrepareAll {
				a.prepareAhead()
			}
		}
		a.componentRows(c)
		if a.components.busy {
			settingsNote(c, "正在准备组件。")
			return
		}
		if missing := a.components.missingExcluding(tools.KokoroModel); len(missing) > 0 {
			settingsItem(c, func() {
				note(c, "尚未就绪："+strings.Join(missing, "、"))
				if button(c, "prepare-components", "准备学习组件", "download", primaryButton).Clicked() {
					a.prepareComponents()
				}
			})
		}
	})
}
