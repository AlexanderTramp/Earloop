// Package desktop coordinates native views. Media players and study state are
// owned by the main thread; background work publishes through Window.Update.
package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"earloop/internal/assistant"
	"earloop/internal/library"
	"earloop/internal/netx"
	"earloop/internal/playback"
	"earloop/internal/pronounce"
	"earloop/internal/source"
	"earloop/internal/study"
	"earloop/internal/tools"
	"earloop/internal/translate"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type app struct {
	components      componentSetup
	youtube         *youtubeLogin
	bili            *biliLogin
	douyin          *douyinLogin
	youtubeRequests youtubeRequests
	// media says whether the open episode's media file can be played.
	media mediaState
	tr    translation
	rec   recognition
	// trFocus is where the learner is in the episode being translated, for the
	// translation worker.
	trFocus atomic.Pointer[translationFocus]
	// opening is the episode the learner waits for on a page that opens it
	// when it is ready.
	opening *opening
	// failures are the stages of the background that stopped, kept until they
	// are retried or dismissed; tasksOpen shows the task centre.
	failures    []taskFailure
	tasksOpen   bool
	qqGroupOpen bool
	// diag keeps the local diagnostic operation summaries and the 60-second
	// reproduction window, with the diagnosis panel's state.
	diag diagnosticState
	// diagHooks maps task keys to recorded operations for the diagnosis views.
	diagHooks diagHookState
	// accessResetting is set while the grants of a browser are being cleared.
	accessResetting bool
	// componentAsk is the large component the learner is asked to fetch, or
	// nil.
	componentAsk *componentAsk
	shadow       shadow
	// difficulty is how hard the episodes are, estimated and as the learner
	// judged.
	difficulty difficultyBook
	// suggestion is the question the app has for the learner, if any, and
	// steps what the latest sentences of practice say about how hard it is.
	suggestion *suggestion
	steps      stepLog
	// celebration is when a high-scoring dictation or shadowing last ended.
	celebration             time.Time
	openRecorder            func(context.Context, string) (recorder, error)
	recordingPlayback       func(string) *exec.Cmd
	recordingRecognition    func(context.Context, string) ([]study.TimedWord, error)
	shadowCoachHook         func(context.Context, assistant.Request) (assistant.Result, error)
	shadowPronounceHook     func(context.Context, string, string) (pronounce.Result, error)
	shadowCompareHook       func(context.Context, string, float64, float64, string, string, []study.TimedWord) *study.SpeechCompare
	pronounceEngine         *pronounceRunner
	shadowAudioNo           *audioCapCache
	confirmDelete, deleting string
	// resetting is set while the reset of the settings waits for its phrase.
	resetting, resetNow bool
	resetAnswer         string
	// pick is the selection mode of the library page.
	pick   libraryPick
	toolMu sync.Mutex
	jobs   []*importJob
	// imported maps a library episode to the subscription listing it came from.
	imported       map[string]library.RecentItem
	fakeTranslator translate.Translator
	model          modelDownload
	dictPack       dictPackState
	win            *mygo.Window
	store          *library.Store
	items          []library.Item
	current        int
	// documents, groups and memberships are the library's reading documents
	// and material groups, reloaded by reloadMaterials.
	documents       []library.DocumentInfo
	groups          []library.Group
	memberships     map[string]string
	covers          map[string]string
	importCover     string
	importCoverFile string
	docImport       documentImportState
	reader          documentReaderState
	groupUI         materialGroupState
	narration       narrationState
	player          *playback.Player
	playerOpened    time.Time
	converting      string // id of the episode whose audio is being converted for playback
	bookmarks       map[string]bool
	analysed        map[string]string // saved grammar analyses by sentence ID
	list            *ui.ListState
	// sentenceMenus holds the open state of each sentence's more menu, so a
	// hover-revealed row keeps its tools while the menu shows.
	sentenceMenus       map[string]*bool
	historyList         ui.ListState // the playback record page
	libraryList         ui.ListState
	query, libraryQuery string
	subtitleView        int
	lastSubtitleView    int
	answer              string
	slots               dictationSlots
	draftID             string // identity of the answer currently loaded in the editor
	grade               *study.Grade
	gradeHelped         bool      // the original was shown before the grade was made
	resultAt            time.Time // when the result on show was first drawn
	resultSerial        int       // names the result on show, so each plays its entrance once
	revealed            bool
	revealFeedback      bool
	listening           listeningPractice
	subtitleFixOpen     bool
	boundaryFix         boundaryFixState
	regroup             regroupCache
	pendingSeek         *float64
	seekSettles         time.Time
	audioSeek           audioSeekDrag
	lastSave            time.Time
	lastPersisted       string
	err, notice         string
	// capturing is the playback action whose shortcut the settings page or
	// study shortcut popover is waiting for a key press for; shortcutsOpen
	// toggles the study page's floating 60% keyboard popover; openMenus are
	// the playback menus a shortcut opened, by menu id.
	capturing     string
	shortcutsOpen bool
	openMenus     map[string]*bool
	// np is what the system's media controls were last told, and npOff
	// stops hearing their commands.
	np                nowPlayingSync
	npOff             func()
	noticeShown       string                   // the notice the toast is timing
	answers           map[string]*buttonAnswer // what buttons show after their action, by key
	noticeSince       time.Time                // when the toast first showed it
	importing, closed bool
	// needsSetup is set while the first-run setup, which asks for the learner's
	// region, is on screen. detectingRegion is true while auto-detection runs.
	// setupShown records that the overlay has rendered at least once so
	// chooseRegion triggers the full-screen headphone soundwave reveal.
	needsSetup      bool
	detectingRegion bool
	setupShown      bool
	setupReveal     setupRevealState
	regionDetect    func(context.Context) string
	// firstLesson is the GUID of the first lesson being brought in for a new
	// learner, or empty.
	firstLesson string
	// homeUnits are the sentences of the episodes the home page asks about,
	// by episode ID.
	homeUnits map[string]unitCache
	// firstLessonFailed is set when the download of the first lesson failed,
	// so that its card offers a retry.
	firstLessonFailed bool
	page              page
	review            reviewState
	practice          practiceState
	segmentation      segmentationState
	retr              retranscribeState
	segEdit           sentenceEditState
	settingsTab       settingsTab
	settingsReveal    string
	dataDir           string
	// configBase is the user's config directory, where the choice of the data
	// folder is kept; it is empty when the folder cannot be changed, such as
	// when it was given on the command line.
	configBase      string
	resolver        source.Resolver
	prefs, jobPrefs preferences
	tools           *tools.Manager
	toolsOnce       sync.Once
	// whisperXApproved remembers which WhisperX model downloads the learner
	// has already agreed to, by model and language. Background imports and
	// word alignment both read it.
	whisperXApproved         sync.Map
	refreshing               bool
	stopAutoUpdate           func()
	autoUpdatedAt            time.Time
	searchQuery, searchError string
	searchResults            []source.SearchResult
	searching, searched      bool
	importURL, importStatus  string
	douyinDraft              *douyinImportDraft
	importCancel             context.CancelFunc
	shows                    []library.Show          // the learner's subscriptions
	course                   library.Show            // the built-in 新概念英语, empty until stored
	courses                  map[string]library.Show // all built-in courses by show ID
	updates                  []library.RecentItem
	thumbs                   thumbCache
	showsList                ui.ListState
	discover                 discoverState
	heads                    map[string]string // starts of audio awaiting removal, by episode
	pictures                 pictureState      // videos fetched after their episodes began as sound
	fetchLatest              fetchLatest
	recommendFetch           func(context.Context) ([]byte, error)
	biliSpace                biliSpaceView
	showID                   string
	showItems                []library.ShowItem
	blurbs                   blurbs
	lookup                   lookupState
	grammar                  grammarState
	overview                 overviewState
	collection               collectionState
	collectTab               int
	rng                      loopRange       // the AB loop over sentences
	slowReplay               slowReplayState // temporary slowed replay (X)
	phrase                   phraseLoopState // sub-sentence caption phrase loop
	wordAlign                wordAlignState  // silent background word-level alignment
	speak                    func(context.Context, string) error
	shortSpeech              *shortSpeech
	playlistOpen             bool
	playWhenReady            bool // the player bar asked to play before the media was ready
	stopAfterCaption         bool // one-shot source playback from a saved analysis
	showList                 *ui.ListState
	// showFocus is the GUID of the episode the subscription page points at,
	// and showScroll says the page still has to scroll to it.
	showFocus          string
	showScroll         bool
	confirmUnsubscribe bool
	coverRepairTried   bool // the stale video pictures of subscriptions were refreshed this run
	showMore           bool // the subscription page's extra actions are open
	showFilter         showFilter
	followed           string // segment the sentence list last scrolled to
	forceFollow        bool   // the next frame scrolls to the current sentence
	// studySidebarOpen says that the learner unfolded the sidebar on the study
	// page, which otherwise shows the rail; opening the study page resets it.
	studySidebarOpen bool
	// Detail pages use a temporary rail without changing the browsing preference.
	detailSidebarOpen bool
	envelope          *mediaEnvelope
	// pageSwapped is set once the learner has opened or left the study page,
	// which is when the page change animates; the first page the app opens
	// does not fade in.
	pageSwapped            bool
	dark                   bool // the interface is in the dark appearance this frame
	systemDark             bool // the system is in dark mode
	reduceMotion           bool // the desktop asks for less motion
	vinyl                  vinylSpin
	studyTask              ui.Handle // the scrolling area of the study page task
	studyTaskUsed          float32   // its height the task was last centred in
	sidePanel              sidePanelState
	wave                   appearanceWave
	subscriptionsCollapsed bool
	revealSubscriptions    bool   // scroll expanded subscription list into view
	revealSubGroup         uint16 // bit of a subscription group just expanded, cleared once visible
	studyFrom              page   // the page the study page was opened from
	sidebarTab             int
	prov                   providerState
	offlineAI              offlineAssistant
	appUpdate              appUpdateState
	secrets                secretStore // nil means the system keychain
	keys                   keyCache
	learn                  learning     // progress of the open episode
	stars                  starBook     // every star earned
	outcomes               outcomeState // durable learning events and summary
	listenTrace            listenTrace  // continuous listening coverage of one sentence
	lockHint               study.Mode   // the locked ability whose hint is open
	egg                    eggState     // the prize animation for the Golden Loop
	profile                profileState // the page of stars
	// worksheet is the practice tab of the open BBC episode; worksheetGet
	// replaces the download of its page and PDF in tests.
	worksheet    worksheetState
	worksheetGet func(context.Context, string) ([]byte, error)
	// coverPicker replaces the native image dialog in tests.
	coverPicker func(string) (string, error)
}

func Run(dataDir, media, subtitle string) (runErr error) {
	defer func() {
		if runErr != nil {
			recordError(dataDir, "启动失败："+runErr.Error())
		}
	}()
	store, err := library.Open(filepath.Join(dataDir, "library.sqlite"))
	if err != nil {
		return err
	}
	defer store.Close()
	if err := RebaseLegacyMedia(store, dataDir); err != nil {
		return err
	}
	items, err := store.List()
	if err != nil {
		return err
	}
	a := &app{store: store, dataDir: dataDir, resolver: source.NewResolver(), items: items, current: -1, page: pageHome, bookmarks: map[string]bool{}, youtube: newYouTubeLogin(), shortSpeech: &shortSpeech{}}
	if backup := store.NewerBackup(); backup != "" {
		recordError(dataDir, "学习记录来自较新版本，已备份原记录并以空白记录启动："+backup)
		a.err = "学习记录来自较新版本，已备份原记录并以空白记录启动"
	}
	if err := a.reloadMaterials(); err != nil {
		return err
	}
	a.migrateNarrationRates()
	a.bili = newBiliLogin()
	a.resolver.BiliCookie = a.bili.cookieHeader
	a.resolver.BiliCache = a.cachedBiliFeed
	a.resolver.BiliTool = func(ctx context.Context) (string, error) { return a.ensureTool(ctx, func(string) {}, tools.YtDlp) }
	a.douyin = newDouyinLogin()
	a.resolver.DouyinCookie = a.douyin.cookieHeader
	a.resolver.DouyinTool = a.resolver.BiliTool
	a.resolver.DouyinCookieFile = func(ctx context.Context) (string, func(), error) {
		login, cleanup, err := a.douyinCredentials(ctx, nil)
		if err != nil {
			return "", func() {}, err
		}
		return login.CookieFile, cleanup, nil
	}
	a.resolver.DouyinFetchFeed = a.douyinFetchFeedViaWebView
	a.resolver.DouyinFetchPreview = a.douyinFetchPreviewViaWebView
	if base, err := os.UserConfigDir(); err == nil && ResolveDataDir(base) == dataDir {
		a.configBase = base
		a.reportError(TakeMoveFailure(base))
	}
	a.loadPreferences()
	a.loadCachedRecommendations()
	a.recommendFetch = newRemoteRecommendFetcher(netx.NewClient(), recommendURLs)
	a.loadReviews()
	a.enableNowPlaying()
	a.needsSetup = a.prefs.Region == ""
	a.seedCourses()
	a.reloadShows()
	if last, e := store.Get(autoUpdateKey); e == nil && last != "" {
		if unix, e := strconv.ParseInt(last, 10, 64); e == nil {
			a.autoUpdatedAt = time.Unix(unix, 0)
		}
	}
	a.loadProviders()
	mygo.App.SetName("Earloop")
	ensureR2UpdateSource()
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(windowOptions(ui.View(a.view)))
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if err := a.save(); err != nil {
				a.reportError(err.Error())
				e.PreventDefault()
				a.win.Invalidate()
				return
			}
			a.close()
		})
		a.win.OnClosed(func() { mygo.App.Quit() })
		a.win.OnFileDrop(func(e *mygo.FileDropEvent) {
			a.importPaths(e.Paths)
			a.win.Invalidate()
		})
		a.refreshYouTubeLogin()
		a.checkBiliLogin()
		a.checkDouyinLogin()
		a.components.after = func() {
			if media != "" {
				a.importPaths([]string{media, subtitle})
			}
			a.seedDefaults()
			a.refreshRecommendations(false)
			a.resumeRecognition()
			a.resumeTranslations()
			a.stopAutoUpdate = a.startAutoUpdate()
			a.autoUpdate()
			a.autoCheckAppUpdate()
		}
		// Startup reads what is installed, then prepares the missing local
		// narration components in the background unless the learner asked to
		// prepare everything ahead.
		a.refreshComponents()
		after := a.components.after
		a.components.after = nil
		after()
		a.autoDetectRegion()
		a.prepareStartupComponents()
	})
	mygo.App.OnWillQuit(func(e *mygo.QuitEvent) {
		if err := a.save(); err != nil {
			a.reportError(err.Error())
			e.PreventDefault()
			if a.win != nil {
				a.win.Invalidate()
			}
		}
	})
	mygo.App.OnQuit(func() { a.close() })
	mygo.App.Run()
	return nil
}

func (a *app) item() *library.Item {
	if a.current < 0 || a.current >= len(a.items) {
		return nil
	}
	return &a.items[a.current]
}
func (a *app) index() int {
	item := a.item()
	if item == nil {
		return -1
	}
	for i, s := range item.Episode.Segments {
		if s.ID == item.Session.SegmentID {
			return i
		}
	}
	return 0
}
func (a *app) segment() study.Segment {
	if item := a.item(); item != nil && len(item.Episode.Segments) > 0 {
		if unit, ok := a.practiceUnitAt(a.index()); ok {
			return unit.Segment
		}
		return item.Episode.Segments[a.index()]
	}
	return study.Segment{}
}
func (a *app) saveDraft() {
	if item := a.item(); item != nil {
		if item.Session.Drafts == nil {
			item.Session.Drafts = map[string]string{}
		}
		id := a.draftID
		if id == "" {
			id = a.segment().ID
		}
		if a.answer == "" {
			delete(item.Session.Drafts, id)
		} else {
			item.Session.Drafts[id] = a.answer
		}
	}
}

func (a *app) loadDraft() {
	a.draftID = a.segment().ID
	a.answer = a.item().Session.Drafts[a.draftID]
}

func (a *app) save() error {
	a.saveDraft()
	a.saveLearning()
	if item := a.item(); item != nil {
		if a.player != nil && a.player.Ready() && a.pendingSeek == nil && time.Now().After(a.seekSettles) {
			item.Session.Position = a.player.Position().Seconds()
		}
		encoded, err := json.Marshal(item.Session)
		if err != nil {
			return err
		}
		signature := item.Episode.ID + string(encoded)
		if signature != a.lastPersisted {
			if err := a.store.SaveSession(item.Episode.ID, item.Session); err != nil {
				return err
			}
			a.lastPersisted = signature
			item.Updated = time.Now().Unix()
		}
	}
	a.lastSave = time.Now()
	return nil
}
func (a *app) close() {
	if a.closed {
		return
	}
	a.saveSidePanel(nil)
	a.biliSpace.reset()
	if a.bili != nil {
		a.bili.reset()
		if a.bili.done != nil {
			close(a.bili.done)
			a.bili.done = nil
		}
	}
	a.closed = true
	if a.envelope != nil {
		a.envelope.cancel()
	}
	a.closeReview()
	a.resetSegmentation()
	if a.components.cancel != nil {
		a.components.cancel()
	}
	a.cancelImport()
	a.cancelJobs()
	a.cancelTranslation()
	a.cancelOfflineModel()
	a.offlineAI.close()
	a.cancelExtDict()
	a.cancelRecognition()
	a.cancelNarration("")
	a.stopWordAudio()
	if a.shortSpeech != nil {
		go a.shortSpeech.close()
	}
	if a.pronounceEngine != nil {
		go a.pronounceEngine.close()
	}
	a.resetShadow()
	if a.stopAutoUpdate != nil {
		a.stopAutoUpdate()
	}
	if a.player != nil {
		a.player.Close()
		a.player = nil
	}
	if a.npOff != nil {
		a.npOff()
	}
	mygo.NowPlaying.Clear()
	a.diagHooks.stop()
	a.diagStop()
	a.diagFlush()
}

func (a *app) selectEpisode(i int) {
	a.resetShadow()
	a.resetSegmentation()
	if err := a.save(); err != nil {
		a.reportError(err.Error())
		return
	}
	a.playWhenReady = false
	a.stopAfterCaption = false
	a.practice = practiceState{}
	a.listening.hideRevealedAnswers()
	a.media = mediaUsable
	a.diagHooks.forgetPlay()
	if a.player != nil {
		a.player.Close()
		a.player = nil
	}
	a.current = i
	a.clearRange()
	// Retire the old state as a whole: the previous frame may still expose
	// its rows to accessibility until the next frame has been built.
	a.list = &ui.ListState{}
	a.followed = ""
	// Opening an episode counts as studying it: the next save stamps it.
	a.lastPersisted = ""
	a.grade = nil
	a.revealed = false
	a.query = ""
	a.sidebarTab = tabSentences
	item := a.item()
	if item == nil {
		return
	}
	if item.Session.Mode == study.Dictation || item.Session.Mode == study.Shadow {
		// A session saved in a practice mode opens on the tab that holds its task.
		a.sidebarTab = tabPractice
	}
	a.loadDraft()
	var err error
	a.bookmarks, err = a.store.Bookmarks(item.Episode)
	if err != nil {
		a.reportError(err.Error())
	}
	a.loadGrammarNotes(item.Episode)
	a.openWorksheet(item)
	info, err := os.Stat(item.Episode.MediaPath)
	if err != nil {
		a.media = mediaMissing
		return
	}
	if item.Episode.MediaModified != 0 && (info.Size() != item.Episode.MediaSize || info.ModTime().UnixNano() != item.Episode.MediaModified) {
		a.media = mediaReplaced
		return
	}
	a.openMedia(item)
}

// seek is shared by transcript clicks, controls and cited AI passages.
func (a *app) seek(i int, play bool) {
	if a.shadow.passage != nil && a.shadow.stage != shadowDone {
		a.resetShadow()
	}
	item := a.item()
	if item == nil || i < 0 || i >= len(item.Episode.Segments) {
		return
	}
	a.stopAfterCaption = false
	a.practice.Finished, a.practice.RoundEnd = false, false
	a.diagHookResetPlaySample()
	if play {
		a.stopWordAudio()
	}
	before := a.segment().ID
	a.saveDraft()
	a.forceFollow = true
	s := item.Episode.Segments[i]
	if unit, ok := a.practiceUnitAt(i); ok {
		s = item.Episode.Segments[unit.First]
	}
	changing := before != s.ID
	if changing {
		a.listening.hideRevealedAnswers()
		a.clearTemporaryPlayback()
	}
	item.Session.SegmentID = s.ID
	item.Session.Position = s.Start
	if changing {
		a.loadDraft()
		a.grade = nil
		a.revealed = false
	}
	if !play {
		a.playWhenReady = false
	}
	if a.player != nil {
		pos := s.Start
		a.pendingSeek = &pos
		if a.player.Ready() {
			a.player.Seek(seconds(pos))
			a.pendingSeek = nil
		}
		a.seekSettles = time.Now().Add(180 * time.Millisecond)
		if play && a.media == mediaUsable {
			if a.player.Ready() {
				a.playMedia()
			} else {
				a.playWhenReady = true
			}
		} else {
			a.playWhenReady = false
			a.player.Pause()
		}
	}
}

func (a *app) tick(c *ui.Context) {
	if len(a.pictures.ready) > 0 {
		a.applyPictures()
	}
	if len(a.heads) > 0 {
		a.dropStartFiles()
	}
	if audio := a.lookup.audio; audio != nil && audio.page != a.page {
		a.stopWordAudio()
	}
	if a.audioSeek.player != nil && (a.page != pageStudy || a.audioSeek.player != a.player) {
		a.finishAudioSeek(false)
	}
	a.shadowTick(c.After)
	a.voiceTick(c.After)
	a.syncNowPlaying()
	if a.player == nil {
		return
	}
	p := a.player
	if !p.Ready() && time.Since(a.playerOpened) > 15*time.Second {
		message := "媒体加载超时（15 秒），请重试或重新下载这一集。"
		if err := p.Err(); err != nil {
			message = "媒体加载失败：" + err.Error()
		}
		a.diagHookPlayFail(diagHookCodePlayOpen, diagHookDepMedia)
		a.reportError(message)
		p.Close()
		a.player = nil
		return
	}
	item := a.item()
	if item == nil {
		return
	}
	a.trackWatching(p)
	a.traceListening(p)
	if p.Ready() && a.pendingSeek != nil {
		p.Seek(seconds(*a.pendingSeek))
		a.pendingSeek = nil
		a.seekSettles = time.Now().Add(180 * time.Millisecond)
	}
	if p.Ready() && a.playWhenReady {
		a.playWhenReady = false
		a.togglePlay()
	}
	blind := a.blindListeningActive()
	passage := a.shadow.runningPassage()
	ended := false
	if !passage && p.Ended() {
		ended = true
		a.stopRoundPlayback(p.Position().Seconds(), true)
	}
	a.diagHookSamplePlayback(p, item, ended)
	if !passage && p.Ready() && p.Playing() && time.Now().After(a.seekSettles) {
		pos := p.Position().Seconds()
		a.tickSlowReplay(pos)
		a.stopRoundPlayback(pos, false)
		s := a.segment()
		// Compare on the player's clock so rounding a source timestamp to a
		// seek target cannot leave its endpoint just beyond that target.
		if a.wrapPhraseLoop(pos) {
			// Back at the start of the chosen phrase.
		} else if !a.phraseLoopActive() && (a.stopAfterCaption || item.Session.Mode != study.Watch || item.Session.Loop) && p.Position() >= seconds(s.End) {
			if item.Session.Loop && !a.stopAfterCaption {
				a.seek(a.index(), true)
			} else {
				a.stopAfterCaption = false
				p.Pause()
				p.Seek(seconds(s.End))
				item.Session.Position = s.End
			}
		} else if !a.phraseLoopActive() && !blind && a.wrapRange(pos) {
			// Back at the start of the chosen range.
		} else if !a.phraseLoopActive() && item.Session.Mode == study.Watch && !item.Session.Loop && !a.stopAfterCaption {
			i := study.SegmentAt(item.Episode.Segments, pos)
			if i >= 0 && item.Session.SegmentID != item.Episode.Segments[i].ID {
				before := a.segment().ID
				a.saveDraft()
				item.Session.SegmentID = item.Episode.Segments[i].ID
				if a.segment().ID != before {
					a.clearTemporaryPlayback()
					a.listening.hideRevealedAnswers()
					a.loadDraft()
					a.grade = nil
					a.revealed = false
				}
			}
		}
	}
	if time.Since(a.lastSave) > 2*time.Second {
		if err := a.save(); err != nil {
			a.reportError("学习进度未保存：" + err.Error())
		}
	}
	if p.Playing() {
		c.After(30 * time.Millisecond)
	} else {
		c.After(500 * time.Millisecond)
	}
}

func readSubtitleFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (8<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 8<<20 {
		return nil, fmt.Errorf("字幕文件超过 8 MB")
	}
	return data, nil
}

// fingerprint identifies a media file by the SHA-256 of its bytes and records
// its size and modification time, so a replaced file is detected when reopened.
type fingerprint struct {
	path, id       string
	size, modified int64
}

func fingerprintOf(media string) (fingerprint, error) {
	path, err := filepath.Abs(media)
	if err != nil {
		return fingerprint{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return fingerprint{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return fingerprint{}, err
	}
	if !info.Mode().IsRegular() {
		return fingerprint{}, fmt.Errorf("请选择普通媒体文件")
	}
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return fingerprint{}, err
	}
	after, err := f.Stat()
	if err != nil {
		return fingerprint{}, err
	}
	if info.Size() != after.Size() || !info.ModTime().Equal(after.ModTime()) {
		return fingerprint{}, fmt.Errorf("媒体正在变化，请等待下载或写入完成后重试")
	}
	return fingerprint{path: path, id: hex.EncodeToString(h.Sum(nil)), size: info.Size(), modified: info.ModTime().UnixNano()}, nil
}

func newEpisode(media string, subtitle []byte) (study.Episode, error) {
	fp, err := fingerprintOf(media)
	if err != nil {
		return study.Episode{}, err
	}
	segments, version, err := study.ParseSubtitles(subtitle)
	if err != nil {
		return study.Episode{}, err
	}
	return study.Episode{ID: fp.id, Title: strings.TrimSuffix(filepath.Base(fp.path), filepath.Ext(fp.path)), MediaPath: fp.path, MediaSize: fp.size, MediaModified: fp.modified, TranscriptVersion: version, Segments: segments}, nil
}

func seconds(v float64) time.Duration { return time.Duration(v * float64(time.Second)) }
func clock(v float64) string {
	if v < 0 {
		v = 0
	}
	if v >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", int(v)/3600, int(v)%3600/60, int(v)%60)
	}
	return fmt.Sprintf("%02d:%02d", int(v)/60, int(v)%60)
}
