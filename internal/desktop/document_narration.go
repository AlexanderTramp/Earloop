package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"earloop/internal/document"
	"earloop/internal/speech"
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
	// narrate is speech.Narrate, or a test's substitute.
	narrate func(context.Context, string, string, document.Document, func(context.Context, string) ([]byte, error), func(int, int)) (study.Episode, error)
}

type narrationEntry struct {
	doc         document.Document
	title       string
	done, total int
	request     int
	failure     string
	rateLimited bool
}

// narrationDirectory is where synthesized audio and its cached parts live.
func narrationDirectory(dataDir string) string {
	return filepath.Join(dataDir, "media")
}

// startNarration queues one document to be read aloud in the background. A
// request already running or queued for the same document is superseded so its
// old result is ignored.
func (a *app) startNarration(id string, d document.Document) {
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
	entry := &narrationEntry{doc: d, title: d.Title, total: len(d.Sentences), request: n.request}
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

// startNarrationWork runs speech.Narrate off the UI thread and posts its
// progress and result back to it.
func (a *app) startNarrationWork(id string, entry *narrationEntry) {
	ctx, cancel := context.WithCancel(context.Background())
	n := &a.narration
	request := entry.request
	doc := entry.doc
	narrate := n.narrate
	if narrate == nil {
		narrate = speech.Narrate
	}
	dir := narrationDirectory(a.dataDir)
	n.running, n.active, n.activeRequest, n.cancel = true, id, request, cancel
	var ep study.Episode
	var err error
	a.background(func() {
		defer cancel()
		ep, err = narrate(ctx, dir, id, doc, nil, func(done, total int) {
			a.post(func() { a.narrationProgress(id, request, done, total) })
		})
	}, func() {
		a.finishNarration(id, request, ep, err)
	})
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
		if errors.Is(err, context.Canceled) {
			delete(n.entries, id)
			n.order = removeNarrationID(n.order, id)
		} else {
			entry.failure = err.Error()
			entry.rateLimited = errors.Is(err, speech.ErrEdgeRateLimited)
			recordError(a.dataDir, fmt.Sprintf("文档朗读失败：文档 %s，已完成 %d / %d 句：%s", id, entry.done, entry.total, entry.failure))
		}
	default:
		delete(n.entries, id)
		n.order = removeNarrationID(n.order, id)
		a.applyOutcome(outcome{episodes: []importedEpisode{{episode: ep}}, stay: true})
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
		n.entries, n.order, n.queue = nil, nil, nil
		return
	}
	if _, ok := n.entries[id]; ok {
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
	a.startNarration(id, entry.doc)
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
		if entry.total > 0 {
			stage.detail = fmt.Sprintf("正在合成朗读 %d / %d 句", min(entry.done, entry.total), entry.total)
			stage.fraction = float64(min(entry.done, entry.total)) / float64(entry.total)
		} else {
			stage.detail = "正在合成朗读"
		}
	default:
		stage.state = taskQueued
		stage.detail = "等待合成朗读"
	}
	g.stages = append(g.stages, stage)
	return g, true
}
