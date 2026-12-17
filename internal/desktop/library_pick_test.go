package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLibraryPicksEpisodesAndDeletesThem(t *testing.T) {
	a, downloaded, own := deletionApp(t)
	a.page = pageLibrary
	tt := newTester(a, 1340, 900)
	if tt.HasText("全选") {
		t.Fatal("picking starts only when asked")
	}
	if err := tt.Click("选择"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("全选") || !tt.HasText("已选 0 集") || tt.HasText("删除所选") {
		t.Fatal("picking shows the select-all box and nothing to delete yet")
	}
	// A click on the row picks the episode instead of opening it.
	if err := tt.Click("Downloaded talk"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.pick.ids["mine"] || a.page != pageLibrary || !tt.HasText("已选 1 集") {
		t.Fatalf("picked %v on page %d", a.pick.ids, a.page)
	}
	// The select-all box picks every shown episode, and again, none.
	if err := tt.Click("全选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.pick.ids["mine"] || !a.pick.ids["own"] || !tt.HasText("已选 2 集") {
		t.Fatalf("picked %v", a.pick.ids)
	}
	if err := tt.Click("全选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	materials := a.materials()
	visible := materialVisibleIDs(materialRows(materials, a.libraryQuery, a.groupUI.filter, a.memberships, a.groups, a.groupUI.byGroup), materials)
	if len(a.pickedIDs(visible)) != 0 {
		t.Fatalf("picked %v", a.pick.ids)
	}
	// Deleting asks first, then deletes the picked ones only.
	if err := tt.Click("Downloaded talk"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("删除所选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.items) != 2 || !tt.HasText("确认删除 1 集") {
		t.Fatal("the first click only asks")
	}
	if err := tt.Click("确认删除 1 集"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.items) != 1 || a.items[0].Episode.ID != "own" || exists(downloaded) || !exists(own) {
		t.Fatalf("items = %d", len(a.items))
	}
	if a.pick.active || a.notice != "已删除 1 集。订阅里仍可重新下载。" {
		t.Fatalf("pick %+v notice %q", a.pick, a.notice)
	}
}

func TestLibraryHeaderAndCompactCardsAtBothSizes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, _, _ := deletionApp(t)
		a.page = pageLibrary
		tt := newTester(a, size[0], size[1])
		stableMaterial(tt)
		title := textNode(t, tt, "素材库")
		count := textNode(t, tt, "2 份素材")
		if count.Y < title.Y+title.H-1 {
			t.Fatalf("%v: the material count must sit under the 素材库 title: title %v count %v", size, title, count)
		}
		view, viewOK := tt.AccessByRole(ui.RoleButton, "按来源")
		manage, manageOK := tt.AccessByRole(ui.RoleButton, "管理分组")
		pick, pickOK := tt.AccessByRole(ui.RoleButton, "选择")
		if !viewOK || !manageOK || !pickOK {
			t.Fatalf("%v: header controls missing: view=%v manage=%v pick=%v", size, viewOK, manageOK, pickOK)
		}
		if manage.Bounds.H != heightLarge || pick.Bounds.H != heightLarge || view.Bounds.H < heightControl-4 {
			t.Fatalf("%v: header controls must share one height: view %v manage %v pick %v", size, view.Bounds, manage.Bounds, pick.Bounds)
		}
		if manage.Bounds.X < title.X+title.W {
			t.Fatalf("%v: header actions must sit to the right of the title: title %v manage %v", size, title, manage.Bounds)
		}
		if search, ok := tt.AccessByRole(ui.RoleTextField, "搜索素材"); !ok || search.Bounds.Y < count.Y+count.H {
			t.Fatalf("%v: the search field must sit below the header: %v %v", size, search, ok)
		}
		card, ok := tt.AccessByRole(ui.RoleButton, "Downloaded talk")
		if !ok || card.Bounds.W < libraryCardMinWidth || card.Bounds.H < 100 || card.Bounds.W <= card.Bounds.H {
			t.Fatalf("%v: compact horizontal card collapsed: %+v, found %v", size, card.Bounds, ok)
		}
		// The three horizontal cards share the available width at both sizes.
		width := min(listPageWidth, float32(size[0])-a.sidebarSpan()-2*space5)
		assertNear(t, "three library columns", card.Bounds.W, (width-2*libraryGap)/3)
		saveScreenshot(t, tt, "library-header", size)
	}
}

func TestLibraryPickIgnoresEpisodesTheSearchHides(t *testing.T) {
	a, _, _ := deletionApp(t)
	a.pick.begin()
	a.pick.set("mine", true)
	a.pick.set("own", true)
	a.libraryQuery = "my own"
	materials := a.materials()
	visible := materialVisibleIDs(materialRows(materials, a.libraryQuery, a.groupUI.filter, a.memberships, a.groups, a.groupUI.byGroup), materials)
	if got := a.pickedIDs(visible); len(got) != 1 || got[0] != "own" {
		t.Fatalf("picked = %v", got)
	}
}
