package desktop

import "github.com/egoist/mygo/ui"

// 设置页由左侧的分类导航和右侧的表单组成：表单按小节分组，每个小节是一张卡片，
// 卡片里的设置项之间用细线隔开；每一项左边是名称和说明，右边是控件，开关用复选框，
// 互斥选项用分段控件。

// settingsCardRows 记录当前小节卡片里已经画了几项：第一项之后的每一项在顶部画
// 一条分隔线。界面在一个线程上依次绘制，所以用包级变量即可；不在卡片里（-1）
// 时，设置项保持原样，不加内边距和分隔线。
var settingsCardRows = -1

// settingsNav 渲染设置页左侧的分类导航。
func (a *app) settingsNav(c *ui.Context) {
	ui.Column(c).Width(settingsNavWidth).Gap(space1).Children(func() {
		for _, tab := range settingsTabs {
			active := a.settingsTab == tab.value
			if navItem(c, "settings-"+tab.name, tab.name, active, func() { sidebarIcon(c, tab.icon) }).Clicked() {
				a.openSettings(tab.value)
			}
		}
	})
}

// settingsSection 渲染一个小节：标题在上，其下是装着各设置项的卡片。
func settingsSection(c *ui.Context, heading string, rows func()) {
	ui.Column(c).FillWidth().Gap(space3).Children(func() {
		ui.Text(c, heading).FontSize(fontSmall).Bold().TextColor(muted)
		ui.Column(c).FillWidth().Background(surface).Border(1, line).Radius(radiusCard).Children(func() {
			settingsCardRows = 0
			defer func() { settingsCardRows = -1 }()
			rows()
		})
	})
}

// settingsItem 渲染卡片里的一项：带内边距，并在上一项之后画分隔线。不在卡片里时
// 原样渲染 body，所以设置项可以在卡片以外复用。
func settingsItem(c *ui.Context, body func()) {
	if settingsCardRows < 0 {
		body()
		return
	}
	if settingsCardRows > 0 {
		divider(c)
	}
	settingsCardRows++
	ui.Column(c).FillWidth().Padding(space3, space4).Gap(space2).Children(body)
}

// settingsNote 在卡片里渲染一行说明文字，作为独立的一项。
func settingsNote(c *ui.Context, text string) {
	settingsItem(c, func() { note(c, text) })
}

// settingLabel 渲染设置项的名称和说明：同一段文字，说明紧跟在名称后面，放得下就
// 是一行，放不下才自然换行，不再把名称和说明拆成上下两行。
func settingLabel(c *ui.Context, label, hint string) {
	spans := []ui.Span{{Text: label, Size: fontBody}}
	if hint != "" {
		spans = append(spans, ui.Span{Text: "  " + hint, Size: fontSmall, Color: muted})
	}
	ui.RichText(c, spans...).FillWidth().FontSize(fontBody).LineHeight(lineHeight)
}

// stackedSettingLabel 是学习与生词页保留的旧样式：名称一行，说明在它下面另起一行。
func stackedSettingLabel(c *ui.Context, label, hint string) {
	ui.Text(c, label).FontSize(fontBody)
	if hint != "" {
		note(c, hint)
	}
}

// stackedSettingRow 是学习与生词页的 settingRow：名称和说明上下两行，控件靠右。
func stackedSettingRow(c *ui.Context, label, hint string, control func()) {
	settingsItem(c, func() {
		ui.Row(c).FillWidth().Gap(space4).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(space1).Children(func() { stackedSettingLabel(c, label, hint) })
			control()
		})
	})
}

// stackedSettingCheck 是学习与生词页的 settingCheck：说明在开关下面，缩进到文字下。
func stackedSettingCheck(c *ui.Context, key, label, hint string, on *bool) bool {
	changed := false
	settingsItem(c, func() {
		ui.Column(c).FillWidth().Gap(space1).Children(func() {
			changed = ui.Checkbox(c.Key(key), on, label).Changed()
			if hint != "" {
				note(c, hint).Padding(0, 0, 0, space5)
			}
		})
	})
	return changed
}

// settingRow 渲染一个设置项：名称和说明在左，控件靠右。
func settingRow(c *ui.Context, label, hint string, control func()) {
	settingsItem(c, func() {
		ui.Row(c).FillWidth().Gap(space4).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(space1).Children(func() { settingLabel(c, label, hint) })
			control()
		})
	})
}

// settingBlock 渲染控件较宽的设置项：控件放在名称和说明下面。
func settingBlock(c *ui.Context, label, hint string, control func()) {
	settingsItem(c, func() {
		ui.Column(c).FillWidth().Gap(space2).Children(func() {
			ui.Column(c).FillWidth().Gap(space1).Children(func() { settingLabel(c, label, hint) })
			control()
		})
	})
}

// settingCheck 渲染一个立即生效的开关设置项：名称和说明在左，开关靠右。开关状态
// 改变时返回 true。
func settingCheck(c *ui.Context, key, label, hint string, on *bool) bool {
	changed := false
	settingRow(c, label, hint, func() {
		changed = ui.Switch(c.Key(key), on).Label(label).Changed()
	})
	return changed
}

// keySwitchSetting 渲染听写按键声的选择：一个菜单，列出各轴体的录音，选中时试听。
func (a *app) keySwitchSetting(c *ui.Context) {
	stackedSettingRow(c, "按键声", "听写时每敲一个字母响一声，录音来自真实键盘的各种轴体；空格键用它自己的声音。", func() {
		button(c, "key-switch", keySwitchName(a.keySwitchChoice()), "", secondaryButton).Height(heightLarge).Label("按键声").PopoverMenuButton(func(m *ui.Menu) {
			choose := func(id string) {
				a.prefs.KeySwitch = id
				a.savePreferences()
				a.typingClick(false)
			}
			if m.Item("关闭").Radio(a.keySwitchChoice() == keySwitchOff).Chosen() {
				choose(keySwitchOff)
			}
			for _, sw := range keySwitches {
				if m.Item(sw.family + " · " + sw.name).Radio(a.keySwitchChoice() == sw.id).Chosen() {
					choose(sw.id)
				}
			}
		})
	})
}
