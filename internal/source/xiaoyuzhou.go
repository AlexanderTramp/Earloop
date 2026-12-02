package source

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
)

// 小宇宙 has no public RSS feed, but its pages embed the show and episode
// data as Next.js JSON.
const xiaoyuzhouMarker = `id="__NEXT_DATA__"`

var nextData = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__"[^>]*>(.*?)</script>`)

type xiaoyuzhouEpisode struct {
	EID         string  `json:"eid"`
	PID         string  `json:"pid"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	PubDate     string  `json:"pubDate"`
	Duration    float64 `json:"duration"`
	Enclosure   struct {
		URL string `json:"url"`
	} `json:"enclosure"`
	Podcast struct {
		PID   string `json:"pid"`
		Title string `json:"title"`
	} `json:"podcast"`
}

const xiaoyuzhouShowURL = "https://www.xiaoyuzhoufm.com/podcast/"

type xiaoyuzhouPage struct {
	Props struct {
		PageProps struct {
			Podcast struct {
				Title  string `json:"title"`
				Author string `json:"author"`
				Image  struct {
					PicURL string `json:"picUrl"`
				} `json:"image"`
				Episodes []xiaoyuzhouEpisode `json:"episodes"`
			} `json:"podcast"`
			Episode xiaoyuzhouEpisode `json:"episode"`
		} `json:"pageProps"`
	} `json:"props"`
}

func readXiaoyuzhou(data []byte) (xiaoyuzhouPage, error) {
	var page xiaoyuzhouPage
	m := nextData.FindSubmatch(data)
	if m == nil || json.NewDecoder(bytes.NewReader(m[1])).Decode(&page) != nil {
		return page, errors.New("无法读取小宇宙页面内容")
	}
	return page, nil
}

func parseXiaoyuzhouPodcast(data []byte) (Feed, error) {
	page, err := readXiaoyuzhou(data)
	if err != nil {
		return Feed{}, err
	}
	podcast := page.Props.PageProps.Podcast
	if strings.TrimSpace(podcast.Title) == "" {
		return Feed{}, errors.New("小宇宙页面里没有找到节目")
	}
	feed := Feed{Title: strings.TrimSpace(podcast.Title), Author: strings.TrimSpace(podcast.Author), Cover: podcast.Image.PicURL}
	for _, ep := range podcast.Episodes {
		if ep.Enclosure.URL == "" {
			continue
		}
		published, _ := time.Parse(time.RFC3339, ep.PubDate)
		feed.Items = append(feed.Items, FeedItem{GUID: ep.EID, Title: strings.TrimSpace(ep.Title), Description: plainText(ep.Description), AudioURL: ep.Enclosure.URL, Published: published, Duration: ep.Duration})
	}
	return feed, nil
}

// xiaoyuzhouEpisodeInfo is a single 小宇宙 episode and the show it belongs to.
type xiaoyuzhouEpisodeInfo struct {
	Item FeedItem
	// Show is the name of the show; ShowURL is its page, empty when the
	// episode page does not name it.
	Show, ShowURL string
}

// parseXiaoyuzhouEpisode reads a single 小宇宙 episode page.
func parseXiaoyuzhouEpisode(data []byte) (xiaoyuzhouEpisodeInfo, error) {
	page, err := readXiaoyuzhou(data)
	if err != nil {
		return xiaoyuzhouEpisodeInfo{}, err
	}
	ep := page.Props.PageProps.Episode
	if ep.Enclosure.URL == "" {
		return xiaoyuzhouEpisodeInfo{}, errors.New("小宇宙页面里没有找到音频")
	}
	published, _ := time.Parse(time.RFC3339, ep.PubDate)
	info := xiaoyuzhouEpisodeInfo{
		Item: FeedItem{GUID: ep.EID, Title: strings.TrimSpace(ep.Title), Description: plainText(ep.Description), AudioURL: ep.Enclosure.URL, Published: published, Duration: ep.Duration},
		Show: strings.TrimSpace(ep.Podcast.Title),
	}
	if pid := firstNonEmpty(ep.Podcast.PID, ep.PID); pid != "" {
		info.ShowURL = xiaoyuzhouShowURL + pid
	}
	return info, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
