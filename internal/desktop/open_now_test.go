package desktop

import (
	"errors"
	"fmt"
	"testing"

	"earloop/internal/library"
)

// lessonOutcome is what finishing the download of guid brings: one episode of
// n sentences with the given ID.
func lessonOutcome(a *app, guid, id string, n int) outcome {
	ep := lessonEpisode(a, n)
	ep.ID = id
	return outcome{episodes: []importedEpisode{{episode: ep, showID: "nce", guid: guid}}}
}

func downloadJob(guid string) *importJob {
	return &importJob{show: library.Show{ID: "nce"}, item: library.ShowItem{GUID: guid, Title: "Episode " + guid}, running: true, cancel: func() {}}
}

func TestADownloadFinishedAfterTheLearnerLeftTakesNobodyAnywhere(t *testing.T) {
	a := studyApp(t)
	playing := a.item().Episode.ID
	a.player.Play()
	job := downloadJob("old")
	a.jobs = []*importJob{job}
	a.opening = &opening{show: job.show, item: job.item, page: pageStudy}
	a.page = pageHome
	a.syncOpening()
	if a.opening != nil {
		t.Fatal("leaving the page ends the wait")
	}
	a.finishJob(job, lessonOutcome(a, "old", "late", 3), nil)
	if a.page != pageHome || a.item().Episode.ID != playing || !a.player.Playing() {
		t.Fatalf("a finished download must not change the page or the player: page %v, open %q, playing %v", a.page, a.item().Episode.ID, a.player.Playing())
	}
	if _, ok := a.itemByID("late"); !ok {
		t.Fatal("the episode still joins the library")
	}
}

func TestConcurrentDownloadsOnlyOpenTheOneWaitedFor(t *testing.T) {
	a := studyApp(t)
	first, second := downloadJob("one"), downloadJob("two")
	a.jobs = []*importJob{first, second}
	a.opening = &opening{show: second.show, item: second.item, page: pageStudy}
	a.page = pageStudy
	playing := a.item().Episode.ID
	a.finishJob(first, lessonOutcome(a, "one", "ep-one", 3), nil)
	if a.item().Episode.ID != playing || a.opening == nil {
		t.Fatalf("the other download must not open or end the wait: open %q", a.item().Episode.ID)
	}
	a.finishJob(second, lessonOutcome(a, "two", "ep-two", 3), nil)
	if a.item().Episode.ID != "ep-two" || a.page != pageStudy || a.opening != nil {
		t.Fatalf("the episode waited for opens: open %q, page %v", a.item().Episode.ID, a.page)
	}
}

func TestCancellingTheWaitedDownloadEndsTheOpening(t *testing.T) {
	a := studyApp(t)
	job := downloadJob("one")
	a.jobs = []*importJob{job}
	a.studyFrom = pageDiscover
	a.page = pageStudy
	a.opening = &opening{show: job.show, item: job.item, page: pageStudy}
	a.cancelJob(job)
	if a.opening != nil || !job.cancelling {
		t.Fatalf("opening = %v", a.opening)
	}
	if a.page != pageDiscover {
		t.Fatalf("cancelling the opening page should return to studyFrom (%v), got %v", pageDiscover, a.page)
	}
	a.finishJob(job, outcome{}, errors.New("late"))
	if a.err != "" || len(a.failures) != 0 {
		t.Fatalf("a cancelled download leaves no failure: %q %+v", a.err, a.failures)
	}
}

func TestCancellingOpeningPageButtonReturnsToSource(t *testing.T) {
	a, show, item := episodeApp(t)
	a.items = nil
	job := &importJob{show: show, item: item, running: true, status: "正在下载音频 3.0 / 9.0 MB", fraction: .33, known: true, cancel: func() {}, open: true}
	a.jobs = []*importJob{job}
	a.studyFrom = pageDiscover
	a.page = pageStudy
	a.opening = &opening{show: show, item: item, page: pageStudy}
	tt := newTester(a, 1280, 800)
	studyClick(t, tt, "取消")
	if a.opening != nil || a.page != pageDiscover {
		t.Fatalf("cancel button should leave opening page to studyFrom (%v): page=%v opening=%v", pageDiscover, a.page, a.opening)
	}
	if tt.HasText("从一份真实的英语开始") {
		t.Fatal("cancelling should not fall through to the empty study state")
	}
}

func TestOpeningPageShowsTheRealEpisodeWhileItDownloads(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, show, item := episodeApp(t)
		job := &importJob{show: show, item: item, running: true, status: "正在下载音频 3.0 / 9.0 MB", fraction: .33, known: true, cancel: func() {}, open: true}
		a.jobs = []*importJob{job}
		a.opening = &opening{show: show, item: item, page: pageStudy}
		a.page = pageStudy
		tt := newTester(a, size[0], size[1])
		for _, want := range []string{item.Title, show.Title, "正在下载音频 3.0 / 9.0 MB"} {
			if !tt.HasText(want) {
				t.Fatalf("%v: the opening page lacks %q: %v", size, want, tt.Texts())
			}
		}
		if _, ok := tt.Access("学习工作台加载中"); !ok {
			t.Fatalf("%v: the opening page lost the workbench: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "opening-download", size)
		studyClick(t, tt, "返回")
		if a.opening != nil || a.page == pageStudy {
			t.Fatalf("back leaves the page and ends the wait: %v %v", a.page, a.opening)
		}
		if len(a.jobs) != 1 {
			t.Fatal("the download goes on in the background")
		}
	}
}

func TestAFailedDownloadIsKeptWithItsRetry(t *testing.T) {
	a, show, item := episodeApp(t)
	job := &importJob{show: show, item: item, running: true, cancel: func() {}}
	a.jobs = []*importJob{job}
	a.finishJob(job, outcome{}, errors.New("网络连接已断开"))
	if a.failureOf(downloadKey(show.ID, item.GUID)) == nil || len(a.taskGroups()) != 1 {
		t.Fatalf("the failure stays until handled: %+v", a.failures)
	}
	tt := newTester(a, 1340, 900)
	studyClick(t, tt, "后台任务，1 项")
	if !tt.HasText("网络连接已断开") || !tt.HasText("失败") {
		t.Fatalf("the failure shows its reason: %v", tt.Texts())
	}
	studyClick(t, tt, fmt.Sprintf("忽略下载失败 %s", item.Title))
	if len(a.failures) != 0 || len(a.taskGroups()) != 0 {
		t.Fatal("dismissing clears it")
	}
	tt.Frame()
	if tt.HasText("后台任务") {
		t.Fatal("the entry is hidden when nothing is left")
	}
}

func TestRetryingAFailedDownloadStartsItAgain(t *testing.T) {
	a, show, item := episodeApp(t)
	job := &importJob{show: show, item: item, running: true, cancel: func() {}}
	a.jobs = []*importJob{job}
	a.finishJob(job, outcome{}, errors.New("offline"))
	a.failureOf(downloadKey(show.ID, item.GUID)).retry()
	if a.failureOf(downloadKey(show.ID, item.GUID)) != nil || len(a.items) != 1 {
		t.Fatalf("the retry reuses the same path and imports it: failures %+v, items %d", a.failures, len(a.items))
	}
}

func TestTaskEntryShowsInTheFoldedRailToo(t *testing.T) {
	a, show, _ := episodeApp(t)
	a.jobs = []*importJob{
		{show: show, item: library.ShowItem{GUID: "a", Title: "First"}, running: true, status: "正在下载音频", cancel: func() {}},
		{show: show, item: library.ShowItem{GUID: "b", Title: "Second"}, status: "排队中"},
	}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, folded := range []bool{false, true} {
			a.prefs.CompactSidebar = folded
			a.tasksOpen = false
			tt := newTester(a, size[0], size[1])
			tt.Frame()
			if _, found := tt.Find("后台任务，2 项"); !found {
				t.Fatalf("%v folded=%v: no entry: %v", size, folded, tt.Texts())
			}
			studyClick(t, tt, "后台任务，2 项")
			if !tt.HasText("排队中") || !tt.HasText("进行中") {
				t.Fatalf("%v folded=%v: states missing: %v", size, folded, tt.Texts())
			}
			saveScreenshot(t, tt, fmt.Sprintf("tasks-folded-%t", folded), size)
		}
	}
}

func TestFailedStagesOfferTheRecoveryThatFitsThem(t *testing.T) {
	a := studyApp(t)
	id := a.item().Episode.ID
	var retried []string
	a.noteFailure(failureKey{taskSubtitle, id}, "转写引擎异常退出", func() { retried = append(retried, "subtitle") })
	a.noteFailure(failureKey{taskMedia, id}, "视频画面（仍可听音频）：YouTube 暂时限制了请求，请于 14:30 后重试", func() { retried = append(retried, "media") })
	a.noteFailure(failureKey{taskTranslate, id}, "网络连接已断开", func() { retried = append(retried, "translate") })
	a.tasksOpen = true
	tt := newTester(a, 1340, 900)
	tt.Frame()
	for _, want := range []string{"导入字幕", "登录 YouTube", "转写引擎异常退出", "网络连接已断开", "仍可听音频"} {
		if !tt.HasText(want) {
			t.Fatalf("recovery lacks %q: %v", want, tt.Texts())
		}
	}
	if len(a.taskGroups()) != 1 || len(a.failures) != 3 {
		t.Fatalf("one material with three failed stages: %d tasks, %d failures", len(a.taskGroups()), len(a.failures))
	}
	for _, f := range a.failures {
		f.retry()
	}
	if len(retried) != 3 {
		t.Fatalf("every stage retries by itself: %v", retried)
	}
}
