package desktop

import (
	"fmt"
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
	a.deleteControlFor(c, ep.ID, ep.Title)
}

// deleteControlFor is the delete button of an episode or document by its ID
// and title. The first click asks for confirmation in place; the second one
// marks it for deletion once the frame is built.
func (a *app) deleteControlFor(c *ui.Context, id, title string) {
	if a.confirmDelete != id {
		if iconAction(c, "delete-"+id, "删除 "+title, "trash").Size(28, 28).Clicked() {
			a.confirmDelete = id
		}
		return
	}
	cancelled, confirmed := confirmButtons(c.Key("confirm-"+id), "cancel-delete-"+id, "confirm-delete-"+id, "确认删除", 28)
	if cancelled {
		a.confirmDelete = ""
	}
	if confirmed {
		a.deleting = id
	}
}

// deleteVeil is the confirmation laid over an episode's card: the card fades
// behind a veil that asks once, with the way out beside the one way through.
// The veil takes the clicks, so the card underneath cannot open meanwhile.
func (a *app) deleteVeil(c *ui.Context, ep study.Episode) {
	a.deleteVeilFor(c, ep.ID, ep.Title, "删除这一集？", a.episodeDeleteHint(ep))
}

// deleteVeilFor is the confirmation veil over a material's card, asking the
// question for an episode or a document with its own reassurance.
func (a *app) deleteVeilFor(c *ui.Context, id, title, question, hint string) {
	ui.ButtonBase(c.Key("delete-veil-" + id)).Label("删除《" + title + "》？").Absolute().Top(0).Right(0).Bottom(0).Left(0).Radius(radiusCard).Background(veil).Children(func() {
		ui.Column(c).FillWidth().Padding(space3).Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Text(c, question).FontSize(fontTitle).Bold().SingleLine()
			caption(c, hint).SingleLine()
			cancelled, confirmed := confirmButtons(c, "cancel-delete-"+id, "confirm-delete-"+id, "确认删除", heightLarge)
			if cancelled {
				a.confirmDelete = ""
			}
			if confirmed {
				a.deleting = id
			}
		})
	})
}

// deleteHint is the reassurance under a downloaded episode's deletion
// question. Local files and reading documents keep their original file when
// they leave the library.
const (
	deleteHint         = "订阅里仍可重新下载"
	documentDeleteHint = "保留原文件"
)

// episodeDeleteHint names how deleting an episode affects its media: a file
// the app downloaded can be downloaded again, while a file the learner
// imported is kept.
func (a *app) episodeDeleteHint(ep study.Episode) string {
	if ep.MediaPath != "" && filepath.Dir(ep.MediaPath) == filepath.Join(a.dataDir, "media") {
		return deleteHint
	}
	return documentDeleteHint
}

// deleteHintForID returns the deletion reassurance of a material ID.
func (a *app) deleteHintForID(id string) string {
	if _, ok := a.documentMaterialOf(id); ok {
		return documentDeleteHint
	}
	for _, item := range a.items {
		if item.Episode.ID == id {
			return a.episodeDeleteHint(item.Episode)
		}
	}
	return deleteHint
}

// confirmButtons is the answer to a deletion question, the same wherever it is
// asked: the way out outlined and the way through filled, in that order.
func confirmButtons(c *ui.Context, cancelKey, confirmKey, confirmLabel string, height float32) (cancelled, confirmed bool) {
	ui.Row(c).Gap(space2).Children(func() {
		cancelled = button(c, cancelKey, "取消", "", secondaryButton).Height(height).Clicked()
		confirmed = button(c, confirmKey, confirmLabel, "", primaryButton).Height(height).Clicked()
	})
	return cancelled, confirmed
}

// finishDeletion carries out the move or deletion chosen during the last
// frame.
func (a *app) finishDeletion() {
	changed := false
	if move := a.pick.move; move != nil {
		a.pick.move = nil
		if err := a.moveMaterials(move.ids, move.group); err != nil {
			a.reportError("移动失败：" + err.Error())
		} else {
			a.notice = "已移动 " + fmt.Sprint(len(move.ids)) + " 份素材。"
		}
		changed = true
	}
	if len(a.pick.doomed) > 0 {
		a.deletePicked()
		changed = true
	}
	if a.deleting != "" {
		id := a.deleting
		a.deleting = ""
		a.deleteMaterial(id)
		changed = true
	}
	if changed && a.win != nil {
		a.win.Invalidate()
	}
}

// deleteMaterial deletes an episode or a reading document from the library by
// its ID.
func (a *app) deleteMaterial(id string) {
	a.confirmDelete = ""
	_, wasDocument := a.documentMaterialOf(id)
	if a.hasMaterialEpisode(id) {
		gone, ok := a.dropEpisode(id)
		if !ok {
			return
		}
		a.afterDeletion()
		if wasDocument {
			a.clearDocumentDerived(id)
			a.notice = "已删除《" + gone.Title + "》。"
		} else {
			a.notice = "已删除《" + gone.Title + "》。订阅里仍可重新下载。"
		}
		return
	}
	if !wasDocument {
		return
	}
	gone, ok := a.dropDocument(id)
	if !ok {
		return
	}
	a.afterDeletion()
	a.clearDocumentDerived(id)
	a.notice = "已删除《" + gone.Title + "》。"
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
	if err := a.reloadMaterials(); err != nil {
		a.reportError(err.Error())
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
	a.invalidateSentenceRequests(id)
	a.cancelNarration(id)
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
	a.outcomes = outcomeState{}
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
