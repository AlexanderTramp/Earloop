package worksheet

import (
	"html"
	"regexp"
	"strings"
)

var (
	worksheetLink = regexp.MustCompile(`href="(https?://[^"]*worksheet[^"]*\.pdf)"`)
	gistBlock     = regexp.MustCompile(`(?is)<h3>\s*This week[^<]{1,8}s question\s*</h3>\s*<p>(.*?)</p>\s*<p>(.*?)</p>`)
	htmlTag       = regexp.MustCompile(`(?s)<[^>]*>`)
	lineBreak     = regexp.MustCompile(`(?i)<br\s*/?>`)
	optionLead    = regexp.MustCompile(`^[a-d]\)\s*`)
)

// PageInfo is what an episode page says about its worksheet.
type PageInfo struct {
	// PDFURL is the worksheet file; empty when the page links none.
	PDFURL string
	// Gist is the question of the week of 6 Minute English, nil elsewhere.
	Gist *Gist
}

// ParsePage reads an episode page.
func ParsePage(page []byte) PageInfo {
	text := string(page)
	var info PageInfo
	if m := worksheetLink.FindStringSubmatch(text); m != nil {
		info.PDFURL = html.UnescapeString(m[1])
	}
	if m := gistBlock.FindStringSubmatch(text); m != nil {
		gist := Gist{Question: plain(m[1])}
		for _, option := range lineBreak.Split(m[2], -1) {
			if option = optionLead.ReplaceAllString(plain(option), ""); option != "" {
				gist.Options = append(gist.Options, option)
			}
		}
		if gist.Question != "" && len(gist.Options) >= 2 {
			info.Gist = &gist
		}
	}
	return info
}

// plain is a piece of HTML as the text a reader sees.
func plain(fragment string) string {
	text := html.UnescapeString(htmlTag.ReplaceAllString(fragment, ""))
	return strings.Join(strings.Fields(text), " ")
}
