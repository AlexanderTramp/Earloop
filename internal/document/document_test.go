package document

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string, b []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func wordFixture(t *testing.T, body string) []byte {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = fmt.Fprintf(w, "<w:document xmlns:w=\"http://schemas.openxmlformats.org/wordprocessingml/2006/main\"><w:body>%s</w:body></w:document>", body); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPreview(t *testing.T) {
	txt := fixture(t, "chat_file_abc_001_1.Day.txt", []byte("\uFEFFDr. Lee paid 3.50.It worked!\r\nGo.\rGo."))
	word := fixture(t, "1.Day.docx", wordFixture(t, "<w:p><w:t>Day</w:t></w:p><w:p><w:r><w:t>Dr. L</w:t></w:r><w:r><w:t>ee paid</w:t><w:tab/><w:t>3.50.</w:t><w:br/><w:t>It worked!</w:t></w:r></w:p><w:p><w:t>Go. Go.</w:t></w:p>"))
	a, err := Read(txt)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Read(word)
	if err != nil {
		t.Fatal(err)
	}
	if a.Title != "1.Day" || b.LessonNumber != "1" || b.Title != "Day" || b.Paragraphs[0].Text != "Dr. Lee paid\t3.50.\nIt worked!" || len(a.Paragraphs) != 3 {
		t.Fatal(a, b)
	}
	if a.FileHash == b.FileHash || !reflect.DeepEqual(Candidates([]Document{a, b}), [][]int{{1, 0}}) {
		t.Fatal(a, b)
	}
	if len(a.Sentences) != 4 || a.Sentences[0].Text != "Dr. Lee paid 3.50." || a.Sentences[2].ID == a.Sentences[3].ID {
		t.Fatal(a.Sentences)
	}
}

func TestBrokenInput(t *testing.T) {
	for name, b := range map[string][]byte{"bad.txt": {255}, "empty.txt": []byte("  "), "bad.pdf": []byte("%PDF-bad"), "bad.docx": wordFixture(t, "<w:p>"), "oversize.txt": bytes.Repeat([]byte("x"), maxBody+1)} {
		if _, err := Read(fixture(t, name, b)); err == nil {
			t.Error(name)
		}
	}
}

func TestParagraphBoundary(t *testing.T) {
	d := Document{Paragraphs: []Paragraph{{Text: "Ask Dr.", Page: 1}, {Text: "Green. “Yes!”", Page: 2}}}
	if err := d.segment(); err != nil {
		t.Fatal(err)
	}
	if len(d.Sentences) != 2 || d.Sentences[0].Text != "Ask Dr. Green." || d.Sentences[0].Last != 1 || d.Sentences[1].Text != "“Yes!”" {
		t.Fatal(d)
	}
}

// Build a tiny two-page file with a Chinese font and a standard xref table.
func pdfFixture(text1, text2 string) []byte {
	stream := func(s string) string { return fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(s), s) }
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 2 /Kids [3 0 R 4 0 R] /Resources << /Font << /F 7 0 R >> >> >>",
		"<< /Type /Page /Parent 2 0 R /Contents 5 0 R >>",
		"<< /Type /Page /Parent 2 0 R /Contents 6 0 R >>",
		stream(text1), stream(text2),
		"<< /Type /Font /Subtype /Type0 /BaseFont /STSong-Light /Encoding /UniGB-UCS2-H >>",
	}
	var buf, offsets strings.Builder
	buf.WriteString("%PDF-1.4\n")
	for i, obj := range objects {
		fmt.Fprintf(&offsets, "%010d 00000 n \n", buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	fmt.Fprintf(&buf, "xref\n0 8\n0000000000 65535 f \n%strailer\n<< /Root 1 0 R /Size 8 >>\nstartxref\n%d\n%%%%EOF\n", offsets.String(), buf.Len())
	return []byte(buf.String())
}

func TestPDF(t *testing.T) {
	d, err := Read(fixture(t, "lesson.pdf", pdfFixture("BT (The day) Tj ET", "BT (ends.) Tj ET BT /F 12 Tf <4F60597D3002> Tj ET")))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Sentences) != 2 || d.Sentences[0].Text != "The day ends." || d.Sentences[1].Text != "你好。" || d.Paragraphs[1].Page != 2 {
		t.Fatal(d)
	}
	if _, err = Read(fixture(t, "scan.pdf", pdfFixture("q Q", "q Q"))); err == nil || !strings.Contains(err.Error(), "扫描") {
		t.Fatal(err)
	}
}

func TestSentenceBoundaries(t *testing.T) {
	for text, want := range map[string][]string{
		"Dr. Smith paid 3.14. OK?":           {"Dr. Smith paid 3.14.", "OK?"},
		"Try fruit, e.g. pears. Wait... Go!": {"Try fruit, e.g. pears.", "Wait...", "Go!"},
		"“Hello!” “你好。”":                     {"“Hello!”", "“你好。”"},
		"She lives.It works.":                {"She lives.", "It works."},
	} {
		d := Document{Paragraphs: []Paragraph{{Text: text}}}
		if err := d.segment(); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, s := range d.Sentences {
			got = append(got, s.Text)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestPDFRange(t *testing.T) {
	d, err := Read(fixture(t, "lesson.pdf", pdfFixture("BT (The day) Tj ET", "BT (ends.) Tj ET BT /F 12 Tf <4F60597D3002> Tj ET")))
	if err != nil {
		t.Fatal(err)
	}
	if d.PageCount != 2 {
		t.Fatalf("PageCount = %d, want 2", d.PageCount)
	}
	before := d
	before.Paragraphs = append([]Paragraph(nil), d.Paragraphs...)
	before.Sentences = append([]Sentence(nil), d.Sentences...)
	before.Warnings = append([]string(nil), d.Warnings...)
	r, err := d.PDFRange(2, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	if r.PageCount != d.PageCount || r.FileHash != d.FileHash || r.Title != d.Title || r.Path != d.Path {
		t.Fatalf("metadata changed: %+v", r)
	}
	if r.BodyHash == d.BodyHash || len(r.Sentences) == 0 || len(r.Sentences) != 2 {
		t.Fatalf("range not resegmented: %+v", r)
	}
	var wantPage2 []Paragraph
	for _, p := range d.Paragraphs {
		if p.Page == 2 {
			wantPage2 = append(wantPage2, p)
		}
	}
	if len(r.Paragraphs) != 2 || !reflect.DeepEqual(r.Paragraphs, wantPage2) || r.Paragraphs[0].Page != 2 {
		t.Fatalf("paragraphs = %+v, want %+v", r.Paragraphs, wantPage2)
	}
	if r.Sentences[0].ID != "s1" || r.Sentences[1].ID != "s2" || r.Sentences[0].First != 0 {
		t.Fatalf("sentences = %+v", r.Sentences)
	}
	if !reflect.DeepEqual(d, before) {
		t.Fatalf("original document changed: %+v", d)
	}
	if len(r.Warnings) > 0 {
		r.Warnings[0] = "changed"
		if d.Warnings[0] == "changed" {
			t.Fatal("warnings share a slice")
		}
	}

	for _, bad := range [][2]int{{0, 1}, {2, 1}, {1, 3}, {-1, 2}} {
		if _, err := d.PDFRange(bad[0], bad[1], false); err == nil {
			t.Errorf("range %v accepted", bad)
		}
	}
	if _, err := (Document{Format: "pdf", PageCount: 1, Paragraphs: []Paragraph{{Page: 1, Text: "Body."}}}).PDFRange(2, 2, false); err == nil {
		t.Fatal("out-of-range accepted")
	}
	if _, err := (Document{Format: "pdf", PageCount: 2, Paragraphs: []Paragraph{{ID: "p1-1", Page: 1, Text: "Only page one."}}}).PDFRange(2, 2, false); err == nil {
		t.Fatal("empty result accepted")
	}
}

func TestPDFRangeTrimHeaders(t *testing.T) {
	d := Document{
		Format:    "pdf",
		PageCount: 3,
		FileHash:  "source-hash",
		Paragraphs: []Paragraph{
			{ID: "p1-1", Page: 1, Line: 1, Text: "Book Header"},
			{ID: "p1-2", Page: 1, Line: 2, Text: "First page body."},
			{ID: "p1-3", Page: 1, Line: 3, Text: "Book Footer"},
			{ID: "p2-1", Page: 2, Line: 1, Text: "Book Header"},
			{ID: "p2-2", Page: 2, Line: 2, Text: "Second page body."},
			{ID: "p2-3", Page: 2, Line: 3, Text: "Book Footer"},
			{ID: "p3-1", Page: 3, Line: 1, Text: "Book Header"},
			{ID: "p3-2", Page: 3, Line: 2, Text: "Third page body."},
			{ID: "p3-3", Page: 3, Line: 3, Text: "Book Footer"},
		},
	}
	before := append([]Paragraph(nil), d.Paragraphs...)
	plain, err := d.PDFRange(1, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(plain.Paragraphs) != 6 {
		t.Fatalf("untrimmed paragraphs = %d, want 6", len(plain.Paragraphs))
	}
	trimmed, err := d.PDFRange(1, 2, true)
	if err != nil {
		t.Fatal(err)
	}
	var texts, ids []string
	for _, p := range trimmed.Paragraphs {
		texts = append(texts, p.Text)
		ids = append(ids, p.ID)
	}
	if !reflect.DeepEqual(texts, []string{"First page body.", "Second page body."}) || !reflect.DeepEqual(ids, []string{"p1-2", "p2-2"}) {
		t.Fatalf("trimmed = %+v", trimmed.Paragraphs)
	}
	if trimmed.Paragraphs[0].Page != 1 || trimmed.Paragraphs[1].Page != 2 || trimmed.FileHash != "source-hash" {
		t.Fatalf("source details lost: %+v", trimmed)
	}
	if !reflect.DeepEqual(d.Paragraphs, before) || len(d.Sentences) != 0 {
		t.Fatal("original slices changed")
	}

	// A unique line, even at the page edge, is kept. Repeated lines only on
	// one page do not trigger trimming.
	single := Document{Format: "pdf", PageCount: 2, Paragraphs: []Paragraph{
		{ID: "p1-1", Page: 1, Text: "Same"},
		{ID: "p1-2", Page: 1, Text: "Body one."},
		{ID: "p2-1", Page: 2, Text: "Other"},
		{ID: "p2-2", Page: 2, Text: "Body two."},
	}}
	kept, err := single.PDFRange(1, 2, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept.Paragraphs) != 4 {
		t.Fatalf("unique edges were removed: %+v", kept.Paragraphs)
	}
}
