package pdftext

import (
	"fmt"
	"strings"
	"testing"
)

// buildPDF writes a one-page PDF whose page content is the given stream,
// with the plain, uncompressed objects that the reader is meant for.
func buildPDF(content string, extra string) []byte {
	var b strings.Builder
	b.WriteString("%PDF-1.3\n")
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
	}
	for i, o := range objects {
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	b.WriteString(extra)
	b.WriteString("trailer\n<< /Root 1 0 R /Size 6 >>\n%%EOF\n")
	return []byte(b.String())
}

func TestParseLinesAndCells(t *testing.T) {
	content := `BT /F1 10 Tf 72 700 Td (Hello world) Tj ET
BT /F1 10 Tf 300 700 Td (Right) Tj ET
BT /F1 10 Tf 90 680 Td (Second \(line\)) Tj ET`
	pages, err := Parse(buildPDF(content, ""))
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || pages[0].Height != 842 {
		t.Fatalf("pages = %+v", pages)
	}
	lines := pages[0].Lines
	if len(lines) != 2 {
		t.Fatalf("lines = %+v", lines)
	}
	if lines[0].Y != 700 || len(lines[0].Cells) != 2 || lines[0].Cells[0].Text != "Hello world" || lines[0].Cells[1].Text != "Right" {
		t.Errorf("first line = %+v", lines[0])
	}
	if lines[0].Cells[0].X != 72 || lines[0].Cells[1].X != 300 {
		t.Errorf("cell positions = %v, %v", lines[0].Cells[0].X, lines[0].Cells[1].X)
	}
	if got := lines[1].Text(); got != "Second (line)" || lines[1].Cells[0].X != 90 {
		t.Errorf("second line = %q at %v", got, lines[1].Cells[0].X)
	}
}

func TestParseKeepsSpacesBetweenRuns(t *testing.T) {
	// A producer may draw each word as its own run, close to the last.
	content := `BT /F1 10 Tf 72 700 Td (Now) Tj ET
BT /F1 10 Tf 90 700 Td (listen) Tj ET`
	pages, err := Parse(buildPDF(content, ""))
	if err != nil {
		t.Fatal(err)
	}
	if got := pages[0].Lines[0].Text(); got != "Now listen" {
		t.Errorf("text = %q", got)
	}
}

func TestParseRefusesWhatItCannotRead(t *testing.T) {
	if _, err := Parse([]byte("not a pdf")); err == nil {
		t.Error("garbage was read")
	}
	if _, err := Parse(buildPDF("", "9 0 obj\n<< /Type /ObjStm /Length 0 >>\nstream\n\nendstream\nendobj\n")); err == nil {
		t.Error("a file with object streams was read")
	}
	encrypted := strings.Replace(string(buildPDF("", "")), "/Size 6", "/Size 6 /Encrypt 7 0 R", 1)
	if _, err := Parse([]byte(encrypted)); err == nil {
		t.Error("an encrypted file was read")
	}
}
