package desktop

import (
	"context"
	"fmt"
	"strings"

	"earloop/internal/library"
	"earloop/internal/source"
)

// recommended is a show a new library of one region starts out subscribed to.
type recommended struct{ name, link string }

// Where the learner is, which decides what is recommended: 小宇宙 and the
// others reachable from mainland China, or the YouTube and BBC shows.
const (
	regionChina  = "china"
	regionGlobal = "global"
)

// regionSubscriptions are subscribed on the first launch with a network, after
// the learner has said which region they are in. YouTube channels are given by
// channel id, which never changes, unlike a handle. The BBC feeds are BBC
// Learning English's own feature feeds, whose episodes are pages with a video
// and, mostly, official subtitles. Learning English from the News has the year
// in its address, which BBC changes every January.
//
// The mainland list uses 小宇宙 listings from the original publishers.
var regionSubscriptions = map[string][]recommended{
	regionGlobal: {
		{"6 Minute English", "https://feeds.bbci.co.uk/learningenglish/english/features/6-minute-english/rss"},
		{"Real Easy English", "https://feeds.bbci.co.uk/learningenglish/english/features/real-easy-english/rss"},
		{"The English We Speak", "https://feeds.bbci.co.uk/learningenglish/english/features/the-english-we-speak/rss"},
		{"Learning English from the News", "https://feeds.bbci.co.uk/learningenglish/english/features/learning-english-from-the-news_2026/rss"},
		{"All Ears English", "https://www.youtube.com/channel/UCajKaiBJSwYcDFbfMICpSpA"},
		{"English with Evie", "https://www.youtube.com/channel/UC0y5KsJPqgkH-yeuJBJQOKg"},
		{"English by Jay", "https://www.youtube.com/channel/UCXtj403nEjWU073xESSMi9w"},
		{"Volka English", "https://www.youtube.com/channel/UCcvjK35lDPZTlkIrrwxpepg"},
	},
	regionChina: {
		{"6 Minute English", "https://www.xiaoyuzhoufm.com/podcast/5e4b906a418a84a046e36af6"},
		{"Learning English Conversations", "https://www.xiaoyuzhoufm.com/podcast/5e650e6d418a84a0461c403b"},
		{"All Ears English", "https://www.xiaoyuzhoufm.com/podcast/5e2946c5418a84a0463972a4"},
		{"Luke's English Podcast", "https://www.xiaoyuzhoufm.com/podcast/5e32801c418a84a046120206"},
		{"TED Talks Daily", "https://www.xiaoyuzhoufm.com/podcast/5e4b9067418a84a046e35aef"},
	},
}

// recommendedShows are the recommendations for the region the learner chose;
// there are none before they have chosen.
func (a *app) recommendedShows() []recommended { return regionSubscriptions[a.prefs.Region] }

// chooseRegion records where the learner is and subscribes to that region's
// recommendations. Shows of the other region already subscribed to stay.
func (a *app) chooseRegion(region string) {
	a.prefs.Region = region
	a.needsSetup = false
	a.savePreferences()
	if a.components.after == nil {
		a.seedDefaults()
	}
}

// retiredSubscriptions are feeds that used to be recommended and were replaced:
// the audio podcast of 6 Minute English, now subscribed to as BBC's feature
// feed with video, and BBC Learning English's YouTube channel, now subscribed
// to as the feature feeds. A library that still has one of them gets it
// removed, once.
var retiredSubscriptions = []string{
	"https://podcasts.files.bbci.co.uk/p02pc9tn.rss",
	"https://www.youtube.com/feeds/videos.xml?channel_id=UCHaHD477h-FeBbVh9Sh7syA",
}

// retiredKey marks a retired subscription as dealt with, so one the user adds
// again later stays.
func retiredKey(link string) string { return "retired:" + link }

// retireDefaults unsubscribes the retired recommendations, with the episodes
// downloaded from them, and says so.
func (a *app) retireDefaults() {
	var gone []string
	deleted := 0
	for _, link := range retiredSubscriptions {
		if done, err := a.store.Get(retiredKey(link)); err != nil || done != "" {
			continue
		}
		id := source.FeedID(link)
		for _, show := range a.shows {
			if show.ID != id {
				continue
			}
			n, ok := a.removeShow(show)
			if !ok {
				return
			}
			gone, deleted = append(gone, show.Title), deleted+n
			break
		}
		if err := a.store.Set(retiredKey(link), "1"); err != nil {
			a.reportError(err.Error())
			return
		}
	}
	if len(gone) > 0 {
		a.notice = fmt.Sprintf("已取消旧的推荐订阅：%s，并删除了已下载的 %d 集。", joinTitles(gone), deleted)
	}
}

// seededKey marks a recommendation as offered, so a show the user later
// unsubscribes from does not come back.
func seededKey(link string) string { return "seeded:" + link }

// pendingDefaults lists the recommendations not offered yet.
func (a *app) pendingDefaults() []recommended {
	var pending []recommended
	for _, r := range a.recommendedShows() {
		if done, err := a.store.Get(seededKey(r.link)); err == nil && done == "" {
			pending = append(pending, r)
		}
	}
	return pending
}

// seedDefaults subscribes to the recommended shows in the background. Shows
// that cannot be reached now are tried again on the next launch.
func (a *app) seedDefaults() {
	a.retireDefaults()
	pending := a.pendingDefaults()
	if len(pending) == 0 {
		a.importBacklog()
		return
	}
	resolver := a.resolver
	go func() {
		results := fetchDefaults(context.Background(), resolver, pending)
		a.post(func() { a.applyDefaults(pending, results) })
	}()
}

// fetchDefaults reads the listing of every recommended show.
func fetchDefaults(ctx context.Context, resolver source.Resolver, pending []recommended) []refreshed {
	results := make([]refreshed, len(pending))
	parallel(feedConcurrency, len(pending), func(i int) {
		resolved, err := resolver.Resolve(ctx, pending[i].link)
		if err == nil && resolved.Kind != source.KindFeed {
			err = fmt.Errorf("%s 不是节目源", pending[i].link)
		}
		results[i].err = err
		if err == nil {
			results[i].show, results[i].items = newShow(resolved.URL, resolved.Feed)
		}
	})
	return results
}

// applyDefaults stores the fetched shows on the UI thread, then downloads the
// latest episode of each show that was just subscribed.
func (a *app) applyDefaults(pending []recommended, results []refreshed) {
	var added, unreachable []string
	for i, r := range results {
		if r.err != nil {
			recordError(a.dataDir, fmt.Sprintf("订阅推荐节目《%s》失败：%s", pending[i].name, r.err.Error()))
			unreachable = append(unreachable, pending[i].name)
			continue
		}
		if _, err := a.store.SaveShow(r.show, r.items); err != nil {
			a.reportError("推荐订阅未保存：" + err.Error())
			return
		}
		if err := a.store.Set(seededKey(pending[i].link), "1"); err != nil {
			a.reportError(err.Error())
			return
		}
		added = append(added, pending[i].name)
	}
	if len(unreachable) > 0 {
		a.reportError(joinTitles(unreachable) + " 暂时无法连接，下次启动会重试")
	}
	if len(added) == 0 {
		return
	}
	a.reloadShows()
	a.notice = fmt.Sprintf("已为你订阅 %d 个推荐节目：%s", len(added), joinTitles(added))
	a.importBacklog()
}

// latestKey marks a recommendation whose newest episode was fetched, so an
// episode the user deletes later is not downloaded again.
func latestKey(link string) string { return "latest:" + link }

// subscribedDefault finds the subscription made for a recommendation. Feeds
// name themselves slightly differently ("All Ears English Podcast"), so the
// names only need to contain one another. Only a subscription of the same
// channel counts: All Ears English on YouTube is not its 小宇宙 listing.
func (a *app) subscribedDefault(r recommended) (library.Show, bool) {
	want, channel := strings.ToLower(r.name), channelOf(library.Show{FeedURL: r.link})
	for _, show := range a.shows {
		have := strings.ToLower(show.Title)
		if channelOf(show) == channel && (strings.Contains(have, want) || strings.Contains(want, have)) {
			return show, true
		}
	}
	return library.Show{}, false
}

// latestBacklog lists the newest episode of every recommended show the user
// is subscribed to and has not been given yet. An unsubscribed show is left
// alone, and a newest episode that is already in the library counts as given.
func (a *app) latestBacklog() []latestTarget {
	var targets []latestTarget
	for _, r := range a.recommendedShows() {
		if done, err := a.store.Get(latestKey(r.link)); err != nil || done != "" {
			continue
		}
		show, ok := a.subscribedDefault(r)
		if !ok {
			continue
		}
		items, err := a.store.ShowItems(show.ID)
		if err != nil {
			continue
		}
		item, ok := newestItem(items)
		if !ok {
			continue
		}
		if item.EpisodeID != "" {
			_ = a.store.Set(latestKey(r.link), "1")
			continue
		}
		targets = append(targets, latestTarget{show: show, item: item, link: r.link})
	}
	return targets
}

// importBacklog queues the pending newest episodes as import jobs.
func (a *app) importBacklog() {
	targets := a.latestBacklog()
	for _, t := range targets {
		a.enqueueImport(t.show, t.item, t.link)
	}
}

// latestTarget is a subscribed show and the episode to fetch for it.
type latestTarget struct {
	show library.Show
	item library.ShowItem
	// link is the recommendation it came from.
	link string
}

// newestItem picks the most recently published episode. Feeds list the
// newest first, so the first one wins when dates are missing or equal.
func newestItem(items []library.ShowItem) (library.ShowItem, bool) {
	if len(items) == 0 {
		return library.ShowItem{}, false
	}
	best := items[0]
	for _, it := range items[1:] {
		if it.Published > best.Published {
			best = it
		}
	}
	return best, true
}
