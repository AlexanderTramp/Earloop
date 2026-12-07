package worksheet

import (
	"context"
	"errors"
	"fmt"

	"earloop/internal/pdftext"
)

// Getter downloads a file.
type Getter func(ctx context.Context, url string) ([]byte, error)

// Fetch reads the worksheet of an episode: the episode page tells where the
// PDF is, and the PDF holds the exercises. The Sheet it returns has the links
// that were found even when err says the exercises could not be made, so that
// the original can still be offered.
func Fetch(ctx context.Context, get Getter, pageURL string) (*Sheet, error) {
	show, ok := ShowOf(pageURL)
	if !ok {
		return nil, fmt.Errorf("worksheet: %s is not an episode with a worksheet", pageURL)
	}
	sheet := &Sheet{Version: Version, Show: show, PageURL: pageURL}
	page, err := get(ctx, pageURL)
	if err != nil {
		return sheet, fmt.Errorf("读取节目页面失败：%w", err)
	}
	info := ParsePage(page)
	sheet.PDFURL, sheet.Gist = info.PDFURL, info.Gist
	if info.PDFURL == "" {
		return sheet, errors.New("这一期的页面没有提供练习 PDF")
	}
	data, err := get(ctx, info.PDFURL)
	if err != nil {
		return sheet, fmt.Errorf("下载练习 PDF 失败：%w", err)
	}
	if err := sheet.ReadPDF(data); err != nil {
		return sheet, err
	}
	return sheet, nil
}

// ReadPDF fills the exercises of the sheet from the worksheet file, as the
// programme of the sheet lays it out.
func (s *Sheet) ReadPDF(data []byte) error {
	pages, err := pdftext.Parse(data)
	if err != nil {
		return fmt.Errorf("无法读取练习 PDF：%w", err)
	}
	switch s.Show {
	case SixMinute, News:
		s.Terms, s.Quiz, err = parseChoiceSheet(pages)
	case RealEasy:
		s.Match, s.Gaps, s.Speak, err = parseRealEasy(pages)
	default:
		err = fmt.Errorf("worksheet: unknown programme %q", s.Show)
	}
	if err != nil {
		return fmt.Errorf("练习 PDF 的版式与预期不符：%w", err)
	}
	linkTerms(s)
	return nil
}

// linkTerms notes, for each question whose right option is a vocabulary
// entry, which one, so that the sentence it comes from can be played.
func linkTerms(s *Sheet) {
	for i := range s.Quiz {
		q := &s.Quiz[i]
		option := tokens(q.Options[q.Answer])
		for t, term := range s.Terms {
			if sameStems(option, tokens(term.Phrase)) {
				q.Term = t + 1
				break
			}
		}
	}
}
