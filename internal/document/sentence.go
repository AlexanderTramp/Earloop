package document

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Keep paragraphs intact in the snapshot. Sentence boundaries can span
// physical lines or pages, and a single paragraph can contain many turns.
func (d *Document) segment() error {
	var sentence, body strings.Builder
	first := 0
	flush := func(last int) {
		text := sentence.String()
		if text == "" {
			return
		}
		if body.Len() > 0 {
			body.WriteByte(' ')
		}
		body.WriteString(text)
		d.Sentences = append(d.Sentences, Sentence{ID: fmt.Sprintf("s%d", len(d.Sentences)+1), Text: text, First: first, Last: last})
		sentence.Reset()
	}
	for i, p := range d.Paragraphs {
		s := strings.Join(strings.Fields(p.Text), " ")
		start := 0
		for j := 0; j < len(s); {
			r, n := utf8.DecodeRuneInString(s[j:])
			j += n
			end := strings.ContainsRune(".?!。！？", r)
			if end {
				for j < len(s) {
					next, width := utf8.DecodeRuneInString(s[j:])
					if !strings.ContainsRune(".?!。！？’”\"')]", next) {
						break
					}
					j += width
				}
				if r == '.' && !periodEnds(s, start, j) {
					end = false
				}
			}
			if !end && j < len(s) {
				continue
			}
			part := strings.TrimSpace(s[start:j])
			if part != "" {
				if sentence.Len() == 0 {
					first = i
				} else {
					sentence.WriteByte(' ')
				}
				sentence.WriteString(part)
			}
			if end {
				flush(i)
			}
			if len(d.Sentences) > maxParts {
				return tooLarge
			}
			start = j
		}
	}
	flush(len(d.Paragraphs) - 1)
	if len(d.Sentences) > maxParts {
		return tooLarge
	}
	d.BodyHash = digest([]byte(body.String()))
	return nil
}

func periodEnds(s string, start, end int) bool {
	if s[end-1] != '.' {
		return true
	}
	if end < len(s) && s[end] != ' ' {
		next, _ := utf8.DecodeRuneInString(s[end:])
		if !unicode.IsUpper(next) {
			return false
		}
		prev, _ := utf8.DecodeLastRuneInString(s[:end-1])
		if !unicode.IsLower(prev) && !unicode.IsDigit(prev) {
			return false
		}
	}
	token := s[start:end]
	token = token[strings.LastIndexByte(token, ' ')+1:]
	switch strings.ToLower(strings.TrimLeft(token, "“\"'(")) {
	case "mr.", "mrs.", "ms.", "dr.", "prof.", "st.", "e.g.", "i.e.", "vs.":
		return false
	}
	if len(token) == 2 && token[0] >= 'A' && token[0] <= 'Z' {
		return false
	}
	if strings.Count(token, ".") > 1 && !strings.HasSuffix(token, "..") {
		next, _ := utf8.DecodeRuneInString(strings.TrimLeft(s[end:], " "))
		if unicode.IsLower(next) {
			return false
		}
	}
	return true
}
