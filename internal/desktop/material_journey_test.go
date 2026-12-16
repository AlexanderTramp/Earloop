package desktop

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"earloop/internal/speech"
	"github.com/egoist/mygo/ui"
)

func journeyWriteFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func journeyWordFixture(t *testing.T, paragraphs []string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	var body strings.Builder
	for _, paragraph := range paragraphs {
		esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(paragraph)
		fmt.Fprintf(&body, `<w:p><w:r><w:t xml:space="preserve">%s</w:t></w:r></w:p>`, esc)
	}
	if _, err = fmt.Fprintf(w, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>%s</w:body></w:document>`, body.String()); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func journeyPDFFixture(text string) []byte {
	stream := fmt.Sprintf("BT /F 12 Tf 72 720 Td (%s) Tj ET", strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`).Replace(text))
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var buf, offsets strings.Builder
	buf.WriteString("%PDF-1.4\n")
	for i, obj := range objects {
		fmt.Fprintf(&offsets, "%010d 00000 n \n", buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n%strailer\n<< /Root 1 0 R /Size %d >>\nstartxref\n%d\n%%%%EOF\n",
		len(objects)+1, offsets.String(), len(objects)+1, buf.Len())
	return []byte(buf.String())
}

func journeyDocumentFixtures(t *testing.T, sentences []string) (txt, pdf, docx string) {
	t.Helper()
	dir := t.TempDir()
	txt = journeyWriteFile(t, dir, "Lesson text.txt", []byte(strings.Join(sentences, "\n\n")+"\n"))
	pdf = journeyWriteFile(t, dir, "Lesson pages.pdf", journeyPDFFixture(strings.Join(sentences, " ")))
	docx = journeyWriteFile(t, dir, "Lesson word.docx", journeyWordFixture(t, sentences))
	return txt, pdf, docx
}

func journeyStoredDocuments(t *testing.T, a *app) int {
	t.Helper()
	docs, err := a.store.Documents()
	if err != nil {
		t.Fatal(err)
	}
	return len(docs)
}

func TestMaterialJourneyImportOpenSelectReturnReopen(t *testing.T) {
	sentences := []string{
		"The first line opens the lesson.",
		"The second line follows it.",
		"The third line changes the subject.",
		"The fourth line closes the page.",
	}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			txt, pdf, docx := journeyDocumentFixtures(t, sentences)
			a := newImportTestApp(t, podcastServer(t))
			a.importPaths([]string{txt, pdf, docx})
			tt := ui.NewTester(a.view, size[0], size[1])
			documentImportFrames(tt)

			// The preview groups the three equivalent bodies and imports nothing yet.
			if !a.docImport.open || a.page != pageImport {
				t.Fatalf("preview not open: open=%v page=%v", a.docImport.open, a.page)
			}
			if len(a.documents) != 0 || journeyStoredDocuments(t, a) != 0 || len(a.items) != 0 {
				t.Fatalf("preview wrote to the library: app=%d store=%d items=%d", len(a.documents), journeyStoredDocuments(t, a), len(a.items))
			}
			groups := documentImportGroups(a.docImport.items)
			if len(groups) != 1 || len(groups[0]) != 3 {
				t.Fatalf("candidate groups = %v, want one group of three", groups)
			}
			hash := a.docImport.items[groups[0][0]].Doc.BodyHash
			primary, separate := a.docImport.groupChoice(hash, groups[0])
			if primary != docx || separate {
				t.Fatalf("default main text = %q (separate=%v), want DOCX %q", primary, separate, docx)
			}
			for _, want := range []string{"3 份正文相同", "DOCX · Lesson word"} {
				if !tt.HasText(want) {
					t.Fatalf("preview does not show %q", want)
				}
			}
			if _, ok := tt.AccessByRole(ui.RoleMenuButton, "主文本"); !ok {
				t.Fatal("preview does not offer the main-text menu")
			}
			if err := tt.Click("展开对比 3 份"); err != nil {
				t.Fatal(err)
			}
			documentImportFrames(tt)
			for _, title := range []string{"标题 Lesson text", "标题 Lesson pages"} {
				if _, ok := tt.AccessByRole(ui.RoleTextField, title); !ok {
					t.Fatalf("expanded comparison is missing %q", title)
				}
			}

			// Confirming commits only the DOCX main text as one lesson.
			if err := tt.Click("确认导入"); err != nil {
				t.Fatal(err)
			}
			documentImportFrames(tt)
			if a.docImport.open || a.page != pageLibrary {
				t.Fatalf("after confirming: open=%v page=%v", a.docImport.open, a.page)
			}
			docs, err := a.store.Documents()
			if err != nil {
				t.Fatal(err)
			}
			if len(docs) != 1 || len(a.documents) != 1 || len(a.items) != 0 {
				t.Fatalf("stored documents=%d app documents=%d items=%d, want one lesson and no media", len(docs), len(a.documents), len(a.items))
			}
			if docs[0].Title != "Lesson word" {
				t.Fatalf("imported title = %q, want the DOCX title", docs[0].Title)
			}
			if !tt.HasText("Lesson word") || !tt.HasText("文档") {
				t.Fatal("library does not list the imported document")
			}

			// Open from the material library and choose the third sentence.
			if err := tt.Click("Lesson word"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.page != pageDocument || a.reader.id != docs[0].ID {
				t.Fatalf("document card did not open the reader: page=%v id=%q", a.page, a.reader.id)
			}
			if !tt.HasText(sentences[0]) || !tt.HasText("第 1 / 4 句") {
				t.Fatal("reader did not show the first sentence and progress")
			}
			if err := tt.Click(sentences[2]); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.reader.current != 2 || storedSentence(t, a, docs[0].ID) != "s3" || !tt.HasText("第 3 / 4 句") {
				t.Fatalf("selecting sentence 3 failed: current=%d saved=%q progress=%v",
					a.reader.current, storedSentence(t, a, docs[0].ID), tt.HasText("第 3 / 4 句"))
			}

			// Return to the library and open it again: the chosen sentence is restored.
			if err := tt.Click("返回素材库"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.page != pageLibrary {
				t.Fatalf("back from reader went to page %v", a.page)
			}
			if err := tt.Click("Lesson word"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.page != pageDocument || a.reader.current != 2 || !tt.HasText("第 3 / 4 句") {
				t.Fatalf("reopen did not restore sentence 3: page=%v current=%d progress=%v",
					a.page, a.reader.current, tt.HasText("第 3 / 4 句"))
			}
		})
	}
}

// journeyNarrationSound is the fake Kokoro output of one narration chunk: a
// tenth of a second of PCM at the offline sample rate, so segment timing is
// known without a recorded fixture.
func journeyNarrationSound(t *testing.T) []int16 {
	t.Helper()
	samples := make([]int16, 2400)
	for i := range samples {
		samples[i] = int16(1000 - i%500)
	}
	return samples
}

func journeyWAVDuration(t *testing.T, path string) float64 {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		t.Fatal("generated narration is not a RIFF WAVE file")
	}
	channels := int(binary.LittleEndian.Uint16(data[22:24]))
	sampleRate := int(binary.LittleEndian.Uint32(data[24:28]))
	blockAlign := int(binary.LittleEndian.Uint16(data[32:34]))
	dataBytes := int(binary.LittleEndian.Uint32(data[40:44]))
	if channels <= 0 || sampleRate <= 0 || blockAlign <= 0 || dataBytes <= 0 || dataBytes%blockAlign != 0 || dataBytes != len(data)-44 {
		t.Fatal("generated narration WAV header is invalid")
	}
	return float64(dataBytes/blockAlign) / float64(sampleRate)
}

func TestMaterialJourneyRealDocumentSamples(t *testing.T) {
	raw := os.Getenv("EARLOOP_DOCUMENT_SAMPLES")
	if strings.TrimSpace(raw) == "" {
		t.Skip("EARLOOP_DOCUMENT_SAMPLES is not set")
	}
	var paths []string
	for _, line := range strings.Split(raw, "\n") {
		if path := strings.TrimSpace(line); path != "" {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		t.Skip("EARLOOP_DOCUMENT_SAMPLES has no paths")
	}

	a := newImportTestApp(t, podcastServer(t))
	a.importPaths(paths)
	tt := ui.NewTester(a.view, 1340, 900)
	documentImportFrames(tt)
	if !a.docImport.open {
		t.Fatal("real sample preview is not open")
	}
	if len(a.documents) != 0 || journeyStoredDocuments(t, a) != 0 {
		t.Fatal("preview wrote the real sample to the database")
	}
	foundDocx := false
	for _, group := range documentImportGroups(a.docImport.items) {
		hash := a.docImport.items[group[0]].Doc.BodyHash
		primary, separate := a.docImport.groupChoice(hash, group)
		if separate || !strings.EqualFold(filepath.Ext(primary), ".docx") {
			continue
		}
		index := a.docImport.indexOf(primary)
		if index < 0 {
			t.Fatalf("main text %q is missing from the preview", primary)
		}
		if got := len(a.docImport.items[index].Doc.Sentences); got != 559 {
			t.Fatalf("DOCX main text has %d sentences, want 559", got)
		}
		foundDocx = true
	}
	if !foundDocx {
		t.Fatalf("no DOCX main text among preview candidates: %v", paths)
	}
	if err := tt.Click("确认导入"); err != nil {
		t.Fatal(err)
	}
	documentImportFrames(tt)
	docs, err := a.store.Documents()
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 1 {
		t.Fatalf("real sample imported %d documents, want one lesson", len(docs))
	}
	doc, _, err := a.store.ReadDocument(docs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Sentences) != 559 {
		t.Fatalf("imported document has %d sentences, want 559", len(doc.Sentences))
	}

	// Narrate the real sample locally through the real offline engine and a
	// fixed PCM fake synth. The sample text is never sent to the network or
	// printed.
	sound := journeyNarrationSound(t)
	dir := t.TempDir()
	episode, err := speech.NarrateOffline(context.Background(), dir, docs[0].ID, doc, "af_heart", func(context.Context, string) ([]int16, error) {
		return sound, nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if episode.ID != docs[0].ID {
		t.Fatal("narration did not keep the document ID")
	}
	if len(episode.Segments) != len(doc.Sentences) {
		t.Fatalf("narration segments = %d, want %d", len(episode.Segments), len(doc.Sentences))
	}
	previousEnd := 0.0
	for i, segment := range episode.Segments {
		want := doc.Sentences[i]
		if segment.ID != want.ID || segment.Text != want.Text {
			t.Fatalf("narration segment %d does not match source sentence ID %d", i, i+1)
		}
		if math.IsNaN(segment.Start) || math.IsNaN(segment.End) || math.IsInf(segment.Start, 0) || math.IsInf(segment.End, 0) || segment.Start < 0 || segment.End <= segment.Start {
			t.Fatalf("narration segment %d has invalid timing", i)
		}
		if i == 0 {
			if segment.Start != 0 {
				t.Fatalf("narration starts at %.6f, want 0", segment.Start)
			}
		} else if math.Abs(segment.Start-previousEnd) > 1e-6 {
			t.Fatalf("narration segment %d starts at %.6f, previous ended at %.6f", i, segment.Start, previousEnd)
		}
		previousEnd = segment.End
	}
	if duration := journeyWAVDuration(t, episode.MediaPath); math.Abs(duration-previousEnd) > 1e-6 {
		t.Fatalf("WAV duration %.6f does not match last sentence end %.6f", duration, previousEnd)
	}
}
