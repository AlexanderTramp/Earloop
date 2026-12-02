package desktop

import "github.com/egoist/mygo/ui"

// 设置页由左侧的分类导航和右侧的表单组成：表单按小节分组，每一项左边是名称
// 和说明，右边是控件；开关用复选框，互斥选项用分段控件。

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

// settingsSection 渲染一个小节：标题在上，其下是各设置项。
func settingsSection(c *ui.Context, heading string, rows func()) {
	ui.Column(c).FillWidth().Gap(space4).Children(func() {
		title(c, heading)
		rows()
	})
}

// settingLabel 渲染设置项左侧的名称和说明。
func settingLabel(c *ui.Context, label, hint string) {
	ui.Text(c, label).FontSize(fontBody)
	if hint != "" {
		note(c, hint)
	}
}

// settingRow 渲染一个设置项：名称和说明在左，控件靠右。
func settingRow(c *ui.Context, label, hint string, control func()) {
	ui.Row(c).FillWidth().Gap(space4).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(space1).Children(func() { settingLabel(c, label, hint) })
		control()
	})
}

// settingBlock 渲染控件较宽的设置项：控件放在名称和说明下面。
func settingBlock(c *ui.Context, label, hint string, control func()) {
	ui.Column(c).FillWidth().Gap(space2).Children(func() {
		ui.Column(c).FillWidth().Gap(space1).Children(func() { settingLabel(c, label, hint) })
		control()
	})
}

// settingCheck 渲染一个开关设置项，选中状态改变时返回 true。
func settingCheck(c *ui.Context, key, label, hint string, on *bool) bool {
	changed := false
	ui.Column(c).FillWidth().Gap(space1).Children(func() {
		changed = ui.Checkbox(c.Key(key), on, label).Changed()
		if hint != "" {
			note(c, hint).Padding(0, 0, 0, space5)
		}
	})
	return changed
}

// keySwitchSetting 渲染听写按键声的选择：一个菜单，列出各轴体的录音，选中时试听。
func (a *app) keySwitchSetting(c *ui.Context) {
	settingRow(c, "按键声", "听写时每敲一个字母响一声，录音来自真实键盘的各种轴体；空格键用它自己的声音。", func() {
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
