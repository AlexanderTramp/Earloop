package desktop

import (
	"fmt"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
)

// TestBackgroundTaskScenesInBothAppearances renders the task centre in each
// state it can be in (waiting, partial, failed, done), light and dark, with
// the sidebar open and folded, at both window sizes.
func TestBackgroundTaskScenesInBothAppearances(t *testing.T) {
	scenes := map[string]func(a *app){
		"waiting": func(a *app) {
			a.jobs = []*importJob{
				{show: library.Show{ID: "s", Title: "Everyday English"}, item: library.ShowItem{GUID: "a", Title: "Fill Me In"}, running: true, status: "正在下载音频 3.0 / 9.0 MB", fraction: .33, known: true, cancel: func() {}},
				{show: library.Show{ID: "s", Title: "Everyday English"}, item: library.ShowItem{GUID: "b", Title: "Second episode"}, status: "排队中"},
			}
		},
		"partial": func(a *app) {
			ep := &a.items[0].Episode
			ep.Pending = &study.Pending{Done: 150, Total: 400, Language: "en", Skipped: []study.Span{{From: 20, To: 150}}}
			a.rec.running, a.rec.episode = true, ep.ID
			a.tr = translation{running: true, episode: ep.ID, done: 2, total: 5}
		},
		"failed": func(a *app) {
			id := a.items[0].Episode.ID
			a.noteFailure(failureKey{taskSubtitle, id}, "转写引擎异常退出", func() {})
			a.noteFailure(failureKey{taskTranslate, id}, "网络连接已断开", func() {})
		},
		"done": func(a *app) {},
	}
	for name, setup := range scenes {
		for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
			for _, dark := range []bool{false, true} {
				for _, folded := range []bool{false, true} {
					a := partialApp(t)
					a.items[0].Episode.Pending = nil
					a.prefs.CompactSidebar = folded
					setup(a)
					a.tasksOpen = len(a.taskGroups()) > 0
					tt := newTester(a, size[0], size[1])
					tt.SetDark(dark)
					tt.Advance(time.Second)
					if (name == "done") == (len(a.taskGroups()) > 0) {
						t.Fatalf("%s: tasks = %d", name, len(a.taskGroups()))
					}
					saveScreenshot(t, tt, fmt.Sprintf("tasks-%s-dark%t-folded%t", name, dark, folded), size)
				}
			}
		}
	}
}
