package desktop

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// groupEditorState is the input state of the manage-groups dialog. It lives in
// materialGroupState.editor, so closing the dialog clears every edit.
type groupEditorState struct {
	focus string

	newName   string
	newSerial int

	rename       string
	renameName   string
	renameSerial int
	renameSelect bool

	confirm string

	err      string
	errScope string
}

const (
	// groupManageWidth keeps the dialog a compact column at both window sizes.
	groupManageWidth float32 = 460
	// groupListMaxHeight scrolls a long group list before the dialog outgrows
	// the smallest window.
	groupListMaxHeight float32 = 320

	groupErrNew    = "new"
	groupErrRename = "rename"
	groupErrDelete = "delete"
	groupErrOrder  = "order"
)

func (e *groupEditorState) clearError() {
	e.err, e.errScope = "", ""
}

func (e *groupEditorState) fail(scope string, err error) {
	e.err, e.errScope = err.Error(), scope
}

// openGroupManage enters the inline group editor and puts the cursor in the
// new-group field. closeGroupManage leaves it and asks the trigger to take the
// focus back once it is drawn again.
func (a *app) openGroupManage() {
	a.groupUI.manage = true
	a.groupUI.editor = groupEditorState{focus: "group-new-input"}
}

func (a *app) closeGroupManage() {
	a.groupUI.manage = false
	a.groupUI.editor = groupEditorState{focus: "manage-groups"}
}

func (a *app) toggleGroupManage() {
	if a.groupUI.manage {
		a.closeGroupManage()
		return
	}
	a.openGroupManage()
}

// manageGroups shows the library's inline group editor while a.groupUI.manage
// is true. All persistence happens in action handlers; successful changes are
// reloaded through reloadMaterials so the page behind it sees them too.
func (a *app) manageGroups(c *ui.Context) {
	if !a.groupUI.manage {
		if a.groupUI.editor.focus != "manage-groups" {
			a.groupUI.editor = groupEditorState{}
		}
		return
	}
	ed := &a.groupUI.editor
	ui.Column(c.Key("group-manage-panel")).FillWidth().Gap(space2).
		OnShortcut(0, ui.KeyEscape, func() { a.closeGroupManage() }).Children(func() {
		ui.Text(c, "管理分组").FontSize(fontSmall).TextColor(muted)
		a.manageGroupCard(c, ed)
		if ed.err != "" && !a.groupErrorInCard(ed) {
			groupErrorLine(c, "group-error", ed.err)
		}
	})
}

// groupErrorInCard reports whether the current error is already shown beside
// the row that caused it.
func (a *app) groupErrorInCard(ed *groupEditorState) bool {
	switch ed.errScope {
	case groupErrNew:
		return true
	case groupErrRename:
		return ed.rename != ""
	case groupErrDelete:
		return ed.confirm != ""
	}
	return false
}

func groupErrorLine(c *ui.Context, key, message string) ui.Element {
	return ui.Row(c.Key(key)).FillWidth().Gap(space2).AlignItems(ui.Start).Role(ui.RoleAlert).Children(func() {
		ui.Icon(c, icons["info"]).Size(14, 14).TextColor(bad).Shrink(0)
		ui.Text(c, message).FontSize(fontSmall).LineHeight(lineHeight).TextColor(bad).FillWidth()
	})
}

// manageGroupCard is the form card: one row per group, separated by hairlines,
// then the new-group row at the foot. Row padding and control height stay the
// same across normal, rename and delete-confirmation states so the list does
// not jump when the learner switches between them.
func (a *app) manageGroupCard(c *ui.Context, ed *groupEditorState) {
	softCard(ui.Column(c.Key("group-manage-card")).FillWidth().Radius(radiusCard).Clip()).Children(func() {
		a.manageGroupNewRow(c, ed)
		insetDivider(c)
		if len(a.groups) == 0 {
			ui.Column(c.Key("group-empty")).FillWidth().Padding(space3, space4).Children(func() {
				note(c, "还没有分组")
			})
		} else {
			ui.Scroll(c.Key("group-manage-list")).FillWidth().MaxHeight(groupListMaxHeight).Children(func() {
				for i, g := range a.groups {
					if i > 0 {
						insetDivider(c)
					}
					id, name := g.ID, g.Name
					switch {
					case ed.rename == id:
						a.manageGroupRenameRow(c, ed, id)
					case ed.confirm == id:
						a.manageGroupDeleteRow(c, ed, id, name)
					default:
						a.manageGroupRow(c, ed, i, id, name, len(a.groups))
					}
				}
			})
		}
	})
}

// groupMaterialCount is how many library materials belong to a group.
func (a *app) groupMaterialCount(id string) int {
	count := 0
	for _, m := range a.materials() {
		if a.memberships[m.id] == id {
			count++
		}
	}
	return count
}

func (a *app) manageGroupRow(c *ui.Context, ed *groupEditorState, index int, id, name string, total int) {
	ui.Row(c.Key("group-row-"+id)).FillWidth().Padding(space3, space4).Gap(space1).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, name).FontSize(fontBody).SingleLine().Tooltip(name)
			caption(c, fmt.Sprintf("%d 份素材", a.groupMaterialCount(id))).SingleLine()
		})
		up := iconAction(c, "group-up-"+id, "上移 "+name, "arrow").FocusBind(&ed.focus, "group-up-"+id)
		if index == 0 {
			up.Disabled(true)
		} else {
			up.OnClick(func() { a.moveGroup(ed, id, index, -1) })
		}
		down := iconAction(c, "group-down-"+id, "下移 "+name, "arrow-down").FocusBind(&ed.focus, "group-down-"+id)
		if index == total-1 {
			down.Disabled(true)
		} else {
			down.OnClick(func() { a.moveGroup(ed, id, index, 1) })
		}
		iconAction(c, "group-rename-"+id, "重命名 "+name, "pen").FocusBind(&ed.focus, "group-rename-"+id).OnClick(func() {
			a.startGroupRename(ed, id, name)
		})
		iconAction(c, "group-delete-"+id, "删除 "+name, "trash").FocusBind(&ed.focus, "group-delete-"+id).OnClick(func() {
			ed.confirm, ed.rename, ed.renameName = id, "", ""
			ed.clearError()
			ed.focus = "group-delete-cancel"
		})
	})
}

func (a *app) manageGroupRenameRow(c *ui.Context, ed *groupEditorState, id string) {
	ui.Column(c.Key("group-row-"+id)).FillWidth().Padding(space3, space4).Gap(space2).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			input := ui.TextInput(c.Key(fmt.Sprintf("group-rename-input-%d", ed.renameSerial)), &ed.renameName).
				Label("分组名称").Placeholder("分组名称").Grow(1).Height(heightControl).FontSize(fontSmall)
			input.FocusBind(&ed.focus, "group-rename-input").AutoFocus()
			if ed.renameSelect {
				input.SetTextSelection(0, utf8.RuneCountInString(ed.renameName))
				ed.renameSelect = false
			}
			input.OnChange(func() {
				if ed.errScope == groupErrRename {
					ed.clearError()
				}
			})
			input.OnSubmit(func() { a.saveGroupRename(ed) })
			button(c, "group-rename-save-"+id, "保存", "", secondaryButton).Height(heightControl).FocusBind(&ed.focus, "group-rename-save").OnClick(func() {
				a.saveGroupRename(ed)
			})
			button(c, "group-rename-cancel-"+id, "取消", "", secondaryButton).Height(heightControl).FocusBind(&ed.focus, "group-rename-cancel").OnClick(func() {
				ed.rename, ed.renameName, ed.renameSelect = "", "", false
				ed.clearError()
				ed.focus = "group-rename-" + id
			})
		})
		if ed.err != "" && ed.errScope == groupErrRename {
			groupErrorLine(c, "group-error-rename", ed.err)
		}
	})
}

func (a *app) manageGroupDeleteRow(c *ui.Context, ed *groupEditorState, id, name string) {
	ui.Column(c.Key("group-row-"+id)).FillWidth().Padding(space3, space4).Gap(space2).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "删除分组「"+name+"」？").FontSize(fontBody).Grow(1).MaxLines(2)
			button(c, "group-delete-cancel-"+id, "取消", "", secondaryButton).Height(heightControl).FocusBind(&ed.focus, "group-delete-cancel").OnClick(func() {
				ed.confirm = ""
				ed.clearError()
				ed.focus = "group-delete-" + id
			})
			button(c, "group-delete-ok-"+id, "删除", "trash", secondaryButton).Height(heightControl).FocusBind(&ed.focus, "group-delete-ok").OnClick(func() {
				a.deleteGroup(ed, id)
			})
		})
		if ed.err != "" && ed.errScope == groupErrDelete {
			groupErrorLine(c, "group-error-delete", ed.err)
		}
	})
}

func (a *app) manageGroupNewRow(c *ui.Context, ed *groupEditorState) {
	ui.Column(c.Key("group-new")).FillWidth().Padding(space3, space4).Gap(space2).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "新建分组").FontSize(fontBody).SingleLine().Shrink(0)
			input := ui.TextInput(c.Key(fmt.Sprintf("group-new-input-%d", ed.newSerial)), &ed.newName).
				Label("新分组名称").Placeholder("新分组名称").Grow(1).Height(heightControl).FontSize(fontSmall)
			input.FocusBind(&ed.focus, "group-new-input").AutoFocus()
			input.OnChange(func() {
				if ed.errScope == groupErrNew {
					ed.clearError()
				}
			})
			input.OnSubmit(func() { a.createGroup(ed) })
			button(c, "group-new-submit", "新建", "plus", primaryButton).Height(heightControl).FocusBind(&ed.focus, "group-new-submit").OnClick(func() {
				a.createGroup(ed)
			})
		})
		if ed.err != "" && ed.errScope == groupErrNew {
			groupErrorLine(c, "group-error-new", ed.err)
		}
	})
}

var errGroupNameTaken = errors.New("分组名称已存在")

// groupNameExists checks the names as the store does: surrounding spaces are
// ignored and case does not distinguish two groups.
func (a *app) groupNameExists(name, exceptID string) bool {
	name = strings.TrimSpace(name)
	for _, g := range a.groups {
		if g.ID != exceptID && strings.EqualFold(strings.TrimSpace(g.Name), name) {
			return true
		}
	}
	return false
}

// groupStoreError turns a duplicate-name constraint into the dialog's message
// so a raw SQLite error never reaches the learner.
func groupStoreError(err error) error {
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return errGroupNameTaken
	}
	return err
}

func (a *app) groupReloaded(scope string) bool {
	if err := a.reloadMaterials(); err != nil {
		a.groupUI.editor.fail(scope, err)
		return false
	}
	a.groupUI.editor.clearError()
	return true
}

func (a *app) createGroup(ed *groupEditorState) {
	if a.groupNameExists(ed.newName, "") {
		ed.fail(groupErrNew, errGroupNameTaken)
		ed.focus = "group-new-input"
		return
	}
	if _, err := a.store.CreateGroup(ed.newName); err != nil {
		ed.fail(groupErrNew, groupStoreError(err))
		ed.focus = "group-new-input"
		return
	}
	ed.newName = ""
	ed.newSerial++
	ed.clearError()
	a.groupReloaded(groupErrNew)
	ed.focus = "group-new-input"
}

func (a *app) startGroupRename(ed *groupEditorState, id, name string) {
	ed.rename, ed.renameName = id, name
	ed.renameSerial++
	ed.renameSelect = true
	ed.confirm = ""
	ed.clearError()
	ed.focus = "group-rename-input"
}

func (a *app) saveGroupRename(ed *groupEditorState) {
	id := ed.rename
	if id == "" {
		return
	}
	if a.groupNameExists(ed.renameName, id) {
		ed.fail(groupErrRename, errGroupNameTaken)
		ed.focus = "group-rename-input"
		return
	}
	if err := a.store.RenameGroup(id, ed.renameName); err != nil {
		ed.fail(groupErrRename, groupStoreError(err))
		ed.focus = "group-rename-input"
		return
	}
	ed.rename, ed.renameName, ed.renameSelect = "", "", false
	ed.clearError()
	a.groupReloaded(groupErrRename)
	ed.focus = "group-rename-" + id
}

func (a *app) moveGroup(ed *groupEditorState, id string, index, delta int) {
	target := index + delta
	if index < 0 || index >= len(a.groups) || target < 0 || target >= len(a.groups) {
		return
	}
	ids := make([]string, len(a.groups))
	for i, g := range a.groups {
		ids[i] = g.ID
	}
	ids[index], ids[target] = ids[target], ids[index]
	if err := a.store.OrderGroups(ids); err != nil {
		ed.fail(groupErrOrder, err)
		return
	}
	ed.clearError()
	if !a.groupReloaded(groupErrOrder) {
		return
	}
	switch {
	case delta < 0 && target == 0:
		ed.focus = "group-down-" + id
	case delta > 0 && target == len(a.groups)-1:
		ed.focus = "group-up-" + id
	case delta < 0:
		ed.focus = "group-up-" + id
	default:
		ed.focus = "group-down-" + id
	}
}

func (a *app) deleteGroup(ed *groupEditorState, id string) {
	if err := a.store.DeleteGroup(id); err != nil {
		ed.fail(groupErrDelete, err)
		return
	}
	ed.confirm = ""
	ed.clearError()
	a.groupReloaded(groupErrDelete)
	ed.focus = "group-new-input"
}
