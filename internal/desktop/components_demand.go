package desktop

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"earloop/internal/tools"
)

// Components are fetched when a task needs them. A large one (a speech model,
// the offline translation model) asks first, with its real size: the learner
// may fetch it now or leave it, and goes on with what is already there.
// Settings can prepare them all ahead (preferences.PrepareAll).

// largeComponent is the size from which a download asks first.
const largeComponent int64 = 100 << 20

// errComponentDeferred is the answer of a learner who left a component for
// later.
var errComponentDeferred = errors.New("尚未下载所需组件（已暂缓）")

// componentAsk is a large component waiting for the learner's choice.
type componentAsk struct {
	label string
	size  int64
	// answers hear the choice: true to download.
	answers []func(bool)
}

// componentLabel names a component for the learner.
func componentLabel(name string) string {
	switch {
	case name == tools.TranslationModel:
		return "离线翻译模型"
	case name == tools.KokoroModel:
		return "离线朗读模型"
	case name == tools.PronunciationModel:
		return "口语发音模型"
	case name == tools.SherpaRuntime:
		return "朗读引擎"
	case name == tools.CrispASR:
		return "语音识别引擎"
	}
	if id, ok := strings.CutPrefix(name, "model:"); ok {
		return "语音识别模型 " + id
	}
	return name
}

// missingLarge lists the large components among names that are not on this
// machine, with their total size.
func (a *app) missingLarge(names []string) (labels []string, size int64) {
	manager := a.toolbox()
	for _, name := range names {
		if _, ok := manager.Find(name); ok {
			continue
		}
		if asset := manager.Assets[name]; asset.Size >= largeComponent {
			labels, size = append(labels, componentLabel(name)), size+asset.Size
		}
	}
	return labels, size
}

// consent is asked by a task on its own thread before it fetches the
// components it needs: it returns at once when none is large and missing, or
// when the learner has chosen to prepare everything, and else waits for the
// learner's answer.
func (a *app) consent(ctx context.Context, report func(string), names ...string) error {
	if a.prefsOf(ctx).PrepareAll {
		return nil
	}
	labels, size := a.missingLarge(names)
	if len(labels) == 0 {
		return nil
	}
	return a.consentDownload(ctx, report, strings.Join(labels, "、"), size)
}

// consentDownload asks before one download the toolbox does not manage, using
// the same question and wait as managed components.
func (a *app) consentDownload(ctx context.Context, report func(string), label string, size int64) error {
	report(fmt.Sprintf("等待确认下载%s（约 %s）", label, megabyteText(size)))
	if op := diagHookOpOf(ctx); op != "" {
		a.diagHookStep(op, diagHookStageWaitAsk, "waiting", "", diagHookDependencyText(label), "")
	}
	reply := make(chan bool, 1)
	a.post(func() { a.askComponent(label, size, func(ok bool) { reply <- ok }) })
	select {
	case ok := <-reply:
		if !ok {
			return errComponentDeferred
		}
		return nil
	case <-ctx.Done():
		a.post(func() { a.dropAsk(label) })
		return ctx.Err()
	}
}

// megabyteText is a size as the learner reads it.
func megabyteText(size int64) string {
	if size >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(size)/(1<<30))
	}
	return fmt.Sprintf("%d MB", size>>20)
}

// askComponent puts a component before the learner. A second task that needs
// the same one hears the same answer.
func (a *app) askComponent(label string, size int64, answer func(bool)) {
	if a.componentAsk != nil && a.componentAsk.label == label {
		a.componentAsk.answers = append(a.componentAsk.answers, answer)
		return
	}
	if a.componentAsk != nil {
		// One question at a time: the other is put off until this is answered.
		a.componentAsk.answers = append(a.componentAsk.answers, func(bool) { a.askComponent(label, size, answer) })
		return
	}
	a.componentAsk = &componentAsk{label: label, size: size, answers: []func(bool){answer}}
}

// answerComponent gives the learner's choice to everyone waiting on it.
func (a *app) answerComponent(ok bool) {
	ask := a.componentAsk
	if ask == nil {
		return
	}
	a.componentAsk = nil
	for _, answer := range ask.answers {
		answer(ok)
	}
}

// dropAsk forgets a question nobody waits on any more.
func (a *app) dropAsk(label string) {
	if a.componentAsk != nil && a.componentAsk.label == label && len(a.componentAsk.answers) <= 1 {
		a.componentAsk = nil
	}
}

// askOfflineModel asks to fetch the offline translation model, and goes on
// with then once it is there. A model that is there, or being fetched,
// needs no question.
func (a *app) askOfflineModel(then func()) {
	a.askOfflineModelAs(then, nil)
}

// askOfflineModelAs is askOfflineModel with cancel run when the model is
// refused or its download fails, instead of then.
func (a *app) askOfflineModelAs(then, cancel func()) {
	if _, ok := a.offlineModelPath(); ok {
		then()
		return
	}
	if !a.offlineRuntime() {
		a.reportError("请在「设置 → AI 与模型」配置字幕翻译模型。")
		if cancel != nil {
			cancel()
		}
		return
	}
	wait := func() {
		a.model.after = append(a.model.after, then)
		if cancel != nil {
			a.model.afterFail = append(a.model.afterFail, cancel)
		}
	}
	if a.model.running {
		wait()
		return
	}
	size := a.toolbox().Assets[tools.TranslationModel].Size
	a.askComponent(componentLabel(tools.TranslationModel), size, func(ok bool) {
		if !ok {
			if cancel != nil {
				cancel()
			}
			return
		}
		wait()
		a.downloadOfflineModel()
	})
}

// componentAskModal is the question of a large component: its name and real
// size, with the choice of fetching it now or leaving it.
func (a *app) componentAskModal(c *ui.Context) {
	ask := a.componentAsk
	if ask == nil {
		return
	}
	open := true
	appDialog(c.Key("component-ask"), &open, func() {
		ui.Column(c).Width(380).Gap(space4).Children(func() {
			ui.Text(c, "下载"+ask.label).FontSize(fontHeading).Bold()
			ui.Text(c, "约 "+megabyteText(ask.size)).FontSize(fontTitle).TextColor(muted)
			ui.Row(c).Gap(space2).Justify(ui.End).Children(func() {
				button(c, "component-defer", "稍后", "", secondaryButton).Height(heightLarge).OnClick(func() { a.answerComponent(false) })
				button(c, "component-download", "下载", "download", primaryButton).Height(heightLarge).AutoFocus().OnClick(func() { a.answerComponent(true) })
			})
		})
	}).Label("下载" + ask.label)
	if !open {
		a.answerComponent(false)
	}
}

// refreshComponents reads which components are on this machine, without
// fetching any.
func (a *app) refreshComponents() {
	s := &a.components
	if s.busy {
		return
	}
	s.steps = a.componentSteps()
	manager := a.toolbox()
	for i := range s.steps {
		_, s.steps[i].ready = manager.Find(s.steps[i].name)
	}
}

// prepareAhead fetches every component and the offline model now, when the
// learner asks to have them ready.
func (a *app) prepareAhead() {
	if a.components.busy {
		a.components.pendingAll = true
		if a.wantsOfflineModel() {
			a.components.pendingOffline = true
		}
		return
	}
	a.prepareComponents()
	if a.wantsOfflineModel() {
		a.downloadOfflineModel()
	}
}
