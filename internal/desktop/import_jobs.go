package desktop

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"earloop/internal/library"
	"earloop/internal/source"
)

// maxRunningImports is how many episodes download and transcribe at once;
// the rest wait their turn.
const maxRunningImports = 2

// importJob is one subscription episode being imported. Several run side by
// side, each with its own progress, so that the rows of the episodes and the
// sidebar can show every one of them.
type importJob struct {
	show     library.Show
	item     library.ShowItem
	status   string
	fraction float64
	// known says the fraction is what the download reported, not a guess
	// from the stage.
	known bool
	// open says the learner waits for the episode on a page that opens it.
	open       bool
	running    bool
	cancelling bool
	cancel     context.CancelFunc
	// diagID is the diagnostic operation of this download attempt.
	diagID string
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
	a.enqueueImport(show, item)
}

// enqueueImport queues an episode and starts it when there is room.
func (a *app) enqueueImport(show library.Show, item library.ShowItem) {
	if a.jobFor(show.ID, item.GUID) != nil {
		return
	}
	_, isBili := source.BilibiliVideo(item.AudioURL)
	_, isDouyin := source.DouyinVideo(item.AudioURL)
	if isBili || isDouyin {
		for _, job := range a.jobs {
			if !job.cancelling && job.item.AudioURL == item.AudioURL {
				return
			}
		}
	}
	a.clearFailure(downloadKey(show.ID, item.GUID))
	id := a.diagHookStart("download", diagHookDownloadSource(item))
	a.diagHookRemember(id, "job:"+show.ID+"|"+item.GUID, show.ID+"|"+item.GUID)
	a.jobs = append(a.jobs, &importJob{show: show, item: item, status: "排队中", open: a.opening.matches(show, item), diagID: id})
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
			case !a.importCleanupPending(j) && (next == nil || j.open && !next.open):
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
	if j.diagID != "" {
		a.diagHookStep(j.diagID, diagHookStagePrepare, "running", "", "", "")
		ctx = a.diagDownloadContext(ctx, j.diagID)
	}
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
	id := j.diagID
	tracker := &diagStageTracker{}
	return a.progressReporter(func(text string) {
		if j.cancelling {
			return
		}
		j.status = text
		j.fraction = max(j.fraction, jobFraction(text))
		j.known = j.known || progressReported(text)
		tracker.step(a, id, text)
	})
}

// finishJob stores a finished job's episode and starts the next one. The
// episode opens only for a learner who is still waiting for it on the page they
// asked from (see opening); otherwise it is added to the library and nothing
// else changes, whatever is playing or open.
func (a *app) finishJob(j *importJob, out outcome, err error) {
	a.diagHookFinishJob(j, err)
	a.removeJob(j)
	title := j.item.Title
	wanted := a.wanted(j)
	switch {
	case j.cancelling:
		// The click already reported cancellation. Ignore late results.
	case errors.Is(err, context.Canceled):
		a.dropFirstLesson(j.item.GUID)
		a.clearOpening(j)
		a.notice = "已取消准备《" + title + "》。"
	case err != nil:
		a.failFirstLesson(j.item.GUID)
		a.reportError(fmt.Sprintf("准备《%s》失败：%s", title, err.Error()))
		a.keepFailure(taskFailure{key: downloadKey(j.show.ID, j.item.GUID), title: title, source: j.show.Title, message: err.Error(),
			retry: func() { a.retryDownload(j.show, j.item) }})
	default:
		a.clearFailure(downloadKey(j.show.ID, j.item.GUID))
		out.stay = !wanted
		before := a.err
		a.applyOutcome(out)
		if wanted {
			a.opening = nil
		}
		if a.err == before {
			a.notice = "素材已添加：《" + title + "》。"
		}
		a.beginFirstLesson(j.item.GUID, importedEpisodeID(out, j.item.GUID))
	}
	a.pumpJobs()
}

// clearOpening ends the wait for the episode of j, leaving the study page if
// the learner was waiting there.
func (a *app) clearOpening(j *importJob) {
	if !a.opening.matches(j.show, j.item) {
		return
	}
	wasStudy := a.opening.page == pageStudy && a.page == pageStudy
	a.opening = nil
	if wasStudy {
		a.leaveStudy()
	}
}

// importedEpisodeID is the ID of the episode an outcome brought for the show
// item with this GUID, or empty if it brought none.
func importedEpisodeID(out outcome, guid string) string {
	for _, imported := range out.episodes {
		if imported.guid == guid {
			return imported.episode.ID
		}
	}
	return ""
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
	a.dropFirstLesson(j.item.GUID)
	a.clearOpening(j)
	if j.running {
		j.cancelling = true
		a.diagHookFinishJob(j, context.Canceled)
		j.cancel()
	} else {
		a.diagHookFinishJob(j, context.Canceled)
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

// progressReported says that the status of a download carries a figure it
// measured, and not only the stage it is in.
func progressReported(text string) bool {
	return streamProgress.MatchString(text) || megabytes.MatchString(text) || percentInText.MatchString(text)
}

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
