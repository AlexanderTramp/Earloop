package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"earloop/internal/document"
	"earloop/internal/library"
	"earloop/internal/speech"
	"earloop/internal/study"
	"earloop/internal/tools"
	"github.com/egoist/mygo/ui"
)

func narrationTestDocument(t *testing.T, s *library.Store, title string, texts []string) (string, document.Document) {
	t.Helper()
	d := readerDocument("doc", title, texts)
	data := []byte(fmt.Sprintf("%s|%v", title, texts))
	d.Path = "n-" + title + ".txt"
	d.Format = "txt"
	d.FileHash = fmt.Sprintf("file-%x", data)
	d.BodyHash = fmt.Sprintf("body-%x", data)
	for i := range d.Sentences {
		d.Sentences[i].First, d.Sentences[i].Last = i, i
	}
	id, err := s.ImportDocument(d, "")
	if err != nil {
		t.Fatal(err)
	}
	return id, d
}

func newNarrationApp(t *testing.T, title string, texts []string) (*app, string, document.Document) {
	t.Helper()
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	a := &app{store: s, current: -1, bookmarks: map[string]bool{}, page: pageHome, dataDir: t.TempDir()}
	a.prefs.NarrationVoice = "edge"
	t.Cleanup(a.close)
	id, doc := narrationTestDocument(t, s, title, texts)
	if err := a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	return a, id, doc
}

// fakeNarration returns the episode the synthesis engine promises: same ID,
// original sentence IDs and texts, audio under <dir>/<id>.wav and a sentence
// cache beside it.
func fakeNarration(dir, id string, d document.Document, write bool) study.Episode {
	if write {
		os.MkdirAll(dir, 0755)
		os.WriteFile(filepath.Join(dir, id+".wav"), []byte("RIFF"), 0600)
		os.MkdirAll(filepath.Join(dir, id+".parts"), 0755)
		os.WriteFile(filepath.Join(dir, id+".parts", "p1"), []byte("part"), 0600)
	}
	segments := make([]study.Segment, len(d.Sentences))
	for i, s := range d.Sentences {
		segments[i] = study.Segment{ID: s.ID, Start: float64(i), End: float64(i + 1), Text: s.Text}
	}
	return study.Episode{
		ID: id, Title: d.Title, MediaPath: filepath.Join(dir, id+".wav"),
		Source: "文档 · 合成朗读", TranscriptVersion: "doc-" + id, Segments: segments,
	}
}

func TestNarrationSuccessStaysOnPageAndKeepsPlayer(t *testing.T) {
	a := studyApp(t)
	a.prefs.AutoTranslate = false
	a.prefs.NarrationVoice = "edge"
	player := a.player
	currentID := a.item().Episode.ID
	page := a.page
	id, doc := narrationTestDocument(t, a.store, "A lesson to hear", []string{"First sentence.", "Second sentence."})
	if err := a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	a.narration.narrate = func(_ context.Context, dir, id string, d document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
		progress(1, 2)
		progress(2, 2)
		return fakeNarration(dir, id, d, true), nil
	}
	a.startNarration(id, doc)
	if a.page != page || a.player != player || a.item().Episode.ID != currentID {
		t.Fatalf("narration stole the page or player: page=%d player=%v current=%s", a.page, a.player, a.item().Episode.ID)
	}
	if done, total, running, failure := a.narrationStatus(id); running || failure != "" || done != 0 || total != 0 {
		t.Fatalf("finished narration still reports a task: %d/%d running=%v failure=%q", done, total, running, failure)
	}
	item, ok := a.itemByID(id)
	if !ok {
		t.Fatal("the synthesized episode was not added to the library")
	}
	if item.Episode.ID != id || item.Episode.Source != "文档 · 合成朗读" || len(item.Episode.Segments) != 2 ||
		item.Episode.Segments[0].ID != doc.Sentences[0].ID || item.Episode.Segments[1].Text != doc.Sentences[1].Text {
		t.Fatalf("episode does not keep the document identity and sentences: %+v", item.Episode)
	}
	if _, err := os.Stat(filepath.Join(a.dataDir, "media", id+".wav")); err != nil {
		t.Fatalf("synthesized audio is missing: %v", err)
	}
	if a.taskCount() != 0 {
		t.Fatalf("a finished narration left %d tasks", a.taskCount())
	}
}

func TestNarrationFailureRetryAndCancel(t *testing.T) {
	a, id, doc := newNarrationApp(t, "A lesson that fails", []string{"First sentence.", "Second sentence."})
	calls := 0
	reused := false
	a.narration.narrate = func(_ context.Context, dir, id string, d document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
		calls++
		progress(1, 2)
		if calls == 1 {
			os.MkdirAll(filepath.Join(dir, id+".parts"), 0755)
			os.WriteFile(filepath.Join(dir, id+".parts", "p1"), []byte("part"), 0600)
			return study.Episode{}, errors.New("语音服务暂时不可用")
		}
		if _, err := os.Stat(filepath.Join(dir, id+".parts", "p1")); err == nil {
			reused = true
		}
		return fakeNarration(dir, id, d, true), nil
	}
	a.startNarration(id, doc)
	done, total, running, failure := a.narrationStatus(id)
	if running || failure != "语音服务暂时不可用" || done != 1 || total != 2 {
		t.Fatalf("failure status = %d/%d running=%v failure=%q", done, total, running, failure)
	}
	if a.itemByIDExists(id) {
		t.Fatal("a failed narration must not add an episode")
	}
	if a.taskCount() != 1 {
		t.Fatalf("failed narration task count = %d", a.taskCount())
	}

	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a.tasksOpen = false
		tt := ui.NewTester(a.view, size[0], size[1])
		documentImportFrames(tt)
		studyClick(t, tt, "后台任务，1 项")
		for _, want := range []string{"A lesson that fails", "朗读", "失败", "语音服务暂时不可用"} {
			if !tt.HasText(want) {
				t.Fatalf("%v: task centre lacks %q: %v", size, want, tt.Texts())
			}
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, "重试朗读 A lesson that fails"); !ok {
			t.Fatalf("%v: task centre has no retry: %v", size, tt.Texts())
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, "取消朗读 A lesson that fails"); !ok {
			t.Fatalf("%v: task centre has no cancel: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "document-narration-failed", size)
	}

	// Retry from the task centre runs the synthesis and clears the failure
	// without rebuiling the page or crashing on the library list.
	a.page = pageLibrary
	a.tasksOpen = false
	tt := ui.NewTester(a.view, 1340, 900)
	documentImportFrames(tt)
	studyClick(t, tt, "后台任务，1 项")
	studyClick(t, tt, "重试朗读 A lesson that fails")
	documentImportFrames(tt)
	if _, ok := a.itemByID(id); !ok || a.taskCount() != 0 || a.page != pageLibrary || !reused {
		t.Fatalf("retry did not finish on the same page: item=%v tasks=%d page=%d reused=%v", ok, a.taskCount(), a.page, reused)
	}

	// A cancellation keeps the completed-sentence cache so generating again
	// resumes from it.
	a2, id2, doc2 := newNarrationApp(t, "A lesson to cancel", []string{"First sentence."})
	a2.narration.narrate = func(_ context.Context, dir, id string, _ document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
		progress(0, 1)
		os.MkdirAll(filepath.Join(dir, id+".parts"), 0755)
		os.WriteFile(filepath.Join(dir, id+".parts", "p1"), []byte("part"), 0600)
		return study.Episode{}, errors.New("合成失败")
	}
	a2.startNarration(id2, doc2)
	parts := filepath.Join(a2.dataDir, "media", id2+".parts", "p1")
	if _, err := os.Stat(parts); err != nil {
		t.Fatalf("test cache missing: %v", err)
	}
	a2.cancelNarration(id2)
	if _, _, running, failure := a2.narrationStatus(id2); running || failure != "" {
		t.Fatalf("cancelled narration still reported: running=%v failure=%q", running, failure)
	}
	if a2.taskCount() != 0 {
		t.Fatalf("cancelled narration left %d tasks", a2.taskCount())
	}
	if _, err := os.Stat(parts); err != nil {
		t.Fatalf("cancelled narration dropped its sentence cache: %v", err)
	}
	regenerated := false
	a2.narration.narrate = func(_ context.Context, dir, id string, d document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
		if _, err := os.Stat(parts); err == nil {
			regenerated = true
		}
		return fakeNarration(dir, id, d, true), nil
	}
	a2.startNarration(id2, doc2)
	if !regenerated || !a2.itemByIDExists(id2) {
		t.Fatalf("regeneration did not reuse the cache: reused=%v item=%v", regenerated, a2.itemByIDExists(id2))
	}
}

func TestNarrationDiscardsDeletedResetAndStaleResults(t *testing.T) {
	// Deleted while synthesizing: nothing is added and its files are removed.
	t.Run("deleted", func(t *testing.T) {
		a, id, doc := newNarrationApp(t, "A deleted document", []string{"Only sentence."})
		a.narration.narrate = func(_ context.Context, dir, id string, d document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
			progress(1, 1)
			ep := fakeNarration(dir, id, d, true)
			if err := a.store.DeleteDocument(id); err != nil {
				t.Fatal(err)
			}
			if err := a.reloadMaterials(); err != nil {
				t.Fatal(err)
			}
			return ep, nil
		}
		a.startNarration(id, doc)
		if a.itemByIDExists(id) || len(a.items) != 0 {
			t.Fatalf("deleted document still added an episode: %+v", a.items)
		}
		for _, name := range []string{id + ".wav", id + ".parts"} {
			if _, err := os.Stat(filepath.Join(a.dataDir, "media", name)); !os.IsNotExist(err) {
				t.Fatalf("deleted document kept %s: %v", name, err)
			}
		}
	})

	// Reset cancels all requests and forgets the documents; a late success is
	// dropped and leaves no files behind.
	t.Run("reset", func(t *testing.T) {
		a, id, doc := newNarrationApp(t, "A reset document", []string{"Only sentence."})
		a.narration.narrate = func(_ context.Context, dir, id string, d document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
			progress(1, 1)
			a.cancelNarration("")
			a.documents = nil
			ep := fakeNarration(dir, id, d, true)
			return ep, nil
		}
		a.startNarration(id, doc)
		if a.itemByIDExists(id) || len(a.items) != 0 {
			t.Fatalf("reset request added an episode: %+v", a.items)
		}
		for _, name := range []string{id + ".wav", id + ".parts"} {
			if _, err := os.Stat(filepath.Join(a.dataDir, "media", name)); !os.IsNotExist(err) {
				t.Fatalf("reset request kept %s: %v", name, err)
			}
		}
	})

	// Cancelling one document keeps its cache and drops the late result; the
	// cache is reused when it is generated again.
	t.Run("cancel keeps cache", func(t *testing.T) {
		a, id, doc := newNarrationApp(t, "A cancelled document", []string{"Only sentence."})
		a.narration.narrate = func(_ context.Context, dir, id string, d document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
			progress(1, 1)
			ep := fakeNarration(dir, id, d, true)
			a.cancelNarration(id)
			return ep, nil
		}
		a.startNarration(id, doc)
		if a.itemByIDExists(id) || len(a.items) != 0 {
			t.Fatalf("cancelled request added an episode: %+v", a.items)
		}
		parts := filepath.Join(a.dataDir, "media", id+".parts", "p1")
		if _, err := os.Stat(parts); err != nil {
			t.Fatalf("cancelled request lost its sentence cache: %v", err)
		}
		reused := false
		a.narration.narrate = func(_ context.Context, dir, id string, d document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
			if _, err := os.Stat(parts); err == nil {
				reused = true
			}
			return fakeNarration(dir, id, d, true), nil
		}
		a.startNarration(id, doc)
		if !reused || !a.itemByIDExists(id) {
			t.Fatalf("regeneration did not reuse the cache: reused=%v item=%v", reused, a.itemByIDExists(id))
		}
	})

	// Closing the app keeps the sentence cache for the next run, which reuses
	// it when the document is generated again.
	t.Run("close keeps cache", func(t *testing.T) {
		a, id, doc := newNarrationApp(t, "A closed document", []string{"Only sentence."})
		a.narration.narrate = func(_ context.Context, dir, id string, _ document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
			progress(0, 1)
			os.MkdirAll(filepath.Join(dir, id+".parts"), 0755)
			os.WriteFile(filepath.Join(dir, id+".parts", "p1"), []byte("part"), 0600)
			return study.Episode{}, errors.New("合成失败")
		}
		a.startNarration(id, doc)
		parts := filepath.Join(a.dataDir, "media", id+".parts", "p1")
		a.close()
		if _, err := os.Stat(parts); err != nil {
			t.Fatalf("closing dropped the sentence cache: %v", err)
		}
		next := &app{store: a.store, current: -1, bookmarks: map[string]bool{}, page: pageHome, dataDir: a.dataDir}
		next.prefs.NarrationVoice = "edge"
		t.Cleanup(next.close)
		if err := next.reloadMaterials(); err != nil {
			t.Fatal(err)
		}
		reused := false
		next.narration.narrate = func(_ context.Context, dir, id string, d document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
			if _, err := os.Stat(parts); err == nil {
				reused = true
			}
			return fakeNarration(dir, id, d, true), nil
		}
		next.startNarration(id, doc)
		if !reused || !next.itemByIDExists(id) {
			t.Fatalf("next run did not reuse the cache: reused=%v item=%v", reused, next.itemByIDExists(id))
		}
	})

	// A late result for an older request is ignored while a newer request owns
	// the material.
	t.Run("old request", func(t *testing.T) {
		a, id, doc := newNarrationApp(t, "A newer request", []string{"Only sentence."})
		a.narration.entries = map[string]*narrationEntry{id: {doc: doc, title: doc.Title, total: 1, request: 2}}
		a.narration.order = []string{id}
		a.finishNarration(id, 1, fakeNarration(filepath.Join(a.dataDir, "media"), id, doc, true), nil)
		if a.itemByIDExists(id) || len(a.items) != 0 {
			t.Fatalf("old request added an episode: %+v", a.items)
		}
		if entry := a.narration.entries[id]; entry == nil || entry.request != 2 {
			t.Fatalf("old request disturbed the newer one: %+v", entry)
		}
	})
}

func TestNarrationTaskCentreShowsRunningProgress(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, id, doc := newNarrationApp(t, "A running document", []string{"First sentence.", "Second sentence."})
		a.narration.entries = map[string]*narrationEntry{id: {doc: doc, title: doc.Title, total: 2, request: 1}}
		a.narration.order = []string{id}
		a.narration.entries[id].done = 1
		a.narration.running, a.narration.active, a.narration.activeRequest = true, id, 1
		a.narration.cancel = func() {}
		tt := ui.NewTester(a.view, size[0], size[1])
		documentImportFrames(tt)
		studyClick(t, tt, "后台任务，1 项")
		for _, want := range []string{"A running document", "朗读", "进行中", "正在合成朗读 1 / 2 句"} {
			if !tt.HasText(want) {
				t.Fatalf("%v: task centre lacks %q: %v", size, want, tt.Texts())
			}
		}
		if _, ok := tt.AccessByRole(ui.RoleButton, "取消朗读 A running document"); !ok {
			t.Fatalf("%v: task centre has no cancel: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "document-narration-running", size)
	}
}

func TestNarrationCacheRemovalUsesSafeBasenames(t *testing.T) {
	for _, id := range []string{"", ".", "..", "../escape", "a/b", `a\b`, "a\x00b", "/tmp/escape"} {
		if safeNarrationID(id) {
			t.Fatalf("unsafe narration ID %q was accepted", id)
		}
	}
	for _, id := range []string{"doc-AbCd", "speech-1", "a_b-c.d"} {
		if !safeNarrationID(id) {
			t.Fatalf("safe narration ID %q was rejected", id)
		}
	}

	a := &app{dataDir: t.TempDir()}
	media := filepath.Join(a.dataDir, "media")
	if err := os.MkdirAll(media, 0755); err != nil {
		t.Fatal(err)
	}
	outsideWav := filepath.Join(a.dataDir, "escape.wav")
	outsideParts := filepath.Join(a.dataDir, "escape.parts")
	if err := os.WriteFile(outsideWav, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outsideParts, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outsideParts, "p1"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"../escape", "..", `..\escape`, "/escape"} {
		a.removeNarrationCache(id)
	}
	if _, err := os.Stat(outsideWav); err != nil {
		t.Fatalf("unsafe ID removed a file outside media: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outsideParts, "p1")); err != nil {
		t.Fatalf("unsafe ID removed a cache outside media: %v", err)
	}

	good := "doc-safe"
	for _, name := range []string{good + ".wav", "." + good + ".wav-123.tmp"} {
		if err := os.WriteFile(filepath.Join(media, name), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	goodParts := filepath.Join(media, good+".parts")
	if err := os.MkdirAll(goodParts, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(goodParts, "p1"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	a.removeNarrationCache(good)
	for _, path := range []string{filepath.Join(media, good+".wav"), filepath.Join(media, "."+good+".wav-123.tmp"), goodParts} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("safe ID did not remove %s: %v", path, err)
		}
	}

	// Starting an unsafe ID is ignored and writes nothing.
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	b := &app{store: s, current: -1, bookmarks: map[string]bool{}, page: pageHome, dataDir: a.dataDir}
	t.Cleanup(b.close)
	b.startNarration("../escape", document.Document{Title: "Unsafe", Sentences: []document.Sentence{{ID: "s1", Text: "Hi."}}})
	if done, total, running, failure := b.narrationStatus("../escape"); running || failure != "" || done != 0 || total != 0 || len(b.narration.order) != 0 {
		t.Fatalf("unsafe narration ID started a task: %d/%d running=%v failure=%q order=%v", done, total, running, failure, b.narration.order)
	}
	if _, err := os.Stat(outsideWav); err != nil {
		t.Fatalf("unsafe start touched a file outside media: %v", err)
	}
}

func narrationErrorLog(t *testing.T, a *app) []errorLogEntry {
	t.Helper()
	data, err := os.ReadFile(errorLogPath(a.dataDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var entries []errorLogEntry
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var entry errorLogEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, entry)
	}
	return entries
}

func TestNarrationFailureLogsOnceWithoutDocumentContent(t *testing.T) {
	a, id, doc := newNarrationApp(t, "Private lesson title", []string{"Secret first sentence.", "Secret second sentence."})
	a.narration.narrate = func(_ context.Context, _ string, _ string, _ document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
		progress(1, 2)
		return study.Episode{}, errors.New("语音服务暂时不可用")
	}
	a.startNarration(id, doc)
	if entry := a.narration.entries[id]; entry == nil || entry.rateLimited {
		t.Fatalf("ordinary failure was flagged as rate limited: %+v", entry)
	}
	entries := narrationErrorLog(t, a)
	if len(entries) != 1 {
		t.Fatalf("valid failure logged %d entries, want 1", len(entries))
	}
	message := entries[0].Message
	for _, want := range []string{"文档朗读", id, "已完成 1 / 2 句", "语音服务暂时不可用"} {
		if !strings.Contains(message, want) {
			t.Fatalf("failure log lacks %q: %q", want, message)
		}
	}
	for _, secret := range []string{"Private lesson title", "Secret first sentence.", "Secret second sentence."} {
		if strings.Contains(message, secret) {
			t.Fatalf("failure log contains document content %q: %q", secret, message)
		}
	}
}

func TestNarrationRateLimitedFailureFlagsEntryAndLogsReason(t *testing.T) {
	a, id, doc := newNarrationApp(t, "Rate limited lesson", []string{"First sentence.", "Second sentence."})
	a.narration.narrate = func(_ context.Context, _ string, _ string, _ document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
		progress(1, 2)
		return study.Episode{}, fmt.Errorf("语音服务返回 HTTP 429：%w", speech.ErrEdgeRateLimited)
	}
	a.startNarration(id, doc)
	entry := a.narration.entries[id]
	if entry == nil || !entry.rateLimited {
		t.Fatalf("rate-limited entry was not flagged: %+v", entry)
	}
	wantFailure := "语音服务返回 HTTP 429：" + speech.ErrEdgeRateLimited.Error()
	if entry.failure != wantFailure {
		t.Fatalf("entry failure should keep the original reason: %q", entry.failure)
	}
	entries := narrationErrorLog(t, a)
	if len(entries) != 1 {
		t.Fatalf("rate-limited failure logged %d entries, want 1", len(entries))
	}
	message := entries[0].Message
	for _, want := range []string{"文档朗读", id, "已完成 1 / 2 句", wantFailure, "HTTP 429"} {
		if !strings.Contains(message, want) {
			t.Fatalf("rate-limited log lacks %q: %q", want, message)
		}
	}
	if strings.Contains(message, "（HTTP 429 或冷却中）") {
		t.Fatalf("desktop layer appended its own rate-limit note: %q", message)
	}
}

func TestNarrationInvalidFailuresDoNotLog(t *testing.T) {
	t.Run("cancelled", func(t *testing.T) {
		a, id, doc := newNarrationApp(t, "Cancelled", []string{"First sentence."})
		a.narration.narrate = func(_ context.Context, _ string, id string, _ document.Document, _ func(context.Context, string) ([]byte, error), _ func(int, int)) (study.Episode, error) {
			a.cancelNarration(id)
			return study.Episode{}, errors.New("已取消")
		}
		a.startNarration(id, doc)
		if entries := narrationErrorLog(t, a); len(entries) != 0 {
			t.Fatalf("cancelled failure was logged: %+v", entries)
		}
	})

	t.Run("context canceled", func(t *testing.T) {
		a, id, doc := newNarrationApp(t, "Context cancelled", []string{"First sentence."})
		a.narration.narrate = func(_ context.Context, _ string, _ string, _ document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
			progress(1, 1)
			return study.Episode{}, context.Canceled
		}
		a.startNarration(id, doc)
		if entries := narrationErrorLog(t, a); len(entries) != 0 {
			t.Fatalf("context cancellation was logged: %+v", entries)
		}
	})

	t.Run("closed", func(t *testing.T) {
		a, id, doc := newNarrationApp(t, "Closed", []string{"First sentence."})
		a.narration.narrate = func(_ context.Context, _ string, _ string, _ document.Document, _ func(context.Context, string) ([]byte, error), _ func(int, int)) (study.Episode, error) {
			a.closed = true
			return study.Episode{}, errors.New("application closed")
		}
		a.startNarration(id, doc)
		if entries := narrationErrorLog(t, a); len(entries) != 0 {
			t.Fatalf("closed failure was logged: %+v", entries)
		}
	})

	t.Run("deleted", func(t *testing.T) {
		a, id, doc := newNarrationApp(t, "Deleted", []string{"First sentence."})
		a.narration.narrate = func(_ context.Context, _ string, _ string, _ document.Document, _ func(context.Context, string) ([]byte, error), _ func(int, int)) (study.Episode, error) {
			if err := a.store.DeleteDocument(id); err != nil {
				t.Fatal(err)
			}
			if err := a.reloadMaterials(); err != nil {
				t.Fatal(err)
			}
			return study.Episode{}, errors.New("document deleted")
		}
		a.startNarration(id, doc)
		if entries := narrationErrorLog(t, a); len(entries) != 0 {
			t.Fatalf("deleted document failure was logged: %+v", entries)
		}
	})

	t.Run("stale request", func(t *testing.T) {
		a, id, doc := newNarrationApp(t, "Stale", []string{"First sentence."})
		a.narration.entries = map[string]*narrationEntry{id: {doc: doc, title: doc.Title, total: 1, request: 2}}
		a.narration.order = []string{id}
		a.finishNarration(id, 1, study.Episode{}, errors.New("late failure"))
		if entries := narrationErrorLog(t, a); len(entries) != 0 {
			t.Fatalf("stale failure was logged: %+v", entries)
		}
	})
}

// simpleOfflineHooks gives an offline test a local engine and paths without
// touching the network or the real Kokoro binding.
func simpleOfflineHooks(t *testing.T, audio []int16, voices *[]string, sids *[]int) narrationOfflineHooks {
	t.Helper()
	return narrationOfflineHooks{
		ensureTool: func(_ context.Context, name string, _ tools.Progress) (string, error) {
			return filepath.Join(t.TempDir(), name), nil
		},
		bundledSherpa: func() (string, bool) { return "/bundled/sherpa", true },
		openEngine: func(string, string, int) (*narrationEngine, error) {
			return &narrationEngine{
				synthesize: func(_ context.Context, _ string, sid int) ([]int16, error) {
					if sids != nil {
						*sids = append(*sids, sid)
					}
					return audio, nil
				},
				close: func() {},
			}, nil
		},
		narrateOffline: func(ctx context.Context, dir, id string, d document.Document, voice string, synth func(context.Context, string) ([]int16, error), progress func(int, int)) (study.Episode, error) {
			if voices != nil {
				*voices = append(*voices, voice)
			}
			if _, err := synth(ctx, d.Sentences[0].Text); err != nil {
				return study.Episode{}, err
			}
			progress(1, len(d.Sentences))
			progress(len(d.Sentences), len(d.Sentences))
			return fakeNarration(dir, id, d, true), nil
		},
	}
}

func TestOfflineNarrationRunsLocallyWithVoiceAndStatus(t *testing.T) {
	a, id, doc := newNarrationApp(t, "Offline lesson", []string{"First sentence.", "Second sentence."})
	a.prefs.NarrationVoice = "am_michael"
	modelPath := filepath.Join(t.TempDir(), "kokoro", "model.onnx")
	libPath := filepath.Join(t.TempDir(), "libsherpa.dylib")
	edgeCalls := 0
	a.narration.narrate = func(_ context.Context, _ string, _ string, _ document.Document, _ func(context.Context, string) ([]byte, error), _ func(int, int)) (study.Episode, error) {
		edgeCalls++
		return study.Episode{}, errors.New("online path must not run")
	}
	var statuses, ensured []string
	var gotVoice string
	var gotSid int
	closed := false
	a.components.busy = true
	a.components.steps = []learningComponent{{name: tools.KokoroModel, label: "离线朗读模型", status: "正在下载模型", fraction: 0.5}}
	a.narration.offline = narrationOfflineHooks{
		ensureTool: func(_ context.Context, name string, progress tools.Progress) (string, error) {
			ensured = append(ensured, name)
			switch name {
			case tools.KokoroModel:
				progress("正在下载语音模型", 1, 2)
				statuses = append(statuses, a.narration.entries[id].status)
				progress("正在解压语音模型", 0, 0)
				statuses = append(statuses, a.narration.entries[id].status)
				return modelPath, nil
			case tools.SherpaRuntime:
				progress("正在下载运行时", 1, 1)
				return libPath, nil
			}
			t.Fatalf("unexpected tool %q", name)
			return "", nil
		},
		bundledSherpa: func() (string, bool) { return "", false },
		openEngine: func(lib, model string, sid int) (*narrationEngine, error) {
			if lib != libPath || model != modelPath || sid != 16 {
				t.Fatalf("engine = %q, %q sid %d; want %q, %q sid 16", lib, model, sid, libPath, modelPath)
			}
			return &narrationEngine{
				synthesize: func(_ context.Context, _ string, sid int) ([]int16, error) {
					gotSid = sid
					return []int16{1, 2}, nil
				},
				close: func() { closed = true },
			}, nil
		},
		narrateOffline: func(ctx context.Context, dir, nid string, d document.Document, voice string, synth func(context.Context, string) ([]int16, error), progress func(int, int)) (study.Episode, error) {
			gotVoice = voice
			if _, err := synth(ctx, d.Sentences[0].Text); err != nil {
				return study.Episode{}, err
			}
			statuses = append(statuses, a.narration.entries[nid].status)
			progress(0, 2)
			if got := a.narration.entries[nid].status; got != "" {
				t.Fatalf("sentence progress did not clear status: %q", got)
			}
			progress(1, 2)
			progress(2, 2)
			return fakeNarration(dir, nid, d, true), nil
		},
	}
	a.startNarration(id, doc)
	if edgeCalls != 0 {
		t.Fatalf("local narration fell back to the online path %d times", edgeCalls)
	}
	if len(ensured) != 2 || ensured[0] != tools.KokoroModel || ensured[1] != tools.SherpaRuntime {
		t.Fatalf("installed tools = %v, want model then runtime", ensured)
	}
	if gotVoice != "am_michael" || gotSid != 16 || !closed {
		t.Fatalf("voice/sid/close = %q %d %v, want am_michael 16 true", gotVoice, gotSid, closed)
	}
	if len(a.components.steps) != 1 || !a.components.steps[0].ready || a.components.steps[0].err != nil {
		t.Fatalf("settings model ready state was not refreshed: %+v", a.components.steps)
	}
	wantStatus := map[string]bool{"下载中": false, "准备中": false, "合成中": false}
	for _, status := range statuses {
		if _, ok := wantStatus[status]; ok {
			wantStatus[status] = true
		}
	}
	for status, seen := range wantStatus {
		if !seen {
			t.Fatalf("status %q was not recorded in %v", status, statuses)
		}
	}
	if !a.itemByIDExists(id) || a.taskCount() != 0 {
		t.Fatalf("offline narration did not finish: item=%v tasks=%d", a.itemByIDExists(id), a.taskCount())
	}
}

func TestOfflineNarrationVoiceSelectionAndBundledRuntime(t *testing.T) {
	cases := []struct {
		pref, voice string
		sid         int
	}{
		{"", "af_heart", 3},
		{"unknown", "af_heart", 3},
		{"am_michael", "am_michael", 16},
		{"bf_emma", "bf_emma", 21},
		{"bm_george", "bm_george", 26},
	}
	for _, c := range cases {
		t.Run(c.pref+"->"+c.voice, func(t *testing.T) {
			a, id, doc := newNarrationApp(t, "Voice "+c.voice, []string{"One line."})
			a.prefs.NarrationVoice = c.pref
			var voices []string
			var sids []int
			a.narration.offline = simpleOfflineHooks(t, []int16{7}, &voices, &sids)
			a.startNarration(id, doc)
			if len(voices) != 1 || voices[0] != c.voice || len(sids) < 1 || sids[0] != c.sid {
				t.Fatalf("pref %q used voice %v sid %v, want %q %d", c.pref, voices, sids, c.voice, c.sid)
			}
			if !a.itemByIDExists(id) {
				t.Fatal("offline narration did not add its episode")
			}
		})
	}

	// A bundled runtime is preferred over installing the fallback tool.
	a, id, doc := newNarrationApp(t, "Bundled runtime", []string{"One line."})
	a.prefs.NarrationVoice = "bf_emma"
	var ensured []string
	var bundledPath string
	a.narration.offline = narrationOfflineHooks{
		ensureTool: func(_ context.Context, name string, _ tools.Progress) (string, error) {
			ensured = append(ensured, name)
			return filepath.Join(t.TempDir(), name), nil
		},
		bundledSherpa: func() (string, bool) { return "/bundled/libsherpa.dylib", true },
		openEngine: func(lib, _ string, sid int) (*narrationEngine, error) {
			if sid != 21 {
				t.Fatalf("British voice sid = %d, want 21", sid)
			}
			bundledPath = lib
			return &narrationEngine{synthesize: func(context.Context, string, int) ([]int16, error) { return []int16{1}, nil }, close: func() {}}, nil
		},
		narrateOffline: func(_ context.Context, dir, nid string, d document.Document, _ string, _ func(context.Context, string) ([]int16, error), _ func(int, int)) (study.Episode, error) {
			return fakeNarration(dir, nid, d, true), nil
		},
	}
	a.startNarration(id, doc)
	if len(ensured) != 1 || ensured[0] != tools.KokoroModel || bundledPath != "/bundled/libsherpa.dylib" {
		t.Fatalf("bundled runtime was not preferred: ensured=%v lib=%q", ensured, bundledPath)
	}
}

func TestOfflineNarrationCancelDuringModelWaitStopsBeforeEngine(t *testing.T) {
	a, id, doc := newNarrationApp(t, "Cancel wait lesson", []string{"One line."})
	a.prefs.NarrationVoice = "bm_george"
	opened := false
	narrated := false
	a.narration.offline = narrationOfflineHooks{
		ensureTool: func(_ context.Context, name string, _ tools.Progress) (string, error) {
			if name != tools.KokoroModel {
				t.Fatalf("unexpected tool %q", name)
			}
			// Simulate the learner cancelling while startup still holds the
			// speech install gate and the model becomes available just afterwards.
			a.cancelNarration(id)
			return "/installed/model.onnx", nil
		},
		bundledSherpa: func() (string, bool) { return "/bundled/sherpa", true },
		openEngine: func(string, string, int) (*narrationEngine, error) {
			opened = true
			return nil, errors.New("must not open after cancel")
		},
		narrateOffline: func(context.Context, string, string, document.Document, string, func(context.Context, string) ([]int16, error), func(int, int)) (study.Episode, error) {
			narrated = true
			return study.Episode{}, nil
		},
	}
	a.startNarration(id, doc)
	if opened || narrated {
		t.Fatalf("cancelled wait still opened/ran: opened=%v narrated=%v", opened, narrated)
	}
	if a.narration.entries[id] != nil || a.taskCount() != 0 || a.itemByIDExists(id) {
		t.Fatalf("cancelled wait left state: entry=%+v tasks=%d item=%v", a.narration.entries[id], a.taskCount(), a.itemByIDExists(id))
	}
	if done, total, running, failure := a.narrationStatus(id); done != 0 || total != 0 || running || failure != "" {
		t.Fatalf("cancelled wait still reported: %d/%d running=%v failure=%q", done, total, running, failure)
	}
	if entries := narrationErrorLog(t, a); len(entries) != 0 {
		t.Fatalf("cancelled wait was logged as failure: %+v", entries)
	}
}

func TestOfflineNarrationFailureRetryKeepsVoiceAndCancelClears(t *testing.T) {
	a, id, doc := newNarrationApp(t, "Offline retry", []string{"First sentence.", "Second sentence."})
	a.prefs.NarrationVoice = "bf_emma"
	edgeCalls := 0
	a.narration.narrate = func(_ context.Context, _ string, _ string, _ document.Document, _ func(context.Context, string) ([]byte, error), _ func(int, int)) (study.Episode, error) {
		edgeCalls++
		return study.Episode{}, errors.New("online path must not run")
	}
	calls := 0
	var voices []string
	var sids []int
	hooks := simpleOfflineHooks(t, []int16{3}, &voices, &sids)
	hooks.narrateOffline = func(ctx context.Context, dir, nid string, d document.Document, voice string, synth func(context.Context, string) ([]int16, error), progress func(int, int)) (study.Episode, error) {
		calls++
		voices = append(voices, voice)
		if _, err := synth(ctx, d.Sentences[0].Text); err != nil {
			return study.Episode{}, err
		}
		progress(1, len(d.Sentences))
		if calls == 1 {
			return study.Episode{}, errors.New("本地合成失败")
		}
		return fakeNarration(dir, nid, d, true), nil
	}
	a.narration.offline = hooks
	a.startNarration(id, doc)
	entry := a.narration.entries[id]
	if entry == nil || entry.failure != "本地合成失败" || entry.status != "" || entry.voice != "bf_emma" || entry.rateLimited {
		t.Fatalf("offline failure entry = %+v", entry)
	}
	if a.itemByIDExists(id) || a.taskCount() != 1 {
		t.Fatalf("offline failure state: item=%v tasks=%d", a.itemByIDExists(id), a.taskCount())
	}
	// Retry keeps the original voice even if the preference changed meanwhile.
	a.prefs.NarrationVoice = "edge"
	a.retryNarration(id)
	if calls != 2 || len(voices) != 2 || voices[0] != "bf_emma" || voices[1] != "bf_emma" {
		t.Fatalf("retry voices = %v (calls=%d), want both bf_emma", voices, calls)
	}
	if len(sids) < 2 || sids[0] != 21 || sids[1] != 21 || edgeCalls != 0 {
		t.Fatalf("retry sid/edge = %v %d", sids, edgeCalls)
	}
	if !a.itemByIDExists(id) || a.taskCount() != 0 {
		t.Fatalf("offline retry did not finish: item=%v tasks=%d", a.itemByIDExists(id), a.taskCount())
	}

	// Cancelling an offline run clears the task and leaves no failure.
	a2, id2, doc2 := newNarrationApp(t, "Offline cancel", []string{"One line."})
	a2.prefs.NarrationVoice = "am_michael"
	hooks2 := simpleOfflineHooks(t, []int16{1}, nil, nil)
	hooks2.narrateOffline = func(_ context.Context, dir, nid string, _ document.Document, _ string, _ func(context.Context, string) ([]int16, error), _ func(int, int)) (study.Episode, error) {
		os.MkdirAll(filepath.Join(dir, nid+".parts"), 0755)
		a2.cancelNarration(nid)
		return study.Episode{}, context.Canceled
	}
	a2.narration.offline = hooks2
	a2.startNarration(id2, doc2)
	if a2.itemByIDExists(id2) || a2.taskCount() != 0 || a2.narration.entries[id2] != nil {
		t.Fatalf("offline cancel left state: item=%v tasks=%d entry=%+v", a2.itemByIDExists(id2), a2.taskCount(), a2.narration.entries[id2])
	}
	if _, _, running, failure := a2.narrationStatus(id2); running || failure != "" {
		t.Fatalf("offline cancel still reported: running=%v failure=%q", running, failure)
	}
}

func TestNarrationTaskCentreShowsOfflineStatuses(t *testing.T) {
	for _, status := range []string{"下载中", "准备中"} {
		for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
			a, id, doc := newNarrationApp(t, "Status "+status, []string{"First sentence.", "Second sentence."})
			a.narration.entries = map[string]*narrationEntry{id: {doc: doc, title: doc.Title, voice: "af_heart", status: status, total: 2, request: 1}}
			a.narration.order = []string{id}
			a.narration.running, a.narration.active, a.narration.activeRequest = true, id, 1
			a.narration.cancel = func() {}
			a.tasksOpen = false
			tt := ui.NewTester(a.view, size[0], size[1])
			documentImportFrames(tt)
			studyClick(t, tt, "后台任务，1 项")
			if !tt.HasText("Status "+status) || !tt.HasText(status) || !tt.HasText("朗读") {
				t.Fatalf("%v status %q not shown in task centre: %v", size, status, tt.Texts())
			}
		}
	}
}

func TestNarrationDoesNotAutoTranslateWithDefaultPreference(t *testing.T) {
	t.Run("edge", func(t *testing.T) {
		a, id, doc := newNarrationApp(t, "No auto translate edge", []string{"First sentence.", "Second sentence."})
		a.prefs.AutoTranslate = true
		a.narration.narrate = func(_ context.Context, dir, id string, d document.Document, _ func(context.Context, string) ([]byte, error), progress func(int, int)) (study.Episode, error) {
			progress(1, 2)
			progress(2, 2)
			return fakeNarration(dir, id, d, true), nil
		}
		a.startNarration(id, doc)
		if !a.itemByIDExists(id) {
			t.Fatal("narration was not stored")
		}
		if len(a.tr.queue) != 0 || a.tr.running || a.taskCount() != 0 {
			t.Fatalf("narration started automatic translation: queue=%v running=%v tasks=%d", a.tr.queue, a.tr.running, a.taskCount())
		}
	})

	t.Run("offline", func(t *testing.T) {
		a, id, doc := newNarrationApp(t, "No auto translate local", []string{"First sentence."})
		a.prefs = defaultPreferences
		a.prefs.NarrationVoice = "bf_emma"
		if !a.prefs.AutoTranslate {
			t.Fatal("default preferences should enable AutoTranslate for this regression")
		}
		a.narration.offline = simpleOfflineHooks(t, []int16{1}, nil, nil)
		a.startNarration(id, doc)
		if !a.itemByIDExists(id) {
			t.Fatal("offline narration was not stored")
		}
		if len(a.tr.queue) != 0 || a.tr.running || a.taskCount() != 0 {
			t.Fatalf("offline narration started automatic translation: queue=%v running=%v tasks=%d", a.tr.queue, a.tr.running, a.taskCount())
		}
	})
}

func TestNarrationInstallGateSerializesKokoroAndSherpaWithoutDuplicates(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var kokoroRequests, sherpaRequests atomic.Int32
	a, counts, closeServer := narrationComponentApp(t, func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		switch path {
		case "4":
			kokoroRequests.Add(1)
			once.Do(func() { close(started) })
			<-release
		case "5":
			sherpaRequests.Add(1)
			<-release
		}
		w.Write([]byte("component"))
	})
	defer closeServer()

	type result struct {
		path string
		err  error
	}
	results := make(chan result, 3)
	start := func(name string) {
		go func() {
			path, err := a.ensureToolProgress(context.Background(), name, nil)
			results <- result{path, err}
		}()
	}
	start(tools.KokoroModel)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Kokoro download did not start")
	}
	// A second startup/narration caller for Kokoro and a caller for Sherpa
	// both wait on the shared speech gate.
	start(tools.KokoroModel)
	start(tools.SherpaRuntime)
	time.Sleep(50 * time.Millisecond)
	if kokoroRequests.Load() != 1 || sherpaRequests.Load() != 0 {
		t.Fatalf("requests while Kokoro is downloading: Kokoro=%d Sherpa=%d", kokoroRequests.Load(), sherpaRequests.Load())
	}
	close(release)
	seen := map[string]string{}
	for range 3 {
		select {
		case r := <-results:
			if r.err != nil {
				t.Fatalf("ensure failed: %v", r.err)
			}
			if r.path != "" {
				seen[r.path] = r.path
			}
		case <-time.After(2 * time.Second):
			t.Fatal("serialized install did not finish")
		}
	}
	// A model: asset makes a probe request and then the download request, so
	// one Kokoro install is two HTTP requests; a duplicate install would be four.
	if kokoroRequests.Load() != 2 || sherpaRequests.Load() != 1 || counts["4"] != 2 || counts["5"] != 1 {
		t.Fatalf("duplicate speech requests: Kokoro=%d Sherpa=%d counts=%v", kokoroRequests.Load(), sherpaRequests.Load(), counts)
	}
}

func TestNarrationInstallGateWaiterCancelsFast(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	a, counts, closeServer := narrationComponentApp(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimPrefix(r.URL.Path, "/") == "4" {
			once.Do(func() { close(started) })
			<-release
		}
		w.Write([]byte("component"))
	})
	defer closeServer()
	firstErr := make(chan error, 1)
	go func() {
		_, err := a.ensureToolProgress(context.Background(), tools.KokoroModel, nil)
		firstErr <- err
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Kokoro download did not start")
	}
	ctx, cancel := context.WithCancel(context.Background())
	waiter := make(chan error, 1)
	go func() {
		_, err := a.ensureToolProgress(ctx, tools.SherpaRuntime, nil)
		waiter <- err
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-waiter:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled waiter error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled waiter did not exit quickly while Kokoro was downloading")
	}
	close(release)
	if err := <-firstErr; err != nil {
		t.Fatalf("first download failed: %v", err)
	}
	if counts["4"] != 2 || counts["5"] != 0 {
		t.Fatalf("canceled waiter still requested Sherpa: counts=%v", counts)
	}
	// An already canceled caller is rejected after taking the gate, before
	// Find can return the installed path.
	canceled, cancelNow := context.WithCancel(context.Background())
	cancelNow()
	if _, err := a.ensureToolProgress(canceled, tools.KokoroModel, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled ensure with installed asset = %v, want context.Canceled", err)
	}
}

func TestNarrationInstallGateDoesNotBlockOtherTools(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	a, counts, closeServer := narrationComponentApp(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimPrefix(r.URL.Path, "/") == "4" {
			once.Do(func() { close(started) })
			<-release
		}
		w.Write([]byte("component"))
	})
	defer closeServer()
	kokoroErr := make(chan error, 1)
	go func() {
		_, err := a.ensureToolProgress(context.Background(), tools.KokoroModel, nil)
		kokoroErr <- err
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Kokoro download did not start")
	}
	// FFmpeg still uses toolMu, which the Kokoro gate does not hold.
	other := make(chan error, 1)
	go func() {
		_, err := a.ensureToolProgress(context.Background(), tools.FFmpeg, nil)
		other <- err
	}()
	select {
	case err := <-other:
		if err != nil {
			t.Fatalf("unrelated tool failed: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("unrelated tool was blocked by the Kokoro download")
	}
	close(release)
	if err := <-kokoroErr; err != nil {
		t.Fatalf("Kokoro download failed: %v", err)
	}
	if counts["0"] != 1 || counts["4"] != 2 {
		t.Fatalf("unexpected requests: counts=%v", counts)
	}
}

func (a *app) itemByIDExists(id string) bool {
	_, ok := a.itemByID(id)
	return ok
}
