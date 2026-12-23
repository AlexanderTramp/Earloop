package desktop

import (
	"context"
	"errors"
	"fmt"

	"earloop/internal/dict"
	"earloop/internal/tools"
	"github.com/egoist/mygo/ui"
)

// dictPackState is the optional ECDICT extended dictionary download.
type dictPackState struct {
	running     bool
	done, total int64
	err         string
	cancel      context.CancelFunc
}

// extDictPath is the downloaded extended dictionary pack on this machine.
func (a *app) extDictPath() (string, bool) {
	return a.toolbox().Find(tools.ExtDict)
}

// loadDictionaryExtension makes an installed extended pack available in the
// background once the core dictionary is ready, so lookups never do disk I/O
// on the UI thread.
func (a *app) loadDictionaryExtension() {
	if dict.ExtensionReady() || a.lookup.dictExtAsk {
		return
	}
	a.lookup.dictExtAsk = true
	path, ok := a.extDictPath()
	if !ok {
		return
	}
	a.background(func() { _ = dict.LoadExtensionFile(path) }, func() {
		a.invalidatePracticeUnits()
	})
}

func (a *app) cancelExtDict() {
	if a.dictPack.cancel != nil {
		a.dictPack.cancel()
	}
}

// downloadExtDict fetches the extended pack in the background and loads it as
// soon as its checksum is verified, so the next lookup can use it.
func (a *app) downloadExtDict() {
	if a.dictPack.running || a.closed {
		return
	}
	if _, ok := a.extDictPath(); ok {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.dictPack.running, a.dictPack.err, a.dictPack.cancel = true, "", cancel
	a.dictPack.done, a.dictPack.total = 0, 0
	var last int64 = -1
	progress := func(stage string, done, total int64) {
		if done < 0 || total <= 0 {
			return
		}
		if percent := done * 100 / total; percent != last {
			last = percent
			a.post(func() { a.dictPack.done, a.dictPack.total = done, total })
		}
	}
	var err error
	a.background(func() {
		defer cancel()
		var path string
		path, err = a.ensureToolProgress(ctx, tools.ExtDict, progress)
		if err == nil {
			err = dict.LoadExtensionFile(path)
		}
	}, func() {
		a.dictPack.running, a.dictPack.cancel = false, nil
		if err != nil && !errors.Is(err, context.Canceled) {
			a.dictPack.err = err.Error()
			recordError(a.dataDir, "下载扩展词库失败："+err.Error())
		} else if err == nil {
			a.lookup.dictExtAsk = false
			a.invalidatePracticeUnits()
			a.notice = "扩展词库已下载。"
		}
	})
}

func (a *app) extDictStatus() string {
	switch {
	case a.dictPack.running && a.dictPack.total > 0:
		return fmt.Sprintf("正在下载 %d%%（%d / %d MB）", a.dictPack.done*100/a.dictPack.total, a.dictPack.done/1000000, a.dictPack.total/1000000)
	case a.dictPack.running:
		return "正在连接下载源…"
	case a.dictPack.err != "":
		return "下载失败：" + a.dictPack.err
	}
	if _, ok := a.extDictPath(); ok {
		return "已下载"
	}
	size := a.toolbox().Assets[tools.ExtDict].Size
	return fmt.Sprintf("未下载，约 %.1f MB", float64(size)/1e6)
}

// extDictRow is the extended dictionary row in 设置 → 学习与生词 → 查词. The
// missing-word card jumps here and scrolls this row into view.
func (a *app) extDictRow(c *ui.Context) {
	row := ui.Column(c.Key("ext-dict-row")).FillWidth()
	row.Children(func() {
		settingRow(c, "扩展词库", a.extDictStatus(), func() {
			if _, installed := a.extDictPath(); installed {
				return
			}
			label := "立即下载"
			if a.dictPack.err != "" {
				label = "重试"
			}
			if button(c, "download-ext-dict", label, "download", secondaryButton).Disabled(a.dictPack.running).Clicked() {
				a.downloadExtDict()
			}
		})
	})
	if a.settingsReveal == "ext-dict" {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter})
		a.settingsReveal = ""
	}
}
