package desktop

import (
	"context"
	"fmt"

	"earloop/internal/library"
	"earloop/internal/source"
)

// Where the learner is, which decides what is recommended: 小宇宙 and the
// others reachable from mainland China, or the YouTube and BBC shows.
const (
	regionChina  = "china"
	regionGlobal = "global"
)

// defaultShows are subscribed to on the first launch with a network, after the
// learner has said which region they are in: the entries of recommend.json
// marked as defaults for that region. Which shows they are, and why, is kept
// there with the rest of the recommendations.
func (a *app) defaultShows() []recommendation { return defaultShowsOf(a.prefs.Region) }

// defaultShowsOf lists the default subscriptions of a region.
func defaultShowsOf(region string) []recommendation {
	var shows []recommendation
	for _, r := range recommendationList() {
		if r.Default && r.Region == region {
			shows = append(shows, r)
		}
	}
	return shows
}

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

// seededKey marks a recommendation as offered, so a show the user later
// unsubscribes from does not come back.
func seededKey(link string) string { return "seeded:" + link }

// pendingDefaults lists the recommendations not offered yet.
func (a *app) pendingDefaults() []recommendation {
	var pending []recommendation
	for _, r := range a.defaultShows() {
		if done, err := a.store.Get(seededKey(r.Link)); err == nil && done == "" {
			pending = append(pending, r)
		}
	}
	return pending
}

// seedDefaults subscribes to the recommended shows in the background. Each
// show appears as soon as its own listing has been read, so one slow server
// does not keep the others off the screen. Shows that cannot be reached now
// are tried again on the next launch.
func (a *app) seedDefaults() {
	pending := a.pendingDefaults()
	if len(pending) == 0 {
		a.importBacklog()
		return
	}
	resolver := a.resolver
	go func() {
		results := fetchDefaults(context.Background(), resolver, pending, func(i int, r refreshed) {
			a.post(func() {
				if a.applyDefault(pending[i], r) {
					a.reloadShows()
					a.importBacklog()
				}
			})
		})
		a.post(func() { a.reportDefaults(pending, results) })
	}()
}

// fetchDefaults reads the listing of every recommended show at once. done, if
// set, is called from the reading goroutine as each one finishes.
func fetchDefaults(ctx context.Context, resolver source.Resolver, pending []recommendation, done func(i int, r refreshed)) []refreshed {
	results := make([]refreshed, len(pending))
	parallel(len(pending), len(pending), func(i int) {
		resolved, err := resolver.Resolve(ctx, pending[i].Link)
		if err == nil && resolved.Kind != source.KindFeed {
			err = fmt.Errorf("%s 不是节目源", pending[i].Link)
		}
		results[i].err = err
		if err == nil {
			results[i].show, results[i].items = newShow(resolved.URL, resolved.Feed)
		}
		if done != nil {
			done(i, results[i])
		}
	})
	return results
}

// applyDefault stores one fetched show on the UI thread and marks it offered.
// It reports whether the show was subscribed.
func (a *app) applyDefault(r recommendation, res refreshed) bool {
	if res.err != nil {
		recordError(a.dataDir, fmt.Sprintf("订阅推荐节目《%s》失败：%s", r.Name, res.err.Error()))
		return false
	}
	if _, err := a.store.SaveShow(res.show, res.items); err != nil {
		a.reportError("推荐订阅未保存：" + err.Error())
		return false
	}
	if err := a.store.Set(seededKey(r.Link), "1"); err != nil {
		a.reportError(err.Error())
		return false
	}
	return true
}

// reportDefaults says which recommended shows were subscribed and which could
// not be reached, once every one has been tried.
func (a *app) reportDefaults(pending []recommendation, results []refreshed) {
	var added, unreachable []string
	for i, r := range results {
		if r.err != nil {
			unreachable = append(unreachable, pending[i].Name)
		} else {
			added = append(added, pending[i].Name)
		}
	}
	if len(unreachable) > 0 {
		a.reportError(joinTitles(unreachable) + " 暂时无法连接，下次启动会重试")
	}
	if len(added) > 0 {
		a.notice = fmt.Sprintf("已为你订阅 %d 个推荐节目：%s", len(added), joinTitles(added))
	}
}

// applyDefaults stores a batch of fetched shows, as seedDefaults does one by
// one as they arrive.
func (a *app) applyDefaults(pending []recommendation, results []refreshed) {
	subscribed := false
	for i, r := range results {
		if a.applyDefault(pending[i], r) {
			subscribed = true
		}
	}
	a.reportDefaults(pending, results)
	if subscribed {
		a.reloadShows()
		a.importBacklog()
	}
}

// latestKey marks a recommendation whose newest episode was fetched, so an
// episode the user deletes later is not downloaded again.
func latestKey(link string) string { return "latest:" + link }

// subscribedDefault finds the subscription made for a recommendation.
func (a *app) subscribedDefault(r recommendation) (library.Show, bool) {
	for _, show := range a.shows {
		if isRecommendation(show, r) {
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
	for _, r := range a.defaultShows() {
		if done, err := a.store.Get(latestKey(r.Link)); err != nil || done != "" {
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
			_ = a.store.Set(latestKey(r.Link), "1")
			continue
		}
		targets = append(targets, latestTarget{show: show, item: item, link: r.Link})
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
