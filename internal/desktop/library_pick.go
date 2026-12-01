package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// libraryPick is the selection mode of the library page: the episodes picked
// so far, and the deletion of them that waits for a confirmation.
type libraryPick struct {
	active  bool
	ids     map[string]bool
	confirm bool
	// doomed are the episodes to delete once the frame is built, so the list
	// being drawn is not changed under its loop.
	doomed []string
}

// set picks or unpicks an episode.
func (p *libraryPick) set(id string, on bool) {
	if p.ids == nil {
		p.ids = map[string]bool{}
	}
	p.ids[id] = on
	p.confirm = false
}

// begin starts picking, with nothing picked.
func (p *libraryPick) begin() { *p = libraryPick{active: true, ids: map[string]bool{}} }

// end leaves the selection mode.
func (p *libraryPick) end() { *p = libraryPick{} }

// visibleEpisodes lists the ids of the episodes the rows show.
func (a *app) visibleEpisodes(rows []libraryRow) []string {
	var ids []string
	for _, row := range rows {
		if row.heading == "" {
			ids = append(ids, a.items[row.index].Episode.ID)
		}
	}
	return ids
}

// picked lists the shown episodes that are picked. An episode that a search
// hides is not deleted with the others.
func (a *app) picked(rows []libraryRow) []string {
	var ids []string
	for _, id := range a.visibleEpisodes(rows) {
		if a.pick.ids[id] {
			ids = append(ids, id)
		}
	}
	return ids
}

// libraryToolbar is the head of the library page: how many episodes there are
// and the button that starts picking; while picking, the check box that picks
// all of the shown episodes, and the deletion of the picked ones.
func (a *app) libraryToolbar(c *ui.Context, rows []libraryRow) {
	ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
		caption(c, fmt.Sprintf("%02d 份本地内容", len(a.items)))
		ui.Box(c).Grow(1)
		switch {
		case a.pick.active:
			if button(c, "pick-done", "完成", "", secondaryButton).Height(28).Clicked() {
				a.pick.end()
			}
		case len(a.items) > 0:
			if button(c, "pick-start", "选择", "", secondaryButton).Height(28).Clicked() {
				a.pick.begin()
				a.confirmDelete = ""
			}
		}
	})
	if !a.pick.active {
		return
	}
	shown, picked := a.visibleEpisodes(rows), a.picked(rows)
	ui.Row(c.Key("pick-bar")).FillWidth().Gap(space3).AlignItems(ui.Center).Padding(space2, space3).Background(well).Radius(radiusControl).Children(func() {
		all := ui.CheckOff
		switch {
		case len(shown) > 0 && len(picked) == len(shown):
			all = ui.CheckOn
		case len(picked) > 0:
			all = ui.CheckMixed
		}
		if ui.CheckboxState(c.Key("pick-all"), &all, "全选").Changed() {
			for _, id := range shown {
				a.pick.set(id, all == ui.CheckOn)
			}
		}
		caption(c, fmt.Sprintf("已选 %d 集", len(picked)))
		ui.Box(c).Grow(1)
		if len(picked) == 0 {
			return
		}
		if !a.pick.confirm {
			if button(c, "pick-delete", "删除所选", "trash", secondaryButton).Height(28).Clicked() {
				a.pick.confirm = true
			}
			return
		}
		if button(c, "pick-confirm", fmt.Sprintf("确认删除 %d 集", len(picked)), "", secondaryButton).Height(28).Clicked() {
			a.pick.doomed = picked
		}
		if button(c, "pick-cancel", "取消", "", secondaryButton).Height(28).Clicked() {
			a.pick.confirm = false
		}
	})
}

// deletePicked deletes the episodes chosen during the last frame, with the
// media files the app downloaded for them.
func (a *app) deletePicked() {
	ids := a.pick.doomed
	a.pick.doomed = nil
	deleted := 0
	for _, id := range ids {
		if _, ok := a.dropEpisode(id); ok {
			deleted++
		}
	}
	a.pick.end()
	a.afterDeletion()
	if deleted > 0 {
		a.notice = fmt.Sprintf("已删除 %d 集。订阅里仍可重新下载。", deleted)
	}
}
