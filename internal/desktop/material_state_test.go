package desktop

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"earloop/internal/document"
)

func TestMaterialStateLoadsAtStartupAndClearsOnReset(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	group, err := a.store.CreateGroup("精读")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "Lesson.txt")
	if err = os.WriteFile(path, []byte("The first sentence.\n\nThe second sentence.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := document.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	id, err := a.store.ImportDocument(d, group)
	if err != nil {
		t.Fatal(err)
	}

	if err = a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	if len(a.documents) != 1 || a.documents[0].ID != id || a.documents[0].Title != d.Title ||
		a.documents[0].FileHash != d.FileHash || a.documents[0].BodyHash != d.BodyHash {
		t.Fatalf("documents = %+v, want one %q", a.documents, id)
	}
	if len(a.groups) != 1 || a.groups[0].ID != group || a.groups[0].Name != "精读" {
		t.Fatalf("groups = %+v", a.groups)
	}
	if a.memberships[id] != group || len(a.memberships) != 1 {
		t.Fatalf("memberships = %+v", a.memberships)
	}
	if a.player != nil {
		t.Fatal("loading reading materials must not open a player")
	}

	a.resetEarloop()
	if len(a.documents) != 0 || len(a.groups) != 0 || len(a.memberships) != 0 {
		t.Fatalf("materials remain after reset: %v %v %v", a.documents, a.groups, a.memberships)
	}
	if !reflect.DeepEqual(a.docImport, documentImportState{}) ||
		!reflect.DeepEqual(a.reader, documentReaderState{}) ||
		!reflect.DeepEqual(a.groupUI, materialGroupState{}) {
		t.Fatal("material UI state remains after reset")
	}
	if docs, err := a.store.Documents(); err != nil || len(docs) != 0 {
		t.Fatalf("stored documents remain: %v %v", docs, err)
	}
	if groups, err := a.store.Groups(); err != nil || len(groups) != 0 {
		t.Fatalf("stored groups remain: %v %v", groups, err)
	}
	if memberships, err := a.store.Memberships(); err != nil || len(memberships) != 0 {
		t.Fatalf("stored memberships remain: %v %v", memberships, err)
	}
}
