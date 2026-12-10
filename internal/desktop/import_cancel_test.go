package desktop

import (
	"context"
	"testing"

	"earloop/internal/library"
	"github.com/egoist/mygo/ui"
)

func TestRunningImportCancelsFromEitherControl(t *testing.T) {
	for _, fromSidebar := range []bool{true, false} {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		job := &importJob{show: library.Show{ID: "show"}, item: library.ShowItem{GUID: "episode", Title: "Episode"}, running: true, cancel: cancel, status: "正在获取视频和字幕…"}
		a := &app{jobs: []*importJob{job}, tasksOpen: fromSidebar}
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Padding(space4).Children(func() {
				if fromSidebar {
					a.taskEntry(c, false)
				} else {
					a.downloadControl(c, job.show, job.item)
				}
			})
		}, 640, 360)
		if fromSidebar {
			tt.Frame()
			studyClick(t, tt, "取消下载 Episode")
		} else {
			studyClick(t, tt, "正在下载，取消下载《Episode》")
		}
		a.jobReporter(job)("下载完成")
		tt.Frame()
		if ctx.Err() != context.Canceled || tt.HasText(job.status) || a.jobFor("show", "episode") != nil || a.notice != "已取消准备《Episode》。" {
			t.Fatalf("cancel did not immediately clear progress: %v, %v", ctx.Err(), tt.Texts())
		}
		a.finishJob(job, outcome{}, nil)
		tt.Frame()
		if len(a.jobs) != 0 || tt.HasText("正在取消…") {
			t.Fatal("finished cancellation did not clear the job")
		}
		if a.err != "" || a.notice != "已取消准备《Episode》。" {
			t.Fatalf("late completion replaced cancellation: %q / %q", a.err, a.notice)
		}
	}
}

func TestRetryWaitsForCancelledDownloadToReleaseFiles(t *testing.T) {
	a, show, item := episodeApp(t)
	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	old := &importJob{show: show, item: item, running: true, cancel: cancel}
	a.jobs = []*importJob{old}
	a.cancelJob(old)
	a.importItem(show, item)
	if retry := a.jobFor(show.ID, item.GUID); retry == nil || retry == old || retry.running {
		t.Fatalf("retry overlapped cancelled worker: %+v", retry)
	}
	a.finishJob(old, outcome{}, nil)
	if len(a.jobs) != 0 || a.err != "" || len(a.items) != 1 {
		t.Fatalf("retry did not finish after cleanup: jobs=%d, episodes=%d, error=%q", len(a.jobs), len(a.items), a.err)
	}
}
