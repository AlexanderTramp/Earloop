package desktop

import (
	"context"
	"strings"
	"time"

	"earloop/internal/tools"
	"github.com/egoist/mygo/ui"
)

type learningComponent struct {
	name, label, hint string
	status            string
	source            string
	ready             bool
	fraction          float32
	err               error
}

// componentSetup completes installation before automatic imports begin. A
// failed download leaves the app usable for browsing, and can be retried.
type componentSetup struct {
	steps   []learningComponent
	visible bool
	busy    bool
	cancel  context.CancelFunc
	after   func()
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
	if model == "" {
		model = defaultPreferences.Model
	}
	return []learningComponent{
		{name: tools.FFmpeg, label: "媒体处理", hint: "播放兼容与音频转换"},
		{name: tools.CrispASR, label: "语音识别", hint: "在本机将音频转成字幕"},
		{name: "model:" + model, label: "英语识别模型", hint: "Whisper " + model},
		{name: tools.YtDlp, label: "视频下载", hint: videoDownloadHint(region)},
	}
}

// prepareComponents also runs on upgrade, so missing components are repaired.
// It checks existing copies first; retry never downloads a completed step.
func (a *app) prepareComponents() {
	s := &a.components
	s.visible = true
	if s.busy || a.closed {
		return
	}
	s.steps = learningComponents(a.prefs.Model, a.prefs.Region)
	manager := a.toolbox()
	for i := range s.steps {
		_, s.steps[i].ready = manager.Find(s.steps[i].name)
	}
	steps := append([]learningComponent(nil), s.steps...)
	ctx, cancel := context.WithCancel(context.Background())
	s.busy, s.cancel = true, cancel
	a.background(func() {
		defer cancel()
		for i, step := range steps {
			if ctx.Err() != nil {
				return
			}
			if step.ready {
				continue
			}
			a.post(func() { s.steps[i].status = "正在准备…" })
			var last time.Time
			var meter downloadMeter
			_, err := a.ensureToolProgress(ctx, step.name, func(label string, done, total int64) {
				if done >= 0 && time.Since(last) < 120*time.Millisecond && done != total {
					return
				}
				last = time.Now()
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
			a.post(func() {
				s.steps[i].ready, s.steps[i].err = err == nil, err
				if err != nil {
					recordError(a.dataDir, "学习组件准备失败："+err.Error())
				}
			})
		}
	}, func() {
		s.busy, s.cancel = false, nil
		if len(s.missing()) > 0 {
			return
		}
		s.visible = false
		if after := s.after; after != nil {
			s.after = nil
			after()
		}
	})
}

func (a *app) componentSetupOverlay(c *ui.Context) {
	if !a.components.visible || a.needsSetup {
		return
	}
	ui.Overlay(c, func() {
		ui.Box(c.Key("component-setup")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Background(canvas).Center().Children(func() {
			ui.Column(c).Width(560).Gap(space4).Children(func() {
				ui.Text(c, "准备学习组件").FontSize(fontDisplay).Bold()
				note(c, "下载播放、视频下载和本机转写所需的组件。只需准备一次，已安装的会自动跳过；准备完成后再下载推荐节目的最新一集。")
				a.componentRows(c)
				ui.Row(c).Gap(space2).Children(func() {
					if !a.components.busy {
						if button(c, "retry-components", "重试未完成的组件", "download", primaryButton).Clicked() {
							a.prepareComponents()
						}
					}
					if button(c, "browse-during-setup", "先浏览已有内容", "", secondaryButton).Clicked() {
						a.components.visible = false
					}
				})
				caption(c, "可在「设置 → 转写与工具」查看进度或重新准备。关闭应用后，下次启动会继续准备未完成的组件。")
			})
		})
	})
}

func (a *app) componentRows(c *ui.Context) {
	for _, step := range a.components.steps {
		settingsItem(c, func() { a.componentRow(c, step) })
	}
}

// componentRow shows one learning component with its status and progress.
func (a *app) componentRow(c *ui.Context, step learningComponent) {
	ui.Column(c.Key("component-" + step.name)).FillWidth().Gap(space2).Children(func() {
		status := "等待下载"
		switch {
		case step.ready:
			status = "已就绪"
		case step.err != nil:
			status = "准备失败"
		case step.status != "":
			status = step.status
		}
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(space1).Children(func() {
				ui.Text(c, step.label).FontSize(fontBody).Bold()
				caption(c, step.hint)
				if step.source != "" && !step.ready {
					caption(c, step.source)
				}
			})
			if !step.ready && step.err == nil && step.status != "" && a.components.busy {
				ui.Spinner(c)
			}
			caption(c, status)
		})
		if step.err != nil {
			ui.Text(c, step.err.Error()).FillWidth().FontSize(fontCaption).TextColor(muted).MaxLines(3)
		} else if !step.ready && step.fraction > 0 {
			progressBar(c, step.fraction)
		}
	})
}

func (a *app) componentSettings(c *ui.Context) {
	if len(a.components.steps) == 0 {
		return
	}
	settingsSection(c, "学习组件", func() {
		a.componentRows(c)
		if a.components.busy {
			settingsNote(c, "正在准备，完成后即可添加素材。")
			return
		}
		if missing := a.components.missing(); len(missing) > 0 {
			settingsItem(c, func() {
				note(c, "尚未就绪："+strings.Join(missing, "、"))
				if button(c, "prepare-components", "准备学习组件", "download", primaryButton).Clicked() {
					a.prepareComponents()
				}
			})
		}
	})
}
