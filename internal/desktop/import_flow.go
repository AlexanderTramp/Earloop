package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
	"earloop/internal/study"
	"earloop/internal/tools"
	"earloop/internal/transcribe"
	"github.com/egoist/mygo"
)

type prefsKey struct{}

// withPrefs gives a job its own copy of the settings, so that changing them
// while it runs cannot race with it, and jobs started at different times keep
// the settings they started with.
func withPrefs(ctx context.Context, p preferences) context.Context {
	return context.WithValue(ctx, prefsKey{}, p)
}

// prefsOf returns the settings a job started with.
func (a *app) prefsOf(ctx context.Context) preferences {
	if p, ok := ctx.Value(prefsKey{}).(preferences); ok {
		return p
	}
	return a.jobPrefs
}

// errNoSelection ends an import quietly when the user dismisses a file dialog.
var errNoSelection = errors.New("未选择文件")

type importedEpisode struct {
	episode study.Episode
	showID  string
	guid    string
	// picture is the video whose picture is still to be downloaded in the
	// background, for an episode that began as its sound alone.
	picture *source.Video
	// rest is the unfinished download of an episode that began as the start
	// of its audio; recognition goes on once it is whole.
	rest *source.Partial
	// skipAutoTranslate keeps generated document narration from automatically
	// starting a full-text translation, which could send the document out.
	skipAutoTranslate bool
	// coverFile is a stored cover image name applied to a locally added file.
	coverFile string
}

type fetchedShow struct {
	show  library.Show
	items []library.ShowItem
}

// outcome is everything an import produced. Work runs off the UI thread and
// only builds an outcome; applyOutcome stores it and updates the UI.
type outcome struct {
	episodes []importedEpisode
	shows    []fetchedShow
	problems []string
	refresh  bool
	// keepView leaves the open subscription page as it is, filters and scroll
	// position included, when only older episodes were added to it.
	keepView bool
	// stay keeps the current page and episode, for imports nobody asked for.
	stay bool
	// relink points an episode at a media file again, instead of importing.
	relink *mediaRelink
	// focus is the GUID of the subscription episode the import was asked for;
	// its page opens scrolled to it.
	focus string
	// message replaces the generated summary when the work produced no
	// content, such as installing a tool.
	message string
	// documentImport carries parsed documents and any prepared media from the
	// same selection; they wait for confirmation in the preview.
	documentImport *documentImportPayload
	// douyinDraft holds a parsed single Douyin video waiting for confirmation
	// on the Add Material page so the learner can opt into subscribing to its creator.
	douyinDraft *douyinImportDraft
	// studyAfter immediately opens and downloads a subscription item once its
	// show has been saved (used when subscribing to a Douyin creator from a single video link).
	studyAfter *studyAfterImport
}

// runImport runs work on a goroutine and applies its outcome on the UI thread.
// Only one import runs at a time; report publishes throttled progress text.
func (a *app) runImport(status string, work func(ctx context.Context, report func(string)) (outcome, error)) {
	if a.importing {
		a.notice = "正在准备素材，请等待当前任务完成或先取消。"
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.importing, a.importStatus, a.importCancel = true, status, cancel
	// Workers read this copy, so changing settings mid-import cannot race.
	ctx = withPrefs(ctx, a.prefs)
	diagID := a.diagHookStart(diagHookRunKind(status), diagHookRunSource(status))
	a.diagHookRemember(diagID, "import")
	ctx = a.diagDownloadContext(ctx, diagID)
	a.diagHookStep(diagID, diagHookStagePrepare, "running", "", "", "")
	var out outcome
	var err error
	tracker := &diagStageTracker{}
	a.background(func() {
		defer cancel()
		report := a.progressReporter(func(text string) {
			if a.importing {
				a.importStatus = text
			}
			tracker.step(a, diagID, text)
		})
		out, err = work(ctx, report)
	}, func() {
		a.importing, a.importStatus, a.importCancel = false, "", nil
		a.diagHookFinishRun(diagID, err)
		switch {
		case errors.Is(err, errNoSelection):
		case errors.Is(err, context.Canceled):
			a.notice = "已取消准备素材。"
		case err != nil:
			a.reportError("素材准备失败：" + err.Error())
		default:
			a.applyOutcome(out)
		}
	})
}

func (a *app) cancelImport() {
	if a.importCancel != nil {
		a.importCancel()
	}
}

// refreshOpenShowItems re-reads the episodes of the subscription page that was
// last open when one of them has just been imported, so that its "已下载" tag
// is right when the page is shown again, not only after it is reopened.
func (a *app) refreshOpenShowItems(imported []importedEpisode) {
	if a.showID == "" {
		return
	}
	for _, ep := range imported {
		_, bili := source.BilibiliVideo(ep.episode.SourceURL)
		_, douyin := source.DouyinVideo(ep.episode.SourceURL)
		if bili || douyin || ep.showID == a.showID {
			a.reloadShowItems()
			return
		}
	}
}

// applyOutcome stores an import result on the UI thread and moves to the most
// relevant page: the study page for new episodes, otherwise the show.
func (a *app) applyOutcome(out outcome) {
	if out.documentImport != nil {
		a.applyDocumentImportPayload(out.documentImport)
		return
	}
	if out.douyinDraft != nil {
		a.douyinDraft = out.douyinDraft
		return
	}
	// The UI thread builds no frames while this runs, so its length is logged,
	// with where it went.
	started := time.Now()
	marks := map[string]int64{}
	mark := func(step string) { marks[step] = time.Since(started).Milliseconds() }
	defer func() {
		a.logPerformance(performanceLogEntry{Event: "apply_outcome", Status: "completed", Source: "ui_thread",
			ElapsedMS: time.Since(started).Milliseconds(), Steps: marks})
	}()
	if err := a.save(); err != nil {
		a.reportError(err.Error())
		return
	}
	var summary []string
	if out.message != "" {
		summary = append(summary, out.message)
	}
	if out.relink != nil {
		if err := a.relinkMedia(*out.relink); err != nil {
			a.reportError("媒体未保存：" + err.Error())
			return
		}
		summary = append(summary, "已找回媒体文件")
	}
	added := 0
	for _, fs := range out.shows {
		n, err := a.store.SaveShow(fs.show, fs.items)
		if err != nil {
			a.reportError("订阅未保存：" + err.Error())
			return
		}
		added += n
	}
	if len(out.shows) > 0 {
		if out.keepView {
			summary = append(summary, fmt.Sprintf("《%s》加载了 %d 个更早的视频", out.shows[0].show.Title, added))
		} else if out.refresh {
			summary = append(summary, fmt.Sprintf("已更新《%s》，新增 %d 集", out.shows[0].show.Title, added))
		} else {
			summary = append(summary, fmt.Sprintf("已订阅 %d 个节目，共 %d 集待下载", len(out.shows), added))
		}
	}
	lastEpisode := ""
	coverUsed := false
	for i := range out.episodes {
		imported := &out.episodes[i]
		existing, ok, err := a.store.Episode(imported.episode.ID)
		if err != nil {
			a.reportError("素材未保存：" + err.Error())
			return
		}
		if ok {
			// Reimport may refresh the file, never the transcript that saved
			// answers, bookmarks and learning progress refer to.
			existing.MediaPath = imported.episode.MediaPath
			existing.MediaSize = imported.episode.MediaSize
			existing.MediaModified = imported.episode.MediaModified
			imported.episode = existing
		}
		if err := a.store.SaveEpisode(imported.episode); err != nil {
			a.reportError("素材未保存：" + err.Error())
			return
		}
		if imported.coverFile != "" {
			if err := a.store.SetMaterialCover(imported.episode.ID, imported.coverFile); err != nil {
				a.reportError("封面未保存：" + err.Error())
				return
			}
			coverUsed = true
		}
		if !ok {
			if err := a.store.SaveSession(imported.episode.ID, initialSession(imported.episode)); err != nil {
				a.reportError("练习进度未保存：" + err.Error())
				return
			}
		}
		_, isBili := source.BilibiliVideo(imported.episode.SourceURL)
		_, isDouyin := source.DouyinVideo(imported.episode.SourceURL)
		if isBili || isDouyin {
			if err := a.store.MarkVideoImported(imported.episode.SourceURL, imported.episode.ID); err != nil {
				a.reportError(err.Error())
				return
			}
		} else if imported.showID != "" {
			if err := a.store.MarkImported(imported.showID, imported.guid, imported.episode.ID); err != nil {
				a.reportError(err.Error())
				return
			}
		}
		lastEpisode = imported.episode.ID
	}
	if len(out.episodes) > 0 {
		summary = append(summary, fmt.Sprintf("已添加 %d 份素材", len(out.episodes)))
	}
	if coverUsed {
		a.clearImportCover()
		if err := a.reloadMaterials(); err != nil {
			a.reportError("封面未保存：" + err.Error())
		}
	}
	mark("saved")
	items, err := a.store.List()
	if err != nil {
		a.reportError(err.Error())
		return
	}
	mark("listed")
	// Retire the current selection before replacing the slice, so a late
	// save cannot write one episode's session into another. The episode the
	// user was studying stays selected unless the import brought a new one.
	target, currentID := lastEpisode, ""
	if current := a.item(); current != nil {
		currentID = current.Episode.ID
		if target == "" {
			target = currentID
		}
	}
	if out.stay {
		// Nobody asked to open what an unattended import brought.
		target = currentID
	}
	a.current = -1
	a.items = items
	for i := range items {
		if items[i].Episode.ID != target {
			continue
		}
		if out.stay && target == currentID {
			// An import nobody is waiting for: the episode being
			// studied keeps playing, only its place in the list moves.
			a.current = i
			continue
		}
		a.selectEpisode(i)
		if lastEpisode != "" && !out.stay {
			a.showStudy()
		}
	}
	mark("selected")
	a.reloadShows()
	a.refreshOpenShowItems(out.episodes)
	mark("shows_reloaded")
	for _, imported := range out.episodes {
		if a.prefs.AutoTranslate && !imported.skipAutoTranslate {
			a.queueTranslation(imported.episode.ID)
		}
		mark("translation_queued")
		if imported.rest != nil {
			a.queueRest(imported.episode.ID, imported.episode.SourceURL, imported.rest)
		}
		if imported.episode.Pending != nil {
			a.queueRecognition(imported.episode.ID)
		}
		mark("recognition_queued")
		if imported.picture != nil {
			a.queuePicture(imported.episode.ID, *imported.picture)
		}
		mark("picture_queued")
	}
	if out.studyAfter != nil && !out.stay {
		a.openShow(out.studyAfter.show.ID)
		if idx := a.libraryIndexOf(out.studyAfter.item); idx >= 0 {
			a.selectEpisode(idx)
			a.showStudy()
		} else {
			a.studyNow(out.studyAfter.show, out.studyAfter.item)
		}
	} else if lastEpisode == "" && len(out.shows) > 0 && !out.stay {
		a.page = pageShows
		a.showID = ""
		if len(out.shows) == 1 {
			a.openShow(out.shows[0].show.ID)
		}
	} else if a.page == pageShows && a.showID != "" {
		if out.keepView {
			a.reloadShowItems()
			if len(out.shows) > 0 && out.shows[0].show.ID == a.showID {
				a.fillBiliSpace(false)
			}
		} else {
			a.openShow(a.showID)
		}
	}
	if out.focus != "" && a.page == pageShows && a.showID != "" {
		a.focusShowEpisode(out.focus)
	}
	switch {
	case len(out.problems) > 0 && len(summary) == 0:
		a.reportError(strings.Join(out.problems, "；"))
	case len(out.problems) > 0:
		recordError(a.dataDir, "部分素材准备失败："+strings.Join(out.problems, "；"))
		a.notice = strings.Join(summary, "；") + "。未处理：" + strings.Join(out.problems, "；")
	default:
		a.notice = strings.Join(summary, "；") + "。"
	}
}

// importPaths handles files chosen in a dialog or dropped on the window.
func (a *app) importPaths(paths []string) {
	paths = expandDirectories(paths)
	docs, rest := splitDocumentImportPaths(paths)
	if len(docs) > 0 {
		a.page = pageImport
		a.runImport("正在解析文档…", func(ctx context.Context, report func(string)) (outcome, error) {
			return a.workDocumentImport(ctx, report, docs, rest)
		})
		return
	}
	cover := a.importCoverFile
	a.runImport("正在读取文件…", func(ctx context.Context, report func(string)) (outcome, error) {
		return a.workPathsWithCover(ctx, report, paths, cover)
	})
}

func expandDirectories(paths []string) []string {
	var files []string
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil || !info.IsDir() {
			files = append(files, p)
			continue
		}
		entries, _ := os.ReadDir(p)
		for _, e := range entries {
			if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				files = append(files, filepath.Join(p, e.Name()))
			}
		}
	}
	return files
}

func (a *app) pickFiles()     { a.pickImportFiles(false) }
func (a *app) pickDocuments() { a.pickImportFiles(true) }
func (a *app) pickImportFiles(documentsOnly bool) {
	cover := a.importCoverFile
	a.runImport("等待选择文件…", func(ctx context.Context, report func(string)) (outcome, error) {
		options := mygo.OpenDialogOptions{Parent: a.win, Title: "选择媒体、字幕和文档（可多选）", Message: "同名的 SRT / VTT 会自动配对", Multiple: true,
			Filters: []mygo.FileFilter{{Name: "媒体、字幕和文档", Extensions: []string{"mp4", "m4v", "mov", "mp3", "m4a", "wav", "aac", "srt", "vtt", "txt", "docx", "pdf"}}}}
		if documentsOnly {
			options.Title = "选择文档（可多选）"
			options.Message = ""
			options.Filters = []mygo.FileFilter{{Name: "文档", Extensions: []string{"txt", "docx", "pdf"}}}
		}
		paths, err := mygo.Dialog.Open(options)
		if err != nil {
			return outcome{}, err
		}
		if len(paths) == 0 {
			return outcome{}, errNoSelection
		}
		docs, rest := splitDocumentImportPaths(paths)
		if len(docs) > 0 {
			return a.workDocumentImport(ctx, report, docs, rest)
		}
		return a.workPathsWithCover(ctx, report, paths, cover)
	})
}

func (a *app) pickOPML() {
	a.runImport("等待选择 OPML…", func(ctx context.Context, report func(string)) (outcome, error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择 OPML 订阅文件",
			Filters: []mygo.FileFilter{{Name: "OPML", Extensions: []string{"opml", "xml"}}}})
		if err != nil {
			return outcome{}, err
		}
		if len(paths) == 0 {
			return outcome{}, errNoSelection
		}
		return a.workOPML(ctx, report, paths[0])
	})
}

func (a *app) importLink() {
	input := strings.TrimSpace(a.importURL)
	if input == "" {
		a.reportError("请先粘贴链接或 RSS 地址。")
		return
	}
	a.douyinDraft = nil
	a.runImport("正在识别链接…", func(ctx context.Context, report func(string)) (outcome, error) {
		return a.workLink(ctx, report, input)
	})
}

func (a *app) refreshShow(show library.Show) {
	a.runImport("正在更新《"+show.Title+"》…", func(ctx context.Context, report func(string)) (outcome, error) {
		feed, err := a.resolver.FetchFeed(ctx, show.FeedURL)
		if err != nil {
			_ = a.store.SetShowError(show.ID, err.Error())
			return outcome{}, err
		}
		updated, items := newShow(show.FeedURL, feed)
		keepKnown(&updated, show)
		return outcome{shows: []fetchedShow{{updated, items}}, refresh: true}, nil
	})
}

// moreBatch is how many older videos one press of 加载更多 reads.
const moreBatch = 30

// isXiaoyuzhou reports whether a subscription is a 小宇宙 show.
func isXiaoyuzhou(show library.Show) bool {
	return strings.Contains(show.FeedURL, "xiaoyuzhoufm.com")
}

// canLoadMore reports whether older episodes can be had for a subscription:
// YouTube feeds and 小宇宙 pages list only the latest few, while podcast feeds
// list them all.
func (a *app) canLoadMore(show library.Show) bool {
	if source.IsBilibiliSpace(show.FeedURL) {
		return !show.Complete && (!show.Partial || show.Loaded > 0)
	}
	return !show.Complete && (a.resolver.PlaylistOf(show.FeedURL) != "" || isXiaoyuzhou(show))
}

// loadMirrorEpisodes reads the older episodes of a 小宇宙 show from the same
// show's podcast feed in Apple Podcasts. That feed lists everything, so one
// press is enough; episodes the page already lists are not added twice.
func (a *app) loadMirrorEpisodes(show library.Show) {
	known := make(map[string]bool, len(a.showItems))
	for _, item := range a.showItems {
		known[source.FoldTitle(item.Title)] = true
	}
	a.runImport("正在加载更早的单集…", func(ctx context.Context, report func(string)) (outcome, error) {
		mirror := show.Mirror
		if mirror == "" {
			report("正在 Apple Podcasts 里查找同名节目…")
			var err error
			if mirror, err = a.resolver.PodcastMirror(ctx, show.Title, show.Author); err != nil {
				return outcome{}, err
			}
		}
		report("正在读取完整的节目列表…")
		feed, err := a.resolver.FetchFeed(ctx, mirror)
		if err != nil {
			return outcome{}, err
		}
		var older []source.FeedItem
		for _, item := range feed.Items {
			if key := source.FoldTitle(item.Title); !known[key] {
				known[key] = true
				older = append(older, item)
			}
		}
		updated := show
		updated.Mirror, updated.Complete = mirror, true
		return outcome{shows: []fetchedShow{{updated, showItems(older)}}, refresh: true, keepView: true}, nil
	})
}

// loadMoreEpisodes reads the next older videos of a YouTube subscription,
// newest first, with yt-dlp.
func (a *app) loadMoreEpisodes(show library.Show) {
	if isXiaoyuzhou(show) {
		a.loadMirrorEpisodes(show)
		return
	}
	a.runImport("正在加载更早的视频…", func(ctx context.Context, report func(string)) (outcome, error) {
		if source.IsBilibiliSpace(show.FeedURL) {
			from := max(show.Loaded, moreBatch) + 1
			f, err := a.resolver.ListBilibili(ctx, show.FeedURL, from)
			if err != nil {
				if ctx.Err() != nil || show.BiliFilled || len(show.BiliLists) == 0 {
					return outcome{}, err
				}
				// A directory is not a page of uploads. Keep the cursor for retry.
				f.Items = a.resolver.BiliDetails(ctx, biliListsOf(show), nil, true)
				if ctx.Err() != nil {
					return outcome{}, ctx.Err()
				}
				if len(f.Items) == 0 {
					return outcome{}, err
				}
				show.Partial, show.BiliFilled = true, true
			} else {
				show.Loaded, show.Complete = from-1+len(f.Items), len(f.Items) < moreBatch
				show.Partial = false
			}
			return outcome{shows: []fetchedShow{{show, showItems(f.Items)}}, refresh: true, keepView: true, stay: true}, nil
		}
		from := max(show.Loaded, source.AtomLimit) + 1
		ytdlp, err := a.ensureTool(ctx, report, tools.YtDlp)
		if err != nil {
			return outcome{}, err
		}
		finish, err := a.beginYouTubeRequest(ctx, report)
		if err != nil {
			return outcome{}, err
		}
		report("正在读取播放列表…")
		listed, err := source.ListPlaylist(ctx, ytdlp, a.resolver.PlaylistOf(show.FeedURL), from, moreBatch)
		if err = finish(err); err != nil {
			return outcome{}, err
		}
		updated := show
		updated.Loaded, updated.Complete = from-1+len(listed), len(listed) < moreBatch
		return outcome{shows: []fetchedShow{{updated, showItems(listed)}}, refresh: true, keepView: true}, nil
	})
}

func (a *app) workPaths(ctx context.Context, report func(string), paths []string) (outcome, error) {
	return a.workPathsWithCover(ctx, report, paths, "")
}

func (a *app) workPathsWithCover(ctx context.Context, report func(string), paths []string, coverFile string) (outcome, error) {
	pairing := source.PairFiles(paths)
	var out outcome
	for _, file := range pairing.OPML {
		o, err := a.workOPML(ctx, report, file)
		if err != nil {
			out.problems = append(out.problems, filepath.Base(file)+"："+err.Error())
			continue
		}
		out.shows = append(out.shows, o.shows...)
		out.problems = append(out.problems, o.problems...)
	}
	// A lone media file may ask for a subtitle file as a last resort; in a
	// batch, files that cannot be transcribed are reported instead.
	askUser := len(pairing.Pairs) == 0 && len(pairing.Unpaired) == 1 && len(pairing.Orphans) == 0
	for i, pair := range pairing.Pairs {
		report(fmt.Sprintf("正在读取媒体 %d/%d：%s", i+1, len(pairing.Pairs), filepath.Base(pair.Media)))
		data, err := readSubtitleFile(pair.Subtitle)
		var ep study.Episode
		if err == nil {
			ep, err = a.episodeWith(pair.Media, "", "本地文件", subtitles{data: data, origin: subtitleLocalFile})
		}
		if err != nil {
			out.problems = append(out.problems, filepath.Base(pair.Media)+"："+err.Error())
			continue
		}
		out.episodes = append(out.episodes, importedEpisode{episode: ep, coverFile: coverFile})
	}
	for _, media := range pairing.Unpaired {
		name := filepath.Base(media)
		found, err := a.findSubtitles(ctx, report, media, name, transcribe.Auto, askUser)
		if err == nil {
			var ep study.Episode
			if ep, err = a.episodeWith(media, "", "本地文件", found); err == nil {
				out.episodes = append(out.episodes, importedEpisode{episode: ep, coverFile: coverFile})
				continue
			}
		}
		if askUser || ctx.Err() != nil {
			return outcome{}, err
		}
		out.problems = append(out.problems, name+"："+err.Error())
	}
	for _, p := range pairing.Orphans {
		out.problems = append(out.problems, filepath.Base(p)+" 没有对应的媒体")
	}
	for _, p := range pairing.Ignored {
		out.problems = append(out.problems, filepath.Base(p)+" 不是支持的文件类型")
	}
	if len(out.episodes) == 0 && len(out.shows) == 0 && len(out.problems) == 0 {
		return outcome{}, errors.New("没有可添加的文件")
	}
	if len(out.episodes) == 0 && len(out.shows) == 0 {
		return outcome{}, errors.New(strings.Join(out.problems, "；"))
	}
	return out, nil
}

// workOPML subscribes to every feed in an OPML file, four at a time. Feeds that
// fail are reported without stopping the others.
func (a *app) workOPML(ctx context.Context, report func(string), file string) (outcome, error) {
	f, err := os.Open(file)
	if err != nil {
		return outcome{}, err
	}
	defer f.Close()
	subs, err := source.ParseOPML(f)
	if err != nil {
		return outcome{}, err
	}
	results := make([]refreshed, len(subs))
	var mu sync.Mutex
	done := 0
	parallel(feedConcurrency, len(subs), func(i int) {
		feed, err := a.resolver.FetchFeed(ctx, subs[i].FeedURL)
		if err == nil {
			results[i].show, results[i].items = newShow(subs[i].FeedURL, feed)
		} else {
			name := subs[i].Title
			if name == "" {
				name = subs[i].FeedURL
			}
			results[i].err = fmt.Errorf("%s：%w", name, err)
		}
		mu.Lock()
		done++
		report(fmt.Sprintf("正在读取订阅 %d/%d", done, len(subs)))
		mu.Unlock()
	})
	if err := ctx.Err(); err != nil {
		return outcome{}, err
	}
	var out outcome
	for _, r := range results {
		if r.err != nil {
			out.problems = append(out.problems, r.err.Error())
		} else {
			out.shows = append(out.shows, fetchedShow{r.show, r.items})
		}
	}
	if len(out.shows) == 0 {
		return outcome{}, errors.New(strings.Join(out.problems, "；"))
	}
	return out, nil
}

func (a *app) workLink(ctx context.Context, report func(string), input string) (outcome, error) {
	resolved, err := a.resolver.Resolve(ctx, input)
	if err != nil {
		return outcome{}, err
	}
	switch resolved.Kind {
	case source.KindFeed:
		show, items := newShow(resolved.URL, resolved.Feed)
		if source.BilibiliFeedURL(resolved.URL) != "" {
			existing, err := a.store.Shows()
			if err != nil {
				return outcome{}, err
			}
			for _, old := range existing {
				if old.ID == show.ID {
					keepKnown(&show, old)
					break
				}
			}
		}
		return outcome{shows: []fetchedShow{{show, items}}}, nil
	case source.KindAudio:
		if resolved.Show != "" {
			report("正在读取节目…")
			// A show that cannot be read still leaves the episode importable.
			if feed, err := a.resolver.FetchFeed(ctx, resolved.Show); err == nil {
				return workShowEpisode(resolved, feed), nil
			} else if ctx.Err() != nil {
				return outcome{}, err
			}
		}
		return a.workAudio(ctx, report, resolved)
	case source.KindDouyin:
		return outcome{douyinDraft: newDouyinImportDraft(input, resolved)}, nil
	default:
		video := resolved.Video()
		ep, err := a.fetchVideo(ctx, report, video, true)
		if err != nil {
			return outcome{}, err
		}
		return outcome{episodes: []importedEpisode{{episode: ep, picture: pictureOwed(ep, video)}}}, nil
	}
}

// workShowEpisode subscribes to the show a single episode belongs to, which
// takes no longer than reading the show's page: nothing is downloaded or
// transcribed until the episode is imported from the show's list. An episode
// the show's page no longer lists is added to the subscription by itself.
func workShowEpisode(resolved source.Resolved, feed source.Feed) outcome {
	show, items := newShow(resolved.Show, feed)
	if _, found := findShowItem(items, resolved.Item.GUID); !found {
		items = append(items, showItems([]source.FeedItem{resolved.Item})...)
	}
	return outcome{shows: []fetchedShow{{show, items}}, focus: resolved.Item.GUID}
}

// findShowItem returns the listed episode with the given GUID.
func findShowItem(items []library.ShowItem, guid string) (library.ShowItem, bool) {
	for _, item := range items {
		if item.GUID == guid {
			return item, true
		}
	}
	return library.ShowItem{}, false
}

// workAudio downloads a single media link and finds subtitles for it.
func (a *app) workAudio(ctx context.Context, report func(string), resolved source.Resolved) (out outcome, err error) {
	started := time.Now()
	a.logPerformance(performanceLogEntry{Event: "prepare", Status: "started", Source: "link", Title: resolved.Title})
	defer func() {
		entry := performanceLogEntry{Event: "prepare", Status: performanceStatus(err), Source: "link", Title: resolved.Title,
			ElapsedMS: time.Since(started).Milliseconds(), Error: performanceError(err)}
		if err == nil && len(out.episodes) > 0 {
			ep := out.episodes[0].episode
			entry.Media, entry.Sentences = filepath.Base(ep.MediaPath), len(ep.Segments)
			entry.TranscriptSource, entry.Pending = ep.SubtitleSource, ep.Pending != nil
		}
		a.logPerformance(entry)
	}()
	path, err := a.downloadDirectMedia(ctx, report, resolved.URL, resolved.Title, "link", "正在下载媒体")
	if err != nil {
		return outcome{}, err
	}
	title := resolved.Title
	if title == "" {
		title = filepath.Base(path)
	}
	found, err := a.findSubtitles(ctx, report, path, title, transcribe.Auto, true)
	if err != nil {
		return outcome{}, err
	}
	origin := resolved.Origin
	if origin == "" {
		origin = "链接"
	}
	ep, err := a.episodeWith(path, resolved.Title, origin, found)
	if err != nil {
		return outcome{}, err
	}
	ep.SourceURL = resolved.URL
	return outcome{episodes: []importedEpisode{{episode: ep}}}, nil
}

// workShowItem imports one listed episode. YouTube videos go
// through yt-dlp; podcast episodes are downloaded and use the publisher's transcript when it
// has one, and the usual subtitle fallbacks otherwise.
func (a *app) workShowItem(ctx context.Context, report func(string), show library.Show, item library.ShowItem) (outcome, error) {
	var ep study.Episode
	var err error
	var picture *source.Video
	var rest *source.Partial
	if video, ok := source.VideoOf(item.AudioURL); ok {
		ep, err = a.fetchVideo(ctx, report, video, false)
		picture = pictureOwed(ep, video)
		if err != nil && !video.IsYouTube() && !video.IsBilibili() && !video.IsDouyin() && ctx.Err() == nil {
			// A page of a publisher's own site may have no video, only audio.
			videoErr := err
			ep, rest, err = a.fetchPodcastEpisode(ctx, report, show, item)
			if err == nil && unreachable(videoErr) {
				// The page was not reached, so its video may exist: fetch it
				// behind the sound, and keep the poster meanwhile.
				picture = &video
			}
		} else if err == nil {
			ep.Title, ep.Source = item.Title, video.Origin+" · "+show.Title
		}
	} else {
		ep, rest, err = a.fetchPodcastEpisode(ctx, report, show, item)
		if err != nil && ctx.Err() == nil {
			if watchURL, ok := source.VOALLEWatchURL(item.GUID); ok {
				if video, ok := source.VideoOf(watchURL); ok {
					if ytEp, ytErr := a.fetchVideo(ctx, report, video, false); ytErr == nil {
						ep, rest, err = ytEp, nil, nil
						ep.Title, ep.Source = item.Title, show.Title
					}
				}
			}
		}
	}
	if err != nil {
		return outcome{}, err
	}
	return outcome{episodes: []importedEpisode{{episode: ep, showID: show.ID, guid: item.GUID, picture: picture, rest: rest}}}, nil
}

// fetchPodcastEpisode downloads a podcast episode and finds its transcript:
// the publisher's when it has one, otherwise by recognising the speech. For
// the second, only the start of the audio is downloaded at first, enough to
// recognise the opening minutes and begin studying; rest is then the unfinished
// download, or nil when the whole file came at once.
func (a *app) fetchPodcastEpisode(ctx context.Context, report func(string), show library.Show, item library.ShowItem) (ep study.Episode, rest *source.Partial, err error) {
	started := time.Now()
	a.logPerformance(performanceLogEntry{Event: "prepare", Status: "started", Source: "podcast", Title: item.Title})
	defer func() {
		entry := performanceLogEntry{Event: "prepare", Status: performanceStatus(err), Source: "podcast", Title: item.Title,
			ElapsedMS: time.Since(started).Milliseconds(), Error: performanceError(err)}
		if err == nil {
			entry.Media, entry.Sentences = filepath.Base(ep.MediaPath), len(ep.Segments)
			entry.TranscriptSource, entry.Pending = ep.SubtitleSource, ep.Pending != nil
		}
		a.logPerformance(entry)
	}()
	var path string
	if item.TranscriptURL == "" && a.prefsOf(ctx).Transcribe {
		path, rest, err = a.downloadStart(ctx, report, item)
	} else {
		label := "正在下载音频"
		if isVideo(item) {
			label = "正在下载视频"
		}
		path, err = a.downloadDirectMedia(ctx, report, item.AudioURL, item.Title, "podcast", label)
	}
	if err != nil {
		return study.Episode{}, nil, err
	}
	var found subtitles
	if item.TranscriptURL != "" {
		report("正在下载字幕…")
		subtitleStarted := time.Now()
		a.logPerformance(performanceLogEntry{Event: "subtitle_download", Status: "started", Source: "podcast", Title: item.Title})
		data, err := source.DownloadText(ctx, a.resolver.HTTP, item.TranscriptURL)
		if err == nil {
			_, _, err = study.ParseSubtitles(data)
		}
		a.logPerformance(performanceLogEntry{Event: "subtitle_download", Status: performanceStatus(err), Source: "podcast", Title: item.Title,
			ElapsedMS: time.Since(subtitleStarted).Milliseconds(), Bytes: int64(len(data)), Error: performanceError(err)})
		if err == nil {
			found = subtitles{data: data, origin: subtitleOfficial}
		}
	}
	if found.data == nil {
		if rest != nil {
			// The file is not whole, so how long it is has to be told.
			ctx = withMediaTotal(ctx, a.mediaTotalOf(ctx, *rest, item))
		}
		if found, err = a.findSubtitles(ctx, report, path, item.Title, transcribe.Auto, false); err != nil {
			return study.Episode{}, nil, err
		}
	}
	origin := "播客 · " + show.Title
	if strings.Contains(show.FeedURL, "xiaoyuzhoufm.com") {
		origin = "小宇宙 · " + show.Title
	}
	ep, err = a.episodeWith(path, item.Title, origin, found)
	ep.SourceURL = item.AudioURL
	return ep, rest, err
}

// askSubtitle shows a file dialog from a worker goroutine, as the native
// dialogs are asynchronous.
func (a *app) askSubtitle(title string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: title, Filters: []mygo.FileFilter{{Name: "字幕", Extensions: []string{"srt", "vtt"}}}})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", errNoSelection
	}
	return paths[0], nil
}

func newShow(feedURL string, feed source.Feed) (library.Show, []library.ShowItem) {
	show := library.Show{ID: source.FeedID(feedURL), FeedURL: feedURL, Title: feed.Title, Author: feed.Author, Cover: feed.Cover, CheckedAt: time.Now().Unix(),
		Banner: feed.Profile.Banner, Handle: feed.Profile.Handle, About: feed.Profile.About, Stats: feed.Profile.Stats}
	if feed.BiliLists != nil {
		show.BiliLists = libraryBiliLists(feed.BiliLists)
		show.BiliDirReady = true
	}
	if source.IsBilibiliSpace(feedURL) {
		show.Partial = feed.Partial
		show.BiliOrdered = !feed.Partial
		if !feed.Partial {
			show.Loaded = len(feed.Items)
			show.Complete = len(feed.Items) < moreBatch
		}
	}
	if show.Title == "" {
		show.Title = feedURL
	}
	if cover := coverOf(feedURL); cover != "" {
		show.Cover = cover
	}
	return show, showItems(feed.Items)
}

// showItems converts listed episodes to their stored form.
func showItems(listed []source.FeedItem) []library.ShowItem {
	items := make([]library.ShowItem, 0, len(listed))
	for _, it := range listed {
		item := library.ShowItem{GUID: it.GUID, Title: it.Title, Description: it.Description, AudioURL: it.AudioURL, TranscriptURL: it.TranscriptURL, Thumb: it.Thumb, Views: it.Views, Duration: it.Duration, Position: it.Position}
		if !it.Published.IsZero() {
			item.Published = it.Published.Unix()
		}
		items = append(items, item)
	}
	return items
}

// libraryBiliLists converts a creator's directory entries to stored lists,
// including the preview videos each list carries.
func libraryBiliLists(lists []source.BiliList) []library.BiliList {
	out := make([]library.BiliList, len(lists))
	for i, list := range lists {
		out[i] = library.BiliList{Title: list.Title, URL: list.URL, Cover: list.Cover, Total: list.Total, Items: showItems(list.Items)}
	}
	return out
}

// keepKnown carries what a refresh could not read over from the stored show:
// a channel page that failed to load must not wipe out the avatar, banner and
// description a good read found before.
func keepKnown(updated *library.Show, old library.Show) {
	if strings.Contains(updated.Cover, "ytimg.com/vi/") && old.Cover != "" && !strings.Contains(old.Cover, "ytimg.com/vi/") {
		updated.Cover = old.Cover
	}
	if updated.BiliLists == nil {
		updated.BiliLists = old.BiliLists
	}
	if old.BiliOrdered {
		updated.BiliOrdered = true
	}
	if old.BiliDirReady && updated.BiliLists == nil && len(old.BiliLists) > 0 {
		updated.BiliLists, updated.BiliDirReady = old.BiliLists, true
	}
	if source.BilibiliFeedURL(updated.FeedURL) != "" {
		if updated.Cover == "" {
			updated.Cover = old.Cover
		}
		if updated.Author == "" && old.Author != "" {
			updated.Title, updated.Author = old.Title, old.Author
		}
		if updated.About == "" {
			updated.About = old.About
		}
		if updated.Handle == "" {
			updated.Handle, updated.Stats = old.Handle, old.Stats
		}
	}
	if old.Loaded > updated.Loaded || old.Complete || updated.Loaded == 0 {
		updated.Loaded, updated.Complete = old.Loaded, old.Complete
	}
	updated.Mirror = old.Mirror
	if updated.Handle == "" && source.BilibiliFeedURL(updated.FeedURL) == "" {
		updated.Banner, updated.Handle, updated.About, updated.Stats = old.Banner, old.Handle, old.About, old.Stats
	}
}

// unreachable reports whether a download failed for not reaching the site,
// which a later try may mend, rather than for the page having no video.
func unreachable(err error) bool {
	text := strings.ToLower(err.Error())
	for _, sign := range []string{"timed out", "connection", "unable to download webpage", "no such host", "network is unreachable"} {
		if strings.Contains(text, sign) {
			return true
		}
	}
	return false
}

func (a *app) cachedBiliFeed(link string) source.Feed {
	id := source.FeedID(link)
	var f source.Feed
	shows, _ := a.store.Shows()
	for _, s := range shows {
		if s.ID == id {
			f.Author, f.Cover = s.Author, s.Cover
			break
		}
	}
	items, _ := a.store.ShowItems(id)
	for _, it := range items {
		f.Items = append(f.Items, source.FeedItem{GUID: it.GUID, Title: it.Title, AudioURL: it.AudioURL, Thumb: it.Thumb, Description: it.Description, Published: time.Unix(it.Published, 0), Duration: it.Duration, Views: it.Views})
	}
	return f
}
