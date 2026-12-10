package desktop

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
)

const (
	autoUpdateKey    = "auto-update-last"
	durationsReadKey = "durations-read"
	autoUpdateTick   = time.Minute
	feedConcurrency  = 4
)

// parallel runs fn for every index below n, at most limit at a time, and waits
// for all of them.
func parallel(limit, n int, fn func(i int)) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, limit)
	for i := range n {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			fn(i)
		}()
	}
	wg.Wait()
}

// refreshed is one subscription's fresh listing, or why it could not be read.
type refreshed struct {
	show  library.Show
	items []library.ShowItem
	err   error
}

// startAutoUpdate checks once a minute whether the subscriptions are due. The
// returned function stops the loop.
func (a *app) startAutoUpdate() (stop func()) {
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(autoUpdateTick)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				a.post(a.autoUpdate)
			case <-done:
				return
			}
		}
	}()
	return func() { close(done) }
}

// autoUpdate refreshes every subscription when the chosen interval has passed
// since the last check. It runs on the UI thread.
func (a *app) autoUpdate() {
	if a.closed {
		return
	}
	// A repair pass needs the whole listing; a regular check of what is new
	// does not.
	if a.needsCoverRepair() || a.needsDurationRepair() {
		a.repairShows()
		return
	}
	if a.autoUpdateDue(time.Now()) {
		a.refreshAllShows(false)
	}
}

// needsCoverRepair reports whether a YouTube subscription lacks its channel
// profile, or still wears the thumbnail of a video as its picture, as channels
// did before their avatars were read. One refresh per run fixes them; if a channel's avatar cannot be read
// the thumbnail stays and is not retried until the next run.
func (a *app) needsCoverRepair() bool {
	if a.coverRepairTried {
		return false
	}
	for _, show := range a.shows {
		unread := strings.Contains(show.FeedURL, "youtube.com/feeds/") && show.Handle == ""
		if unread || strings.Contains(show.Cover, "ytimg.com/vi/") {
			a.coverRepairTried = true
			return true
		}
	}
	return false
}

// needsDurationRepair reports whether the subscriptions were listed before
// episode lengths were kept. One refresh, once, reads them in; the mark is
// saved first so that a feed without lengths is not read again at every start.
func (a *app) needsDurationRepair() bool {
	if len(a.shows) == 0 {
		return false
	}
	if done, err := a.store.Get(durationsReadKey); err != nil || done != "" {
		return false
	}
	if err := a.store.Set(durationsReadKey, "1"); err != nil {
		a.reportError(err.Error())
		return false
	}
	return true
}

func (a *app) autoUpdateDue(now time.Time) bool {
	hours := a.prefs.AutoUpdateHours
	return hours > 0 && now.Sub(a.autoUpdatedAt) >= time.Duration(hours)*time.Hour
}

// refreshAllShows re-reads every subscription in the background, stopping at
// the episodes each one already lists. A manual run always reports; a scheduled
// one only speaks up when something is new.
func (a *app) refreshAllShows(manual bool) { a.refreshAll(manual, false) }

// repairShows re-reads every listing in full, for a pass that needs what only
// the whole listing carries: every episode's length, or a channel's profile.
func (a *app) repairShows() { a.refreshAll(false, true) }

// refreshKnown bounds how many stored episodes name a re-read's stopping point.
const refreshKnown = 50

func (a *app) refreshAll(manual, full bool) {
	if a.refreshing {
		return
	}
	if len(a.shows) == 0 {
		if manual {
			a.notice = "还没有订阅。"
		}
		return
	}
	a.refreshing = true
	shows := append([]library.Show(nil), a.shows...)
	var known []map[string]bool
	if !full {
		known = a.knownEpisodes(shows)
	}
	resolver := a.resolver
	go func() {
		results := fetchShows(context.Background(), resolver, shows, known)
		a.post(func() {
			a.refreshing = false
			a.applyRefresh(shows, results, manual)
		})
	}()
}

// knownEpisodes names what each subscription lists already, which is where a
// re-read of it stops.
func (a *app) knownEpisodes(shows []library.Show) []map[string]bool {
	known := make([]map[string]bool, len(shows))
	for i, show := range shows {
		guids, err := a.store.RecentGUIDs(show.ID, refreshKnown)
		if err != nil {
			a.reportError("订阅更新未保存：" + err.Error())
			continue
		}
		known[i] = guids
	}
	return known
}

// fetchShows re-reads the listings of shows, several at a time. A show whose
// stored episodes are given is read only up to them.
func fetchShows(ctx context.Context, resolver source.Resolver, shows []library.Show, known []map[string]bool) []refreshed {
	results := make([]refreshed, len(shows))
	parallel(feedConcurrency, len(shows), func(i int) {
		var feed source.Feed
		var err error
		if i < len(known) && known[i] != nil {
			feed, err = resolver.FetchFeedUpdates(ctx, shows[i].FeedURL, func(guid string) bool { return known[i][guid] })
		} else {
			feed, err = resolver.FetchFeed(ctx, shows[i].FeedURL)
		}
		results[i].err = err
		if err == nil {
			results[i].show, results[i].items = newShow(shows[i].FeedURL, feed)
			keepKnown(&results[i].show, shows[i])
		}
	})
	return results
}

// applyRefresh stores the listings on the UI thread and tells the user.
func (a *app) applyRefresh(old []library.Show, results []refreshed, manual bool) {
	added, failed := 0, 0
	var updated []string
	for i, r := range results {
		if r.err != nil {
			failed++
			recordError(a.dataDir, fmt.Sprintf("更新订阅《%s》失败：%s", old[i].Title, r.err.Error()))
			_ = a.store.SetShowError(old[i].ID, r.err.Error())
			continue
		}
		n, err := a.store.SaveShow(r.show, r.items)
		if err != nil {
			a.reportError("订阅未保存：" + err.Error())
			return
		}
		if n > 0 {
			added += n
			updated = append(updated, r.show.Title)
		}
	}
	a.autoUpdatedAt = time.Now()
	if err := a.store.Set(autoUpdateKey, strconv.FormatInt(a.autoUpdatedAt.Unix(), 10)); err != nil {
		a.reportError(err.Error())
	}
	a.reloadShows()
	if a.page == pageShows && a.showID != "" {
		a.openShow(a.showID)
	}
	switch {
	case added > 0:
		a.notice = fmt.Sprintf("订阅有更新：%d 个节目新增 %d 集（%s）", len(updated), added, joinTitles(updated))
	case manual && failed > 0:
		a.reportError(fmt.Sprintf("已检查 %d 个订阅，其中 %d 个读取失败，详情见各节目页。", len(results), failed))
	case manual:
		a.notice = fmt.Sprintf("已检查 %d 个订阅，没有新内容。", len(results))
	}
}

// joinTitles lists up to three show names.
func joinTitles(titles []string) string {
	const shown = 3
	text := ""
	for i, title := range titles {
		if i == shown {
			return text + " 等"
		}
		if i > 0 {
			text += "、"
		}
		text += title
	}
	return text
}

// lastCheckText says when the subscriptions were last checked.
func (a *app) lastCheckText() string {
	if a.autoUpdatedAt.IsZero() {
		return "尚未检查"
	}
	return "上次检查 " + a.autoUpdatedAt.Format("01-02 15:04")
}
