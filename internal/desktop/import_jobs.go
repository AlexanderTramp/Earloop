package desktop

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"earloop/internal/library"
	"github.com/egoist/mygo/ui"
)

// maxRunningImports is how many episodes download and transcribe at once;
// the rest wait their turn.
const maxRunningImports = 2

// importJob is one subscription episode being imported. Several run side by
// side, each with its own progress, so that the rows of the episodes and the
// sidebar can show every one of them.
type importJob struct {
	show library.Show
	item library.ShowItem
	// link names the recommended show this episode is the newest of, so
	// that finishing it can be remembered; empty for any other episode.
	link       string
	status     string
	fraction   float64
	running    bool
	cancelling bool
	cancel     context.CancelFunc
}

// jobFor returns the job importing an episode, or nil.
func (a *app) jobFor(showID, guid string) *importJob {
	for _, j := range a.jobs {
		if !j.cancelling && j.show.ID == showID && j.item.GUID == guid {
			return j
		}
	}
	return nil
}

// importItem imports one episode of a subscription. An episode that is
// already queued or running is left alone, so a second click cannot import
// it twice.
func (a *app) importItem(show library.Show, item library.ShowItem) {
	a.enqueueImport(show, item, "")
}

// enqueueImport queues an episode and starts it when there is room.
func (a *app) enqueueImport(show library.Show, item library.ShowItem, link string) {
	if a.jobFor(show.ID, item.GUID) != nil {
		return
	}
	a.jobs = append(a.jobs, &importJob{show: show, item: item, link: link, status: "排队中"})
	a.pumpJobs()
}

// pumpJobs starts waiting jobs until maxRunningImports run.
func (a *app) pumpJobs() {
	for !a.closed {
		running := 0
		var next *importJob
		for _, j := range a.jobs {
			switch {
			case j.running:
				running++
			case next == nil && !a.importCleanupPending(j):
				next = j
			}
		}
		if next == nil || running >= maxRunningImports {
			return
		}
		a.startJob(next)
	}
}

// Keep using the same partial download after an immediate retry, once the
// cancelled worker has released its output files.
func (a *app) importCleanupPending(queued *importJob) bool {
	for _, j := range a.jobs {
		if j.cancelling && j.item.AudioURL == queued.item.AudioURL {
			return true
		}
	}
	return false
}

func (a *app) visibleImportCount() int {
	count := 0
	for _, j := range a.jobs {
		if !j.cancelling {
			count++
		}
	}
	return count
}

func (a *app) startJob(j *importJob) {
	ctx, cancel := context.WithCancel(withPrefs(context.Background(), a.prefs))
	j.running, j.cancel, j.status = true, cancel, "准备中…"
	report := a.jobReporter(j)
	var out outcome
	var err error
	a.background(func() {
		defer cancel()
		out, err = a.workShowItem(ctx, report, j.show, j.item)
	}, func() { a.finishJob(j, out, err) })
}

// jobReporter returns the progress callback of a job: throttled, and applied
// on the UI thread.
func (a *app) jobReporter(j *importJob) func(string) {
	return a.progressReporter(func(text string) {
		if j.cancelling {
			return
		}
		j.status = text
		j.fraction = max(j.fraction, jobFraction(text))
	})
}

// finishJob stores a finished job's episode and starts the next one.
func (a *app) finishJob(j *importJob, out outcome, err error) {
	a.removeJob(j)
	title := j.item.Title
	switch {
	case j.cancelling:
		// The click already reported cancellation. Ignore late results.
	case errors.Is(err, context.Canceled):
		a.notice = "已取消准备《" + title + "》。"
	case err != nil:
		a.reportError(fmt.Sprintf("准备《%s》失败：%s", title, err.Error()))
	default:
		// An episode the user asked for opens when it is ready, unless
		// something else is playing; one fetched on its own (a recommended
		// show's newest) must not interrupt.
		out.stay = j.link != "" || a.player != nil && a.player.Playing()
		before := a.err
		a.applyOutcome(out)
		if a.err == before {
			a.notice = "素材已添加：《" + title + "》。"
		}
		if j.link != "" {
			_ = a.store.Set(latestKey(j.link), "1")
		}
	}
	a.pumpJobs()
}

func (a *app) removeJob(j *importJob) {
	for i, other := range a.jobs {
		if other == j {
			a.jobs = append(a.jobs[:i:i], a.jobs[i+1:]...)
			return
		}
	}
}

// cancelJob stops a running job, or drops a waiting one.
func (a *app) cancelJob(j *importJob) {
	if j.cancelling {
		return
	}
	if j.running {
		j.cancelling = true
		j.cancel()
	} else {
		a.removeJob(j)
	}
	a.notice = "已取消准备《" + j.item.Title + "》。"
}

// cancelJobs stops every job, for when the app closes.
func (a *app) cancelJobs() {
	for _, j := range a.jobs {
		if j.cancel != nil {
			j.cancel()
		}
	}
}

var (
	megabytes      = regexp.MustCompile(`([\d.]+) / ([\d.]+) MB`)
	percentInText  = regexp.MustCompile(`(\d+)%`)
	streamProgress = regexp.MustCompile(`^正在下载(视频|音频) (\d+(?:\.\d+)?)%`)
)

// jobFraction estimates how far an import is from what its status says, in
// [0, 1], or 0 when the text says nothing about progress. The stages are
// weighted by how long they usually take: the download first, then the
// subtitles, then speech recognition when there are none. Callers keep the
// largest value seen, so a stage that restarts never moves the bar back.
func jobFraction(text string) float64 {
	if m := streamProgress.FindStringSubmatch(text); m != nil {
		percent, _ := strconv.ParseFloat(m[2], 64)
		if m[1] == "视频" {
			return .1 + .55*percent/100
		}
		return .65 + .1*percent/100
	}
	if m := megabytes.FindStringSubmatch(text); m != nil {
		done, _ := strconv.ParseFloat(m[1], 64)
		total, _ := strconv.ParseFloat(m[2], 64)
		if total > 0 {
			return .05 + .65*min(done/total, 1)
		}
	}
	if m := percentInText.FindStringSubmatch(text); m != nil {
		percent, _ := strconv.ParseFloat(m[1], 64)
		return .8 + .19*percent/100
	}
	switch {
	case strings.Contains(text, "字幕"):
		return .75
	case strings.Contains(text, "获取视频和字幕"):
		return .1
	}
	return 0
}

// jobOverlay veils an episode's row while it is queued or importing, with its
// progress. The veil takes the clicks, so the row cannot start the import a
// second time. Draw it as the last child of a box holding the row.
func (a *app) jobOverlay(c *ui.Context, showID, guid string) {
	j := a.jobFor(showID, guid)
	if j == nil {
		return
	}
	key := "job-" + showID + guid
	ui.ButtonBase(c.Key(key)).Label("正在准备 " + j.item.Title).Absolute().Top(0).Right(0).Bottom(0).Left(0).Background(veil).Children(func() {
		ui.Row(c).FillWidth().Padding(0, space4+heightControl, 0, space4).Gap(space3).AlignItems(ui.Center).Children(func() {
			if !j.running {
				ui.Spinner(c)
			}
			ui.Column(c).Grow(1).Gap(space2).Children(func() {
				ui.Text(c, j.status).FontSize(fontSmall).TextColor(ink).SingleLine().TextAlign(ui.Start)
				progressBar(c, float32(j.fraction))
			})
		})
	})
	iconAction(c, "cancel-"+key, "取消准备 "+j.item.Title, "close").Absolute().Right(space2).Top(space2).OnClick(func() { a.cancelJob(j) })
}

// jobList shows every queued and running import in the sidebar, whichever
// page is open.
func (a *app) jobList(c *ui.Context) {
	count := a.visibleImportCount()
	if count == 0 {
		return
	}
	const shown = 4
	ui.Column(c.Key("job-list")).FillWidth().Padding(space3).Gap(space3).Margin(0, 0, space2, 0).Background(canvas).Border(1, line).Radius(radiusControl).Children(func() {
		ui.Text(c, fmt.Sprintf("准备素材  %d", count)).FontSize(fontSmall).Bold()
		visible := 0
		for _, j := range a.jobs {
			if j.cancelling {
				continue
			}
			if visible == shown {
				caption(c, fmt.Sprintf("还有 %d 个在等待…", count-shown))
				break
			}
			visible++
			a.jobRow(c, j)
		}
	})
}

func (a *app) jobRow(c *ui.Context, j *importJob) {
	key := "sidebar-job-" + j.show.ID + j.item.GUID
	ui.Column(c.Key(key)).FillWidth().Gap(space1).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, j.item.Title).FontSize(fontSmall).SingleLine().Grow(1)
			iconAction(c, "sidebar-cancel-"+j.show.ID+j.item.GUID, "取消准备 "+j.item.Title, "close").Size(24, 24).OnClick(func() { a.cancelJob(j) })
		})
		progressBar(c, float32(j.fraction))
		caption(c, j.status).SingleLine()
	})
}
