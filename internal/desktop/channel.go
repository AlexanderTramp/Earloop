package desktop

import (
	"strings"

	"earloop/internal/library"
)

// A channel is where a subscription comes from. Subscriptions are grouped by
// it, and each channel can have a layout of its own.
const (
	channelYouTube    = "YouTube"
	channelPodcast    = "播客"
	channelXiaoyuzhou = "小宇宙"
)

// channelOrder is the order the groups appear in.
var channelOrder = []string{channelYouTube, channelPodcast, channelXiaoyuzhou}

// channelLayout is how the subscriptions of one channel are presented. It is
// the one place to give a channel a look of its own.
type channelLayout struct {
	// columns is how many episodes sit side by side: video channels are
	// grids of cards, anything else a list with one episode to a line.
	columns int
}

var channelLayouts = map[string]channelLayout{
	channelYouTube:    {columns: 3},
	channelPodcast:    {columns: 1},
	channelXiaoyuzhou: {columns: 1},
}

// layoutOf is how a subscription is presented.
func layoutOf(show library.Show) channelLayout { return channelLayouts[channelOf(show)] }

// channelOf names the channel of a subscription from its feed address.
func channelOf(show library.Show) string {
	switch {
	case strings.Contains(show.FeedURL, "youtube.com"):
		return channelYouTube
	case strings.Contains(show.FeedURL, "xiaoyuzhoufm.com"):
		return channelXiaoyuzhou
	}
	return channelPodcast
}

// channelGroup is the subscriptions of one channel, by index into the list.
type channelGroup struct {
	name  string
	shows []int
}

// groupByChannel splits subscriptions by channel, in channelOrder and keeping
// their own order within a channel. Channels without subscriptions are left out.
func groupByChannel(shows []library.Show) []channelGroup {
	var groups []channelGroup
	for _, name := range channelOrder {
		group := channelGroup{name: name}
		for i, show := range shows {
			if channelOf(show) == name {
				group.shows = append(group.shows, i)
			}
		}
		if len(group.shows) > 0 {
			groups = append(groups, group)
		}
	}
	return groups
}
