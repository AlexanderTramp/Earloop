package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"earloop/internal/document"
	"earloop/internal/library"
	"earloop/internal/speech"
	"earloop/internal/study"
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

func (a *app) itemByIDExists(id string) bool {
	_, ok := a.itemByID(id)
	return ok
}
