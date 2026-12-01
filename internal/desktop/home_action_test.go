package desktop

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func homeActionApp(t *testing.T) *app {
	t.Helper()
	a := focusTransportApp(t)
	a.exitFocus()
	a.player.Close()
	a.player = nil
	a.current = -1
	a.page = pageHome
	a.pendingSeek = nil
	a.items[0].Session = study.Session{Mode: study.Watch, Rate: 1, SegmentID: "1"}
	if err := a.store.SaveSession(a.items[0].Episode.ID, a.items[0].Session); err != nil {
		t.Fatal(err)
	}
	return a
}

func saveHomeItem(t *testing.T, a *app, item library.Item) {
	t.Helper()
	if err := a.store.SaveEpisode(item.Episode); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveSession(item.Episode.ID, item.Session); err != nil {
		t.Fatal(err)
	}
}

func homeAction(t *testing.T, tt *ui.Tester, label string) ui.AccessInfo {
	t.Helper()
	action, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok || action.Disabled {
		t.Fatalf("usable action %q is missing: %+v", label, action)
	}
	return action
}

func TestHomeActionEmptyImportsThenReturnsWithoutConfiguration(t *testing.T) {
	a := homeActionApp(t)
	a.items = nil
	tt := ui.NewTester(a.view, 1120, 760)
	homeAction(t, tt, "添加第一份素材")
	if err := tt.Click("添加第一份素材"); err != nil || a.page != pageImport || a.needsSetup {
		t.Fatalf("first import: %v, page=%d setup=%v", err, a.page, a.needsSetup)
	}
	if err := tt.Click("首页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	homeAction(t, tt, "添加第一份素材")
	if _, ok := tt.AccessByRole(ui.RoleButton, "开始练一段"); ok {
		t.Fatal("an empty library must not offer a fake practice")
	}
}

func TestHomeActionReadyStartsSuggestedMediaAndOffersLibrary(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := homeActionApp(t)
			tt := ui.NewTester(a.view, size[0], size[1])
			action := homeAction(t, tt, "开始练一段")
			if !tt.HasText(a.items[0].Episode.Title) || !tt.HasText(a.items[0].Episode.Source) || !tt.HasText("第 1 / 5 句 · 00:00") {
				t.Fatal("the suggestion must identify its actual media and starting position")
			}
			feed, ok := tt.Find("订阅更新")
			if !ok || action.Bounds.Y >= feed.Y || action.Bounds.X+action.Bounds.W > float32(size[0]) || action.Bounds.Y+action.Bounds.H > float32(size[1]) {
				t.Fatalf("practice must be visible before discovery: action=%+v feed=%+v", action.Bounds, feed)
			}
			if err := tt.Click("换一份素材"); err != nil || a.page != pageLibrary || a.current != -1 || a.player != nil {
				t.Fatalf("choosing media must only open the library: %v", err)
			}
			if err := tt.Click("首页"); err != nil {
				t.Fatal(err)
			}
			if err := tt.Click("开始练一段"); err != nil {
				t.Fatal(err)
			}
			if a.page != pageStudy || a.item() == nil || a.item().Episode.ID != "synthetic-focus" || a.player == nil || a.player.Playing() || a.playWhenReady {
				t.Fatalf("a first start must select real media and open the normal page, paused: page=%d current=%d", a.page, a.current)
			}
			if a.item().Session.Practice != nil || a.segment().ID != "1" {
				t.Fatal("a first start opens normal playback at the suggested sentence, with no practice range")
			}
		})
	}
}

func TestHomeActionRestoresUnfinishedSavedEpisodeInsteadOfCurrentSelection(t *testing.T) {
	a := homeActionApp(t)
	unfinished := a.items[0]
	unfinished.Session = study.Session{Mode: study.Dictation, Rate: .75, SegmentID: "3", Position: 11.25,
		Drafts:   map[string]string{"3": "a saved unfinished answer"},
		Practice: &study.PracticeRange{StartID: "2", EndID: "4", Started: true}}
	saveHomeItem(t, a, unfinished)
	other := a.items[0]
	other.Episode.ID, other.Episode.Title = "new-import", "A newer unstarted import"
	saveHomeItem(t, a, other)
	// Read the persisted sessions, as a fresh process does. Import order and the
	// current selection must not hide another episode's unfinished task.
	var err error
	a.items, err = a.store.List()
	if err != nil {
		t.Fatal(err)
	}
	for i := range a.items {
		if a.items[i].Episode.ID == other.Episode.ID {
			a.current = i
			a.items[i].Updated += 100
		}
	}
	tt := ui.NewTester(a.view, 1340, 900)
	if !tt.HasText("第 3 / 5 句 · 00:11") {
		t.Fatal("resume must describe the saved sentence and position")
	}
	if err := tt.Click("继续上次练习"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageFocus || a.item().Episode.ID != unfinished.Episode.ID || a.answer != unfinished.Session.Drafts["3"] ||
		a.item().Session.Position != 11.25 || !reflect.DeepEqual(a.item().Session.Practice, unfinished.Session.Practice) || a.item().Session.Mode != study.Dictation {
		t.Fatalf("resume lost the actual task: current=%d session=%+v answer=%q", a.current, a.item().Session, a.answer)
	}
	if a.player == nil || a.player.Playing() || a.playWhenReady {
		t.Fatal("resuming focus must not autoplay")
	}
}

func TestHomeActionPlayingEpisodeKeepsPlayerDraftAndRange(t *testing.T) {
	a := focusTransportApp(t)
	a.exitFocus()
	a.seek(2, false)
	a.item().Session.Position = 11.25
	a.item().Session.Practice.Started = true
	a.answer = "the current unsaved answer"
	a.seekSettles = time.Now().Add(time.Hour)
	other := a.items[0]
	other.Episode.ID, other.Episode.Title = "other-task", "A newer unfinished task"
	other.Session.Practice = &study.PracticeRange{StartID: "1", EndID: "2", Started: true}
	other.Updated += 100
	saveHomeItem(t, a, other)
	a.items = append(a.items, other)
	player, practice := a.player, *a.item().Session.Practice
	player.Seek(seconds(11.25))
	player.Play()
	if !player.Playing() {
		t.Fatal("fixture's real silent transport did not start")
	}
	a.page = pageHome
	tt := ui.NewTester(a.view, 1340, 900)
	if err := tt.Click("继续上次练习"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageFocus || a.current != 0 || a.player != player || player.Playing() || a.answer != "the current unsaved answer" || *a.item().Session.Practice != practice || a.item().Session.Position != 11.25 {
		t.Fatal("opening current playback in focus must preserve player, task, position and draft, then pause")
	}
}

func TestHomeActionUnavailableMediaNeverBecomesAReadyTask(t *testing.T) {
	for _, reason := range []string{"missing", "empty-transcript", "empty-media", "replaced"} {
		t.Run(reason, func(t *testing.T) {
			a := homeActionApp(t)
			switch reason {
			case "missing":
				a.items[0].Episode.MediaPath = filepath.Join(t.TempDir(), "missing.wav")
			case "empty-transcript":
				a.items[0].Episode.Segments = nil
			case "empty-media":
				path := filepath.Join(t.TempDir(), "empty.wav")
				if err := os.WriteFile(path, nil, 0600); err != nil {
					t.Fatal(err)
				}
				a.items[0].Episode.MediaPath = path
			case "replaced":
				a.items[0].Episode.MediaModified = 1
			}
			tt := ui.NewTester(a.view, 1120, 760)
			if _, ok := tt.AccessByRole(ui.RoleButton, "开始练一段"); ok {
				t.Fatal("unavailable media was offered as ready")
			}
			if err := tt.Click("查看已下载"); err != nil || a.page != pageLibrary || a.current != -1 || a.player != nil {
				t.Fatalf("unavailable media must retain library access without selecting it: %v", err)
			}
		})
	}
}

func TestHomeActionAvailableMediaWinsOverMissingRecentTaskAndPendingJobs(t *testing.T) {
	a := homeActionApp(t)
	missing := a.items[0]
	missing.Episode.ID, missing.Episode.Title, missing.Episode.MediaPath = "missing", "Missing task", filepath.Join(t.TempDir(), "missing.wav")
	missing.Session.Practice = &study.PracticeRange{StartID: "1", EndID: "4", Started: true}
	missing.Updated += 100
	a.items = append(a.items, missing)
	a.jobs = []*importJob{{item: library.ShowItem{GUID: "waiting", Title: "Downloading episode"}, status: "排队中"}}
	tt := ui.NewTester(a.view, 1120, 760)
	if err := tt.Click("开始练一段"); err != nil || a.page != pageStudy || a.item().Episode.ID != "synthetic-focus" {
		t.Fatalf("available media must win over missing task and pending download: %v", err)
	}
	if len(a.jobs) != 1 {
		t.Fatal("starting available practice must leave the pending import alone")
	}
}

func TestHomeActionPendingOnlyShowsRealPreparationStatus(t *testing.T) {
	for _, kind := range []string{"queued", "importing", "transcribing"} {
		t.Run(kind, func(t *testing.T) {
			a := homeActionApp(t)
			a.items = nil
			status := ""
			switch kind {
			case "queued":
				status = "排队中"
				a.jobs = []*importJob{{item: library.ShowItem{GUID: "waiting", Title: "Still downloading"}, status: status}}
			case "importing":
				status = "正在下载音频 1.0 / 9.0 MB"
				a.importing, a.importStatus = true, status
			case "transcribing":
				ep := study.Episode{ID: "transcribing", Title: "Transcript not ready", MediaPath: "pending.wav", Pending: &study.Pending{Language: "en"}}
				a.items = []library.Item{{Episode: ep}}
			}
			tt := ui.NewTester(a.view, 1120, 760)
			if status != "" && !tt.HasText(status) {
				t.Fatalf("actual preparation status %q is hidden", status)
			}
			for _, label := range []string{"开始练一段", "继续上次练习", "添加第一份素材"} {
				if _, ok := tt.AccessByRole(ui.RoleButton, label); ok {
					t.Fatalf("pending content must not offer %q", label)
				}
			}
			if a.page == pageFocus || a.current != -1 || a.player != nil {
				t.Fatal("rendering pending content must not create or select a fake task")
			}
		})
	}
}

func TestHomeActionSidebarImportUsesNavigationSelectionInBothSizes(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(fmt.Sprint(compact), func(t *testing.T) {
			a := homeActionApp(t)
			a.items = nil
			a.prefs.CompactSidebar = compact
			tt := ui.NewTester(a.view, 1120, 760)
			if info := homeAction(t, tt, "添加素材"); info.Current != ui.CurrentNone || info.Checked {
				t.Fatal("import must not be selected on home")
			}
			if err := tt.Click("添加素材"); err != nil || a.page != pageImport {
				t.Fatalf("import navigation: %v", err)
			}
			if info := homeAction(t, tt, "添加素材"); info.Current != ui.CurrentPage || info.Checked {
				t.Fatal("import must report its selected page")
			}
			if err := tt.Click("已下载"); err != nil {
				t.Fatal(err)
			}
			if info := homeAction(t, tt, "添加素材"); info.Current != ui.CurrentNone || info.Checked {
				t.Fatal("leaving import must clear its selection")
			}
		})
	}
}

func TestHomeActionNativeScreenshots(t *testing.T) {
	dir := os.Getenv("EARLOOP_HOME_ACTION_SCREENSHOT_DIR")
	if dir == "" {
		t.Skip("EARLOOP_HOME_ACTION_SCREENSHOT_DIR is not set")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, scene := range []string{"empty", "ready", "unfinished", "pending", "rail", "import-selected"} {
			t.Run(fmt.Sprintf("%s-%dx%d", scene, size[0], size[1]), func(t *testing.T) {
				a := homeActionApp(t)
				switch scene {
				case "empty":
					a.items = nil
				case "unfinished", "rail":
					a.items[0].Session = study.Session{Mode: study.Watch, Rate: 1, SegmentID: "3", Position: 11.25,
						Practice: &study.PracticeRange{StartID: "2", EndID: "4", Started: true}}
					a.prefs.CompactSidebar = scene == "rail"
				case "pending":
					a.items = nil
					a.jobs = []*importJob{{item: library.ShowItem{GUID: "download", Title: "New listening material"}, status: "正在下载音频 3.0 / 9.0 MB", fraction: .2}}
				case "import-selected":
					a.page = pageImport
				}
				tt := ui.NewTester(a.view, size[0], size[1])
				path := filepath.Join(dir, fmt.Sprintf("home-%s-%dx%d.png", scene, size[0], size[1]))
				file, err := os.Create(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(file, tt.Image()); err != nil {
					file.Close()
					t.Fatal(err)
				}
				if err := file.Close(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestHomeActionLegacySessionKeepsItsActualPositionAndDraft(t *testing.T) {
	a := homeActionApp(t)
	a.items[0].Session = study.Session{Mode: study.Dictation, Rate: 1, SegmentID: "3", Position: 11.25,
		Drafts: map[string]string{"3": "legacy saved answer"}}
	saveHomeItem(t, a, a.items[0])
	tt := ui.NewTester(a.view, 1340, 900)
	if err := tt.Click("继续上次练习"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageFocus || a.item().Session.Position != 11.25 || a.segment().ID != "3" || a.answer != "legacy saved answer" ||
		a.item().Session.Practice == nil || !a.item().Session.Practice.Started || a.player == nil || a.player.Playing() {
		t.Fatalf("legacy resume lost its actual place: session=%+v answer=%q", a.item().Session, a.answer)
	}
}

func TestHomeActionCompletedPracticeStartsAtAdvertisedNextPosition(t *testing.T) {
	a := homeActionApp(t)
	a.items[0].Session = study.Session{Mode: study.Watch, Rate: 1, SegmentID: "3", Position: 14,
		Practice: &study.PracticeRange{StartID: "2", EndID: "3", Started: true, Completed: true}}
	saveHomeItem(t, a, a.items[0])
	tt := ui.NewTester(a.view, 1120, 760)
	if !tt.HasText("第 4 / 5 句 · 00:14") {
		t.Fatal("a new practice must advertise the next available sentence")
	}
	if err := tt.Click("开始练一段"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageFocus || a.segment().ID != "4" || a.item().Session.Position != 14 ||
		a.item().Session.Practice.Completed || a.item().Session.Practice.Started {
		t.Fatalf("completed task was not replaced by the advertised next range: %+v", a.item().Session)
	}
}

func TestHomeActionMediaDisappearingBeforeStartDoesNotSelectIt(t *testing.T) {
	a := homeActionApp(t)
	suggestion := a.suggestedPractice()
	if suggestion.index < 0 {
		t.Fatal("fixture must initially have available media")
	}
	if err := os.Remove(a.items[0].Episode.MediaPath); err != nil {
		t.Fatal(err)
	}
	a.openHomePractice(suggestion)
	if a.page != pageHome || a.current != -1 || a.player != nil || a.notice == "" {
		t.Fatal("a stale suggestion must report unavailable media without selecting or entering focus")
	}
}

func TestHomeActionPlaybackOutsideSavedRangeAdvertisesFocusReturnPosition(t *testing.T) {
	a := focusTransportApp(t)
	a.exitFocus()
	a.seek(4, false)
	a.seekSettles = time.Time{}
	a.pendingSeek = nil
	player := a.player
	player.Seek(seconds(22))
	player.Play()
	a.page = pageHome
	tt := ui.NewTester(a.view, 1340, 900)
	if !tt.HasText("第 2 / 5 句 · 00:04") {
		t.Fatal("the homepage must describe the frozen task's return position, not out-of-range playback")
	}
	if err := tt.Click("继续上次练习"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageFocus || a.player != player || a.segment().ID != "2" || a.item().Session.Position != 4 {
		t.Fatalf("focus return did not match the advertised position: %+v", a.item().Session)
	}
}
