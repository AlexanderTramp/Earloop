package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"earloop/internal/source"
)

// taskPanelWidth is the width of the task centre's panel.
const taskPanelWidth float32 = 360

// taskEntry is the entry to the task centre at the foot of the sidebar: an
// icon and a count, whichever way the sidebar is folded, and nothing when no
// material has anything in the background. It opens the panel of every
// material's stages (taskPanel) above itself.
func (a *app) taskEntry(c *ui.Context, rail bool) {
	groups := a.taskGroups()
	if len(groups) == 0 {
		a.tasksOpen = false
		return
	}
	label := fmt.Sprintf("后台任务，%d 项", len(groups))
	var entry ui.Element
	if rail {
		entry = railItemWith(c, "open-tasks", label, "tasks", a.tasksOpen, func() {
			ui.Box(c.Key("open-tasks-count")).Absolute().Top(-space1).Right(-space1).IgnoreInput(true).Children(func() { countPill(c, len(groups)) })
		})
	} else {
		entry = sidebarNavStyle(ui.ButtonBase(c.Key("open-tasks")).Label(label), a.tasksOpen)
		entry.Children(func() {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				sidebarIcon(c, "tasks", sidebarIconTone(a.tasksOpen))
				ui.Text(c, "后台任务").FontSize(fontBody).SingleLine().Grow(1).TextAlign(ui.Start)
				countPill(c, len(groups))
			})
		})
	}
	entry.Shrink(0)
	if entry.Clicked() {
		a.tasksOpen = !a.tasksOpen
	}
	ui.Popover(c.Key("tasks-popover"), entry, &a.tasksOpen, func() {
		a.taskPanel(c, groups)
	})
}

// taskPanel lists the materials with something in the background, each with
// its stages: what the stage is, where it stands, and the actions that apply.
func (a *app) taskPanel(c *ui.Context, groups []taskGroup) {
	ui.Column(c.Key("tasks-panel")).Width(taskPanelWidth).Children(func() {
		a.taskPanelHeader(c, groups)
		if len(groups) == 0 {
			divider(c)
			ui.Column(c).FillWidth().Padding(space5).Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(42, 42).Radius(14).Background(well).Center().Children(func() {
					ui.Icon(c, icons["tasks"]).Size(20, 20).TextColor(muted)
				})
				ui.Text(c, "没有后台任务。").FontSize(fontBody).TextColor(muted)
			})
			return
		}
		divider(c)
		ui.Scroll(c.Key("tasks-scroll")).Width(taskPanelWidth).MaxHeight(360).Children(func() {
			ui.Column(c.Key("tasks")).FillWidth().Children(func() {
				for i, g := range groups {
					if i > 0 {
						insetDivider(c)
					}
					a.taskGroupView(c, g)
				}
			})
		})
	})
}

// taskPanelHeader is the head of the task centre: its mark, its name and how
// the stages in it stand.
func (a *app) taskPanelHeader(c *ui.Context, groups []taskGroup) {
	failed, active := 0, 0
	for _, g := range groups {
		if g.failed() {
			failed++
		} else {
			active++
		}
	}
	ui.Row(c.Key("tasks-head")).FillWidth().Padding(space4, space4, space3, space4).Gap(space3).AlignItems(ui.Center).Children(func() {
		tile := ui.Box(c).Size(34, 34).Radius(11).Center().Shrink(0)
		if vibrantOn {
			tile.LinearGradient(vibrantPrimaryGrad(135))
		} else {
			tile.Background(accent)
		}
		tile.Children(func() { ui.Icon(c, icons["tasks"]).Size(17, 17).TextColor(onAccent) })
		ui.Text(c, "后台任务中心").FontSize(fontTitle).Bold().SingleLine().Grow(1).MinWidth(0)
		switch {
		case failed > 0:
			ui.Row(c).Padding(4, 10).Radius(999).Background(badSoft).Children(func() {
				ui.Text(c, fmt.Sprintf("%d 项失败", failed)).FontSize(fontCaption).Bold().TextColor(bad).SingleLine()
			})
		case active > 0:
			ui.Row(c).Padding(4, 10).Radius(999).Background(accentSoft).Children(func() {
				ui.Text(c, fmt.Sprintf("%d 项进行中", active)).FontSize(fontCaption).Bold().TextColor(accentFg).SingleLine()
			})
		default:
			ui.Row(c).Padding(4, 10).Radius(999).Background(well).Children(func() {
				ui.Text(c, "空闲").FontSize(fontCaption).Bold().TextColor(muted).SingleLine()
			})
		}
	})
}

// taskGroupView is one material of the task centre: its name and the stages
// that are still going on for it.
func (a *app) taskGroupView(c *ui.Context, g taskGroup) {
	ui.Column(c.Key("task-group-"+g.key)).FillWidth().Padding(space3+2, space4).Gap(space3).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, g.title).FontSize(fontBody).Bold().SingleLine().Tooltip(g.title)
				if g.source != "" {
					caption(c, g.source).SingleLine()
				}
			})
			if g.enter != nil && !a.studyOpenOn(g.key) {
				button(c, "task-enter-"+g.key, "进入学习", "", groupedButton).Height(26).Padding(0, space2).OnClick(func() {
					a.tasksOpen = false
					g.enter()
				})
			}
		})
		for _, stage := range g.stages {
			a.taskStageView(c, g, stage)
		}
	})
}

// taskStageView is one stage: its name and state, the line saying where it
// stands, a thin line of progress when the progress is known, and its actions.
func (a *app) taskStageView(c *ui.Context, g taskGroup, s taskStage) {
	key := fmt.Sprintf("task-%s-%d", g.key, s.kind)
	stateColor, dotColor := muted, line
	switch s.state {
	case taskRunning:
		stateColor, dotColor = accent, accent
	case taskFailed:
		stateColor, dotColor = bad, bad
	case taskPaused:
		dotColor = muted
	}
	ui.Column(c.Key(key)).FillWidth().Gap(space1).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(7, 7).Radius(3.5).Background(dotColor).Shrink(0)
			ui.Text(c, s.kind.label()).FontSize(fontSmall).Bold().SingleLine()
			ui.Text(c, s.state.label()).FontSize(fontSmall).TextColor(stateColor).SingleLine().Grow(1)
			a.taskActions(c, key, g.title, s)
		})
		if s.detail != "" {
			detail := caption(c, s.detail).Tooltip(s.detail)
			if !source.IsBrowserAccessGuide(s.detail) {
				// A recovery guide wraps whole: its steps are the point.
				detail.SingleLine()
			}
		}
		if s.state == taskRunning && s.fraction >= 0 {
			progressBar(c, float32(s.fraction))
		}
		_, system := source.BrowserAccessSettingsURL(s.detail)
		if len(s.extras) > 0 || system || s.state == taskFailed {
			ui.Row(c).FillWidth().Gap(space1).Wrap().Children(func() {
				for i, extra := range s.extras {
					button(c, fmt.Sprintf("%s-extra-%d", key, i), extra.label, "", groupedButton).Height(28).Padding(0, space2).OnClick(func() {
						a.tasksOpen = false
						extra.do()
					})
				}
				if system {
					button(c, key+"-system-settings", browserAccessLabel, "settings", groupedButton).Height(28).Padding(0, space2).OnClick(func() {
						a.openBrowserAccessSettings(c, s.detail)
					})
				}
				if s.state == taskFailed {
					button(c, key+"-diagnosis", "问题诊断", "", groupedButton).Height(28).Padding(0, space2).OnClick(func() {
						a.diagTaskDiagnosis(s.kind, g.key)
					})
				}
			})
		}
	})
}

// taskActions are the actions that apply to a stage, icons together at its end.
func (a *app) taskActions(c *ui.Context, key, title string, s taskStage) {
	type action struct {
		suffix, label, icon string
		do                  func()
	}
	var actions []action
	if s.pause != nil {
		actions = append(actions, action{"pause", "暂停" + s.kind.label() + " " + title, "pause", s.pause})
	}
	if s.resume != nil {
		actions = append(actions, action{"resume", "继续" + s.kind.label() + " " + title, "play", s.resume})
	}
	if s.retry != nil {
		actions = append(actions, action{"retry", "重试" + s.kind.label() + " " + title, "refresh", s.retry})
	}
	if s.cancel != nil {
		actions = append(actions, action{"cancel", "取消" + s.kind.label() + " " + title, "close", s.cancel})
	}
	if s.dismiss != nil {
		actions = append(actions, action{"dismiss", "忽略" + s.kind.label() + "失败 " + title, "close", s.dismiss})
	}
	for _, act := range actions {
		if iconAction(c, key+"-"+act.suffix, act.label, act.icon).Size(24, 24).Clicked() {
			act.do()
		}
	}
}

// studyOpenOn reports whether the study page is showing the episode of the
// material with this key, which has no use for a way in.
func (a *app) studyOpenOn(key string) bool {
	item := a.item()
	return a.page == pageStudy && item != nil && item.Episode.ID == key
}
