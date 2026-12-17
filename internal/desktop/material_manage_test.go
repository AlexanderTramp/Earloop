package desktop

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"earloop/internal/library"
	"github.com/egoist/mygo/ui"
)

func newMaterialManageTestApp(t *testing.T, names ...string) *app {
	t.Helper()
	s, err := library.Open(filepath.Join(t.TempDir(), "materials.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	for _, name := range names {
		if _, err := s.CreateGroup(name); err != nil {
			t.Fatal(err)
		}
	}
	a := &app{store: s, prefs: defaultPreferences}
	if err := a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	return a
}

// materialManageView is the inline group editor over a small page with its
// trigger, so the tester covers opening, closing and returning the focus.
func materialManageView(a *app) func(*ui.Context) {
	return func(c *ui.Context) {
		a.applySkin(c.Theme().Dark)
		c.SetTheme(appTheme())
		ui.Column(c).Fill().Background(canvas).TextColor(ink).Padding(space5).Gap(space4).Children(func() {
			button(c, "open-group-manage", "打开分组管理", "", secondaryButton).
				FocusBind(&a.groupUI.editor.focus, "manage-groups").OnClick(a.toggleGroupManage)
			a.manageGroups(c)
		})
	}
}

func materialManageFrames(tt *ui.Tester) {
	for range 3 {
		tt.Frame()
	}
}

func groupNames(a *app) []string {
	names := make([]string, len(a.groups))
	for i, g := range a.groups {
		names[i] = g.Name
	}
	return names
}

func assertGroupNames(t *testing.T, a *app, want ...string) {
	t.Helper()
	got := groupNames(a)
	if len(got) != len(want) {
		t.Fatalf("groups = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("groups = %v, want %v", got, want)
		}
	}
}

func TestManageGroupsCreateRenameReorderDelete(t *testing.T) {
	a := newMaterialManageTestApp(t, "精读", "听力", "口语")
	a.groupUI.manage = true
	tt := ui.NewTester(materialManageView(a), 1340, 900)
	materialManageFrames(tt)

	for _, text := range []string{"管理分组", "精读", "听力", "口语"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q in dialog: %v", text, tt.Texts())
		}
	}
	if !tt.Focused("新分组名称") {
		t.Fatal("the new-group field must take the focus when the dialog opens")
	}

	// An empty name reports its error in place and keeps the dialog open.
	tt.Key(0, ui.KeyEnter)
	materialManageFrames(tt)
	if !tt.HasText("分组名称无效") || !a.groupUI.manage {
		t.Fatalf("empty group name: texts %v, open %v", tt.Texts(), a.groupUI.manage)
	}
	assertGroupNames(t, a, "精读", "听力", "口语")

	tt.Type("语法")
	tt.Key(0, ui.KeyEnter)
	materialManageFrames(tt)
	assertGroupNames(t, a, "精读", "听力", "口语", "语法")
	if !tt.HasText("语法") || !tt.Focused("新分组名称") || tt.HasText("分组名称无效") {
		t.Fatalf("created group: texts %v, focus new input %v", tt.Texts(), tt.Focused("新分组名称"))
	}

	// Rename starts with the name selected; an invalid value reports in the row.
	if err := tt.Click("重命名 精读"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	if !tt.Focused("分组名称") {
		t.Fatal("the rename field must take the focus")
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyEnter)
	materialManageFrames(tt)
	if !tt.HasText("分组名称无效") || !tt.HasText("保存") {
		t.Fatalf("invalid rename should stay in the row: %v", tt.Texts())
	}
	assertGroupNames(t, a, "精读", "听力", "口语", "语法")
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	if !tt.Focused("重命名 精读") || tt.HasText("保存") {
		t.Fatalf("canceling rename: focus rename %v, texts %v", tt.Focused("重命名 精读"), tt.Texts())
	}

	if err := tt.Click("重命名 精读"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	tt.Type("阅读")
	tt.Key(0, ui.KeyEnter)
	materialManageFrames(tt)
	assertGroupNames(t, a, "阅读", "听力", "口语", "语法")
	if !tt.HasText("阅读") || tt.HasText("精读") || !tt.Focused("重命名 阅读") {
		t.Fatalf("renamed group: texts %v, focus rename %v", tt.Texts(), tt.Focused("重命名 阅读"))
	}

	// Reordering keeps the moved row's focus on a usable direction.
	if err := tt.Click("上移 听力"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	assertGroupNames(t, a, "听力", "阅读", "口语", "语法")
	if up, ok := tt.AccessByRole(ui.RoleButton, "上移 听力"); !ok || !up.Disabled {
		t.Fatalf("first row up should be disabled: %+v, found %v", up, ok)
	}
	if !tt.Focused("下移 听力") {
		t.Fatal("moving a row to the top must focus its enabled down action")
	}
	reading, _ := tt.Find("阅读")
	listening, _ := tt.Find("听力")
	if !(listening.Y < reading.Y) {
		t.Fatalf("reordered rows are not drawn in order: %v %v", listening, reading)
	}

	// Delete asks first; cancel keeps the group and returns focus to its action.
	if err := tt.Click("删除 语法"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	if !tt.HasText("删除分组「语法」？") || !tt.Focused("取消") {
		t.Fatalf("delete confirmation: texts %v, focus cancel %v", tt.Texts(), tt.Focused("取消"))
	}
	assertGroupNames(t, a, "听力", "阅读", "口语", "语法")
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	assertGroupNames(t, a, "听力", "阅读", "口语", "语法")
	if !tt.Focused("删除 语法") {
		t.Fatal("canceling delete must return focus to the delete action")
	}

	if err := tt.Click("删除 语法"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	assertGroupNames(t, a, "听力", "阅读", "口语")
	if tt.HasText("语法") || !tt.Focused("新分组名称") {
		t.Fatalf("deleted group: texts %v, focus new input %v", tt.Texts(), tt.Focused("新分组名称"))
	}

	if err := tt.Click("打开分组管理"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	if a.groupUI.manage || tt.HasText("新建分组") || tt.HasText("还没有分组") ||
		a.groupUI.editor.newName != "" || a.groupUI.editor.rename != "" || a.groupUI.editor.confirm != "" {
		t.Fatalf("closing editor: open %v, texts %v, editor %+v", a.groupUI.manage, tt.Texts(), a.groupUI.editor)
	}
}

func TestManageGroupsFocusAndClose(t *testing.T) {
	a := newMaterialManageTestApp(t)
	tt := ui.NewTester(materialManageView(a), 1120, 760)
	materialManageFrames(tt)

	if err := tt.Click("打开分组管理"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	if !a.groupUI.manage || !tt.HasText("新建分组") || !tt.HasText("还没有分组") || !tt.Focused("新分组名称") {
		t.Fatalf("opened editor: open %v, texts %v, focus %v", a.groupUI.manage, tt.Texts(), tt.Focused("新分组名称"))
	}
	tt.Key(0, ui.KeyEscape)
	materialManageFrames(tt)
	if a.groupUI.manage || tt.HasText("新建分组") || !tt.Focused("打开分组管理") {
		t.Fatalf("Escape must close and return focus: open %v, texts %v, focus %v", a.groupUI.manage, tt.Texts(), tt.Focused("打开分组管理"))
	}

	if err := tt.Click("打开分组管理"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	if err := tt.Click("打开分组管理"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	if a.groupUI.manage || tt.HasText("新建分组") || !tt.Focused("打开分组管理") {
		t.Fatalf("toggling must close and return focus: open %v, texts %v, focus %v", a.groupUI.manage, tt.Texts(), tt.Focused("打开分组管理"))
	}
}

func TestManageGroupsDuplicateNamesIgnoreCaseAndSpaces(t *testing.T) {
	a := newMaterialManageTestApp(t, "Reading", "听力")
	a.groupUI.manage = true
	tt := ui.NewTester(materialManageView(a), 1340, 900)
	materialManageFrames(tt)

	tt.Type(" reading ")
	tt.Key(0, ui.KeyEnter)
	materialManageFrames(tt)
	assertGroupNames(t, a, "Reading", "听力")
	if !tt.HasText("分组名称已存在") || !a.groupUI.manage {
		t.Fatalf("duplicate create: texts %v, open %v", tt.Texts(), a.groupUI.manage)
	}
	for _, text := range tt.Texts() {
		lower := strings.ToLower(text)
		if strings.Contains(lower, "unique") || strings.Contains(lower, "constraint") || strings.Contains(lower, "sqlite") {
			t.Fatalf("raw storage error shown: %q", text)
		}
	}

	if err := tt.Click("重命名 听力"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	tt.Type(" READING ")
	tt.Key(0, ui.KeyEnter)
	materialManageFrames(tt)
	assertGroupNames(t, a, "Reading", "听力")
	if !tt.HasText("分组名称已存在") || !tt.HasText("保存") {
		t.Fatalf("duplicate rename should stay in the row: %v", tt.Texts())
	}
	for _, text := range tt.Texts() {
		lower := strings.ToLower(text)
		if strings.Contains(lower, "unique") || strings.Contains(lower, "constraint") || strings.Contains(lower, "sqlite") {
			t.Fatalf("raw storage error shown: %q", text)
		}
	}
	if got := groupStoreError(fmt.Errorf("constraint failed: UNIQUE constraint failed: material_groups.name")); got != errGroupNameTaken {
		t.Fatalf("raw constraint error = %v, want %v", got, errGroupNameTaken)
	}
}

func TestManageGroupsOpensAndClosesInLibraryPage(t *testing.T) {
	a, _, _ := materialLibraryApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()

	if err := tt.Click("管理分组"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	if !a.groupUI.manage || !tt.Focused("新分组名称") || !tt.HasText("新建分组") {
		t.Fatalf("library editor did not open: manage %v, focus new input %v, texts %v", a.groupUI.manage, tt.Focused("新分组名称"), tt.Texts())
	}
	// The toolbar button toggles the inline editor closed and takes the focus back.
	manage, ok := tt.AccessByRole(ui.RoleButton, "管理分组")
	if !ok {
		t.Fatal("missing manage-groups button")
	}
	tt.ClickAt(manage.Bounds.X+manage.Bounds.W/2, manage.Bounds.Y+manage.Bounds.H/2)
	materialManageFrames(tt)
	if a.groupUI.manage || tt.HasText("新建分组") || !tt.Focused("管理分组") {
		t.Fatalf("library editor did not close cleanly: manage %v, focus trigger %v, texts %v", a.groupUI.manage, tt.Focused("管理分组"), tt.Texts())
	}

	if err := tt.Click("管理分组"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	if !a.groupUI.manage {
		t.Fatal("library editor did not reopen after closing")
	}
	tt.Key(0, ui.KeyEscape)
	materialManageFrames(tt)
	if a.groupUI.manage || !tt.Focused("管理分组") {
		t.Fatalf("library editor did not close on Escape: manage %v, focus trigger %v", a.groupUI.manage, tt.Focused("管理分组"))
	}
}

func TestManageGroupsScreenshotsAndAlignment(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, dark := range []bool{false, true} {
			name := "light"
			if dark {
				name = "dark"
			}
			t.Run(fmt.Sprintf("%dx%d-%s", size[0], size[1], name), func(t *testing.T) {
				a, _, _ := materialLibraryApp(t)
				for _, groupName := range []string{"听力", "口语"} {
					if _, err := a.store.CreateGroup(groupName); err != nil {
						t.Fatal(err)
					}
				}
				if err := a.reloadMaterials(); err != nil {
					t.Fatal(err)
				}
				a.openGroupManage()
				tt := newTester(a, size[0], size[1])
				tt.SetDark(dark)
				materialManageFrames(tt)
				stableMaterial(tt)
				saveScreenshot(t, tt, "manage-groups-"+name, size)

				// Names share one left edge; repeated row actions share one
				// column and width; the footer stays inside the window.
				var nameX float32
				for i, text := range []string{"精读", "听力", "口语"} {
					box, ok := tt.Find(text)
					if !ok || box.W <= 0 || box.H <= 0 {
						t.Fatalf("missing group name %q", text)
					}
					if i == 0 {
						nameX = box.X
					} else if box.X != nameX {
						t.Fatalf("group name %q starts at %.1f, want %.1f", text, box.X, nameX)
					}
				}
				first, ok := tt.AccessByRole(ui.RoleButton, "重命名 精读")
				if !ok {
					t.Fatal("missing rename action")
				}
				for _, label := range []string{"重命名 听力", "重命名 口语", "上移 听力", "下移 精读", "删除 精读"} {
					box, ok := tt.AccessByRole(ui.RoleButton, label)
					if !ok || box.Bounds.W <= 0 || box.Bounds.H <= 0 {
						t.Fatalf("missing action %q", label)
					}
					if strings.HasPrefix(label, "重命名") && (box.Bounds.X != first.Bounds.X || box.Bounds.W != first.Bounds.W) {
						t.Fatalf("%q at %v, want the same column as rename %v", label, box.Bounds, first.Bounds)
					}
				}
				newSubmit, ok := tt.AccessByRole(ui.RoleButton, "新建")
				if !ok || newSubmit.Bounds.X < 0 || newSubmit.Bounds.Y < 0 ||
					newSubmit.Bounds.X+newSubmit.Bounds.W > float32(size[0]) ||
					newSubmit.Bounds.Y+newSubmit.Bounds.H > float32(size[1]) {
					t.Fatalf("new-group control is outside the window: %+v", newSubmit.Bounds)
				}
				if !tt.Focused("新分组名称") {
					t.Fatal("the new-group field should keep the focus")
				}

				// Switching a row into rename and delete confirmation must keep
				// the new-group row and the panel in place.
				before := newSubmit.Bounds.Y
				if err := tt.Click("重命名 精读"); err != nil {
					t.Fatal(err)
				}
				materialManageFrames(tt)
				if after, ok := tt.AccessByRole(ui.RoleButton, "新建"); !ok || after.Bounds.Y != before {
					t.Fatalf("rename moved the new-group row: %v -> %v", before, after.Bounds)
				}
				if err := tt.Click("取消"); err != nil {
					t.Fatal(err)
				}
				materialManageFrames(tt)
				if err := tt.Click("删除 口语"); err != nil {
					t.Fatal(err)
				}
				materialManageFrames(tt)
				if after, ok := tt.AccessByRole(ui.RoleButton, "新建"); !ok || after.Bounds.Y != before {
					t.Fatalf("delete confirmation moved the new-group row: %v -> %v", before, after.Bounds)
				}
				if !tt.Focused("取消") {
					t.Fatal("delete confirmation must focus its safe action")
				}
			})
		}
	}
}
