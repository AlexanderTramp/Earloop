package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"earloop/internal/study"

	"github.com/egoist/mygo/ui"
)

func writeCoverPNG(t *testing.T, dir, name string, shade uint8) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, solidPNG(t, shade), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestImportCoverImageAppliesToLocalMediaAndDocuments(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	dir := t.TempDir()
	coverA := writeCoverPNG(t, dir, "cover-a.png", 24)
	coverB := writeCoverPNG(t, dir, "cover-b.png", 120)
	picked := coverA
	var titles []string
	a.coverPicker = func(title string) (string, error) {
		titles = append(titles, title)
		return picked, nil
	}

	a.page = pageImport
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if err := tt.Click("选择封面图片"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(titles) != 1 || !strings.Contains(titles[0], "封面") {
		t.Fatalf("cover dialog titles = %q", titles)
	}
	if a.importCover != coverA || a.importCoverFile == "" {
		t.Fatalf("chosen cover = %q / %q", a.importCover, a.importCoverFile)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "更换封面图片"); !ok {
		t.Fatal("the chosen cover must offer changing it")
	}

	// A local media pair imported from files gets the chosen cover.
	wav := filepath.Join(dir, "talk.wav")
	if err := os.WriteFile(wav, testWAV(), 0o600); err != nil {
		t.Fatal(err)
	}
	srt := docImportTXT(t, dir, "talk.srt", "1\n00:00:00,000 --> 00:00:01,000\nHello there.\n")
	mediaCover := a.importCoverFile
	a.importPaths([]string{wav, srt})
	tt.Frame()
	if len(a.items) != 1 {
		t.Fatalf("local media was not imported: %d items", len(a.items))
	}
	id := a.items[0].Episode.ID
	if a.covers[id] != mediaCover {
		t.Fatalf("media cover = %q, want %q", a.covers[id], mediaCover)
	}
	if got := a.episodeThumb(a.items[0].Episode); got != coverAddress(mediaCover) {
		t.Fatalf("episode thumb = %q, want %q", got, coverAddress(mediaCover))
	}
	if bmp := a.thumbImage(a.materialCoverAddress(id)); bmp == nil {
		t.Fatal("the stored cover did not decode as a picture")
	}
	if a.importCover != "" || a.importCoverFile != "" {
		t.Fatal("the cover must be cleared after it was applied")
	}

	// The cover survives reloading the material state.
	a.covers = nil
	if err := a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	if a.covers[id] != mediaCover {
		t.Fatalf("cover not loaded after reload: %v", a.covers)
	}

	// A document imported from the preview uses the cover selected in its dialog.
	picked = coverB
	a.page = pageImport
	tt = newTester(a, 1340, 900)
	tt.Frame()
	if err := tt.Click("选择封面图片"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	docCover := a.importCoverFile
	if docCover == "" || docCover == mediaCover {
		t.Fatalf("second cover = %q", docCover)
	}
	txt := docImportTXT(t, dir, "Reader.txt", "Hello world. Another line.")
	a.importPaths([]string{txt})
	tt = newTester(a, 1340, 900)
	documentImportFrames(tt)
	if !a.docImport.open {
		t.Fatal("document preview did not open")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "更换导入封面"); !ok {
		t.Fatal("the preview must show the chosen cover")
	}
	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	docs, err := a.store.Documents()
	if err != nil || len(docs) != 1 {
		t.Fatalf("documents = %+v, %v", docs, err)
	}
	if a.covers[docs[0].ID] != docCover {
		t.Fatalf("document cover = %q, want %q", a.covers[docs[0].ID], docCover)
	}
	if a.importCover != "" || a.importCoverFile != "" {
		t.Fatal("the cover must be cleared after the document import")
	}
}

func TestImportCoverRejectsANonImage(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	bad := filepath.Join(t.TempDir(), "not-an-image.png")
	if err := os.WriteFile(bad, []byte("plain text"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.coverPicker = func(string) (string, error) { return bad, nil }
	a.page = pageImport
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if err := tt.Click("选择封面图片"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.importCover != "" || a.importCoverFile != "" {
		t.Fatalf("invalid image was kept: %q %q", a.importCover, a.importCoverFile)
	}
	if !strings.Contains(a.err, "封面图片无法使用") {
		t.Fatalf("error = %q", a.err)
	}
}

func TestLibraryCardSetsCoverForLocalFilesAndDocuments(t *testing.T) {
	a, _, doc := materialLibraryApp(t)
	dir := t.TempDir()
	picked := writeCoverPNG(t, dir, "cover.png", 60)
	a.coverPicker = func(string) (string, error) { return picked, nil }
	tt := newTester(a, 1340, 900)
	stableMaterial(tt)

	clickMaterialMenu(t, tt, "My own file", "设置封面")
	stableMaterial(tt)
	if a.covers["own"] == "" {
		t.Fatalf("local episode cover was not saved: %v", a.covers)
	}
	var ep study.Episode
	for _, item := range a.items {
		if item.Episode.ID == "own" {
			ep = item.Episode
		}
	}
	if got := a.episodeThumb(ep); got != a.materialCoverAddress("own") || got == "" {
		t.Fatalf("episode thumb = %q, want %q", got, a.materialCoverAddress("own"))
	}
	if a.thumbImage(a.materialCoverAddress("own")) == nil {
		t.Fatal("the episode cover did not load")
	}

	clickMaterialMenu(t, tt, "Reading Lesson", "设置封面")
	stableMaterial(tt)
	if a.covers[doc] == "" {
		t.Fatalf("document cover was not saved: %v", a.covers)
	}
	if got := a.materialCoverAddress(doc); got != coverAddress(a.covers[doc]) || a.thumbImage(got) == nil {
		t.Fatalf("document cover address = %q", got)
	}
}

func TestSidebarListsMaterialGroupsAndOpensThem(t *testing.T) {
	a, group, _ := materialLibraryApp(t)
	a.page = pageHome
	tt := newTester(a, 1340, 900)
	tt.Frame()
	studyClick(t, tt, "素材与订阅")
	entry, ok := tt.AccessByRole(ui.RoleButton, "打开分组 精读")
	if !ok || entry.Bounds.W <= 0 || entry.Bounds.H <= 0 {
		t.Fatalf("sidebar group entry missing: %+v %v", entry, ok)
	}
	if err := tt.Click("打开分组 精读"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if a.page != pageLibrary || a.groupUI.filter != group || !a.groupUI.byGroup {
		t.Fatalf("group click: page=%d filter=%q byGroup=%v", a.page, a.groupUI.filter, a.groupUI.byGroup)
	}
	if !tt.HasText("Reading Lesson") || tt.HasText("My own file") {
		t.Fatal("the sidebar group must show only that group's materials")
	}
	current, _ := tt.AccessByRole(ui.RoleButton, "打开分组 精读")
	if current.Current != ui.CurrentPage {
		t.Fatal("the chosen group is not marked current")
	}
	if library, _ := tt.AccessByRole(ui.RoleButton, "全部本地素材"); library.Current == ui.CurrentPage {
		t.Fatal("素材库 must not look chosen while a group filters the library")
	}

	if err := tt.Click("全部本地素材"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if a.groupUI.filter != "" || a.page != pageLibrary {
		t.Fatalf("素材库 must clear the group filter: %q page=%d", a.groupUI.filter, a.page)
	}
	if !tt.HasText("Reading Lesson") || !tt.HasText("My own file") {
		t.Fatal("素材库 must show all materials again")
	}

	if err := a.store.RenameGroup(group, "阅读"); err != nil {
		t.Fatal(err)
	}
	if err := a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "打开分组 阅读"); !ok {
		t.Fatal("renamed group did not update in the sidebar")
	}
	if err := a.store.DeleteGroup(group); err != nil {
		t.Fatal(err)
	}
	if err := a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "打开分组 阅读"); ok {
		t.Fatal("deleted group remained in the sidebar")
	}
}

func TestMaterialCoverAndGroupSidebarFitBothSizes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, dark := range []bool{false, true} {
			theme := "light"
			if dark {
				theme = "dark"
			}
			t.Run(fmt.Sprintf("%dx%d-%s", size[0], size[1], theme), func(t *testing.T) {
				a, _, _ := materialLibraryApp(t)
				cover := writeCoverPNG(t, t.TempDir(), "cover.png", 70)
				file, err := a.storeCoverFile(cover)
				if err != nil {
					t.Fatal(err)
				}
				a.importCover, a.importCoverFile = cover, file
				a.page = pageImport
				tt := newTester(a, size[0], size[1])
				tt.SetDark(dark)
				documentImportFrames(tt)
				for _, label := range []string{"更换封面图片", "移除封面图片", "打开分组 精读"} {
					if label == "打开分组 精读" {
						saveScreenshot(t, tt, "material-cover-"+theme, size)
						studyClick(t, tt, "素材与订阅")
						stableMaterial(tt)
					}
					info, ok := tt.AccessByRole(ui.RoleButton, label)
					if !ok || info.Bounds.W <= 0 || info.Bounds.H <= 0 ||
						info.Bounds.X < 0 || info.Bounds.Y < 0 ||
						info.Bounds.X+info.Bounds.W > float32(size[0]) || info.Bounds.Y+info.Bounds.H > float32(size[1]) {
						t.Fatalf("%q is missing or outside the window: %+v (found %v)", label, info.Bounds, ok)
					}
				}
				saveScreenshot(t, tt, "material-groups-"+theme, size)
			})
		}
	}
}
