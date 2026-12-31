package desktop

import (
	"os"
	"path/filepath"
	"time"

	"earloop/internal/library"

	"github.com/egoist/mygo/ui"
)

// resetPhrase is what the learner types to confirm a reset.
const resetPhrase = "初始化"

// downloadedFolders are the folders of the data directory that only hold what
// the app fetched or derived. The tools and models in "tools" are kept, as
// they are slow to install and hold nothing of the learner's.
var downloadedFolders = []string{"media", "thumbs", "playable", "logs", "covers", wordAudioFolder}

// resetSettings is the reset section of the data settings: a button, then the
// question that asks to type the phrase before anything is deleted.
func (a *app) resetSettings(c *ui.Context) {
	settingsSection(c, "初始化", func() {
		if !a.resetting {
			settingRow(c, "初始化 Earloop", "", func() {
				if button(c, "reset-start", "初始化…", "", secondaryButton).Clicked() {
					a.resetting, a.resetAnswer = true, ""
				}
			})
			return
		}
		settingBlock(c, "要初始化吗？", "将删除所有单集、订阅、学习记录、复习、收藏、已下载的媒体和偏好设置，回到首次启动的状态；已安装的工具与语音模型、系统钥匙串里的 AI 密钥保留。此操作无法撤销，请输入“"+resetPhrase+"”后确认。", func() {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.TextInput(c.Key("reset-answer"), &a.resetAnswer).Placeholder(resetPhrase).Label("输入确认文字").Grow(1).Height(heightLarge)
				if button(c, "reset-cancel", "取消", "", secondaryButton).Height(heightLarge).Clicked() {
					a.resetting, a.resetAnswer = false, ""
				}
				if button(c, "reset-confirm", "确认初始化", "", primaryButton).Height(heightLarge).Disabled(a.resetAnswer != resetPhrase).Clicked() {
					a.resetNow = true // carried out after the frame, by finishReset
				}
			})
		})
	})
}

// finishReset carries out the reset confirmed during the last frame.
func (a *app) finishReset() {
	if !a.resetNow {
		return
	}
	a.resetNow = false
	a.resetEarloop()
	if a.win != nil {
		a.win.Invalidate()
	}
}

// resetEarloop returns the app to its first launch: it stops what runs in the
// background, deletes the learner's records and downloads, and shows the
// first-run setup again. When something cannot be deleted a.err says what, and
// the rest is still reset.
func (a *app) resetEarloop() {
	a.resetting, a.resetAnswer = false, ""
	a.closeReview()
	a.cancelImport()
	a.cancelJobs()
	a.cancelTranslation()
	a.cancelRecognition()
	a.cancelNarration("")
	a.resetSegmentation()
	a.stopWordAudio()
	a.resetShadow()
	// Dropping the episodes one by one also stops their downloads, closes the
	// player and removes their media.
	for _, id := range episodeIDs(a.items) {
		a.dropEpisode(id)
	}
	if err := a.store.Reset(); err != nil {
		a.reportError("初始化失败：" + err.Error())
		return
	}
	for _, folder := range downloadedFolders {
		if err := os.RemoveAll(filepath.Join(a.dataDir, folder)); err != nil {
			a.reportError("未能删除 " + folder + "：" + err.Error())
		}
	}
	a.forgetEverything()
	a.autoDetectRegion()
	a.notice = "已初始化 Earloop。"
}

// episodeIDs lists the IDs of the library's episodes.
func episodeIDs(items []library.Item) []string {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.Episode.ID
	}
	return ids
}

// forgetEverything empties what the app holds in memory from the records that
// were deleted, and loads the defaults the way a first launch does.
func (a *app) forgetEverything() {
	a.items, a.current, a.lastPersisted = nil, -1, ""
	a.documents, a.groups, a.memberships, a.covers = nil, nil, nil, nil
	a.clearImportCover()
	a.docImport, a.reader, a.groupUI = documentImportState{}, documentReaderState{}, materialGroupState{}
	a.bookmarks, a.analysed = map[string]bool{}, nil
	a.answer, a.grade, a.revealed, a.draftID = "", nil, false, ""
	a.learn = learning{}
	a.stars = starBook{}
	a.outcomes = outcomeState{}
	a.listenTrace = listenTrace{}
	a.lookup.book = nil
	a.overview = overviewState{}
	a.collection = collectionState{}
	a.sidePanel = sidePanelState{}
	a.grammar.book.loaded = false
	a.review.cards, a.review.daily = nil, nil
	a.shows, a.course, a.courses, a.updates, a.imported = nil, library.Show{}, nil, nil, nil
	a.showID, a.showItems, a.showFocus = "", nil, ""
	a.discover.mu.Lock()
	a.discover.list = ui.ListState{}
	a.discover.latest, a.discover.loading = nil, nil
	a.discover.fetchedAt = time.Time{}
	a.discover.mu.Unlock()
	setRecommendationList(mustLoadRecommendations(recommendJSON))
	a.autoUpdatedAt = time.Time{}
	a.clearRange()
	a.list = &ui.ListState{}
	a.page = pageHome
	a.loadPreferences()
	a.loadReviews()
	a.loadProviders()
	a.seedCourses()
	a.reloadShows()
	if err := a.reloadMaterials(); err != nil {
		a.reportError(err.Error())
	}
	a.needsSetup = a.prefs.Region == ""
	a.setupShown = false
	a.setupReveal = setupRevealState{}
}
