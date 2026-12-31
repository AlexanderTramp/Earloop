package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

var settingsCardReveal = ui.Animation{Duration: 340 * time.Millisecond, Ease: ui.EaseOut}

// settingsCardRows 记录当前小节卡片里已经画了几项：第一项之后的每一项在顶部画
// 一条分隔线。界面在一个线程上依次绘制，所以用包级变量即可；不在卡片里（-1）
// 时，设置项保持原样，不加内边距和分隔线。
var settingsCardRows = -1

// settingsNav 渲染设置页顶部的分类标签：纯文字、选中项加粗并用下划线标出，
// 整行铺满表单列，在两档窗口都保持一行。
func (a *app) settingsNav(c *ui.Context) {
	a.settingsNavWithLift(c, 0)
}

func (a *app) settingsNavWithLift(c *ui.Context, lift float32) {
	root := ui.Column(c.Key("settings-tabs")).FillWidth()
	idx := ui.Local(root, "selected", func() int { return int(a.settingsTab) })
	tabs := ui.TabsBase(c, idx, len(settingsTabs))
	if !tabs.List.Changed() && *idx != int(a.settingsTab) {
		*idx = int(a.settingsTab)
	}
	root.Children(func() {
		list := tabs.List.FillWidth().Justify(ui.SpaceBetween).Gap(0)
		if vibrantOn {
			list.Padding(6).Gap(4).Radius(999).Background(surface).Border(1, vibrantBorder()).
				Shadow(0, 8+2*lift, 22+8*lift, 0, withAlpha(ui.Hex("#4C1D95"), .06+.08*lift))
		}
		list.Children(func() {
			for i, item := range settingsTabs {
				on := i == *idx
				if vibrantOn {
					tab := tabs.Tab(i).AccessSelected(on).Height(34).Padding(0, 12).Radius(999).FocusRingOffset(2).TextColor(muted).Transition(colorTransition)
					if on {
						tab.LinearGradient(vibrantPrimaryGrad(90)).TextColor(ui.Hex("#FFFFFF")).
							Shadow(0, 6, 16, 0, withAlpha(vibrantGlow(), .26))
					} else if tab.Hovered() {
						tabBg := well
						if vibrantDefaultTheme && !appDark {
							tabBg = vibrantLightWell
						}
						tab.Background(tabBg).TextColor(ink)
					}
					tab.Children(func() {
						label := ui.Text(c, item.name).FontSize(fontSmall).Bold().SingleLine()
						if on {
							label.TextColor(ui.Hex("#FFFFFF"))
						}
					})
					continue
				}
				tab := tabs.Tab(i).Height(heightControl).Padding(0, 0).Radius(radiusControl).FocusRingOffset(2).TextColor(muted)
				if on {
					tab.TextColor(accentText())
				} else if tab.Hovered() {
					tab.TextColor(ink)
				}
				tab.DrawOver(func(p *ui.Painter, r ui.Rect) {
					if !on {
						return
					}
					lineColor := ink
					if branded {
						lineColor = accent
					}
					p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 2, W: r.W, H: 2}, lineColor, 1)
				})
				tab.Children(func() {
					label := ui.Text(c, item.name).FontSize(fontBody).SingleLine()
					if on {
						label.Bold()
					}
				})
			}
		})
		if tabs.List.Changed() && *idx >= 0 && *idx < len(settingsTabs) && settingsTabs[*idx].value != a.settingsTab {
			a.openSettings(settingsTabs[*idx].value)
		}
	})
}

// settingsSection 渲染一个小节：标题在上，其下是装着各设置项的卡片。
func settingsSection(c *ui.Context, heading string, rows func()) {
	settingsSectionWith(c, heading, nil, rows)
}

// settingsSectionWith 与 settingsSection 相同，标题右侧可放控件（如“获取模型”）。
func settingsSectionWith(c *ui.Context, heading string, trailing, rows func()) {
	section := ui.Column(c).FillWidth().Gap(space3)
	if vibrantOn {
		// Pure fade reveal keeps layout bounds, button heights and hit targets
		// rock-steady while cards glide smoothly into view on scroll.
		target := ui.Pose{Fade: 0.55}
		if section.InViewMargin(40) || c.Preferences().ReduceMotion {
			target = ui.Pose{}
		}
		section.AnimatePose(target, settingsCardReveal)
	}
	section.Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			headingCol := muted
			if vibrantOn && vibrantDefaultTheme && !appDark {
				headingCol = ui.Hex("#5B21B6")
			}
			ui.Text(c, heading).FontSize(fontSmall).Bold().TextColor(headingCol)
			if trailing != nil {
				ui.Box(c).Grow(1)
				trailing()
			}
		})
		cardRad := radiusCard
		if vibrantOn {
			cardRad = 22
		}
		softCard(ui.Column(c).FillWidth().Radius(cardRad).Clip()).Children(func() {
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
		if vibrantOn && vibrantDefaultTheme && !appDark {
			b.Background(ui.Hex("#EDE7FE"))
		} else {
			b.Background(pressed)
		}
	case selected || b.Hovered():
		if vibrantOn && vibrantDefaultTheme && !appDark {
			b.Background(vibrantLightWell)
		} else {
			b.Background(well)
		}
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
			if vibrantOn {
				changed = vibrantSwitch(c, key, on).LabelledBy(name).Changed()
			} else {
				changed = ui.Switch(c.Key(key), on).LabelledBy(name).Changed()
			}
		})
	})
	return changed
}

// vibrantSwitch styles ui.SwitchBase with the High-Energy Vibrant palette:
// a coral-rose (or theme accent) gradient track, soft glow and snappy knob.
func vibrantSwitch(c *ui.Context, key string, on *bool) ui.Element {
	const (
		swW   float32 = 44
		swH   float32 = 24
		swPad float32 = 3
	)
	target := float32(0)
	if *on {
		target = 1
	}
	sw := ui.SwitchBase(c.Key(key), on).Size(swW, swH).Radius(swH / 2).Shrink(0)
	pos := sw.AnimateTo("knob", target, ui.Snappy)
	hovered := sw.Hovered()
	sw.Draw(func(p *ui.Painter, r ui.Rect) {
		rad := r.H / 2
		t := pos
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}

		// Off track: soft tinted capsule with a delicate rim.
		offBg := vibrantLightWell
		offBorder := vibrantLightBorder
		if appDark {
			offBg = withAlpha(ui.Hex("#FFFFFF"), .10)
			offBorder = withAlpha(ui.Hex("#FFFFFF"), .18)
		}
		if hovered && t < 0.5 {
			offBorder = mix(offBorder, accent, .35)
		}
		p.Fill(r, offBg, rad)
		p.Stroke(r, offBorder, rad, 1)

		// On track: vibrant gradient with a subtle colored glow faded in by t.
		if t > 0 {
			glow := vibrantGlow()
			grad := vibrantPrimaryGrad(135)
			for i := range grad.Stops {
				grad.Stops[i].Color = withAlpha(grad.Stops[i].Color, t)
			}
			glowAlpha := float32(0.28) * t
			if hovered {
				glowAlpha = float32(0.36) * t
			}
			p.Shadow(r, rad, 0, 3, 10, 0, withAlpha(glow, glowAlpha))
			p.FillGradient(r, grad, rad)
		}

		// White knob with spring travel and soft lift shadow.
		d := r.H - 2*swPad
		knob := ui.Rect{
			X: r.X + swPad + pos*(r.W-r.H),
			Y: r.Y + swPad,
			W: d,
			H: d,
		}
		p.Shadow(knob, d/2, 0, 1.5, 4, 0, ui.RGBA(0, 0, 0, 0.20))
		p.Fill(knob, ui.RGB(255, 255, 255), d/2)
	})
	return sw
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
