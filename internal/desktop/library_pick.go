package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// libraryMove is the move of the picked materials that waits for the frame to
// be built, so the list being drawn is not changed under its loop.
type libraryMove struct {
	ids   []string
	group string
}

// libraryPick is the selection mode of the library page: the episodes and
// documents picked so far, the move or deletion of them that waits for a
// confirmation, and the pending move to a group.
type libraryPick struct {
	active  bool
	ids     map[string]bool
	confirm bool
	// doomed are the materials to delete once the frame is built, so the list
	// being drawn is not changed under its loop.
	doomed []string
	move   *libraryMove
}

// set picks or unpicks an episode or document.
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

// pickedIDs lists the shown material ids that are picked, keeping the order of
// the library so a move or deletion reports the same selection the rows show.
func (a *app) pickedIDs(visible []string) []string {
	var ids []string
	for _, id := range visible {
		if a.pick.ids[id] {
			ids = append(ids, id)
		}
	}
	return ids
}

// pickedHasDocument reports whether the picked materials include a document.
func (a *app) pickedHasDocument(ids []string) bool {
	for _, id := range ids {
		if _, ok := a.documentMaterialOf(id); ok {
			return true
		}
	}
	return false
}

// libraryToolbar is the head of the library page: the 素材库 heading with how
// many materials there are, the switch between source and group views, the
// group filter and the button that starts picking; while picking, the check
// box that picks all of the shown materials, the move to a group, and the
// deletion of the picked ones.
func (a *app) libraryToolbar(c *ui.Context, visible []string, materials []materialItem) {
	total := len(materials)
	ui.Row(c.Key("library-header")).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
		if !vibrantOn {
			ui.Column(c).Gap(space1).Children(func() {
				ui.Text(c, "素材库").FontSize(fontHeading).LetterSpacing(trackingFor(fontHeading, "素材库")).Bold().SingleLine()
				caption(c, fmt.Sprintf("%d 份素材", total))
			})
		} else {
			caption(c, fmt.Sprintf("%d 份素材", total))
		}
		ui.Box(c).Grow(1)
		view := 0
		if a.groupUI.byGroup {
			view = 1
		}
		if clicked := headerSegmented(c, "library-view", []string{"按来源", "按分组"}, view); clicked >= 0 {
			a.groupUI.byGroup = clicked == 1
		}
		if len(a.groups) > 0 {
			a.libraryGroupFilter(c)
		}
		if button(c, "manage-groups", "管理分组", "", secondaryButton).Height(heightLarge).
			FocusBind(&a.groupUI.editor.focus, "manage-groups").Clicked() {
			a.toggleGroupManage()
		}
		switch {
		case a.pick.active:
			if button(c, "pick-done", "完成", "", secondaryButton).Height(heightLarge).Clicked() {
				a.pick.end()
			}
		case total > 0:
			if button(c, "pick-start", "选择", "", secondaryButton).Height(heightLarge).Clicked() {
				a.pick.begin()
				a.confirmDelete = ""
			}
		}
	})
	if !a.pick.active {
		return
	}
	picked := a.pickedIDs(visible)
	hasDocument := a.pickedHasDocument(picked)
	unit := "集"
	if hasDocument {
		unit = "项"
	}
	ui.Row(c.Key("pick-bar")).FillWidth().Gap(space3).AlignItems(ui.Center).Padding(space2, space3).Background(well).Radius(radiusControl).Children(func() {
		all := ui.CheckOff
		switch {
		case len(visible) > 0 && len(picked) == len(visible):
			all = ui.CheckOn
		case len(picked) > 0:
			all = ui.CheckMixed
		}
		if ui.CheckboxState(c.Key("pick-all"), &all, "全选").Changed() {
			for _, id := range visible {
				a.pick.set(id, all == ui.CheckOn)
			}
		}
		caption(c, fmt.Sprintf("已选 %d %s", len(picked), unit))
		ui.Box(c).Grow(1)
		if len(picked) == 0 {
			return
		}
		if !a.pick.confirm {
			a.libraryMoveButton(c, picked)
			if button(c, "pick-delete", "删除所选", "trash", secondaryButton).Height(28).Clicked() {
				a.pick.confirm = true
			}
			return
		}
		hint := deleteHint
		for _, id := range picked {
			if a.deleteHintForID(id) != deleteHint {
				hint = documentDeleteHint
				break
			}
		}
		caption(c, hint).SingleLine()
		cancelled, confirmed := confirmButtons(c, "pick-cancel", "pick-confirm", fmt.Sprintf("确认删除 %d %s", len(picked), unit), 28)
		if cancelled {
			a.pick.confirm = false
		}
		if confirmed {
			a.pick.doomed = picked
		}
	})
}

// libraryGroupFilter is the menu choosing which group the library shows, or
// all groups or the ungrouped materials.
func (a *app) libraryGroupFilter(c *ui.Context) {
	filter := materialFilterGroup(a.groups, a.groupUI.filter)
	name := "全部分组"
	if filter != "" {
		name = materialGroupName(a.groups, filter)
	}
	b := selectButton(c, "library-group-filter", name).Height(heightLarge).Label("筛选分组：" + name).Tooltip("筛选分组")
	b.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item("全部分组").Radio(filter == "").Chosen() {
			a.groupUI.filter = ""
		}
		if m.Item("未分组").Radio(filter == materialUngrouped).Chosen() {
			a.groupUI.filter = materialUngrouped
		}
		m.Separator()
		for _, g := range a.groups {
			if m.Item(g.Name).Radio(filter == g.ID).Chosen() {
				a.groupUI.filter = g.ID
			}
		}
	})
}

// libraryMoveButton is the menu that moves the picked materials to one of the
// material groups or to ungrouped.
func (a *app) libraryMoveButton(c *ui.Context, picked []string) {
	b := buttonFull(c, "pick-move", "移动到分组", "", secondaryButton, false, "chevron-down").Height(28).Label("移动所选到分组").Tooltip("移动所选到分组")
	b.PopoverMenuButton(func(m *ui.Menu) {
		ids := append([]string(nil), picked...)
		for _, g := range a.groups {
			if m.Item(g.Name).Chosen() {
				a.pick.move = &libraryMove{ids: ids, group: g.ID}
			}
		}
		if len(a.groups) > 0 {
			m.Separator()
		}
		if m.Item("未分组").Chosen() {
			a.pick.move = &libraryMove{ids: ids}
		}
	})
}

// deletePicked deletes the materials chosen during the last frame, with the
// media files the app downloaded for episodes.
func (a *app) deletePicked() {
	ids := a.pick.doomed
	a.pick.doomed = nil
	deleted, documents := 0, 0
	var deletedDocuments []string
	for _, id := range ids {
		_, isDocument := a.documentMaterialOf(id)
		if a.hasMaterialEpisode(id) {
			if _, ok := a.dropEpisode(id); !ok {
				continue
			}
			deleted++
			if isDocument {
				documents++
				deletedDocuments = append(deletedDocuments, id)
			}
			continue
		}
		if !isDocument {
			continue
		}
		if _, ok := a.dropDocument(id); !ok {
			continue
		}
		deleted++
		documents++
		deletedDocuments = append(deletedDocuments, id)
	}
	a.pick.end()
	a.afterDeletion()
	for _, id := range deletedDocuments {
		a.clearDocumentDerived(id)
	}
	switch {
	case deleted == 0:
	case documents == deleted:
		a.notice = fmt.Sprintf("已删除 %d 份文档。", documents)
	case documents > 0:
		a.notice = fmt.Sprintf("已删除 %d 份素材。", deleted)
	default:
		a.notice = fmt.Sprintf("已删除 %d 集。订阅里仍可重新下载。", deleted)
	}
}
