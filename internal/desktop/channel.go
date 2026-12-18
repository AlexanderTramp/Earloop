package desktop

import (
	"net/url"
	"strings"

	"earloop/internal/library"
	"earloop/internal/source"
)

// A channel is where a subscription comes from. Each channel can have a layout of its own.
const (
	channelYouTube    = "YouTube"
	channelPodcast    = "播客"
	channelXiaoyuzhou = "小宇宙"
)

// channelLayout is how the subscriptions of one channel are presented. It is
// the one place to give a channel a look of its own.
type channelLayout struct {
	// columns is how many episodes sit side by side: video channels are
	// grids of cards, anything else a list with one episode to a line.
	columns int
}

var channelLayouts = map[string]channelLayout{
	channelYouTube:    {columns: 3},
	source.Bilibili:   {columns: 3},
	source.Douyin:     {columns: 5},
	channelPodcast:    {columns: 1},
	channelXiaoyuzhou: {columns: 1},
}

// layoutOf is how a subscription is presented.
func layoutOf(show library.Show) channelLayout { return channelLayouts[channelOf(show)] }

// channelOf names the channel of a subscription from its feed address.
func channelOf(show library.Show) string {
	u, err := url.Parse(show.FeedURL)
	if err != nil {
		return channelPodcast
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case source.BilibiliFeedURL(show.FeedURL) != "":
		return source.Bilibili
	case source.DouyinFeedURL(show.FeedURL) != "":
		return source.Douyin
	case host == "youtube.com" || strings.HasSuffix(host, ".youtube.com"):
		return channelYouTube
	case host == "xiaoyuzhoufm.com" || strings.HasSuffix(host, ".xiaoyuzhoufm.com"):
		return channelXiaoyuzhou
	}
	return channelPodcast
}

const (
	channelBBC = "BBC Learning English"
	otherKind  = "其他"
)

// The bit is persisted independently of display order and translated labels.
type subscriptionGroup struct {
	name, icon string
	bit        uint16
}

var subscriptionGroups = []subscriptionGroup{
	{"实时新闻", "", 1 << 0},
	{"实时播客", "", 1 << 1},
	{channelBBC, "bbc", 1 << 2},
	{channelYouTube, "youtube", 1 << 3},
	{source.Bilibili, "bilibili", 1 << 4},
	{source.Douyin, "douyin", 1 << 7},
	{channelXiaoyuzhou, "xiaoyuzhou", 1 << 5},
	{otherKind, "", 1 << 6},
}

func bbcLearningFeed(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "feeds.bbci.co.uk", "www.bbc.co.uk", "www.bbc.com", "bbc.co.uk", "bbc.com":
		return strings.HasPrefix(u.Path, "/learningenglish/")
	}
	return false
}

func subscriptionTitle(show library.Show) string {
	if !bbcLearningFeed(show.FeedURL) {
		return show.Title
	}
	for _, r := range recommendationList() {
		if r.Link == show.FeedURL {
			return r.Name
		}
	}
	title := strings.TrimSpace(strings.TrimLeft(strings.TrimPrefix(show.Title, channelBBC), " ·:-–—|："))
	if title == "" {
		return show.Title
	}
	return title
}

func subscriptionKind(show library.Show) string {
	ch := channelOf(show)
	if ch == channelXiaoyuzhou {
		// A mirror keeps its original category. Match the canonical podcast
		// URL so a similarly named personal subscription stays under 小宇宙.
		for _, r := range recommendationList() {
			if r.Link != show.FeedURL {
				continue
			}
			if r.BBCLearning {
				return channelBBC
			}
			if r.Group == "news" {
				return groupName(r.Group)
			}
			return groupName("podcast")
		}
	}
	if ch != channelPodcast {
		return ch
	}
	if bbcLearningFeed(show.FeedURL) {
		return channelBBC
	}
	if kind := groupOf(show); kind == "实时新闻" || kind == "实时播客" {
		return kind
	}
	return otherKind
}

type kindGroup struct {
	subscriptionGroup
	shows []int
}

func groupByKind(shows []library.Show) []kindGroup {
	byName := make(map[string][]int)
	for i, show := range shows {
		name := subscriptionKind(show)
		byName[name] = append(byName[name], i)
	}
	var groups []kindGroup
	for _, g := range subscriptionGroups {
		if indices := byName[g.name]; len(indices) > 0 {
			groups = append(groups, kindGroup{g, indices})
		}
	}
	return groups
}
