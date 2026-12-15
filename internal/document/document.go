// Package document parses local lessons without creating a media timeline.
package document

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	maxFile  = 32 << 20
	maxBody  = 4 << 20
	maxParts = 100000
)

type Paragraph struct {
	ID         string
	Page, Line int // One-based source coordinates. Page is zero outside PDF.
	Text       string
}
type Sentence struct {
	ID, Text    string
	First, Last int // Inclusive paragraph indices, including across page breaks.
}
type Document struct {
	Path, Title, Format string
	LessonNumber        string
	FileHash, BodyHash  string
	PageCount           int // Set for PDF snapshots.
	Paragraphs          []Paragraph
	Sentences           []Sentence
	Warnings            []string
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

var downloadPrefix = regexp.MustCompile("^chat_file_[[:alnum:]]+_[0-9]+_")
var lessonNumber = regexp.MustCompile("^([0-9]+)[.、 -]+")
var tooLarge = errors.New("文档超过大小或段落数量限制")

func Read(path string) (Document, error) {
	f, err := os.Open(path)
	if err != nil {
		return Document{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Document{}, err
	}
	if !info.Mode().IsRegular() {
		return Document{}, errors.New("请选择普通文件")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return Document{}, err
	}
	if len(b) > maxFile {
		return Document{}, tooLarge
	}
	ext := filepath.Ext(path)
	d := Document{Path: path, Format: strings.ToLower(strings.TrimPrefix(ext, ".")), FileHash: digest(b), Title: downloadPrefix.ReplaceAllString(strings.TrimSuffix(filepath.Base(path), ext), "")}
	switch d.Format {
	case "txt":
		if len(b) > maxBody {
			return Document{}, tooLarge
		}
		if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
			return Document{}, errors.New("TXT 编码无效，请保存为 UTF-8")
		}
		s := strings.TrimPrefix(string(b), "\uFEFF")
		s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
		i := 0
		for line := range strings.SplitSeq(s, "\n") {
			i++
			if err = d.add(line, 0, i); err != nil {
				break
			}
		}
	case "docx":
		err = d.word(b)
	case "pdf":
		err = d.pdf(b)
	default:
		return Document{}, errors.New("不支持的文档格式")
	}
	if err != nil {
		return Document{}, err
	}
	if m := lessonNumber.FindStringSubmatch(d.Title); m != nil {
		d.LessonNumber = m[1]
	}
	d.detectTitle()
	if len(d.Paragraphs) == 0 {
		return Document{}, errors.New("文档没有正文")
	}
	if err = d.segment(); err != nil {
		return Document{}, err
	}
	return d, nil
}

func (d *Document) add(s string, page, line int) error {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	if len(d.Paragraphs) >= maxParts {
		return tooLarge
	}
	d.Paragraphs = append(d.Paragraphs, Paragraph{ID: fmt.Sprintf("p%d-%d", page, line), Page: page, Line: line, Text: s})
	return nil
}

func (d *Document) detectTitle() {
	if len(d.Paragraphs) == 0 {
		return
	}
	p := &d.Paragraphs[0]
	first := strings.TrimSpace(p.Text)
	// PDF producers can put the heading and the first paragraph in one text object.
	name := lessonNumber.ReplaceAllString(d.Title, "")
	if d.Format == "pdf" && len(name) > 0 && len(first) > len(name) && strings.EqualFold(first[:len(name)], name) && strings.HasPrefix(first[len(name):], " ") {
		d.Title = first[:len(name)]
		p.Text = strings.TrimSpace(first[len(name):])
		return
	}
	if len(d.Paragraphs) < 2 {
		return
	}
	if strings.EqualFold(first, name) || strings.EqualFold(first, d.Title) {
		d.Title = first
		d.Paragraphs = d.Paragraphs[1:]
	} else if utf8.RuneCountInString(first) <= 100 && !strings.ContainsAny(first, ".?!。！？") && d.Format != "pdf" {
		d.Title = first
		d.Warnings = append(d.Warnings, "首段可能是标题，已保留在正文中")
	}
}

// Candidates groups equivalent texts for preview. All originals remain selectable.
func Candidates(docs []Document) [][]int {
	var groups [][]int
	seen := map[string]int{}
	for i, d := range docs {
		if d.BodyHash == "" {
			continue
		}
		n, ok := seen[d.BodyHash]
		if !ok {
			n = len(groups)
			seen[d.BodyHash] = n
			groups = append(groups, nil)
		}
		groups[n] = append(groups[n], i)
		if d.Format == "docx" && docs[groups[n][0]].Format != "docx" {
			g := groups[n]
			g[0], g[len(g)-1] = g[len(g)-1], g[0]
		}
	}
	return groups
}
