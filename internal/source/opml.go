package source

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// Subscription is one podcast listed in an OPML file.
type Subscription struct{ Title, FeedURL string }

type outline struct {
	Title    string    `xml:"title,attr"`
	Text     string    `xml:"text,attr"`
	XMLURL   string    `xml:"xmlUrl,attr"`
	Children []outline `xml:"outline"`
}

// ParseOPML returns every feed in an OPML document, in file order and
// without duplicates. Folders are flattened.
func ParseOPML(r io.Reader) ([]Subscription, error) {
	var doc struct {
		Body struct {
			Outlines []outline `xml:"outline"`
		} `xml:"body"`
	}
	if err := xml.NewDecoder(io.LimitReader(r, maxFeedBytes)).Decode(&doc); err != nil {
		return nil, errors.New("不是有效的 OPML 文件")
	}
	var subs []Subscription
	seen := map[string]bool{}
	var walk func([]outline)
	walk = func(list []outline) {
		for _, o := range list {
			if u := strings.TrimSpace(o.XMLURL); u != "" && !seen[normalizeURL(u)] {
				seen[normalizeURL(u)] = true
				title := strings.TrimSpace(o.Title)
				if title == "" {
					title = strings.TrimSpace(o.Text)
				}
				subs = append(subs, Subscription{Title: title, FeedURL: u})
			}
			walk(o.Children)
		}
	}
	walk(doc.Body.Outlines)
	if len(subs) == 0 {
		return nil, errors.New("OPML 中没有找到订阅源")
	}
	return subs, nil
}
