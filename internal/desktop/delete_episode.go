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
	cancelled, confirmed := confirmButtons(c.Key("confirm-"+ep.ID), "cancel-delete-"+ep.ID, "confirm-delete-"+ep.ID, "确认删除", 28)
	if cancelled {
		a.confirmDelete = ""
	}
	if confirmed {
		a.deleting = ep.ID
	}
}

// deleteVeil is the confirmation laid over an episode's card: the card fades
// behind a veil that asks once, with the way out beside the one way through.
// The veil takes the clicks, so the card underneath cannot open meanwhile.
func (a *app) deleteVeil(c *ui.Context, ep study.Episode) {
	ui.ButtonBase(c.Key("delete-veil-" + ep.ID)).Label("删除《" + ep.Title + "》？").Absolute().Top(0).Right(0).Bottom(0).Left(0).Radius(radiusCard).Background(veil).Children(func() {
		ui.Column(c).FillWidth().Padding(space3).Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "删除这一集？").FontSize(fontTitle).Bold().SingleLine()
			caption(c, deleteHint).SingleLine()
			cancelled, confirmed := confirmButtons(c, "cancel-delete-"+ep.ID, "confirm-delete-"+ep.ID, "确认删除", heightLarge)
			if cancelled {
				a.confirmDelete = ""
			}
			if confirmed {
				a.deleting = ep.ID
			}
		})
	})
}

// deleteHint is the reassurance under every deletion question.
const deleteHint = "订阅里仍可重新下载"

// confirmButtons is the answer to a deletion question, the same wherever it is
// asked: the way out outlined and the way through filled, in that order.
func confirmButtons(c *ui.Context, cancelKey, confirmKey, confirmLabel string, height float32) (cancelled, confirmed bool) {
	ui.Row(c).Gap(space2).Children(func() {
		cancelled = button(c, cancelKey, "取消", "", secondaryButton).Height(height).Clicked()
		confirmed = button(c, confirmKey, confirmLabel, "", primaryButton).Height(height).Clicked()
	})
	return cancelled, confirmed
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
	if a.showID != "" {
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
	a.stopPicture(id)
	a.pauseTranslation(id)
	a.clearFailures(id)
	delete(a.rec.paused, id)
	delete(a.tr.paused, id)
	delete(a.tr.intents, id)
	if a.store != nil {
		_ = a.store.Set("translate:"+id, "")
	}
	if err := a.store.DeleteEpisode(id); err != nil {
		a.reportError("删除失败：" + err.Error())
		return gone, false
	}
	a.review.cards = slices.DeleteFunc(a.review.cards, func(card study.SentenceReview) bool { return card.EpisodeID == id })
	a.review.daily = nil
	a.grammar.book.loaded = false
	a.collection.loaded = false
	if a.overview.key == overviewKey(gone) {
		a.overview = overviewState{}
	}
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
	// An episode that began as sound alone leaves it behind its video.
	os.Remove(stem + ".m4a")
	os.Remove(stem + ".info.json")
	for _, pattern := range []string{stem + ".en*.vtt", stem + ".en*.srt", stem + ".en*.ttml"} {
		found, _ := filepath.Glob(pattern)
		for _, f := range found {
			os.Remove(f)
		}
	}
}
