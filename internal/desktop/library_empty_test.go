package desktop

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLibraryEmptyOffersFirstLessonAndImport(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, _ := newProviderApp(t)
		a.page = pageLibrary
		a.thumbs.fetch = func(string) ([]byte, error) { return nil, os.ErrNotExist }
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		for _, label := range []string{"素材库里还没有内容", "下载并练习", "新概念英语"} {
			if !tt.HasText(label) {
				t.Errorf("%v missing %s", size, label)
			}
		}
		if tt.HasText("管理分组") {
			t.Errorf("%v: an empty library without groups hides group management", size)
		}
		saveScreenshot(t, tt, "empty-library", size)
		if tt.HasText("搜索标题") {
			t.Error("empty library offers a search with no results")
		}
		a.firstLessonFailed = true
		tt.Frame()
		if !tt.HasText("重试") {
			t.Error("first lesson should allow retry")
		}
		studyClick(t, tt, "添加素材")
		tt.Frame()
		if a.page != pageImport {
			t.Error("did not open import")
		}
	}
}

func TestLibraryEmptyKeepsGroupManagementWithExistingGroups(t *testing.T) {
	a, _ := newProviderApp(t)
	a.page = pageLibrary
	a.thumbs.fetch = func(string) ([]byte, error) { return nil, os.ErrNotExist }
	if _, err := a.store.CreateGroup("精读"); err != nil {
		t.Fatal(err)
	}
	if err := a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if !tt.HasText("管理分组") {
		t.Fatal("an empty library with existing groups must keep group management reachable")
	}
	if err := tt.Click("管理分组"); err != nil {
		t.Fatal(err)
	}
	materialManageFrames(tt)
	if !a.groupUI.manage || !tt.Focused("新分组名称") {
		t.Fatalf("group management did not open from the empty library: manage %v focus %v", a.groupUI.manage, tt.Focused("新分组名称"))
	}
	tt.Key(0, ui.KeyEscape)
	materialManageFrames(tt)
	if a.groupUI.manage || !tt.Focused("管理分组") {
		t.Fatalf("closing group management must return focus: manage %v focus %v", a.groupUI.manage, tt.Focused("管理分组"))
	}
}
