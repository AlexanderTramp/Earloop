package desktop

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// deleteControl is the delete button of an episode. The first click asks for
// confirmation in place; the second one marks the episode for deletion, which
// happens once the frame is built, so that the lists being drawn are not
// changed under their loops.
func (a *app) deleteControl(c *ui.Context, ep study.Episode) {
	if a.confirmDelete != ep.ID {
		if iconAction(c, "delete-"+ep.ID, "删除 "+ep.Title, "trash").Size(28, 28).Clicked() {
			a.confirmDelete = ep.ID
		}
		return
	}
	ui.Row(c.Key("confirm-" + ep.ID)).Gap(space1).AlignItems(ui.Center).Children(func() {
		if button(c, "confirm-delete-"+ep.ID, "确认删除", "", secondaryButton).Height(28).Clicked() {
			a.deleting = ep.ID
		}
		if button(c, "cancel-delete-"+ep.ID, "取消", "", secondaryButton).Height(28).Clicked() {
			a.confirmDelete = ""
		}
	})
}

// finishDeletion carries out the deletion chosen during the last frame.
func (a *app) finishDeletion() {
	if len(a.pick.doomed) > 0 {
		a.deletePicked()
		if a.win != nil {
			a.win.Invalidate()
		}
	}
	if a.deleting == "" {
		return
	}
	id := a.deleting
	a.deleting = ""
	a.deleteEpisode(id)
	if a.win != nil {
		a.win.Invalidate()
	}
}

// deleteEpisode removes an episode from the library, with the media file the
// app downloaded for it. A file the user imported from their own folders is
// never touched. Studying another episode is not interrupted.
func (a *app) deleteEpisode(id string) {
	a.confirmDelete = ""
	gone, ok := a.dropEpisode(id)
	if !ok {
		return
	}
	a.afterDeletion()
	a.notice = "已删除《" + gone.Title + "》。订阅里仍可重新下载。"
}

// afterDeletion brings the subscription pages up to date with the library.
func (a *app) afterDeletion() {
	a.reloadShows()
	if a.page == pageShows && a.showID != "" {
		a.reloadShowItems()
	}
}

// dropEpisode does the work of deleteEpisode and leaves the pages to its
// caller. It reports the episode it removed, or false when there was none or
// the removal failed, in which case a.err says why.
func (a *app) dropEpisode(id string) (gone study.Episode, ok bool) {
	for _, item := range a.items {
		if item.Episode.ID == id {
			gone = item.Episode
		}
	}
	if gone.ID == "" {
		return gone, false
	}
	// Save the session being studied first, so that deleting another
	// episode cannot lose it and deleting this one cannot revive it.
	if err := a.save(); err != nil {
		a.reportError(err.Error())
		return gone, false
	}
	current := ""
	if item := a.item(); item != nil {
		current = item.Episode.ID
	}
	a.stopRecognition(id)
	if err := a.store.DeleteEpisode(id); err != nil {
		a.reportError("删除失败：" + err.Error())
		return gone, false
	}
	a.review.cards = slices.DeleteFunc(a.review.cards, func(card study.SentenceReview) bool { return card.EpisodeID == id })
	a.review.daily = nil
	a.grammar.book.loaded = false
	a.removeDownloadedMedia(gone.MediaPath)
	items, err := a.store.List()
	if err != nil {
		a.reportError(err.Error())
		return gone, false
	}
	if current == id {
		if a.player != nil {
			a.player.Close()
			a.player = nil
		}
		a.current, a.lastPersisted = -1, ""
		a.clearRange()
		a.list = &ui.ListState{}
		a.answer, a.grade, a.revealed = "", nil, false
		a.draftID = ""
	}
	a.items = items
	if current != id {
		for i := range items {
			if items[i].Episode.ID == current {
				a.current = i
			}
		}
	}
	return gone, true
}

// removeDownloadedMedia deletes a media file in the app's own media folder,
// and the subtitle and info files yt-dlp saved beside it.
func (a *app) removeDownloadedMedia(path string) {
	dir := filepath.Join(a.dataDir, "media")
	if path == "" || filepath.Dir(path) != dir {
		return
	}
	os.Remove(path)
	stem := strings.TrimSuffix(path, filepath.Ext(path))
	os.Remove(stem + ".info.json")
	for _, pattern := range []string{stem + ".en*.vtt", stem + ".en*.srt", stem + ".en*.ttml"} {
		found, _ := filepath.Glob(pattern)
		for _, f := range found {
			os.Remove(f)
		}
	}
}
