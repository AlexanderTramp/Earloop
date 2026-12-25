package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"earloop/internal/document"
	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// materialLibraryApp is a library with two episodes, one group and one reading
// document in that group.
func materialLibraryApp(t *testing.T) (a *app, group, doc string) {
	t.Helper()
	a, _, _ = deletionApp(t)
	group, err := a.store.CreateGroup("精读")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "Reading Lesson.txt")
	if err = os.WriteFile(path, []byte("The first sentence.\n\nThe second sentence.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := document.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = a.store.ImportDocument(d, group)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	a.page = pageLibrary
	return a, group, doc
}

func clickMaterial(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
}

// clickMaterialMenu opens a card's more menu and chooses one action.
func clickMaterialMenu(t *testing.T, tt *ui.Tester, title, item string) {
	t.Helper()
	if err := tt.Click("更多 " + title); err != nil {
		t.Fatalf("open more menu of %q: %v", title, err)
	}
	if err := tt.ChooseMenuItem(item); err != nil {
		t.Fatalf("choose %q for %q: %v", item, title, err)
	}
}

func TestLibraryMaterialsShareSearchAndGroupControls(t *testing.T) {
	a, _, _ := materialLibraryApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	for _, text := range []string{"文档", "Reading Lesson", "本地文件", "My own file"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q in the source view", text)
		}
	}

	// One search narrows both documents and media.
	a.libraryQuery = "reading"
	tt.Frame()
	if !tt.HasText("Reading Lesson") || tt.HasText("My own file") {
		t.Fatal("search must keep matching documents and hide other materials")
	}
	a.libraryQuery = "own file"
	tt.Frame()
	if tt.HasText("Reading Lesson") || !tt.HasText("My own file") {
		t.Fatal("search must keep matching media and hide other materials")
	}
	a.libraryQuery = ""
	tt.Frame()

	clickMaterial(t, tt, "按分组")
	tt.Frame()
	for _, text := range []string{"精读", "未分组", "Reading Lesson", "My own file"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q in the group view", text)
		}
	}

	clickMaterial(t, tt, "筛选分组：全部分组")
	if err := tt.ChooseMenuItem("精读"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Reading Lesson") || tt.HasText("My own file") {
		t.Fatal("the group filter must keep only that group's materials")
	}

	clickMaterial(t, tt, "筛选分组：精读")
	if err := tt.ChooseMenuItem("未分组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("Reading Lesson") || !tt.HasText("My own file") {
		t.Fatal("the ungrouped filter must keep only ungrouped materials")
	}

	clickMaterial(t, tt, "筛选分组：未分组")
	if err := tt.ChooseMenuItem("全部分组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickMaterial(t, tt, "按来源")
	tt.Frame()
	if !tt.HasText("文档") || !tt.HasText("Reading Lesson") {
		t.Fatal("returning to the source view must list documents again")
	}
}

func TestLibraryGroupFilterFallsBackWhenItsGroupIsDeleted(t *testing.T) {
	a, group, _ := materialLibraryApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	clickMaterial(t, tt, "按分组")
	tt.Frame()
	clickMaterial(t, tt, "筛选分组：全部分组")
	if err := tt.ChooseMenuItem("精读"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.groupUI.filter != group || tt.HasText("My own file") {
		t.Fatal("the group filter was not applied")
	}
	if err := a.store.DeleteGroup(group); err != nil {
		t.Fatal(err)
	}
	if err := a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.groupUI.filter != "" {
		t.Fatalf("a filter for a deleted group must fall back to all groups, got %q", a.groupUI.filter)
	}
	if !tt.HasText("My own file") || !tt.HasText("Reading Lesson") || !tt.HasText("未分组") {
		t.Fatal("all materials must show after the deleted group's filter falls back")
	}
}

func TestLibraryMaterialsPickMoveAndDelete(t *testing.T) {
	a, group, doc := materialLibraryApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	clickMaterial(t, tt, "选择")
	tt.Frame()
	clickMaterial(t, tt, "Reading Lesson")
	tt.Frame()
	clickMaterial(t, tt, "My own file")
	tt.Frame()
	if !a.pick.ids[doc] || !a.pick.ids["own"] {
		t.Fatalf("picked = %v", a.pick.ids)
	}

	clickMaterial(t, tt, "移动所选到分组")
	if err := tt.ChooseMenuItem("未分组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := a.memberships[doc]; ok {
		t.Fatalf("the document was not moved to ungrouped: %v", a.memberships)
	}

	clickMaterial(t, tt, "移动所选到分组")
	if err := tt.ChooseMenuItem("精读"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.memberships[doc] != group || a.memberships["own"] != group {
		t.Fatalf("memberships = %v, want both in %q", a.memberships, group)
	}

	// Deleting picked materials keeps the existing episode deletion and also
	// deletes a picked document.
	clickMaterial(t, tt, "My own file")
	tt.Frame()
	clickMaterial(t, tt, "删除所选")
	tt.Frame()
	if !tt.HasText(documentDeleteHint) || tt.HasText(deleteHint) {
		t.Fatal("a document's deletion must not promise it can be downloaded again")
	}
	clickMaterial(t, tt, "确认删除 1 项")
	tt.Frame()
	docs, err := a.store.Documents()
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 0 || len(a.documents) != 0 {
		t.Fatalf("documents remain: %v %v", docs, a.documents)
	}
	if len(a.items) != 2 {
		t.Fatalf("deleting a document must keep media: %d", len(a.items))
	}
}

// stableMaterial waits out the library's entrance animation before checking
// or capturing what is laid out.
func stableMaterial(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
}

// assertCardPixelsVisible checks that a material card has its real box and
// painted content, not just a blank grid cell.
func assertCardPixelsVisible(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, label)
	// A poster on the next shelf may be partially clipped at minimum height.
	if ok && info.Bounds.H > 0 && info.Bounds.H < 100 {
		x, y := info.Bounds.X+20, info.Bounds.Y+5
		tt.Scroll(x, y, 0, 250)
		stableMaterial(tt)
		info, ok = tt.AccessByRole(ui.RoleButton, label)
		defer func() { tt.Scroll(x, y, 0, -1000); stableMaterial(tt) }()
	}
	if !ok || info.Bounds.W < 120 || info.Bounds.H < 100 {
		t.Fatalf("card %q is missing or collapsed: %+v", label, info.Bounds)
	}
	img := tt.Image()
	b := info.Bounds
	colors := map[uint32]bool{}
	for y := int(b.Y); y < int(b.Y+b.H); y += 2 {
		for x := int(b.X); x < int(b.X+b.W); x += 2 {
			r, g, bl, _ := img.At(x, y).RGBA()
			colors[uint32(r>>8)<<16|uint32(g>>8)<<8|uint32(bl>>8)] = true
		}
	}
	if len(colors) < 8 {
		t.Fatalf("card %q has only %d colours; its content was not painted", label, len(colors))
	}
}

func TestLibraryMaterialsSwitchKeepsControlsAndMatchesSizes(t *testing.T) {
	sizes := [][2]int{{1340, 900}, {1120, 760}}
	for _, size := range sizes {
		for _, dark := range []bool{false, true} {
			theme := "light"
			if dark {
				theme = "dark"
			}
			name := fmt.Sprintf("%dx%d-%s", size[0], size[1], theme)
			t.Run(name, func(t *testing.T) {
				a, _, _ := materialLibraryApp(t)
				tt := newTester(a, size[0], size[1])
				tt.SetDark(dark)
				stableMaterial(tt)
				if !tt.HasText("Reading Lesson") || !tt.HasText("My own file") {
					t.Fatal("the source view must show both document and media cards")
				}
				assertCardPixelsVisible(t, tt, "Reading Lesson")
				assertCardPixelsVisible(t, tt, "My own file")
				saveScreenshot(t, tt, "library-source-"+theme, size)

				view, viewOK := tt.Find("按来源")
				manage, manageOK := tt.AccessByRole(ui.RoleButton, "管理分组")
				pick, pickOK := tt.AccessByRole(ui.RoleButton, "选择")
				filter, filterOK := tt.AccessByRole(ui.RoleMenuButton, "筛选分组：全部分组")
				if !viewOK || !manageOK || !pickOK || !filterOK {
					t.Fatalf("toolbar controls missing: view=%v manage=%v pick=%v filter=%v", viewOK, manageOK, pickOK, filterOK)
				}
				if filter.Bounds.X+filter.Bounds.W > manage.Bounds.X+1 || manage.Bounds.X+manage.Bounds.W > pick.Bounds.X+1 {
					t.Fatalf("toolbar controls overlap or wrap: filter=%v manage=%v pick=%v", filter.Bounds, manage.Bounds, pick.Bounds)
				}
				if delta := centerY(manage.Bounds) - centerY(pick.Bounds); delta < -3 || delta > 3 {
					t.Fatalf("toolbar controls are not on one line: %v vs %v", manage.Bounds, pick.Bounds)
				}
				if delta := centerY(view) - centerY(manage.Bounds); delta < -3 || delta > 3 {
					t.Fatalf("view switch and actions are not centered together: %v vs %v", view, manage.Bounds)
				}
				before := []ui.Rect{view, filter.Bounds, manage.Bounds, pick.Bounds}

				clickMaterial(t, tt, "按分组")
				stableMaterial(tt)
				if !tt.HasText("精读") || !tt.HasText("未分组") {
					t.Fatal("the group view must show its sections")
				}
				assertCardPixelsVisible(t, tt, "Reading Lesson")
				assertCardPixelsVisible(t, tt, "My own file")
				saveScreenshot(t, tt, "library-groups-"+theme, size)
				afterView, _ := tt.Find("按来源")
				afterFilter, _ := tt.AccessByRole(ui.RoleMenuButton, "筛选分组：全部分组")
				afterManage, _ := tt.AccessByRole(ui.RoleButton, "管理分组")
				afterPick, _ := tt.AccessByRole(ui.RoleButton, "选择")
				after := []ui.Rect{afterView, afterFilter.Bounds, afterManage.Bounds, afterPick.Bounds}
				for i := range before {
					if absRect(before[i], after[i]) > 1 {
						t.Fatalf("control %d moved after switching views: %v -> %v", i, before[i], after[i])
					}
				}

				// A card stays clickable after switching to the group view.
				clickMaterial(t, tt, "Reading Lesson")
				stableMaterial(tt)
				if a.page != pageDocument {
					t.Fatal("the document card is not clickable after switching views")
				}
				clickMaterial(t, tt, "返回素材库")
				stableMaterial(tt)
				if a.page != pageLibrary {
					t.Fatal("the library did not return")
				}

				clickMaterial(t, tt, "选择")
				stableMaterial(tt)
				clickMaterial(t, tt, "Reading Lesson")
				stableMaterial(tt)
				assertCardPixelsVisible(t, tt, "Reading Lesson")
				saveScreenshot(t, tt, "library-pick-"+theme, size)
				done, doneOK := tt.AccessByRole(ui.RoleButton, "完成")
				if !doneOK {
					t.Fatal("picking must offer the done button")
				}
				if absRect(done.Bounds, after[3]) > 1 {
					t.Fatalf("starting picking shifted its control: %v -> %v", after[3], done.Bounds)
				}

				// Every toolbar action is reachable by Tab and shows focus.
				focused := false
				for range len(tt.AccessAll()) + 1 {
					if tt.Focused("管理分组") {
						focused = true
						break
					}
					tt.Key(0, ui.KeyTab)
					tt.Frame()
				}
				if !focused {
					t.Fatal("manage groups is unreachable by Tab")
				}
			})
		}
	}
}

func centerY(r ui.Rect) float32 { return r.Y + r.H/2 }

func absRect(a, b ui.Rect) float32 {
	d := func(x, y float32) float32 {
		if x > y {
			return x - y
		}
		return y - x
	}
	return max(max(d(a.X, b.X), d(a.Y, b.Y)), max(d(a.W, b.W), d(a.H, b.H)))
}

func TestLibraryDocumentDeleteVeilUsesDocumentHint(t *testing.T) {
	a, _, _ := materialLibraryApp(t)
	tt := newTester(a, 1340, 900)
	stableMaterial(tt)
	clickMaterialMenu(t, tt, "Reading Lesson", "删除")
	tt.Frame()
	if !tt.HasText("删除这份文档？") || !tt.HasText(documentDeleteHint) || tt.HasText(deleteHint) {
		t.Fatal("the document delete veil must use the document hint")
	}
	clickMaterial(t, tt, "取消")
	tt.Frame()
	if a.confirmDelete != "" || a.page != pageLibrary {
		t.Fatal("cancelling the document delete must keep the library as it was")
	}
}

func TestLibrarySyntheticDocumentKeepsDocumentCardAndHint(t *testing.T) {
	for _, batch := range []bool{false, true} {
		mode := "single"
		if batch {
			mode = "batch"
		}
		t.Run(mode, func(t *testing.T) {
			a, _, doc := materialLibraryApp(t)
			docObj, _, err := a.store.ReadDocument(doc)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(docObj.Path, []byte("The first sentence.\n\nThe second sentence.\n"), 0600); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(a.dataDir, "media")
			if err = os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			wav := filepath.Join(dir, doc+".wav")
			parts := filepath.Join(dir, doc+".parts")
			other := filepath.Join(dir, "unrelated.mp3")
			for _, f := range []string{wav, other} {
				if err = os.WriteFile(f, []byte("derived"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err = os.MkdirAll(parts, 0700); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(parts, "p1"), []byte("part"), 0600); err != nil {
				t.Fatal(err)
			}
			ep := study.Episode{
				ID: doc, Title: "Reading Lesson", MediaPath: wav,
				Source: "文档 · 合成朗读", TranscriptVersion: "doc-" + doc,
				Segments: []study.Segment{{ID: "s1", Start: 0, End: 1, Text: "The first sentence."}},
			}
			if err = a.store.SaveEpisode(ep); err != nil {
				t.Fatal(err)
			}
			if err = a.store.SaveSession(doc, study.Session{SegmentID: "s1", Position: .5}); err != nil {
				t.Fatal(err)
			}
			items, err := a.store.List()
			if err != nil {
				t.Fatal(err)
			}
			a.items = items
			if err = a.reloadMaterials(); err != nil {
				t.Fatal(err)
			}
			if got := len(a.materials()); got != 3 {
				t.Fatalf("materials = %d, want the document and two media once each", got)
			}
			tt := newTester(a, 1340, 900)
			stableMaterial(tt)
			if !tt.HasText("3 份素材") || !tt.HasText("文档 · 已合成") {
				t.Fatalf("the library must count and mark the original document only: %v", tt.Texts())
			}
			if !batch {
				clickMaterialMenu(t, tt, "Reading Lesson", "删除")
				tt.Frame()
				if !tt.HasText("删除这份文档？") || !tt.HasText(documentDeleteHint) || tt.HasText(deleteHint) {
					t.Fatal("a narrated document must keep the document deletion question and hint")
				}
				if err := tt.Click("确认删除"); err != nil {
					t.Fatal(err)
				}
			} else {
				clickMaterial(t, tt, "选择")
				stableMaterial(tt)
				clickMaterial(t, tt, "Reading Lesson")
				stableMaterial(tt)
				clickMaterial(t, tt, "删除所选")
				tt.Frame()
				if !tt.HasText(documentDeleteHint) || tt.HasText(deleteHint) {
					t.Fatal("batch deleting a narrated document must keep the document hint")
				}
				if err := tt.Click("确认删除 1 项"); err != nil {
					t.Fatal(err)
				}
			}
			tt.Frame()
			docs, err := a.store.Documents()
			if err != nil {
				t.Fatal(err)
			}
			if len(docs) != 0 || len(a.documents) != 0 || len(a.items) != 2 {
				t.Fatalf("deleting the narrated document removed documents=%d items=%d", len(docs), len(a.items))
			}
			if _, ok, err := a.store.Episode(doc); err != nil || ok {
				t.Fatalf("the synthesized playback record remains: ok=%v err=%v", ok, err)
			}
			if len(a.historyItems()) != 0 {
				t.Fatal("the synthesized playback history remains")
			}
			if _, err := os.Stat(docObj.Path); err != nil {
				t.Fatalf("the original document file was deleted: %v", err)
			}
			for _, path := range []string{wav, parts} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("derived cache %s remains: %v", path, err)
				}
			}
			if _, err := os.Stat(other); err != nil {
				t.Fatalf("unrelated file was deleted: %v", err)
			}
		})
	}
}

func TestLibraryDocumentCardOpensDocument(t *testing.T) {
	a, _, _ := materialLibraryApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	clickMaterial(t, tt, "Reading Lesson")
	tt.Frame()
	if a.page != pageDocument {
		t.Fatalf("clicking a document card must open the document page, got %v", a.page)
	}
}

func TestLibraryCardsUseMoreMenuAndKeyboardAccess(t *testing.T) {
	a, _, doc := materialLibraryApp(t)
	a.items = append(a.items, library.Item{Episode: study.Episode{ID: doc, Title: "Reading Lesson", TranscriptVersion: "v",
		Segments: []study.Segment{{ID: "s1", Start: 0, End: 1, Text: "One."}, {ID: "s2", Start: 1, End: 2, Text: "Two."}}},
		Session: study.Session{SegmentID: "s2"}})
	tt := newTester(a, 1340, 900)
	stableMaterial(tt)
	for _, title := range []string{"My own file", "Reading Lesson"} {
		focused := false
		for range len(tt.AccessAll()) + 30 {
			if tt.Focused("更多 " + title) {
				focused = true
				break
			}
			tt.Key(0, ui.KeyTab)
			tt.Frame()
		}
		if !focused {
			t.Fatalf("more menu for %q is unreachable by Tab", title)
		}
		if err := tt.Click("更多 " + title); err != nil {
			t.Fatal(err)
		}
		menu := tt.Menu()
		if len(menu) < 3 {
			t.Fatalf("%s more menu = %v, want cover and delete", title, menu)
		}
		tt.CloseMenu()
		tt.Frame()
	}
	if a.documentProgress(doc) == 0 {
		t.Fatal("a document with real sentence progress must report it")
	}
	a.items = a.items[:2]
	if got := a.documentProgress(doc); got != 0 {
		t.Fatalf("a plain document must not have progress, got %v", got)
	}
}

func TestLibraryContentColumnKeepsOuterMargins(t *testing.T) {
	for _, c := range []struct {
		width       int
		left, right float32
	}{
		{1340, 296, 24},
		{1120, 250, 20},
	} {
		a, _, _ := materialLibraryApp(t)
		a.libraryQuery = ""
		tt := newTester(a, c.width, 900)
		stableMaterial(tt)
		title, ok := tt.Find("3 份素材")
		if !ok {
			t.Fatalf("%d: missing library count", c.width)
		}
		if title.X < c.left {
			t.Fatalf("%d: title starts at %.1f, want at least %.1f", c.width, title.X, c.left)
		}
		pick, ok := tt.AccessByRole(ui.RoleButton, "选择")
		if !ok {
			t.Fatalf("%d: missing pick button", c.width)
		}
		if margin := float32(c.width) - (pick.Bounds.X + pick.Bounds.W); margin < c.right {
			t.Fatalf("%d: right margin %.1f is below %.1f", c.width, margin, c.right)
		}
		if pick.Bounds.X+pick.Bounds.W-title.X > float32(c.width)-c.left-c.right+1 {
			t.Fatalf("%d: library content is wider than the reading column: %.1f", c.width, pick.Bounds.X+pick.Bounds.W-title.X)
		}
	}
}
