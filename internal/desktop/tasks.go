package desktop

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
	"earloop/internal/study"
)

// A background task is one stage of preparing a material: its download, the
// rest of its audio or its picture, its subtitles, its translation, or a
// component the app needs. The task centre shows them per material. Nothing
// here is stored apart from what the stages already keep: a task is read from
// the state of the jobs, the recognition, the translation and the pictures,
// so every page tells the same truth, and only failures are kept (taskFailure)
// until the learner retries or dismisses them.

// taskKind says what a stage does.
type taskKind int

const (
	taskDownload taskKind = iota
	taskMedia
	taskSubtitle
	taskTranslate
	taskComponent
	taskNarration
)

// label is the name of a kind of stage.
func (k taskKind) label() string {
	switch k {
	case taskDownload:
		return "下载"
	case taskMedia:
		return "媒体"
	case taskSubtitle:
		return "字幕"
	case taskTranslate:
		return "翻译"
	case taskNarration:
		return "朗读"
	}
	return "组件"
}

// taskState is where a stage stands. Queued waits its turn, waiting has to
// wait for something else, paused was stopped by the learner and failed
// stopped by itself.
type taskState int

const (
	taskQueued taskState = iota
	taskRunning
	taskWaiting
	taskPaused
	taskFailed
)

// label is the name of a state.
func (s taskState) label() string {
	switch s {
	case taskQueued:
		return "排队中"
	case taskRunning:
		return "进行中"
	case taskWaiting:
		return "等待中"
	case taskPaused:
		return "已暂停"
	}
	return "失败"
}

// unknownProgress marks a stage that cannot say how far it is: it shows its
// stage, not a percentage.
const unknownProgress = -1.0

// taskStage is one stage of a material, with the actions that apply to it. An
// action that does not apply is nil.
type taskStage struct {
	kind     taskKind
	state    taskState
	detail   string
	fraction float64
	cancel   func()
	pause    func()
	resume   func()
	retry    func()
	dismiss  func()
	// extras are other ways forward from a failure, as text actions.
	extras []taskExtra
}

// taskExtra is a text action of a stage.
type taskExtra struct {
	label string
	do    func()
}

// taskGroup is the stages of one material.
type taskGroup struct {
	key           string
	title, source string
	stages        []taskStage
	// enter opens the material on the study page; nil when it cannot be
	// opened yet.
	enter func()
}

// failed says that a stage of the group failed.
func (g taskGroup) failed() bool {
	for _, s := range g.stages {
		if s.state == taskFailed {
			return true
		}
	}
	return false
}

// failureKey names the stage of a material that failed: the ID of the library
// episode, or "show|guid" of a download that is not one yet.
type failureKey struct {
	kind taskKind
	id   string
}

// taskFailure is why a stage stopped, kept until it is retried or dismissed.
type taskFailure struct {
	key           failureKey
	title, source string
	message       string
	retry         func()
	at            time.Time
}

// failureOf is the failure kept for a stage, or nil.
func (a *app) failureOf(key failureKey) *taskFailure {
	for i := range a.failures {
		if a.failures[i].key == key {
			return &a.failures[i]
		}
	}
	return nil
}

// noteFailure keeps why the stage of a library episode stopped. A failure
// that is already kept for the stage is replaced.
func (a *app) noteFailure(key failureKey, message string, retry func()) {
	failure := taskFailure{key: key, message: message, retry: retry, at: time.Now()}
	if item, ok := a.itemByID(key.id); ok {
		failure.title, failure.source = item.Episode.Title, sourceLabel(item.Episode)
	}
	a.keepFailure(failure)
}

// keepFailure replaces the failure of its stage, or adds it.
func (a *app) keepFailure(failure taskFailure) {
	for i := range a.failures {
		if a.failures[i].key == failure.key {
			a.failures[i] = failure
			return
		}
	}
	a.failures = append(a.failures, failure)
}

// clearFailure forgets the failure of a stage, as when it is tried again or
// has succeeded.
func (a *app) clearFailure(key failureKey) {
	for i := range a.failures {
		if a.failures[i].key == key {
			a.failures = append(a.failures[:i:i], a.failures[i+1:]...)
			return
		}
	}
}

// clearFailures forgets every failure of a material.
func (a *app) clearFailures(id string) {
	kept := a.failures[:0]
	for _, f := range a.failures {
		if f.key.id != id {
			kept = append(kept, f)
		}
	}
	a.failures = kept
}

// downloadKey names the download of a subscription episode.
func downloadKey(showID, guid string) failureKey {
	return failureKey{taskDownload, showID + "|" + guid}
}

// taskGroups reads every material that has something in the background, in
// the order the learner started them, those that failed last.
func (a *app) taskGroups() []taskGroup {
	var groups []taskGroup
	index := map[string]int{}
	add := func(g taskGroup) {
		if at, ok := index[g.key]; ok {
			groups[at].stages = append(groups[at].stages, g.stages...)
			return
		}
		index[g.key] = len(groups)
		groups = append(groups, g)
	}
	for _, j := range a.jobs {
		if !j.cancelling {
			add(a.jobGroup(j))
		}
	}
	for _, f := range a.failures {
		if f.key.kind != taskDownload || a.jobFor(splitDownloadKey(f.key.id)) != nil {
			continue
		}
		add(taskGroup{key: "job:" + f.key.id, title: f.title, source: f.source, stages: []taskStage{a.failedStage(f)}})
	}
	for _, id := range a.narration.order {
		if g, ok := a.narrationGroup(id); ok {
			add(g)
		}
	}
	for _, item := range a.items {
		if g, ok := a.episodeGroup(item); ok {
			add(g)
		}
	}
	if g, ok := a.componentGroup(); ok {
		add(g)
	}
	sort.SliceStable(groups, func(i, j int) bool { return !groups[i].failed() && groups[j].failed() })
	return groups
}

// taskCount is how many materials have something in the background.
func (a *app) taskCount() int { return len(a.taskGroups()) }

// splitDownloadKey is the show and the GUID a download key was made of.
func splitDownloadKey(id string) (showID, guid string) {
	for i := 0; i < len(id); i++ {
		if id[i] == '|' {
			return id[:i], id[i+1:]
		}
	}
	return id, ""
}

// failedStage is the stage a kept failure shows: its message, a retry when
// there is one, and a way to dismiss it.
func (a *app) failedStage(f taskFailure) taskStage {
	key := f.key
	stage := taskStage{kind: key.kind, state: taskFailed, detail: f.message, fraction: unknownProgress, retry: f.retry, dismiss: func() { a.clearFailure(key) }}
	if strings.Contains(f.message, "YouTube") {
		stage.extras = append(stage.extras, taskExtra{"登录 YouTube", a.openYouTubeSignIn})
	}
	if key.kind == taskSubtitle {
		stage.extras = append(stage.extras, taskExtra{"导入字幕", func() { a.page = pageImport }})
	}
	return stage
}

// jobGroup is the download of a subscription episode.
func (a *app) jobGroup(j *importJob) taskGroup {
	stage := taskStage{kind: taskDownload, state: taskQueued, detail: j.status, fraction: unknownProgress, cancel: func() { a.cancelJob(j) }}
	if j.running {
		stage.state = taskRunning
		if j.known {
			stage.fraction = j.fraction
		}
	}
	g := taskGroup{key: "job:" + j.show.ID + "|" + j.item.GUID, title: j.item.Title, source: j.show.Title, stages: []taskStage{stage}}
	if j.open {
		g.enter = func() { a.studyNow(j.show, j.item) }
	}
	return g
}

// episodeGroup is the stages an episode of the library has running, queued,
// paused or failed. An episode with none is not a task.
func (a *app) episodeGroup(item library.Item) (taskGroup, bool) {
	ep := item.Episode
	g := taskGroup{key: ep.ID, title: ep.Title, source: sourceLabel(ep), enter: func() { a.openEpisode(ep.ID) }}
	if stage, ok := a.episodePictureStage(ep); ok {
		g.stages = append(g.stages, stage)
	}
	if stage, ok := a.subtitleStage(ep); ok {
		g.stages = append(g.stages, stage)
	}
	if stage, ok := a.translationStage(ep); ok {
		g.stages = append(g.stages, stage)
	}
	return g, len(g.stages) > 0
}

// episodePictureStage is the download of the rest of an episode's audio or of its
// picture.
func (a *app) episodePictureStage(ep study.Episode) (taskStage, bool) {
	if _, busy := a.pictures.cancels[ep.ID]; busy {
		return taskStage{kind: taskMedia, state: taskRunning, detail: a.pictures.status[ep.ID], fraction: unknownProgress,
			cancel: func() { a.cancelMedia(ep.ID) }}, true
	}
	if f := a.failureOf(failureKey{taskMedia, ep.ID}); f != nil {
		return a.failedStage(*f), true
	}
	return taskStage{}, false
}

// cancelMedia stops the download of an episode's audio or picture.
func (a *app) cancelMedia(id string) {
	if cancel := a.pictures.cancels[id]; cancel != nil {
		cancel()
	}
}

// subtitleStage is the recognition of an episode's subtitles.
func (a *app) subtitleStage(ep study.Episode) (taskStage, bool) {
	if f := a.failureOf(failureKey{taskSubtitle, ep.ID}); f != nil {
		return a.failedStage(*f), true
	}
	if ep.Pending == nil {
		return taskStage{}, false
	}
	stage := taskStage{kind: taskSubtitle, state: taskPaused, fraction: unknownProgress, detail: "已生成至 " + clock(ep.Pending.Done)}
	if ep.Pending.Total > 0 {
		stage.fraction = min(ep.Pending.Done/ep.Pending.Total, 1)
		stage.detail += " / " + clock(ep.Pending.Total)
	}
	switch {
	case a.rec.paused[ep.ID]:
		stage.resume = func() { a.resumeRecognitionOf(ep.ID) }
	case a.rec.running && a.rec.episode == ep.ID:
		stage.state = taskRunning
		stage.pause = func() { a.pauseRecognition(ep.ID) }
	case a.recognizing(ep.ID):
		stage.state = taskQueued
		stage.pause = func() { a.pauseRecognition(ep.ID) }
	case source.IsHead(ep.MediaPath):
		stage.state, stage.detail = taskWaiting, "等待完整音频"
		stage.pause = func() { a.pauseRecognition(ep.ID) }
	default:
		stage.resume = func() { a.resumeRecognitionOf(ep.ID) }
	}
	return stage, true
}

// pauseRecognition stops the recognition of one episode until the learner
// goes on.
func (a *app) pauseRecognition(id string) {
	if a.rec.paused == nil {
		a.rec.paused = map[string]bool{}
	}
	a.rec.paused[id] = true
	opID := a.diagTaskID("subtitle:" + id)
	if opID == "" {
		opID = a.diagHookStart("sub", diagHookSourceSubtitle)
		a.diagHookRemember(opID, "subtitle:"+id, id)
	}
	a.diagHookStep(opID, diagHookStagePause, "ok", diagHookCodeSubPaused, "", "")
	a.stopRecognition(id)
}

// resumeRecognitionOf goes on with the recognition of one episode.
func (a *app) resumeRecognitionOf(id string) {
	delete(a.rec.paused, id)
	a.clearFailure(failureKey{taskSubtitle, id})
	a.queueRecognition(id)
}

// translationStage is the translation of an episode.
func (a *app) translationStage(ep study.Episode) (taskStage, bool) {
	if f := a.failureOf(failureKey{taskTranslate, ep.ID}); f != nil {
		return a.failedStage(*f), true
	}
	stage := taskStage{kind: taskTranslate, fraction: unknownProgress}
	left := untranslated(ep)
	switch {
	case a.tr.paused[ep.ID]:
		stage.state, stage.detail = taskPaused, fmt.Sprintf("还有 %d 句", left)
		stage.resume = func() { a.resumeTranslation(ep.ID) }
	case a.tr.running && a.tr.episode == ep.ID && a.tr.loading:
		stage.state, stage.detail = taskRunning, "正在加载离线翻译模型"
	case a.tr.running && a.tr.episode == ep.ID:
		stage.state, stage.detail = taskRunning, fmt.Sprintf("已翻译 %d / %d 句", a.tr.done, a.tr.total)
		stage.fraction = float64(a.tr.done) / float64(max(a.tr.total, 1))
	case a.translating(ep.ID) && a.waitingForOfflineModel():
		stage.state, stage.detail = taskWaiting, "等待离线翻译模型"
	case a.translating(ep.ID):
		stage.state, stage.detail = taskQueued, "等待翻译"
	default:
		return taskStage{}, false
	}
	if stage.resume == nil {
		stage.pause = func() { a.pauseTranslation(ep.ID) }
	}
	return stage, true
}

// componentGroup is the components the app is fetching for its tasks: the
// tools, the speech models and the offline translation model, once for every
// material that needs them.
func (a *app) componentGroup() (taskGroup, bool) {
	g := taskGroup{key: "components", title: "公共组件", source: "应用工具与模型"}
	for _, step := range a.components.steps {
		if step.ready {
			continue
		}
		name := step.name
		if step.err != nil {
			stage := taskStage{kind: taskComponent, state: taskFailed, detail: step.label + "：" + step.err.Error(), fraction: unknownProgress,
				dismiss: func() { a.dismissComponentError(name) }}
			if !a.components.busy {
				stage.retry = func() { a.retryComponent(name) }
			}
			g.stages = append(g.stages, stage)
			continue
		}
		if !a.components.busy || !step.queued {
			continue
		}
		stage := taskStage{kind: taskComponent, state: taskQueued, detail: step.label, fraction: unknownProgress, cancel: step.cancel}
		if step.status != "" {
			stage.state, stage.detail = taskRunning, step.label+" · "+step.status
			if step.fraction > 0 {
				stage.fraction = float64(step.fraction)
			}
		}
		g.stages = append(g.stages, stage)
	}
	switch {
	case a.model.running:
		stage := taskStage{kind: taskComponent, state: taskRunning, detail: "离线翻译模型", fraction: unknownProgress, cancel: a.cancelOfflineModel}
		if a.model.total > 0 {
			stage.fraction = float64(a.model.done) / float64(a.model.total)
			stage.detail = fmt.Sprintf("离线翻译模型 · %d%%", a.model.done*100/a.model.total)
		}
		g.stages = append(g.stages, stage)
	case a.model.err != "":
		g.stages = append(g.stages, taskStage{kind: taskComponent, state: taskFailed, detail: "离线翻译模型：" + a.model.err, fraction: unknownProgress,
			retry: a.downloadOfflineModel, dismiss: func() { a.model.err = "" }})
	}
	return g, len(g.stages) > 0
}
