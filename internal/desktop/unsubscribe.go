package desktop

import (
	"strconv"

	"earloop/internal/library"
	"earloop/internal/source"
)

// importedCount is how many episodes of the open subscription are in the
// library.
func (a *app) importedCount() int {
	n := 0
	for _, item := range a.showItems {
		if a.libraryIndexOf(item) >= 0 {
			n++
		}
	}
	return n
}

// unsubscribe removes the open subscription together with what came from it;
// see removeShow.
func (a *app) unsubscribe(show library.Show) {
	deleted, ok := a.removeShow(show)
	if !ok {
		return
	}
	a.showID, a.confirmUnsubscribe, a.showMore = "", false, false
	a.notice = "已取消订阅。"
	if deleted > 0 {
		a.notice = "已取消订阅，并删除了已下载的 " + strconv.Itoa(deleted) + " 集。"
	}
}

// removeShow deletes a subscription with what came from it: the episodes
// imported from it, their study records, and the media files the app
// downloaded for them. Files the user imported from their own folders stay.
// It reports how many episodes it deleted, and false when it failed, in which
// case a.err says why.
func (a *app) removeShow(show library.Show) (deleted int, ok bool) {
	items, err := a.store.ShowItems(show.ID)
	if err != nil {
		a.reportError(err.Error())
		return 0, false
	}
	// A video can still belong to other collections and the UP channel.
	if source.BilibiliFeedURL(show.FeedURL) != "" {
		items = nil
	}
	for _, item := range items {
		if item.EpisodeID == "" {
			continue
		}
		if _, dropped := a.dropEpisode(item.EpisodeID); dropped {
			deleted++
		}
	}
	if err := a.store.DeleteShow(show.ID); err != nil {
		a.reportError(err.Error())
		return deleted, false
	}
	a.reloadShows()
	return deleted, true
}
