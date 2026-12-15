package document

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

const maxXML = 24 << 20

// Only open the main part. In particular, never resolve external relationships.
func (d *Document) word(data []byte) error {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("DOCX 文件损坏：%w", err)
	}
	for _, f := range z.File {
		if f.Name != "word/document.xml" {
			continue
		}
		if f.UncompressedSize64 > maxXML {
			return tooLarge
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		defer r.Close()
		return d.wordXML(r)
	}
	return errors.New("DOCX 缺少正文")
}

func (d *Document) wordXML(r io.Reader) error {
	dec := xml.NewDecoder(io.LimitReader(r, maxXML+1))
	var buf strings.Builder
	var line, total int
	var inP, inText bool
	for {
		tok, err := dec.Token()
		if dec.InputOffset() > maxXML {
			return tooLarge
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("DOCX 正文损坏：%w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Space != "http://schemas.openxmlformats.org/wordprocessingml/2006/main" && t.Name.Space != "http://purl.oclc.org/ooxml/wordprocessingml/main" {
				continue
			}
			switch t.Name.Local {
			case "p":
				if inP {
					return errors.New("暂不支持嵌套的 DOCX 段落")
				}
				line++
				inP = true
			case "t":
				inText = inP
			case "tab":
				if inP {
					buf.WriteByte('\t')
				}
			case "br", "cr":
				if inP {
					buf.WriteByte('\n')
				}
			}
		case xml.CharData:
			if inText {
				buf.Write(t)
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inText = false
			}
			if t.Name.Local == "p" && inP {
				total += buf.Len()
				if total > maxBody {
					return tooLarge
				}
				if err := d.add(buf.String(), 0, line); err != nil {
					return err
				}
				buf.Reset()
				inP = false
			}
		}
	}
}

func (d *Document) pdf(data []byte) (err error) {
	// Some malformed page trees panic in the underlying reader.
	defer func() {
		if recover() != nil {
			err = errors.New("PDF 文件损坏或结构不受支持")
		}
	}()
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if errors.Is(err, pdf.ErrInvalidPassword) || err != nil && strings.Contains(err.Error(), "encrypt") || err == nil && !r.Trailer().Key("Encrypt").IsNull() {
		return errors.New("暂不支持加密 PDF")
	}
	if err != nil {
		return fmt.Errorf("PDF 无法读取：%w", err)
	}
	pages := r.NumPage()
	if pages > 500 {
		return tooLarge
	}
	d.PageCount = pages
	total := 0
	for page := 1; page <= pages; page++ {
		s, err := r.Page(page).GetPlainText(nil)
		if err != nil {
			return fmt.Errorf("PDF 第 %d 页解析失败：%w", page, err)
		}
		total += len(s)
		if total > maxBody {
			return tooLarge
		}
		if !utf8.ValidString(s) || strings.ContainsAny(s, "\uFFFD\x00") {
			return fmt.Errorf("PDF 第 %d 页文字编码异常", page)
		}
		if strings.TrimSpace(s) == "" {
			d.Warnings = append(d.Warnings, fmt.Sprintf("第 %d 页没有可提取的文字", page))
			continue
		}
		i := 0
		for line := range strings.SplitSeq(s, "\n") {
			i++
			if err = d.add(line, page, i); err != nil {
				return err
			}
		}
	}
	if len(d.Paragraphs) == 0 {
		return errors.New("PDF 没有可提取的文字，暂不支持扫描件")
	}
	d.Warnings = append(d.Warnings, "PDF 按文字层顺序提取，请核对阅读顺序")
	return nil
}
