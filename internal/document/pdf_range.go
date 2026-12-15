package document

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// PDFRange returns a new snapshot of the selected PDF pages, segmented and
// fingerprinted again. Paragraph coordinates and IDs keep their original
// values, and the source file hash is preserved.
func (d Document) PDFRange(first, last int, trimHeaders bool) (Document, error) {
	if d.PageCount <= 0 || first < 1 || last < first || last > d.PageCount {
		return Document{}, errors.New("页码范围无效")
	}
	paragraphs := make([]Paragraph, 0, len(d.Paragraphs))
	for _, p := range d.Paragraphs {
		if p.Page >= first && p.Page <= last {
			paragraphs = append(paragraphs, p)
		}
	}
	if len(paragraphs) == 0 {
		return Document{}, errors.New("所选页面没有正文")
	}
	if trimHeaders {
		paragraphs = trimRepeatedEdges(paragraphs)
	}
	if len(paragraphs) == 0 {
		return Document{}, errors.New("所选页面没有正文")
	}
	out := d
	out.Paragraphs = paragraphs
	out.Sentences = nil
	out.BodyHash = ""
	out.Warnings = append([]string(nil), d.Warnings...)
	if err := out.segment(); err != nil {
		return Document{}, err
	}
	if len(out.Sentences) == 0 {
		return Document{}, errors.New("所选页面没有正文")
	}
	return out, nil
}

// trimRepeatedEdges removes short first or last lines that repeat on at least
// two pages of the range. It only removes lines at the same page edge and
// never empties a page, keeping ordinary body text.
func trimRepeatedEdges(paragraphs []Paragraph) []Paragraph {
	type edgeKey struct {
		first bool
		text  string
	}
	pageIndices := map[int][]int{}
	order := make([]int, 0)
	for i, p := range paragraphs {
		if _, ok := pageIndices[p.Page]; !ok {
			order = append(order, p.Page)
		}
		pageIndices[p.Page] = append(pageIndices[p.Page], i)
	}
	edgeText := func(p Paragraph) (string, bool) {
		text := strings.Join(strings.Fields(p.Text), " ")
		if text == "" || utf8.RuneCountInString(text) > 80 {
			return "", false
		}
		return text, true
	}
	seen := map[edgeKey]map[int]bool{}
	for _, page := range order {
		indices := pageIndices[page]
		if len(indices) < 2 {
			continue
		}
		for _, edge := range []struct {
			first bool
			index int
		}{{true, indices[0]}, {false, indices[len(indices)-1]}} {
			text, ok := edgeText(paragraphs[edge.index])
			if !ok {
				continue
			}
			k := edgeKey{edge.first, text}
			if seen[k] == nil {
				seen[k] = map[int]bool{}
			}
			seen[k][page] = true
		}
	}
	repeated := map[edgeKey]bool{}
	for k, pages := range seen {
		if len(pages) >= 2 {
			repeated[k] = true
		}
	}
	if len(repeated) == 0 {
		return paragraphs
	}
	remove := make([]bool, len(paragraphs))
	for _, page := range order {
		indices := pageIndices[page]
		if len(indices) < 2 {
			continue
		}
		first, last := indices[0], indices[len(indices)-1]
		if text, ok := edgeText(paragraphs[first]); ok && repeated[edgeKey{true, text}] {
			remove[first] = true
		}
		if text, ok := edgeText(paragraphs[last]); ok && repeated[edgeKey{false, text}] {
			remove[last] = true
		}
		removed := 0
		for _, i := range indices {
			if remove[i] {
				removed++
			}
		}
		if removed >= len(indices) {
			for _, i := range indices {
				remove[i] = false
			}
		}
	}
	out := make([]Paragraph, 0, len(paragraphs))
	for i, p := range paragraphs {
		if !remove[i] {
			out = append(out, p)
		}
	}
	return out
}
