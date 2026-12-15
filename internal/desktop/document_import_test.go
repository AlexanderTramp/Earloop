package desktop

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"earloop/internal/document"
	"github.com/egoist/mygo/ui"
)

func docImportTXT(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func docImportDOCX(t *testing.T, dir, name, paragraphs string) string {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = fmt.Fprintf(w, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>%s</w:body></w:document>`, paragraphs); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err = os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newDocumentImportApp(t *testing.T, groups ...string) *app {
	t.Helper()
	a := newImportTestApp(t, podcastServer(t))
	for _, name := range groups {
		if _, err := a.store.CreateGroup(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	return a
}

func documentImportClickRole(t *testing.T, tt *ui.Tester, role ui.Role, name string) {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if !ok || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		t.Fatalf("missing %v %q: %+v, found %v", role, name, info, ok)
	}
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	documentImportFrames(tt)
}

func documentImportFrames(tt *ui.Tester) {
	for range 3 {
		tt.Frame()
	}
}

func containsText(texts []string, want string) bool {
	for _, text := range texts {
		if text == want {
			return true
		}
	}
	return false
}

func TestDocumentImportGroupsDocumentsAndCommitsAfterConfirmation(t *testing.T) {
	a := newDocumentImportApp(t, "精读", "听力")
	dir := t.TempDir()
	// An existing document with the same body gives the duplicate hint.
	existingPath := docImportTXT(t, dir, "existing.txt", "Hello world. Second sentence.")
	existing, err := document.Read(existingPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.store.ImportDocument(existing, ""); err != nil {
		t.Fatal(err)
	}
	if err = a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	txt := docImportTXT(t, dir, "chat_file_abcdef_001_DayCopy.txt", "Hello world. Second sentence.")
	docx := docImportDOCX(t, dir, "1.Day.docx", `<w:p><w:t>Day</w:t></w:p><w:p><w:t>Hello world. Second sentence.</w:t></w:p>`)
	other := docImportTXT(t, dir, "Other.txt", "Another text. Its second sentence.")
	a.importPaths([]string{txt, docx, other})
	if !a.docImport.open || a.page != pageImport {
		t.Fatalf("preview did not open: open=%v page=%d", a.docImport.open, a.page)
	}
	if docs, err := a.store.Documents(); err != nil || len(docs) != 1 {
		t.Fatalf("preview must not commit before confirmation: %d %v", len(docs), err)
	}
	if groups := documentImportGroups(a.docImport.items); len(groups) != 2 || len(groups[0]) != 2 || a.docImport.items[groups[0][0]].Doc.Format != "docx" {
		t.Fatalf("Candidates must group equal bodies with DOCX first: %+v", groups)
	}
	tt := ui.NewTester(a.view, 1340, 900)
	documentImportFrames(tt)
	for _, text := range []string{"导入文档", "批量分组", "文档", "2 份正文相同", "DOCX · 1.Day", "Hello world. Second sentence.", "DOCX · 1 段 · 2 句", "正文与《existing》相同", "展开对比 2 份"} {
		if !tt.HasText(text) {
			t.Fatalf("preview is missing %q: %v", text, tt.Texts())
		}
	}
	// Non-main duplicates are folded until compared.
	if _, ok := tt.AccessByRole(ui.RoleTextField, "标题 DayCopy"); ok {
		t.Fatal("the duplicate candidate must start folded")
	}
	if err := tt.Click("展开对比 2 份"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if _, ok := tt.AccessByRole(ui.RoleTextField, "标题 DayCopy"); !ok {
		t.Fatal("expanding the group must show the duplicate candidate")
	}
	if err := tt.Click("收起对比 2 份"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)

	// The title is editable in place.
	if err := tt.Click("标题 1.Day"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if !tt.Focused("标题 1.Day") {
		t.Fatal("the title field must take focus")
	}
	tt.Command("selectAll")
	tt.Type("My Day")
	documentImportFrames(tt)
	docxIndex := a.docImport.indexOf(docx)
	if docxIndex < 0 || a.docImport.items[docxIndex].Doc.Title != "My Day" {
		t.Fatalf("edited title was not bound: %+v", a.docImport.items)
	}

	// Batch group and a single item's own group.
	documentImportClickRole(t, tt, ui.RoleMenuButton, "批量分组")
	if err := tt.ChooseMenuItem("精读"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	documentImportClickRole(t, tt, ui.RoleMenuButton, "分组 Other")
	if err := tt.ChooseMenuItem("听力"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if got := a.resolveDocumentGroup(a.docImport.items[a.docImport.indexOf(other)]); got != a.groups[1].ID {
		t.Fatalf("single item group = %q, want %q", got, a.groups[1].ID)
	}
	// The single item group button should show its own choice.
	if !tt.HasText("听力") {
		t.Fatalf("chosen group is not shown: %v", tt.Texts())
	}

	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if a.docImport.open {
		t.Fatal("the preview must close after a successful import")
	}
	if a.page != pageLibrary {
		t.Fatalf("confirmation must go to the library, got page %d", a.page)
	}
	docs, err := a.store.Documents()
	if err != nil || len(docs) != 3 {
		t.Fatalf("documents = %+v, %v", docs, err)
	}
	if err = a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	var foundDocx, foundOther bool
	for _, info := range a.documents {
		switch info.Title {
		case "My Day":
			foundDocx = a.memberships[info.ID] == a.groups[0].ID
		case "Other":
			foundOther = a.memberships[info.ID] == a.groups[1].ID
		}
	}
	if !foundDocx || !foundOther {
		t.Fatalf("imported titles/groups are wrong: docs=%+v memberships=%+v", a.documents, a.memberships)
	}
	if !strings.Contains(a.notice, "已添加 2 份文档") {
		t.Fatalf("notice = %q", a.notice)
	}
}

func TestDocumentImportSeparateCopiesAndIndependentErrors(t *testing.T) {
	a := newDocumentImportApp(t)
	dir := t.TempDir()
	txt := docImportTXT(t, dir, "chat_file_xyz_001_DayCopy.txt", "Hello world. Second sentence.")
	docx := docImportDOCX(t, dir, "1.Day.docx", `<w:p><w:t>Day</w:t></w:p><w:p><w:t>Hello world. Second sentence.</w:t></w:p>`)
	broken1 := filepath.Join(dir, "broken1.docx")
	broken2 := filepath.Join(dir, "broken2.pdf")
	if err := os.WriteFile(broken1, []byte("not a docx"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(broken2, []byte("%PDF-bad"), 0600); err != nil {
		t.Fatal(err)
	}
	a.importPaths([]string{txt, docx, broken1, broken2})
	tt := ui.NewTester(a.view, 1120, 760)
	documentImportFrames(tt)
	tt.Scroll(560, 380, 0, 10000)
	documentImportFrames(tt)
	if !tt.HasText("未解析") || !tt.HasText("重试 broken1.docx") || !tt.HasText("取消 broken2.pdf") {
		t.Fatalf("errors must be listed independently: %v", tt.Texts())
	}
	if b, ok := tt.AccessByRole(ui.RoleButton, "确认导入"); !ok || !b.Disabled {
		t.Fatalf("confirmation must wait for errors to be resolved: %+v %v", b, ok)
	}
	// Repairing one file and retrying succeeds; cancelling the other removes it.
	docImportDOCX(t, dir, "broken1.docx", `<w:p><w:t>Repaired</w:t></w:p><w:p><w:t>It works now.</w:t></w:p>`)
	if err := tt.Click("重试 broken1.docx"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	tt.Scroll(560, 380, 0, 10000)
	documentImportFrames(tt)
	if tt.HasText("重试 broken1.docx") || !tt.HasText("取消 broken2.pdf") {
		t.Fatalf("retry should resolve only its own file: %v", tt.Texts())
	}
	if err := tt.Click("取消 broken2.pdf"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if tt.HasText("未解析") || a.docImport.indexOf(broken2) >= 0 {
		t.Fatal("cancelling an error must remove only that item")
	}
	// Keeping equal bodies separately imports every original with its own ID.
	if err := tt.Click("分别保留"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if _, ok := tt.AccessByRole(ui.RoleTextField, "标题 DayCopy"); !ok {
		t.Fatal("separate copies must all be shown")
	}
	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if a.docImport.open || a.page != pageLibrary {
		t.Fatalf("preview stayed open or wrong page: %v page=%d", a.docImport.open, a.page)
	}
	docs, err := a.store.Documents()
	if err != nil || len(docs) != 3 {
		t.Fatalf("documents = %+v, %v", docs, err)
	}
	ids := map[string]bool{}
	for _, d := range docs {
		ids[d.ID] = true
	}
	if len(ids) != 3 {
		t.Fatalf("kept copies must have independent IDs: %+v", docs)
	}
}

func TestDocumentImportHoldsMixedMediaUntilConfirmation(t *testing.T) {
	a := newDocumentImportApp(t)
	dir := t.TempDir()
	wav := filepath.Join(dir, "talk.wav")
	if err := os.WriteFile(wav, testWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	srt := docImportTXT(t, dir, "talk.srt", "1\n00:00:00,000 --> 00:00:01,000\nHello there.\n")
	txt := docImportTXT(t, dir, "Lesson.txt", "Read this sentence.")
	paths := []string{wav, srt, txt}
	a.importPaths(paths)
	if !a.docImport.open || a.docImport.pending == nil || len(a.docImport.pending.episodes) != 1 {
		t.Fatalf("mixed selection did not prepare media and preview: %+v", a.docImport)
	}
	if items, err := a.store.List(); err != nil || len(items) != 0 {
		t.Fatalf("media must wait for confirmation: %d %v", len(items), err)
	}
	tt := ui.NewTester(a.view, 1340, 900)
	documentImportFrames(tt)
	title := a.docImport.pending.episodes[0].episode.Title
	if title == "" {
		title = filepath.Base(a.docImport.pending.episodes[0].episode.MediaPath)
	}
	for _, text := range []string{"媒体", title, "同时添加 1 份媒体"} {
		if !tt.HasText(text) {
			t.Fatalf("mixed preview is missing %q: %v", text, tt.Texts())
		}
	}
	if err := tt.Click("取消导入"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if a.docImport.open || len(a.docImport.items) != 0 {
		t.Fatal("cancelling the preview must discard it")
	}
	if items, _ := a.store.List(); len(items) != 0 {
		t.Fatal("cancelling must not import the prepared media")
	}
	if docs, _ := a.store.Documents(); len(docs) != 0 {
		t.Fatal("cancelling must not import the document")
	}
	// Now confirm the same selection: both the paired media and the document arrive.
	a.importPaths(paths)
	tt = ui.NewTester(a.view, 1340, 900)
	documentImportFrames(tt)
	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if a.docImport.open || a.page != pageLibrary {
		t.Fatalf("mixed confirmation did not finish: open=%v page=%d", a.docImport.open, a.page)
	}
	items, err := a.store.List()
	if err != nil || len(items) != 1 {
		t.Fatalf("media was not imported: %+v %v", items, err)
	}
	if len(items[0].Episode.Segments) != 1 || items[0].Episode.Segments[0].Text != "Hello there." {
		t.Fatalf("media must keep its paired subtitle, not a fake timeline: %+v", items[0].Episode.Segments)
	}
	if docs, err := a.store.Documents(); err != nil || len(docs) != 1 {
		t.Fatalf("document was not imported: %+v %v", docs, err)
	}
}

func TestDocumentImportScreenshotsAlignmentFocusAndStability(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, dark := range []bool{false, true} {
			theme := "light"
			if dark {
				theme = "dark"
			}
			t.Run(fmt.Sprintf("%dx%d-%s", size[0], size[1], theme), func(t *testing.T) {
				a := newDocumentImportApp(t, "精读", "听力")
				dir := t.TempDir()
				docImportTXT(t, dir, "chat_file_abcdef_001_DayCopy.txt", "Hello world. Second sentence.")
				docImportDOCX(t, dir, "1.Day.docx", `<w:p><w:t>Day</w:t></w:p><w:p><w:t>Hello world. Second sentence.</w:t></w:p>`)
				docImportTXT(t, dir, "Other.txt", "Another text. Its second sentence.")
				a.importPaths([]string{
					filepath.Join(dir, "chat_file_abcdef_001_DayCopy.txt"),
					filepath.Join(dir, "1.Day.docx"),
					filepath.Join(dir, "Other.txt"),
				})
				tt := ui.NewTester(a.view, size[0], size[1])
				tt.SetDark(dark)
				documentImportFrames(tt)
				saveScreenshot(t, tt, "document-import-"+theme, size)

				// The dialog and its controls stay inside the window at both sizes.
				confirm, ok := tt.AccessByRole(ui.RoleButton, "确认导入")
				if !ok {
					t.Fatal("missing confirm action")
				}
				cancel, ok := tt.AccessByRole(ui.RoleButton, "取消导入")
				if !ok {
					t.Fatal("missing cancel action")
				}
				for name, box := range map[string]ui.Rect{"confirm": confirm.Bounds, "cancel": cancel.Bounds} {
					if box.X < 0 || box.Y < 0 || box.X+box.W > float32(size[0]) || box.Y+box.H > float32(size[1]) {
						t.Fatalf("%s is outside the window: %+v", name, box)
					}
				}
				if confirm.Bounds.Y != cancel.Bounds.Y || confirm.Bounds.H != cancel.Bounds.H {
					t.Fatalf("footer actions do not align: %+v %+v", confirm.Bounds, cancel.Bounds)
				}

				// Visible title inputs share one left edge and width.
				first, ok := tt.AccessByRole(ui.RoleTextField, "标题 1.Day")
				if !ok {
					t.Fatalf("missing main title input: %v", tt.Texts())
				}
				second, ok := tt.AccessByRole(ui.RoleTextField, "标题 Other")
				if !ok {
					t.Fatal("missing second document input")
				}
				if first.Bounds.X != second.Bounds.X || first.Bounds.W != second.Bounds.W {
					t.Fatalf("title fields are not aligned: %+v %+v", first.Bounds, second.Bounds)
				}
				if err := tt.Click("标题 1.Day"); err != nil {
					t.Fatal(err)
				}
				documentImportFrames(tt)
				if !tt.Focused("标题 1.Day") {
					t.Fatal("the title field did not take focus")
				}
				beforeConfirm, beforeCancel := confirm.Bounds, cancel.Bounds

				// Expanding the duplicate group keeps the footer controls in place.
				if err := tt.Click("展开对比 2 份"); err != nil {
					t.Fatal(err)
				}
				documentImportFrames(tt)
				if after, ok := tt.AccessByRole(ui.RoleButton, "确认导入"); !ok || after.Bounds != beforeConfirm {
					t.Fatalf("expand moved confirm: %v -> %+v", beforeConfirm, after.Bounds)
				}
				if _, ok := tt.AccessByRole(ui.RoleTextField, "标题 DayCopy"); !ok {
					t.Fatal("expanded duplicate is missing")
				}
				// Switching to separate copies keeps the footer stable and shows all items.
				if err := tt.Click("分别保留"); err != nil {
					t.Fatal(err)
				}
				documentImportFrames(tt)
				if after, ok := tt.AccessByRole(ui.RoleButton, "确认导入"); !ok || after.Bounds != beforeConfirm {
					t.Fatalf("separate moved confirm: %v -> %+v", beforeConfirm, after.Bounds)
				}
				if after, ok := tt.AccessByRole(ui.RoleButton, "取消导入"); !ok || after.Bounds != beforeCancel {
					t.Fatalf("separate moved cancel: %v -> %+v", beforeCancel, after.Bounds)
				}
				saveScreenshot(t, tt, "document-import-"+theme+"-separate", size)
				if err := tt.Click("保留主文本"); err != nil {
					t.Fatal(err)
				}
				documentImportFrames(tt)
				if after, ok := tt.AccessByRole(ui.RoleButton, "确认导入"); !ok || after.Bounds != beforeConfirm {
					t.Fatalf("main text moved confirm: %v -> %+v", beforeConfirm, after.Bounds)
				}
			})
		}
	}
}

func docImportPDF(t *testing.T, dir, name string, pages [][]string) string {
	t.Helper()
	n := len(pages)
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", ""}
	var pageRefs []string
	for i := range pages {
		pageRefs = append(pageRefs, fmt.Sprintf("%d 0 R", 3+i))
	}
	fontNumber := 2 + 2*n + 1
	objects[1] = fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] /Resources << /Font << /F %d 0 R >> >> >>", n, strings.Join(pageRefs, " "), fontNumber)
	stream := func(s string) string { return fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(s), s) }
	for i := range pages {
		objects = append(objects, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /Contents %d 0 R >>", 3+n+i))
	}
	for _, lines := range pages {
		var b strings.Builder
		for _, line := range lines {
			fmt.Fprintf(&b, "BT (%s) Tj ET\n", line)
		}
		objects = append(objects, stream(b.String()))
	}
	objects = append(objects, "<< /Type /Font /Subtype /Type0 /BaseFont /STSong-Light /Encoding /UniGB-UCS2-H >>")
	var buf, offsets strings.Builder
	buf.WriteString("%PDF-1.4\n")
	for i, obj := range objects {
		fmt.Fprintf(&offsets, "%010d 00000 n \n", buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n%strailer\n<< /Root 1 0 R /Size %d >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, offsets.String(), len(objects)+1, buf.Len())
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(buf.String()), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func documentImportReplace(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	tt.Command("selectAll")
	tt.Type(text)
	documentImportFrames(tt)
}

func TestDocumentImportPDFRangeTrimAndLessonNumber(t *testing.T) {
	a := newDocumentImportApp(t)
	dir := t.TempDir()
	path := docImportPDF(t, dir, "4.Book.pdf", [][]string{
		{"Book Header", "First page body.", "Book Footer"},
		{"Book Header", "Second page body.", "Book Footer"},
		{"Book Header", "Third page body.", "Book Footer"},
	})
	full, err := document.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if full.PageCount != 3 || len(full.Paragraphs) != 9 {
		t.Fatalf("fixture = pages %d, paragraphs %d", full.PageCount, len(full.Paragraphs))
	}
	existing := full
	existing.Title, existing.LessonNumber = "Book", "4"
	if _, err = a.store.ImportDocument(existing, ""); err != nil {
		t.Fatal(err)
	}
	if err = a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	a.importPaths([]string{path})
	tt := ui.NewTester(a.view, 1120, 760)
	documentImportFrames(tt)
	item := &a.docImport.items[0]
	if item.PDFFirst != "1" || item.PDFLast != "3" || item.TrimHeaders || item.PDFErr != "" {
		t.Fatalf("a PDF must start with its whole range: %+v", item)
	}
	if len(item.Doc.Paragraphs) != 9 || len(item.Doc.Sentences) == 0 {
		t.Fatalf("whole document not kept: %d paragraphs, %d sentences", len(item.Doc.Paragraphs), len(item.Doc.Sentences))
	}
	if item.Doc.Title != "Book" || item.Doc.LessonNumber != "4" {
		t.Fatalf("title must not repeat the lesson number: title=%q lesson=%q", item.Doc.Title, item.Doc.LessonNumber)
	}
	for _, text := range []string{"起始页", "结束页", "去除重复页眉页脚", "课程序号", "已有《Book》", "共 3 页 · 9 段"} {
		if !tt.HasText(text) {
			t.Fatalf("PDF preview is missing %q: %v", text, tt.Texts())
		}
	}
	documentImportReplace(t, tt, "起始页 4.Book", "2")
	documentImportReplace(t, tt, "结束页 4.Book", "3")
	if len(item.Doc.Paragraphs) != 6 || item.Doc.BodyHash == full.BodyHash {
		t.Fatalf("range edit did not rebuild the snapshot: %d paragraphs", len(item.Doc.Paragraphs))
	}
	if texts := tt.Texts(); !containsText(texts, "同一文件已有《Book》") || containsText(texts, "已有《Book》") {
		t.Fatalf("duplicate hint did not follow the new range: %v", texts)
	}
	if got := a.documentImportDuplicate(*item); got != "同一文件已有《Book》" {
		t.Fatalf("duplicate hint = %q", got)
	}

	if err := tt.Click("去除重复页眉页脚"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if !item.TrimHeaders || len(item.Doc.Paragraphs) != 2 {
		t.Fatalf("trimming headers/footers failed: trim=%v paragraphs=%+v", item.TrimHeaders, item.Doc.Paragraphs)
	}
	if !tt.HasText("Second page body.") || tt.HasText("Book Header") {
		t.Fatalf("excerpt or body did not update after trimming: %v", tt.Texts())
	}

	// Invalid ranges report in place and keep confirmation disabled.
	documentImportReplace(t, tt, "结束页 4.Book", "9")
	if item.PDFErr != "页码范围无效" || !tt.HasText("页码范围无效") {
		t.Fatalf("bad range error = %q", item.PDFErr)
	}
	if confirm, ok := tt.AccessByRole(ui.RoleButton, "确认导入"); !ok || !confirm.Disabled {
		t.Fatalf("confirm must be disabled for an invalid range: %+v %v", confirm, ok)
	}
	documentImportReplace(t, tt, "结束页 4.Book", "3")
	if item.PDFErr != "" {
		t.Fatalf("valid range did not clear the error: %q", item.PDFErr)
	}

	// The lesson number is editable, and the title loses a duplicate prefix on commit.
	documentImportReplace(t, tt, "课程序号 4.Book", "5")
	documentImportReplace(t, tt, "标题 4.Book", "5. New Book")
	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	docs, err := a.store.Documents()
	if err != nil {
		t.Fatal(err)
	}
	var saved document.Document
	var found bool
	for _, info := range docs {
		if info.Title == "New Book" {
			saved, _, err = a.store.ReadDocument(info.ID)
			if err != nil {
				t.Fatal(err)
			}
			found = true
		}
	}
	if !found {
		t.Fatalf("imported document not found: %+v", docs)
	}
	if saved.LessonNumber != "5" || saved.Title != "New Book" {
		t.Fatalf("lesson/title not committed cleanly: lesson=%q title=%q", saved.LessonNumber, saved.Title)
	}
	if len(saved.Paragraphs) != 2 || saved.Paragraphs[0].Text != "Second page body." || saved.Paragraphs[1].Text != "Third page body." {
		t.Fatalf("trimmed range was not saved: %+v", saved.Paragraphs)
	}
}

func TestDocumentImportPDFDefaultsKeepWholeDocument(t *testing.T) {
	a := newDocumentImportApp(t)
	dir := t.TempDir()
	path := docImportPDF(t, dir, "Whole.pdf", [][]string{
		{"Book Header", "First page body.", "Book Footer"},
		{"Book Header", "Second page body.", "Book Footer"},
		{"Book Header", "Third page body.", "Book Footer"},
	})
	a.importPaths([]string{path})
	tt := ui.NewTester(a.view, 1340, 900)
	documentImportFrames(tt)
	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	docs, err := a.store.Documents()
	if err != nil || len(docs) != 1 {
		t.Fatalf("documents = %+v, %v", docs, err)
	}
	saved, _, err := a.store.ReadDocument(docs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Paragraphs) != 9 || len(saved.Sentences) == 0 {
		t.Fatalf("unconfirmed edits must leave the whole document: %d paragraphs", len(saved.Paragraphs))
	}
	var joined []string
	for _, paragraph := range saved.Paragraphs {
		joined = append(joined, paragraph.Text)
	}
	text := strings.Join(joined, " | ")
	if !strings.Contains(text, "Book Header") || !strings.Contains(text, "Third page body.") || !strings.Contains(text, "Book Footer") {
		t.Fatalf("whole document paragraphs were trimmed or ranged: %+v", saved.Paragraphs)
	}
}

func TestDocumentImportPDFControlsFitBothThemes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, dark := range []bool{false, true} {
			theme := "light"
			if dark {
				theme = "dark"
			}
			t.Run(fmt.Sprintf("%dx%d-%s", size[0], size[1], theme), func(t *testing.T) {
				a := newDocumentImportApp(t)
				dir := t.TempDir()
				path := docImportPDF(t, dir, "Fit.pdf", [][]string{
					{"Book Header", "First page body.", "Book Footer"},
					{"Book Header", "Second page body.", "Book Footer"},
				})
				a.importPaths([]string{path})
				tt := ui.NewTester(a.view, size[0], size[1])
				tt.SetDark(dark)
				documentImportFrames(tt)
				saveScreenshot(t, tt, "document-import-pdf-"+theme, size)
				confirm, ok := tt.AccessByRole(ui.RoleButton, "确认导入")
				if !ok || confirm.Bounds.X < 0 || confirm.Bounds.Y < 0 ||
					confirm.Bounds.X+confirm.Bounds.W > float32(size[0]) || confirm.Bounds.Y+confirm.Bounds.H > float32(size[1]) {
					t.Fatalf("confirm outside window: %+v", confirm.Bounds)
				}
				for _, label := range []string{"起始页 Fit", "结束页 Fit", "标题 Fit", "课程序号 Fit"} {
					field, ok := tt.AccessByRole(ui.RoleTextField, label)
					if !ok || field.Bounds.W <= 0 || field.Bounds.H <= 0 ||
						field.Bounds.X < 0 || field.Bounds.Y < 0 ||
						field.Bounds.X+field.Bounds.W > float32(size[0]) || field.Bounds.Y+field.Bounds.H > float32(size[1]) {
						t.Fatalf("field %q is missing or outside the window: %+v (found %v)", label, field.Bounds, ok)
					}
				}
				trim, ok := tt.AccessByRole(ui.RoleCheckBox, "去除重复页眉页脚")
				if !ok || trim.Checked || trim.Bounds.X < 0 || trim.Bounds.Y < 0 ||
					trim.Bounds.X+trim.Bounds.W > float32(size[0]) || trim.Bounds.Y+trim.Bounds.H > float32(size[1]) {
					t.Fatalf("trim option is missing, checked or outside the window: %+v (found %v)", trim, ok)
				}
				if err := tt.Click("课程序号 Fit"); err != nil {
					t.Fatal(err)
				}
				documentImportFrames(tt)
				if !tt.Focused("课程序号 Fit") {
					t.Fatal("the lesson number field did not take focus")
				}
				before := confirm.Bounds
				if err := tt.Click("去除重复页眉页脚"); err != nil {
					t.Fatal(err)
				}
				documentImportFrames(tt)
				if after, ok := tt.AccessByRole(ui.RoleButton, "确认导入"); !ok || after.Bounds != before {
					t.Fatalf("trimming moved the footer: %v -> %+v", before, after.Bounds)
				}
			})
		}
	}
}

func TestDocumentImportDeduplicatesPathsAndDisambiguatesSameNames(t *testing.T) {
	a := newDocumentImportApp(t)
	root := t.TempDir()
	dirA, dirB := filepath.Join(root, "A"), filepath.Join(root, "B")
	if err := os.MkdirAll(dirA, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirB, 0o700); err != nil {
		t.Fatal(err)
	}
	pathA := docImportTXT(t, dirA, "Lesson.txt", "Same body. Same second.")
	pathB := docImportTXT(t, dirB, "Lesson.txt", "Same body. Same second.")
	// The direct file, its directory, and repeated paths all point at the same files.
	a.importPaths([]string{pathA, dirA, pathB, pathB})
	if len(a.docImport.items) != 2 {
		t.Fatalf("duplicate paths were kept: %+v", a.docImport.items)
	}
	if a.docImport.items[0].Path != pathA || a.docImport.items[1].Path != pathB {
		t.Fatalf("deduplication changed order: %+v", a.docImport.items)
	}
	if groups := documentImportGroups(a.docImport.items); len(groups) != 1 || len(groups[0]) != 2 {
		t.Fatalf("same-body candidates must form one group: %+v", groups)
	}
	tt := ui.NewTester(a.view, 1340, 900)
	documentImportFrames(tt)
	if !tt.HasText("TXT · Lesson (A)") || !tt.HasText("Lesson (A)") {
		t.Fatalf("duplicate names need directory labels: %v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "标题 Lesson (A)"); !ok {
		t.Fatal("the primary title field is not uniquely named")
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "标题 Lesson (B)"); ok {
		t.Fatal("the folded candidate must stay hidden")
	}
	documentImportClickRole(t, tt, ui.RoleMenuButton, "主文本")
	if err := tt.ChooseMenuItem("TXT · Lesson (B)"); err != nil {
		t.Fatalf("same-name candidate menu is ambiguous: %v", err)
	}
	documentImportFrames(tt)
	if !tt.HasText("TXT · Lesson (B)") {
		t.Fatalf("the candidate menu entry was not shown: %v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "标题 Lesson (B)"); !ok {
		t.Fatal("switching the main text did not show the chosen candidate")
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "标题 Lesson (A)"); ok {
		t.Fatal("the old main candidate should be folded")
	}
	if err := tt.Click("展开对比 2 份"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if _, ok := tt.AccessByRole(ui.RoleTextField, "标题 Lesson (A)"); !ok {
		t.Fatal("expanded candidates need unique fields")
	}
	// While editing a candidate, controls that could hide its editor are disabled.
	documentImportClickRole(t, tt, ui.RoleMenuButton, "分组 Lesson (A)")
	if err := tt.ChooseMenuItem("新建分组…"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if !a.docImport.groupEditor.active {
		t.Fatal("item editor did not open")
	}
	if b, ok := tt.AccessByRole(ui.RoleMenuButton, "主文本"); !ok || !b.Disabled {
		t.Fatalf("main text control must be disabled while editing: %+v %v", b, ok)
	}
	if b, ok := tt.AccessByRole(ui.RoleButton, "收起对比 2 份"); !ok || !b.Disabled {
		t.Fatalf("collapse control must be disabled while editing: %+v %v", b, ok)
	}
	if err := tt.Click("分别保留"); err == nil {
		documentImportFrames(tt)
	}
	if a.docImport.items[a.docImport.indexOf(pathA)].Group != "" || a.docImport.groupEditor.path != pathA {
		t.Fatalf("mode control changed state while editing: %+v", a.docImport.groupEditor)
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "新分组名称"); !ok {
		t.Fatal("editing controls hid the active item editor")
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "标题 Lesson (A)"); !ok {
		t.Fatal("the edited candidate disappeared while editing")
	}
	documentImportClickRole(t, tt, ui.RoleButton, "取消新建分组")
	if b, ok := tt.AccessByRole(ui.RoleButton, "收起对比 2 份"); !ok || b.Disabled {
		t.Fatalf("collapse control stayed disabled after cancel: %+v %v", b, ok)
	}
}

func TestDocumentImportCancelLastFailedDocKeepsMixedMediaConfirmable(t *testing.T) {
	a := newDocumentImportApp(t)
	dir := t.TempDir()
	wav := filepath.Join(dir, "talk.wav")
	if err := os.WriteFile(wav, testWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	srt := docImportTXT(t, dir, "talk.srt", "1\n00:00:00,000 --> 00:00:01,000\nHello there.\n")
	broken := filepath.Join(dir, "broken.pdf")
	if err := os.WriteFile(broken, []byte("%PDF-bad"), 0600); err != nil {
		t.Fatal(err)
	}
	a.importPaths([]string{wav, srt, broken})
	if !a.docImport.open || !a.docImport.hasMedia() || len(a.docImport.items) != 1 || a.docImport.items[0].Err == "" {
		t.Fatalf("mixed fixture did not prepare as expected: %+v", a.docImport)
	}
	tt := ui.NewTester(a.view, 1120, 760)
	documentImportFrames(tt)
	if b, ok := tt.AccessByRole(ui.RoleButton, "确认导入"); !ok || !b.Disabled {
		t.Fatalf("confirm must wait while the document is broken: %+v %v", b, ok)
	}
	if err := tt.Click("取消 broken.pdf"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if !a.docImport.open || len(a.docImport.items) != 0 || !a.docImport.hasMedia() {
		t.Fatalf("cancelling the last failed document discarded the media: %+v", a.docImport)
	}
	if !tt.HasText("媒体") || !tt.HasText("同时添加 1 份媒体") {
		t.Fatalf("media preview disappeared: %v", tt.Texts())
	}
	if b, ok := tt.AccessByRole(ui.RoleButton, "确认导入"); !ok || b.Disabled {
		t.Fatalf("confirm must be enabled once only media remains: %+v %v", b, ok)
	}
	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if a.docImport.open || a.page != pageLibrary {
		t.Fatalf("preview stayed open or wrong page: open=%v page=%d", a.docImport.open, a.page)
	}
	items, err := a.store.List()
	if err != nil || len(items) != 1 {
		t.Fatalf("prepared media was not imported: %+v %v", items, err)
	}
	if docs, err := a.store.Documents(); err != nil || len(docs) != 0 {
		t.Fatalf("the cancelled document was imported: %+v %v", docs, err)
	}
}

func documentGroupID(t *testing.T, a *app, name string) string {
	t.Helper()
	for _, group := range a.groups {
		if group.Name == name {
			return group.ID
		}
	}
	t.Fatalf("group %q not found: %+v", name, a.groups)
	return ""
}

func TestDocumentImportGroupCreationBatchAndSingle(t *testing.T) {
	a := newDocumentImportApp(t, "精读", "听力")
	dir := t.TempDir()
	one := docImportTXT(t, dir, "One.txt", "First body.")
	two := docImportTXT(t, dir, "Two.txt", "Second body.")
	a.importPaths([]string{one, two})
	tt := ui.NewTester(a.view, 1340, 900)
	documentImportFrames(tt)

	// Keep one item in its own group; a later batch choice must not overwrite it.
	documentImportClickRole(t, tt, ui.RoleMenuButton, "分组 Two")
	if err := tt.ChooseMenuItem("听力"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	listeningID := documentGroupID(t, a, "听力")
	twoItem := &a.docImport.items[a.docImport.indexOf(two)]
	if twoItem.UseBatch || twoItem.Group != listeningID {
		t.Fatalf("single item group was not kept: %+v", twoItem)
	}
	documentImportReplace(t, tt, "标题 One", "Own Title")
	documentImportReplace(t, tt, "课程序号 One", "7")

	documentImportClickRole(t, tt, ui.RoleMenuButton, "批量分组")
	if err := tt.ChooseMenuItem("新建分组…"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if !a.docImport.groupEditor.active || a.docImport.groupEditor.path != "" {
		t.Fatalf("batch editor did not open: %+v", a.docImport.groupEditor)
	}
	if !tt.Focused("新分组名称") {
		t.Fatal("the inline group input must take focus")
	}
	if b, ok := tt.AccessByRole(ui.RoleButton, "确认导入"); !ok || !b.Disabled {
		t.Fatalf("confirm must be disabled while editing a group: %+v %v", b, ok)
	}
	if b, ok := tt.AccessByRole(ui.RoleButton, "新建分组"); !ok || !b.Disabled {
		t.Fatalf("empty group name must disable creating: %+v %v", b, ok)
	}
	beforeGroups := len(a.groups)
	tt.Key(0, ui.KeyEnter)
	documentImportFrames(tt)
	if len(a.groups) != beforeGroups || !a.docImport.groupEditor.active {
		t.Fatalf("Enter on an empty name must not create a group: %+v", a.groups)
	}
	tt.Type("Batch")
	documentImportFrames(tt)
	if b, ok := tt.AccessByRole(ui.RoleButton, "新建分组"); !ok || b.Disabled {
		t.Fatalf("a non-empty name must enable creating: %+v %v", b, ok)
	}
	tt.Key(0, ui.KeyEnter)
	documentImportFrames(tt)
	if a.docImport.groupEditor.active {
		t.Fatal("Enter must create and close the group editor")
	}
	if !a.docImport.open {
		docs, _ := a.store.Documents()
		t.Fatalf("Enter must not confirm the document import: docs=%d notice=%q groups=%+v batch=%q", len(docs), a.notice, a.groups, a.docImport.batchGroup)
	}
	if docs, err := a.store.Documents(); err != nil || len(docs) != 0 {
		t.Fatalf("creating a group imported documents early: %+v %v", docs, err)
	}
	batchID := documentGroupID(t, a, "Batch")
	if a.docImport.batchGroup != batchID {
		t.Fatalf("new batch group was not selected: %q, want %q", a.docImport.batchGroup, batchID)
	}
	oneItem := &a.docImport.items[a.docImport.indexOf(one)]
	if !oneItem.UseBatch || oneItem.Doc.Title != "Own Title" || oneItem.Doc.LessonNumber != "7" {
		t.Fatalf("batch creation lost title, lesson or batch selection: %+v", oneItem)
	}
	twoItem = &a.docImport.items[a.docImport.indexOf(two)]
	if twoItem.UseBatch || twoItem.Group != listeningID {
		t.Fatalf("batch creation overwrote the single item group: %+v", twoItem)
	}
	if b, ok := tt.AccessByRole(ui.RoleButton, "确认导入"); !ok || b.Disabled {
		t.Fatalf("confirm should be enabled after creating: %+v %v", b, ok)
	}
	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	docs, err := a.store.Documents()
	if err != nil || len(docs) != 2 {
		t.Fatalf("documents = %+v, %v", docs, err)
	}
	if err = a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	for _, info := range a.documents {
		switch info.Title {
		case "Own Title":
			if a.memberships[info.ID] != batchID {
				t.Fatalf("batch document membership = %q, want %q", a.memberships[info.ID], batchID)
			}
		case "Two":
			if a.memberships[info.ID] != listeningID {
				t.Fatalf("single document membership = %q, want %q", a.memberships[info.ID], listeningID)
			}
		}
	}
}

func TestDocumentImportGroupCreationSingleDuplicateCancelKeyboardAndReopen(t *testing.T) {
	a := newDocumentImportApp(t, "精读")
	dir := t.TempDir()
	path := docImportPDF(t, dir, "Fit.pdf", [][]string{
		{"Book Header", "First page body.", "Book Footer"},
		{"Book Header", "Second page body.", "Book Footer"},
		{"Book Header", "Third page body.", "Book Footer"},
	})
	a.importPaths([]string{path})
	tt := ui.NewTester(a.view, 1120, 760)
	documentImportFrames(tt)
	existingID := documentGroupID(t, a, "精读")

	// Closing the whole preview while editing leaves no input or error behind.
	documentImportClickRole(t, tt, ui.RoleMenuButton, "分组 Fit")
	if err := tt.ChooseMenuItem("新建分组…"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	tt.Type("残留")
	documentImportFrames(tt)
	documentImportClickRole(t, tt, ui.RoleButton, "取消导入")
	if a.docImport.open || a.docImport.groupEditor != (documentImportGroupEditor{}) {
		t.Fatalf("closing the preview did not clear the group editor: %+v", a.docImport.groupEditor)
	}
	if len(a.groups) != 1 {
		t.Fatalf("closing the preview created a group: %+v", a.groups)
	}
	a.importPaths([]string{path})
	tt = ui.NewTester(a.view, 1120, 760)
	documentImportFrames(tt)
	if a.docImport.groupEditor.active || tt.HasText("新分组名称") || tt.HasText("新建分组") {
		t.Fatalf("reopening kept group editor residue: %+v", a.docImport.groupEditor)
	}

	// Give the item an existing group, then edit its title, lesson and PDF options.
	documentImportClickRole(t, tt, ui.RoleMenuButton, "分组 Fit")
	if err := tt.ChooseMenuItem("精读"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	documentImportReplace(t, tt, "起始页 Fit", "2")
	documentImportReplace(t, tt, "结束页 Fit", "3")
	if err := tt.Click("去除重复页眉页脚"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	documentImportReplace(t, tt, "标题 Fit", "Custom")
	documentImportReplace(t, tt, "课程序号 Fit", "9")
	item := &a.docImport.items[0]
	if item.PDFFirst != "2" || item.PDFLast != "3" || !item.TrimHeaders || item.Doc.Title != "Custom" || item.Doc.LessonNumber != "9" || len(item.Doc.Paragraphs) != 2 {
		t.Fatalf("precondition edits failed: %+v", item)
	}

	// Duplicate names report in place; empty names disable creation.
	documentImportClickRole(t, tt, ui.RoleMenuButton, "分组 Fit")
	if err := tt.ChooseMenuItem("新建分组…"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if !tt.Focused("新分组名称") {
		t.Fatal("single-item group input must take focus")
	}
	if b, ok := tt.AccessByRole(ui.RoleButton, "确认导入"); !ok || !b.Disabled {
		t.Fatalf("confirm must be disabled while editing a group: %+v %v", b, ok)
	}
	tt.Type("精读")
	documentImportFrames(tt)
	tt.Key(0, ui.KeyEnter)
	documentImportFrames(tt)
	if a.docImport.groupEditor.err != errGroupNameTaken.Error() || !tt.HasText(errGroupNameTaken.Error()) {
		t.Fatalf("duplicate group error = %q", a.docImport.groupEditor.err)
	}
	if len(a.groups) != 1 || !a.docImport.groupEditor.active {
		t.Fatalf("duplicate creation changed groups or closed editor: %+v", a.groups)
	}
	if !tt.Focused("新分组名称") {
		t.Fatal("the input should keep focus after a duplicate error")
	}
	tt.Command("selectAll")
	tt.Key(0, ui.KeyBackspace)
	documentImportFrames(tt)
	if a.docImport.groupEditor.name != "" || a.docImport.groupEditor.err != "" {
		t.Fatalf("clearing the name should clear the error: %+v", a.docImport.groupEditor)
	}
	if b, ok := tt.AccessByRole(ui.RoleButton, "新建分组"); !ok || !b.Disabled {
		t.Fatalf("empty name must disable creating: %+v %v", b, ok)
	}
	tt.Key(0, ui.KeyEnter)
	documentImportFrames(tt)
	if len(a.groups) != 1 || !a.docImport.groupEditor.active {
		t.Fatal("empty Enter must not create or close the editor")
	}

	// Cancel restores the old selection and leaves the document untouched.
	documentImportClickRole(t, tt, ui.RoleButton, "取消新建分组")
	if a.docImport.groupEditor.active || tt.HasText("新分组名称") {
		t.Fatal("cancelling did not close the inline editor")
	}
	item = &a.docImport.items[0]
	if item.UseBatch || item.Group != existingID || !tt.HasText("精读") {
		t.Fatalf("cancel lost the previous group selection: %+v", item)
	}
	if item.Doc.Title != "Custom" || item.Doc.LessonNumber != "9" || item.PDFFirst != "2" || item.PDFLast != "3" || !item.TrimHeaders {
		t.Fatalf("cancel lost document settings: %+v", item)
	}

	// Reopening starts empty, and Enter creates and selects the new group for this path only.
	documentImportClickRole(t, tt, ui.RoleMenuButton, "分组 Fit")
	if err := tt.ChooseMenuItem("新建分组…"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	if a.docImport.groupEditor.name != "" || a.docImport.groupEditor.err != "" || !tt.Focused("新分组名称") {
		t.Fatalf("reopened editor has residue or lost focus: %+v", a.docImport.groupEditor)
	}
	tt.Type("新单组")
	documentImportFrames(tt)
	tt.Key(0, ui.KeyEnter)
	documentImportFrames(tt)
	if a.docImport.groupEditor.active {
		t.Fatal("Enter on the group input did not close the editor")
	}
	if !a.docImport.open {
		t.Fatal("Enter on the group input confirmed the import")
	}
	newID := documentGroupID(t, a, "新单组")
	item = &a.docImport.items[0]
	if item.UseBatch || item.Group != newID {
		t.Fatalf("new single group was not selected for the path: %+v", item)
	}
	if item.Doc.Title != "Custom" || item.Doc.LessonNumber != "9" || item.PDFFirst != "2" || item.PDFLast != "3" || !item.TrimHeaders || len(item.Doc.Paragraphs) != 2 {
		t.Fatalf("group creation lost title, lesson or PDF settings: %+v", item)
	}
	if docs, err := a.store.Documents(); err != nil || len(docs) != 0 {
		t.Fatalf("creating a group imported the document early: %+v %v", docs, err)
	}
	if b, ok := tt.AccessByRole(ui.RoleButton, "确认导入"); !ok || b.Disabled {
		t.Fatalf("confirm should be enabled after creating: %+v %v", b, ok)
	}
	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	docs, err := a.store.Documents()
	if err != nil || len(docs) != 1 {
		t.Fatalf("documents = %+v, %v", docs, err)
	}
	saved, _, err := a.store.ReadDocument(docs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Title != "Custom" || saved.LessonNumber != "9" || len(saved.Paragraphs) != 2 {
		t.Fatalf("committed document lost settings: title=%q lesson=%q paragraphs=%d", saved.Title, saved.LessonNumber, len(saved.Paragraphs))
	}
	if a.memberships[docs[0].ID] != newID {
		t.Fatalf("committed membership = %q, want %q", a.memberships[docs[0].ID], newID)
	}
}

func TestDocumentImportGroupNewStateScreenshots(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, dark := range []bool{false, true} {
			theme := "light"
			if dark {
				theme = "dark"
			}
			t.Run(fmt.Sprintf("%dx%d-%s", size[0], size[1], theme), func(t *testing.T) {
				a := newDocumentImportApp(t, "精读")
				dir := t.TempDir()
				path := docImportTXT(t, dir, "Lesson.txt", "A short body.")
				a.importPaths([]string{path})
				tt := ui.NewTester(a.view, size[0], size[1])
				tt.SetDark(dark)
				documentImportFrames(tt)

				documentImportClickRole(t, tt, ui.RoleMenuButton, "批量分组")
				if err := tt.ChooseMenuItem("新建分组…"); err != nil {
					t.Fatal(err)
				}
				documentImportFrames(tt)
				tt.Type("新分组")
				documentImportFrames(tt)
				if !tt.Focused("新分组名称") {
					t.Fatal("batch inline input did not keep focus")
				}
				if b, ok := tt.AccessByRole(ui.RoleButton, "确认导入"); !ok || !b.Disabled {
					t.Fatalf("confirm must stay disabled while editing: %+v %v", b, ok)
				}
				for _, label := range []string{"新分组名称", "取消新建分组", "新建分组"} {
					info, ok := tt.Access(label)
					if !ok || info.Bounds.W <= 0 || info.Bounds.H <= 0 ||
						info.Bounds.X < 0 || info.Bounds.Y < 0 ||
						info.Bounds.X+info.Bounds.W > float32(size[0]) || info.Bounds.Y+info.Bounds.H > float32(size[1]) {
						t.Fatalf("%q is missing or outside the window: %+v (found %v)", label, info.Bounds, ok)
					}
				}
				saveScreenshot(t, tt, "document-import-group-new-"+theme, size)

				documentImportClickRole(t, tt, ui.RoleButton, "取消新建分组")
				documentImportClickRole(t, tt, ui.RoleMenuButton, "分组 Lesson")
				if err := tt.ChooseMenuItem("新建分组…"); err != nil {
					t.Fatal(err)
				}
				documentImportFrames(tt)
				tt.Type("新分组")
				documentImportFrames(tt)
				if !tt.Focused("新分组名称") {
					t.Fatal("item inline input did not keep focus")
				}
				if b, ok := tt.AccessByRole(ui.RoleButton, "确认导入"); !ok || !b.Disabled {
					t.Fatalf("confirm must stay disabled while editing an item group: %+v %v", b, ok)
				}
				saveScreenshot(t, tt, "document-import-group-new-item-"+theme, size)
			})
		}
	}
}
