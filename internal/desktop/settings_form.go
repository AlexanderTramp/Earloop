package desktop

import "github.com/egoist/mygo/ui"

// 设置页由左侧的分类导航和右侧的表单组成：表单按小节分组，每个小节是一张卡片，
// 卡片里的设置项之间用细线隔开；每一项左边是名称，右边是控件，开关用复选框，
// 互斥选项用分段控件。

// settingsCardRows 记录当前小节卡片里已经画了几项：第一项之后的每一项在顶部画
// 一条分隔线。界面在一个线程上依次绘制，所以用包级变量即可；不在卡片里（-1）
// 时，设置项保持原样，不加内边距和分隔线。
var settingsCardRows = -1

// settingsNav 渲染设置页顶部的分类标签：一行可换行的标签，选中项用品牌色底和描边，
// 不再占用第二列左侧导航。
func (a *app) settingsNav(c *ui.Context) {
	ui.Row(c.Key("settings-tabs")).FillWidth().Wrap().Gap(space1).Children(func() {
		for _, tab := range settingsTabs {
			active := a.settingsTab == tab.value
			b := ui.ButtonBase(c.Key("settings-"+tab.name)).Label(tab.name).Height(heightControl).Padding(0, space3).Gap(space2).Radius(radiusControl).Border(1, ui.Transparent).TextColor(muted)
			if active {
				selectedStyle(b).TextColor(ink)
			} else if b.Hovered() {
				b.Background(well).TextColor(ink)
			}
			hue := muted
			if active {
				hue = accent
			}
			b.Children(func() {
				ui.Icon(c, icons[tab.icon]).Size(15, 15).TextColor(hue)
				ui.Text(c, tab.name).FontSize(fontSmall).Bold().SingleLine()
			})
			if b.Clicked() {
				a.openSettings(tab.value)
			}
		}
	})
}

// settingsSection 渲染一个小节：标题在上，其下是装着各设置项的卡片。
func settingsSection(c *ui.Context, heading string, rows func()) {
	settingsSectionWith(c, heading, nil, rows)
}

// settingsSectionWith 与 settingsSection 相同，标题右侧可放控件（如“获取模型”）。
func settingsSectionWith(c *ui.Context, heading string, trailing, rows func()) {
	ui.Column(c).FillWidth().Gap(space3).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, heading).FontSize(fontSmall).Bold().TextColor(muted)
			if trailing != nil {
				ui.Box(c).Grow(1)
				trailing()
			}
		})
		softCard(ui.Column(c).FillWidth().Radius(radiusCard).Clip()).Children(func() {
			settingsCardRows = 0
			defer func() { settingsCardRows = -1 }()
			rows()
		})
	})
}

// settingsItem 渲染卡片里的一项：带内边距，并在上一项之后画缩进分隔线。不在卡片里时
// 原样渲染 body，所以设置项可以在卡片以外复用。
func settingsItem(c *ui.Context, body func()) {
	if settingsCardRows < 0 {
		body()
		return
	}
	if settingsCardRows > 0 {
		insetDivider(c)
	}
	settingsCardRows++
	ui.Column(c).FillWidth().Padding(space3, space4).Gap(space2).Children(body)
}

// settingsRaw 渲染卡片里自带内边距的一项（整行可点的列表行）：只画缩进分隔线，不加内边距。
func settingsRaw(c *ui.Context, body func()) {
	if settingsCardRows < 0 {
		body()
		return
	}
	if settingsCardRows > 0 {
		insetDivider(c)
	}
	settingsCardRows++
	ui.Column(c).FillWidth().Children(body)
}

// settingsRowButton 渲染卡片里整行可点的一项：悬停、按下和选中时换底色；first 为
// false 时，顶部画一条缩进细线与上一行隔开，线与行内文字对齐、不到卡片两边。
func settingsRowButton(c *ui.Context, label string, selected, first bool, body func()) ui.Element {
	b := ui.ButtonBase(c).FillWidth().Label(label)
	switch {
	case b.Pressed():
		b.Background(pressed)
	case selected || b.Hovered():
		b.Background(well)
	}
	return b.Children(func() {
		ui.Column(c).FillWidth().Children(func() {
			if !first {
				insetDivider(c)
			}
			ui.Column(c).FillWidth().Padding(space3, space4).Children(body)
		})
	})
}

// settingsNote 在卡片里渲染一行说明文字，作为独立的一项。
func settingsNote(c *ui.Context, text string) {
	settingsItem(c, func() { note(c, text) })
}

// settingLabel 渲染设置项的名称；status 是名称后面的当前状态（如“未安装，约 55 MB”），
// 与名称同一段文字，放不下时自然换行。设置项不写功能说明。
func settingLabel(c *ui.Context, label, hint string) ui.Element {
	spans := []ui.Span{{Text: label, Size: fontBody}}
	if hint != "" {
		spans = append(spans, ui.Span{Text: "  " + hint, Size: fontSmall, Color: muted})
	}
	return ui.RichText(c, spans...).FillWidth().FontSize(fontBody).LineHeight(lineHeight)
}

// settingLine 让文字、开关和菜单行等高，名称换行时仍可撑开。
func settingLine(c *ui.Context) ui.Element {
	row := ui.Row(c).FillWidth().Gap(space4).AlignItems(ui.Center)
	if settingsCardRows >= 0 {
		row.MinHeight(heightLarge+2*space2).Padding(space2, space4)
	}
	return row
}

// settingRow 渲染一个设置项：名称在左，其后可跟一段当前状态，控件靠右。
func settingRow(c *ui.Context, label, hint string, control func()) {
	settingsRaw(c, func() {
		settingLine(c).Children(func() {
			ui.Column(c).Grow(1).Gap(space1).Children(func() { settingLabel(c, label, hint) })
			control()
		})
	})
}

// settingBlock 渲染控件较宽的设置项：控件放在名称下面。
func settingBlock(c *ui.Context, label, hint string, control func()) {
	settingsItem(c, func() {
		ui.Column(c).FillWidth().Gap(space2).Children(func() {
			ui.Column(c).FillWidth().Gap(space1).Children(func() { settingLabel(c, label, hint) })
			control()
		})
	})
}

// settingCheck 渲染一个立即生效的开关设置项：名称在左，开关靠右；点名称也会翻转开关。
// 开关状态改变时返回 true。
func settingCheck(c *ui.Context, key, label string, on *bool) bool {
	changed := false
	settingsRaw(c, func() {
		settingLine(c).Children(func() {
			name := settingLabel(c, label, "")
			changed = ui.Switch(c.Key(key), on).LabelledBy(name).Changed()
		})
	})
	return changed
}

// keySwitchSetting 渲染听写按键声的选择：一个菜单，列出各轴体的录音，选中时试听。
func (a *app) keySwitchSetting(c *ui.Context) {
	settingRow(c, "按键声", "", func() {
		selectButton(c, "key-switch", keySwitchName(a.keySwitchChoice())).Height(heightLarge).Label("按键声").PopoverMenuButton(func(m *ui.Menu) {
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
