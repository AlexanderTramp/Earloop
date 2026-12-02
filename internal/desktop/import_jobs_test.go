package desktop

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"earloop/internal/library"
)

func TestJobFractionFollowsTheStageAndOnlyGrowsWhenKept(t *testing.T) {
	steps := []string{
		"正在下载音频 1.0 / 10.0 MB",
		"正在下载音频 9.0 / 10.0 MB",
		"正在下载字幕…",
		"正在转写 0%（a.mp3）",
		"正在转写 50%（a.mp3）",
		"正在转写 100%（a.mp3）",
	}
	last := 0.
	for _, text := range steps {
		got := jobFraction(text)
		if got <= last || got > 1 {
			t.Fatalf("%q = %v, after %v", text, got, last)
		}
		last = got
	}
	if jobFraction("正在准备…") != 0 {
		t.Fatal("a status without progress says nothing")
	}
	if v, a := jobFraction("正在下载视频 100%"), jobFraction("正在下载音频 0%"); v > a || a >= jobFraction("正在转写 0%（x）") {
		t.Fatalf("video %v, audio %v", v, a)
	}
}

// episodeApp has one subscribed show with one episode that is not imported.
func episodeApp(t *testing.T) (*app, library.Show, library.ShowItem) {
	t.Helper()
	srv := podcastServer(t)
	a := newImportTestApp(t, srv)
	resolved, err := a.resolver.Resolve(t.Context(), srv.URL+"/feed")
	if err != nil {
		t.Fatal(err)
	}
	show, items := newShow(resolved.URL, resolved.Feed)
	if _, err := a.store.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	a.page = pageHome
	return a, show, items[0]
}

func TestAnEpisodeAlreadyBeingImportedIsNotQueuedAgain(t *testing.T) {
	a, show, item := episodeApp(t)
	a.jobs = []*importJob{{show: show, item: item, running: true, status: "正在下载音频 3.0 / 9.0 MB", fraction: .2}}
	a.importItem(show, item)
	a.importItem(show, item)
	if len(a.jobs) != 1 {
		t.Fatalf("jobs = %d", len(a.jobs))
	}
}

func TestEpisodeRowsShowTheirImportProgressUnderAVeilThatTakesTheClick(t *testing.T) {
	a, show, item := episodeApp(t)
	tt := newTester(a, 1340, 900)
	if tt.HasText("正在下载音频") {
		t.Fatal("no import yet")
	}
	a.jobs = []*importJob{{show: show, item: item, running: true, status: "正在下载音频 3.0 / 9.0 MB", fraction: .2}}
	tt = newTester(a, 1340, 900)
	if !tt.HasText("正在下载音频 3.0 / 9.0 MB") {
		t.Fatal("the row must show the progress")
	}
	if err := tt.Click("正在准备 " + item.Title); err != nil {
		t.Fatal(err)
	}
	if len(a.jobs) != 1 || a.notice != "" || a.err != "" {
		t.Fatalf("a click on the veil must do nothing: jobs=%d notice=%q err=%q", len(a.jobs), a.notice, a.err)
	}
}

func TestCancellingAQueuedImportRemovesItAndLetsTheNextRun(t *testing.T) {
	a, show, item := episodeApp(t)
	other := library.ShowItem{GUID: "other", Title: "Other", AudioURL: item.AudioURL}
	a.jobs = []*importJob{
		{show: show, item: library.ShowItem{GUID: "r1", Title: "R1"}, running: true},
		{show: show, item: library.ShowItem{GUID: "r2", Title: "R2"}, running: true},
		{show: show, item: other, status: "排队中"},
	}
	a.pumpJobs()
	if a.jobs[2].running {
		t.Fatalf("only %d imports run at a time", maxRunningImports)
	}
	a.cancelJob(a.jobs[2])
	if len(a.jobs) != 2 {
		t.Fatalf("jobs = %d", len(a.jobs))
	}
}

func TestSidebarListsEveryImportWithItsProgress(t *testing.T) {
	a, show, _ := episodeApp(t)
	a.jobs = []*importJob{
		{show: show, item: library.ShowItem{GUID: "a", Title: "First episode"}, running: true, status: "正在下载音频 5.0 / 10.0 MB", fraction: .35},
		{show: show, item: library.ShowItem{GUID: "b", Title: "Second episode"}, status: "排队中"},
	}
	tt := newTester(a, 1340, 900)
	for _, want := range []string{"准备素材  2", "First episode", "Second episode", "正在下载音频 5.0 / 10.0 MB", "排队中"} {
		if !tt.HasText(want) {
			t.Fatalf("the sidebar is missing %q", want)
		}
	}
	if err := tt.Click("取消准备 Second episode"); err != nil {
		t.Fatal(err)
	}
	if len(a.jobs) != 1 || a.jobs[0].item.GUID != "a" {
		t.Fatalf("jobs = %+v", a.jobs)
	}
}

func TestAFailedImportIsReportedWithTheEpisodeName(t *testing.T) {
	a, show, item := episodeApp(t)
	item.AudioURL = strings.Replace(item.AudioURL, "ep1.wav", "gone.wav", 1)
	a.importItem(show, item)
	if len(a.jobs) != 0 || !strings.Contains(a.err, "准备《"+item.Title+"》失败") {
		t.Fatalf("jobs = %d, err = %q", len(a.jobs), a.err)
	}
	data, err := os.ReadFile(errorLogPath(a.dataDir))
	if err != nil {
		t.Fatal(err)
	}
	var entry errorLogEntry
	if err := json.Unmarshal(data, &entry); err != nil || entry.Message != a.err {
		t.Fatalf("the import error was not saved in full: %v", err)
	}
}

func TestBackgroundImportReportsWhySubtitlesAreMissing(t *testing.T) {
	a, show, item := episodeApp(t)
	item.TranscriptURL = ""
	a.prefs.Transcribe = false
	a.importItem(show, item)
	if !strings.Contains(a.err, "没有字幕，且自动转写未开启") || strings.Contains(a.err, "未选择文件") {
		t.Fatalf("a background import must explain the subtitle failure without opening a file dialog: %q", a.err)
	}
}

func TestAnEpisodeTheUserAskedForOpensWhenReady(t *testing.T) {
	a, show, item := episodeApp(t)
	a.page = pageHome
	a.importItem(show, item)
	if len(a.items) != 1 || len(a.jobs) != 0 {
		t.Fatalf("items = %d, jobs = %d", len(a.items), len(a.jobs))
	}
	if a.page != pageStudy || a.item() == nil || a.item().Episode.ID != a.items[0].Episode.ID {
		t.Fatalf("the episode must open on the study page: page %v", a.page)
	}
}

func TestAnEpisodeFetchedOnItsOwnDoesNotMoveTheUser(t *testing.T) {
	a, show, item := episodeApp(t)
	a.page = pageHome
	a.enqueueImport(show, item, "https://example.com/feed")
	if len(a.items) != 1 || len(a.jobs) != 0 {
		t.Fatalf("items = %d, jobs = %d", len(a.items), len(a.jobs))
	}
	if a.page != pageHome {
		t.Fatal("an unattended import never moves the user to another page")
	}
	if !strings.Contains(a.notice, "素材已添加：《"+item.Title+"》") {
		t.Fatalf("notice = %q", a.notice)
	}
}
