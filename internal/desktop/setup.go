package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// regionChoices are the answers to "where are you?", in the order they are
// offered, with the sentence that says what each one subscribes to.
var regionChoices = []struct{ id, name, hint string }{
	{regionChina, "国内", "订阅小宇宙上的推荐节目，在国内可直接访问。"},
	{regionGlobal, "国外", "订阅 YouTube 频道和 BBC Learning English 的推荐节目。"},
}

// setupOverlay is the first-run setup. It covers the window until the learner
// says which region they are in, which decides the recommended subscriptions.
func (a *app) setupOverlay(c *ui.Context) {
	if !a.needsSetup {
		return
	}
	ui.Overlay(c, func() {
		ui.Box(c.Key("setup")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Background(canvas).Center().Children(func() {
			ui.Column(c.Key("setup-card")).Width(560).Gap(space4).Children(func() {
				ui.Text(c, "欢迎使用 Earloop").FontSize(fontDisplay).Bold()
				note(c, "你在哪里使用？Earloop 会按所在地区订阅推荐的英语学习节目，之后可以在「设置 → 订阅更新」里更改。")
				for _, choice := range regionChoices {
					a.regionCard(c, choice.id, choice.name, choice.hint)
				}
			})
		})
	})
}

// regionCard is one answer of the setup: what it subscribes to, and the button
// that picks it.
func (a *app) regionCard(c *ui.Context, id, name, hint string) {
	panel(c.Key("region-" + id)).FillWidth().Children(func() {
		title(c, name)
		note(c, hint)
		note(c, "推荐节目："+recommendedNames(regionSubscriptions[id]))
		if button(c, "region-pick-"+id, "选择"+name, "check", primaryButton).Clicked() {
			a.chooseRegion(id)
		}
	})
}

func recommendedNames(shows []recommended) string {
	names := make([]string, len(shows))
	for i, show := range shows {
		names[i] = show.name
	}
	return strings.Join(names, "、")
}

// regionSettings lets the learner change the region after the setup.
func (a *app) regionSettings(c *ui.Context) {
	settingsSection(c, "推荐订阅", func() {
		names, selected := make([]string, len(regionChoices)), -1
		for i, choice := range regionChoices {
			names[i] = choice.name
			if choice.id == a.prefs.Region {
				selected = i
			}
		}
		settingBlock(c, "所在地区", "按地区订阅推荐节目。切换后会补订新地区的推荐节目，已有的订阅不会取消。", func() {
			if i := segmented(c, "region", names, selected); i >= 0 && regionChoices[i].id != a.prefs.Region {
				a.chooseRegion(regionChoices[i].id)
			}
		})
	})
}
