package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func (a *app) translationProgress(c *ui.Context, episodeID string) {
	if !a.translating(episodeID) {
		return
	}
	label, fraction := "等待翻译", -1.0
	if a.waitingForOfflineModel() {
		label = "正在下载离线翻译模型"
		if a.model.total > 0 {
			label = fmt.Sprintf("正在下载离线翻译模型 · %d%%", a.model.done*100/a.model.total)
			fraction = float64(a.model.done) / float64(a.model.total)
		}
	}
	if a.tr.running && a.tr.episode == episodeID {
		if a.tr.loading {
			label = "正在加载离线翻译模型"
		} else {
			label = fmt.Sprintf("正在翻译 · %d / %d 句", a.tr.done, a.tr.total)
			fraction = float64(a.tr.done) / float64(max(a.tr.total, 1))
		}
	}
	if a.reduceMotion && fraction < 0 {
		fraction = 0
	}
	ui.Box(c.Key("translation-progress")).FillWidth().Shrink(0).Transition(practiceSwap).Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			caption(c, label).SingleLine()
			ui.Progress(c, fraction).Grow(1).Label("字幕翻译进度")
		})
	})
}
