package desktop

import (
	"context"
	"errors"
	"fmt"

	"earloop/internal/providers"
	"earloop/internal/tools"
	"earloop/internal/translate"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 离线翻译的推理引擎随应用安装，模型（约 1.1 GB）太大，不放进安装包：应用启动后
// 在后台下载一次，之后本机已有就不再下载。

// modelDownload is the state of the offline translation model's download.
type modelDownload struct {
	running     bool
	done, total int64
	// err is why the last download failed; empty when it did not.
	err string
	// cancel stops a running download.
	cancel context.CancelFunc
	// after are what waits for the model: they run once it is there, and are
	// dropped when it is not. afterFail clears pending state when it is not.
	after     []func()
	afterFail []func()
	// Tests replace the download and the check for the shipped runtime.
	fetch      func(ctx context.Context, progress tools.Progress) error
	hasRuntime func() bool
}

// offlineRuntime reports whether this build ships the offline inference
// runtime. Development builds and builds without it have nothing to download a
// model for.
func (a *app) offlineRuntime() bool {
	if hook := a.model.hasRuntime; hook != nil {
		return hook()
	}
	resources, err := mygo.App.Path(mygo.PathResources)
	return err == nil && translate.HasRuntime(resources)
}

// offlineModelPath is the model on this machine: the downloaded one, or the one
// that older installers carried inside the app.
func (a *app) offlineModelPath() (string, bool) {
	if path, ok := a.toolbox().Find(tools.TranslationModel); ok {
		return path, true
	}
	if resources, err := mygo.App.Path(mygo.PathResources); err == nil {
		return translate.BundledModel(resources)
	}
	return "", false
}

// offlineTranslationRef is a task choice, not a provider/model reference.
// It must not be inherited by tasks that need a general-purpose model.
const offlineTranslationRef = "earloop:offline-translation"

func (a *app) prefersOfflineTranslation() bool {
	return a.prov.settings.Tasks[providers.TaskTranslate] == offlineTranslationRef
}

const offlineTranslationName = "离线翻译模型"

func (a *app) offlineAssignmentStatus() string {
	if !a.offlineRuntime() {
		return "当前版本不可用"
	}
	if _, ok := a.offlineModelPath(); ok {
		return "已下载"
	}
	return "未下载"
}

// hasTranslationProvider reports whether translation will use a remote model.
func (a *app) hasTranslationProvider() bool {
	if a.prefersOfflineTranslation() {
		return false
	}
	if a.fakeTranslator != nil {
		return true
	}
	_, _, err := a.prov.settings.Resolve(providers.TaskTranslate)
	return err == nil
}

// wantsOfflineModel reports whether the app would translate offline, and that
// needs a model it does not have yet.
func (a *app) wantsOfflineModel() bool {
	if _, ok := a.offlineModelPath(); ok || a.hasTranslationProvider() {
		return false
	}
	return a.offlineRuntime()
}

// waitingForOfflineModel reports whether translations are held back until the
// model has been downloaded.
func (a *app) waitingForOfflineModel() bool {
	return a.model.running && !a.hasTranslationProvider()
}

// downloadOfflineModel fetches the model in the background. It does nothing
// when the model is there or being fetched. Translations queued meanwhile
// start once it arrives, or report why they cannot when it fails.
func (a *app) downloadOfflineModel() {
	if a.model.running || a.closed {
		return
	}
	if _, ok := a.offlineModelPath(); ok {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.model.running, a.model.err, a.model.cancel = true, "", cancel
	a.model.done, a.model.total = 0, 0
	fetch := a.model.fetch
	if fetch == nil {
		fetch = func(ctx context.Context, progress tools.Progress) error {
			_, err := a.ensureToolProgress(ctx, tools.TranslationModel, progress)
			return err
		}
	}
	var last int64 = -1
	progress := func(stage string, done, total int64) {
		if done < 0 || total <= 0 {
			return
		}
		// One redraw per percent is enough for a download of this size.
		if percent := done * 100 / total; percent != last {
			last = percent
			a.post(func() { a.model.done, a.model.total = done, total })
		}
	}
	var err error
	a.background(func() {
		defer cancel()
		err = fetch(ctx, progress)
	}, func() {
		a.model.running, a.model.cancel = false, nil
		if err != nil && !errors.Is(err, context.Canceled) {
			a.model.err = err.Error()
			recordError(a.dataDir, "下载离线翻译模型失败："+err.Error())
		}
		after, afterFail := a.model.after, a.model.afterFail
		a.model.after, a.model.afterFail = nil, nil
		if err == nil {
			for _, then := range after {
				then()
			}
		} else {
			for _, cancel := range afterFail {
				cancel()
			}
		}
		a.translateNext()
	})
}

// cancelOfflineModel stops a running download, as when the app closes.
func (a *app) cancelOfflineModel() {
	if a.model.cancel != nil {
		a.model.cancel()
	}
}

// offlineModelMissing is what a translation says when it needs the model and
// there is none.
func (a *app) offlineModelMissing(setup error) string {
	if !a.offlineRuntime() {
		return setup.Error()
	}
	msg := "离线翻译的模型还没有下载好。可以在「设置 → 转写与工具」下载（约 1.1 GB），或在「设置 → AI 服务」选一个翻译模型。"
	if a.model.err != "" {
		msg += "上次下载失败：" + a.model.err
	}
	return msg
}

// offlineModelStatus is the line shown for the model in the settings.
func (a *app) offlineModelStatus() string {
	switch {
	case a.model.running && a.model.total > 0:
		return fmt.Sprintf("正在下载 %d%%（%d / %d MB）", a.model.done*100/a.model.total, a.model.done/1000000, a.model.total/1000000)
	case a.model.running:
		return "正在连接下载源…"
	case a.model.err != "":
		return "下载失败：" + a.model.err
	}
	if _, ok := a.offlineModelPath(); ok {
		return "已下载"
	}
	if !a.offlineRuntime() {
		return "此版本不含离线翻译引擎"
	}
	size := a.toolbox().Assets[tools.TranslationModel].Size
	if a.hasTranslationProvider() {
		return fmt.Sprintf("未下载，约 %.1f GB；已配置 AI 翻译模型，暂时用不到", float64(size)/1e9)
	}
	return fmt.Sprintf("未下载，约 %.1f GB；需要时会先询问", float64(size)/1e9)
}

// offlineModelRow shows whether the offline translation model is on this
// machine, and lets the learner fetch it now or try again.
func (a *app) offlineModelRow(c *ui.Context) {
	if !a.offlineRuntime() {
		return
	}
	settingRow(c, "离线翻译模型", a.offlineModelStatus(), func() {
		if _, installed := a.offlineModelPath(); installed {
			return
		}
		label := "立即下载"
		if a.model.err != "" {
			label = "重试"
		}
		if button(c, "download-offline-model", label, "download", secondaryButton).Disabled(a.model.running).Clicked() {
			a.downloadOfflineModel()
		}
	})
}
