package source

import (
	"bytes"
	"encoding/xml"
	"errors"
	"strings"
	"time"
)

const youtubeWatch = "https://www.youtube.com/watch?v="

type atomDocument struct {
	Title  string `xml:"title"`
	Author struct {
		Name string `xml:"name"`
	} `xml:"author"`
	Entries []struct {
		VideoID   string `xml:"videoId"`
		Title     string `xml:"title"`
		Published string `xml:"published"`
		Group     struct {
			Description string `xml:"description"`
			Thumbnail   struct {
				URL string `xml:"url,attr"`
			} `xml:"thumbnail"`
			Statistics struct {
				Views int64 `xml:"views,attr"`
			} `xml:"community>statistics"`
		} `xml:"group"`
	} `xml:"entry"`
}

// isAtom reports whether the document's root element is <feed>.
func isAtom(data []byte) bool {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Strict = false
	for {
		token, err := decoder.Token()
		if err != nil {
			return false
		}
		if start, ok := token.(xml.StartElement); ok {
			return start.Name.Local == "feed"
		}
	}
}

// parseAtom reads a YouTube channel or playlist feed. Each entry becomes an
// item whose AudioURL is the video page, which yt-dlp downloads on import.
func parseAtom(data []byte) (Feed, error) {
	var doc atomDocument
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Strict = false
	if err := decoder.Decode(&doc); err != nil {
		return Feed{}, errors.New("不是有效的 Atom 节目源")
	}
	feed := Feed{Title: strings.TrimSpace(doc.Title), Author: strings.TrimSpace(doc.Author.Name)}
	if feed.Title == "Videos" && feed.Author != "" {
		// A channel's uploads playlist is titled "Videos"; the channel name is
		// the useful title.
		feed.Title = feed.Author
	}
	for _, entry := range doc.Entries {
		id := strings.TrimSpace(entry.VideoID)
		if id == "" {
			continue
		}
		published, _ := time.Parse(time.RFC3339, strings.TrimSpace(entry.Published))
		if feed.Cover == "" {
			feed.Cover = strings.TrimSpace(entry.Group.Thumbnail.URL)
		}
		feed.Items = append(feed.Items, FeedItem{
			GUID: "yt:video:" + id, Title: strings.TrimSpace(entry.Title), AudioURL: youtubeWatch + id,
			Description: plainText(entry.Group.Description), Thumb: strings.TrimSpace(entry.Group.Thumbnail.URL), Published: published, Views: entry.Group.Statistics.Views,
		})
	}
	if feed.Title == "" && len(feed.Items) == 0 {
		return Feed{}, errors.New("不是有效的 Atom 节目源")
	}
	return feed, nil
}
