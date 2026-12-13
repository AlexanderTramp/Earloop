package desktop

import (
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
	channelPodcast:    {columns: 1},
	channelXiaoyuzhou: {columns: 1},
}

// layoutOf is how a subscription is presented.
func layoutOf(show library.Show) channelLayout { return channelLayouts[channelOf(show)] }

// channelOf names the channel of a subscription from its feed address.
func channelOf(show library.Show) string {
	switch {
	case source.BilibiliFeedURL(show.FeedURL) != "":
		return source.Bilibili
	case strings.Contains(show.FeedURL, "youtube.com"):
		return channelYouTube
	case strings.Contains(show.FeedURL, "xiaoyuzhoufm.com"):
		return channelXiaoyuzhou
	}
	return channelPodcast
}

// otherKind groups the subscriptions the learner added themselves.
const otherKind = "其他"

// kindGroup is the subscriptions of one kind, by index into the list.
type kindGroup struct {
	name  string
	shows []int
}

// groupByKind splits subscriptions into live news, live podcasts and
// learning shows (the groups of recommend.json), then the learner's own, in
// that order and keeping their own order within a group. Empty groups are left
// out.
func groupByKind(shows []library.Show) []kindGroup {
	names := make([]string, 0, len(recommendGroups)+1)
	for _, g := range recommendGroups {
		names = append(names, g.name)
	}
	names = append(names, otherKind)
	var groups []kindGroup
	for _, name := range names {
		group := kindGroup{name: name}
		for i, show := range shows {
			kind := groupOf(show)
			if kind == "" {
				kind = otherKind
			}
			if kind == name {
				group.shows = append(group.shows, i)
			}
		}
		if len(group.shows) > 0 {
			groups = append(groups, group)
		}
	}
	return groups
}
