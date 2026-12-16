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

	"earloop/internal/document"
	"earloop/internal/study"
)

// narrationState is the background synthesis of reading documents into audio.
// One narration runs at a time; each document keeps its own progress, failure
// and snapshot until it succeeds, is cancelled or its document is deleted.
type narrationState struct {
	entries map[string]*narrationEntry
	// order is the order the learner started the documents in.
	order []string
	// queue holds the documents waiting for the one worker.
	queue   []string
	running bool
	active  string
	// activeRequest names the request the worker is finishing, so a stale
	// result cannot clear a newer one.
	activeRequest int
	cancel        context.CancelFunc
	request       int
	// Tests can replace the complete local worker.
	narrate func(context.Context, string, string, document.Document, string, func(int, int)) (study.Episode, error)
	// offline holds the local components, replaceable in tests.
	offline narrationOfflineHooks
	// installOnce/installGate serialize the local speech model and runtime
	// installs without holding the shared toolMu during a large download.
	installOnce sync.Once
	installGate chan struct{}
}

// acquireNarrationInstall waits for the local speech installation gate and
// returns its release function, or ctx.Err while waiting.
func (a *app) acquireNarrationInstall(ctx context.Context) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	a.narration.installOnce.Do(func() { a.narration.installGate = make(chan struct{}, 1) })
	select {
	case a.narration.installGate <- struct{}{}:
		return func() { <-a.narration.installGate }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type narrationEntry struct {
	doc         document.Document
	title       string
	voice       string
	status      string
	done, total int
	request     int
	failure     string
	diagID      string
}

// narrationDirectory is where synthesized audio and its cached parts live.
func narrationDirectory(dataDir string) string {
	return filepath.Join(dataDir, "media")
}

// startNarration queues one document to be read aloud in the background with
// the current voice preference. A request already running or queued for the
// same document is superseded so its old result is ignored.
func (a *app) startNarration(id string, d document.Document) {
	a.startNarrationVoice(id, d, narrationVoiceChoice(a.prefs.NarrationVoice))
}

// startNarrationVoice queues a narration with one fixed voice, so a retry uses
// the voice the task started with.
func (a *app) startNarrationVoice(id string, d document.Document, voice string) {
	if !safeNarrationID(id) || a.closed || a.store == nil {
		return
	}
	n := &a.narration
	if n.entries == nil {
		n.entries = map[string]*narrationEntry{}
	}
	if _, ok := n.entries[id]; ok {
		delete(n.entries, id)
		n.order = removeNarrationID(n.order, id)
		n.queue = removeNarrationID(n.queue, id)
		if n.active == id && n.cancel != nil {
			n.cancel()
		}
	}
	n.request++
	diagID := a.diagHookStart("other", diagHookSourceNarration)
	a.diagHookRemember(diagID, "narration:"+id, fmt.Sprintf("narration:%s:%d", id, n.request), id)
	a.diagHookStep(diagID, diagHookStageQueued, "waiting", "", "", "")
	entry := &narrationEntry{doc: d, title: d.Title, voice: voice, total: len(d.Sentences), request: n.request, diagID: diagID}
	n.entries[id] = entry
	n.order = append(n.order, id)
	n.queue = append(n.queue, id)
	a.narrateNext()
}

// narrateNext starts the next queued document when the one worker is free.
func (a *app) narrateNext() {
	n := &a.narration
	if a.closed || n.running {
		return
	}
	for len(n.queue) > 0 {
		id := n.queue[0]
		n.queue = n.queue[1:]
		entry := n.entries[id]
		if entry == nil {
			continue
		}
		a.startNarrationWork(id, entry)
		return
	}
}

// startNarrationWork runs one narration off the UI thread and posts its result.
func (a *app) startNarrationWork(id string, entry *narrationEntry) {
	ctx, cancel := context.WithCancel(context.Background())
	prefs := a.prefs
	ctx = withPrefs(ctx, prefs)
	n := &a.narration
	request := entry.request
	doc := entry.doc
	voice := entry.voice
	dir := narrationDirectory(a.dataDir)
	n.running, n.active, n.activeRequest, n.cancel = true, id, request, cancel
	opID := entry.diagID
	if opID == "" {
		opID = a.diagTaskID("narration:" + id)
	}
	a.diagHookStep(opID, diagHookStagePrepare, "running", "", "", "")
	ctx = diagHookWithOp(ctx, opID)
	entry.status = "准备中"
	var ep study.Episode
	var err error
	throttle := &narrationProgressThrottle{}
	reportProgress := func(done, total int) {
		throttle.update(done, total, func(d, t int) {
			a.post(func() { a.narrationProgress(id, request, d, t) })
		})
	}
	finish := func() {
		if d, total := throttle.latest(); d > 0 || total > 0 {
			a.narrationProgress(id, request, d, total)
		}
		a.finishNarration(id, request, ep, err)
	}
	if narrate := n.narrate; narrate != nil {
		entry.status = "合成中"
		a.background(func() {
			defer cancel()
			ep, err = narrate(ctx, dir, id, doc, voice, reportProgress)
		}, finish)
		return
	}
	hooks := n.offline
	lastStatus := "准备中"
	reportStatus := func(status string) {
		if status == "" || status == lastStatus {
			return
		}
		lastStatus = status
		a.post(func() { a.narrationStatusUpdate(id, request, status) })
	}
	a.background(func() {
		defer cancel()
		ep, err = a.workOfflineNarration(ctx, hooks, id, dir, doc, voice, reportStatus, reportProgress)
	}, finish)
}

// narrationProgressThrottle keeps progress posts from flooding the UI while
// still publishing the first and final counts.
type narrationProgressThrottle struct {
	mu          sync.Mutex
	last        time.Time
	done, total int
	sent        bool
}

func (t *narrationProgressThrottle) update(done, total int, post func(int, int)) {
	t.mu.Lock()
	if total > 0 {
		t.total = total
	}
	done = max(done, 0)
	changed := !t.sent || done != t.done
	t.done = done
	now := time.Now()
	send := changed && (now.Sub(t.last) >= 120*time.Millisecond || !t.sent || done == t.total)
	if send {
		t.sent, t.last = true, now
		d, tot := t.done, t.total
		t.mu.Unlock()
		post(d, tot)
		return
	}
	t.mu.Unlock()
}

func (t *narrationProgressThrottle) latest() (int, int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.done, t.total
}

// narrationStatusUpdate records the short status of one running task.
func (a *app) narrationStatusUpdate(id string, request int, status string) {
	entry := a.narration.entries[id]
	if entry == nil || entry.request != request {
		return
	}
	entry.status = status
}

// narrationProgress records how many sentences of a document are done.
func (a *app) narrationProgress(id string, request, done, total int) {
	entry := a.narration.entries[id]
	if entry == nil || entry.request != request {
		return
	}
	if total > 0 {
		entry.total = total
	}
	entry.done = max(done, 0)
	// Once sentence progress arrives, the task's detail is the sentence
	// counter, not the earlier preparation state.
	entry.status = ""
}

// finishNarration applies or discards a finished narration on the UI thread.
// It drops the result when the request was superseded, cancelled, reset, or
// the document was deleted meanwhile, and never changes the current page or
// the player.
func (a *app) finishNarration(id string, request int, ep study.Episode, err error) {
	n := &a.narration
	active := n.active == id && n.activeRequest == request
	if active {
		n.running, n.active, n.activeRequest, n.cancel = false, "", 0, nil
	}
	entry := n.entries[id]
	current := entry != nil && entry.request == request
	opID := a.diagTaskID(fmt.Sprintf("narration:%s:%d", id, request))
	if opID != "" {
		switch {
		case err == nil:
			a.diagHookStep(opID, diagHookStageDone, "ok", "", "", "")
		case errors.Is(err, context.Canceled):
			a.diagHookStep(opID, diagHookStageCancelled, "cancelled", "", "", "")
		default:
			a.diagHookStep(opID, "合成失败", "failed", diagHookCodeDlFail, diagHookDepNarration, "")
		}
		a.diagHookRemember(opID, id, "narration:"+id)
	}
	switch {
	case a.closed:
		// The app is closing; a worker that was still running leaves nothing
		// for the next frame, and its sentence cache stays for the next run.
	case !current:
		// A superseded or cancelled request. A cancel by the learner keeps the
		// sentence cache for a later retry; only a document that no longer
		// exists (deleted or reset) loses its files.
		if entry == nil && !a.documentExists(id) {
			a.removeNarrationCache(id)
		}
	case !a.documentExists(id):
		// The document was deleted or reset while its audio was being made.
		delete(n.entries, id)
		n.order = removeNarrationID(n.order, id)
		a.removeNarrationCache(id)
	case err != nil:
		switch {
		case errors.Is(err, context.Canceled):
			delete(n.entries, id)
			n.order = removeNarrationID(n.order, id)
		default:
			entry.status = ""
			entry.failure = err.Error()
			recordError(a.dataDir, fmt.Sprintf("文档朗读失败：文档 %s，已完成 %d / %d 句：%s", id, entry.done, entry.total, entry.failure))
		}
	default:
		delete(n.entries, id)
		n.order = removeNarrationID(n.order, id)
		// Document narration only adds the spoken audio; it must not start
		// the learner's automatic full-text translation.
		a.applyOutcome(outcome{episodes: []importedEpisode{{episode: ep, skipAutoTranslate: true}}, stay: true})
	}
	if active {
		a.narrateNext()
	}
}

// cancelNarration stops one document's narration and drops its result, or
// every document's when id is empty. The worker keeps its slot until it has
// actually stopped so two narrations never run at once.
func (a *app) cancelNarration(id string) {
	n := &a.narration
	if id == "" {
		if n.cancel != nil {
			n.cancel()
		}
		for _, entry := range n.entries {
			if entry.diagID != "" {
				a.diagHookStep(entry.diagID, diagHookStageCancelled, "cancelled", "", "", "")
			}
		}
		n.entries, n.order, n.queue = nil, nil, nil
		return
	}
	if entry, ok := n.entries[id]; ok {
		if entry.diagID != "" {
			a.diagHookStep(entry.diagID, diagHookStageCancelled, "cancelled", "", "", "")
		}
		delete(n.entries, id)
		n.order = removeNarrationID(n.order, id)
		n.queue = removeNarrationID(n.queue, id)
	}
	if n.active == id && n.cancel != nil {
		n.cancel()
	}
	// Cancelling keeps the completed-sentence cache so generating the same
	// document again resumes from it. Deleting the document calls
	// removeNarrationCache separately.
}

// retryNarration starts a failed document again from its saved snapshot.
func (a *app) retryNarration(id string) {
	entry := a.narration.entries[id]
	if entry == nil || entry.failure == "" || a.closed {
		return
	}
	voice := entry.voice
	if voice == "" {
		voice = narrationVoiceChoice(a.prefs.NarrationVoice)
	}
	a.startNarrationVoice(id, entry.doc, voice)
}

// narrationStatus reports the progress of a document's narration. running is
// true while it is queued or active; failure is set once it stopped.
func (a *app) narrationStatus(id string) (done, total int, running bool, failure string) {
	entry := a.narration.entries[id]
	if entry == nil {
		return 0, 0, false, ""
	}
	if entry.failure != "" {
		return entry.done, entry.total, false, entry.failure
	}
	return entry.done, entry.total, true, ""
}

// documentExists reports whether the reading document is still in the
// library's loaded documents.
func (a *app) documentExists(id string) bool {
	for _, d := range a.documents {
		if d.ID == id {
			return true
		}
	}
	return false
}

// safeNarrationID reports whether id can name files directly under the media
// directory: one plain basename with no path separator or parent step.
func safeNarrationID(id string) bool {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, "/\\") || strings.ContainsRune(id, 0) {
		return false
	}
	return filepath.IsLocal(id) && filepath.Base(id) == id
}

// removeNarrationCache removes the synthesized audio, its sentence cache and
// any unpublished temporary file of a deleted document. It never touches a
// path outside the media directory.
func (a *app) removeNarrationCache(id string) {
	if a.dataDir == "" || !safeNarrationID(id) {
		return
	}
	dir := narrationDirectory(a.dataDir)
	os.Remove(filepath.Join(dir, id+".wav"))
	os.RemoveAll(filepath.Join(dir, id+".parts"))
	if entries, err := os.ReadDir(dir); err == nil {
		prefix, suffix := "."+id+".wav-", ".tmp"
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, suffix) {
				os.Remove(filepath.Join(dir, name))
			}
		}
	}
}

// removeNarrationID drops one ID from a narration ID list.
func removeNarrationID(ids []string, id string) []string {
	kept := ids[:0]
	for _, v := range ids {
		if v != id {
			kept = append(kept, v)
		}
	}
	return kept
}

// narrationGroup is the task centre's stages for one document's narration.
func (a *app) narrationGroup(id string) (taskGroup, bool) {
	entry := a.narration.entries[id]
	if entry == nil || !a.documentExists(id) {
		return taskGroup{}, false
	}
	title := entry.title
	if d, ok := a.documentMaterialOf(id); ok && strings.TrimSpace(d.Title) != "" {
		title = d.Title
	}
	g := taskGroup{key: id, title: title, source: kindDocument, enter: func() { a.openDocument(id) }}
	stage := taskStage{kind: taskNarration, fraction: unknownProgress, cancel: func() { a.cancelNarration(id) }}
	switch {
	case entry.failure != "":
		stage.state = taskFailed
		stage.detail = entry.failure
		stage.retry = func() { a.retryNarration(id) }
	case a.narration.running && a.narration.active == id:
		stage.state = taskRunning
		switch {
		case entry.status != "" && entry.status != "合成中":
			stage.detail = entry.status
			if entry.total > 0 {
				stage.fraction = float64(min(entry.done, entry.total)) / float64(entry.total)
			}
		case entry.total > 0:
			stage.detail = fmt.Sprintf("正在合成朗读 %d / %d 句", min(entry.done, entry.total), entry.total)
			stage.fraction = float64(min(entry.done, entry.total)) / float64(entry.total)
		default:
			stage.detail = "正在合成朗读"
		}
	default:
		stage.state = taskQueued
		stage.detail = "等待合成朗读"
	}
	g.stages = append(g.stages, stage)
	return g, true
}
