package tools

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const probeRange = "bytes=0-262143"

func modelManager(t *testing.T, urls []string, body []byte) *Manager {
	t.Helper()
	return manager(t, map[string]Asset{"model:test": {
		URLs: urls, SHA256: sum(body), Size: int64(len(body)), Dir: "models", Entry: "test.bin",
	}})
}

func serveRange(w http.ResponseWriter, r *http.Request, body []byte) (int, int) {
	var start, end int
	if _, err := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &start, &end); err != nil {
		start, end = 0, len(body)-1
	} else {
		end = min(end, len(body)-1)
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(body)))
		w.Header().Set("Content-Length", fmt.Sprint(end-start+1))
		w.WriteHeader(http.StatusPartialContent)
	}
	return start, end
}

func TestModelSelectsFasterSource(t *testing.T) {
	body := bytes.Repeat([]byte("model"), 100000)
	var slowDownloads, fastDownloads atomic.Int32
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != probeRange {
			slowDownloads.Add(1)
		}
		time.Sleep(80 * time.Millisecond)
		start, end := serveRange(w, r, body)
		w.Write(body[start : end+1])
	}))
	defer slow.Close()
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != probeRange {
			fastDownloads.Add(1)
		}
		start, end := serveRange(w, r, body)
		w.Write(body[start : end+1])
	}))
	defer fast.Close()
	m := modelManager(t, []string{slow.URL, fast.URL}, body)
	if _, err := m.Ensure(t.Context(), "model:test", nil); err != nil {
		t.Fatal(err)
	}
	if slowDownloads.Load() != 0 || fastDownloads.Load() != 1 {
		t.Fatalf("the faster mirror should transfer the model: slow=%d, fast=%d", slowDownloads.Load(), fastDownloads.Load())
	}
}

func TestModelProbeTimeoutDoesNotDisableParallelDownloads(t *testing.T) {
	body := bytes.Repeat([]byte("m"), 2<<20)
	var first atomic.Bool
	var downloads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !first.Swap(true) {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(4 * time.Second):
			}
		}
		if r.Header.Get("Range") != probeRange {
			downloads.Add(1)
		}
		start, end := serveRange(w, r, body)
		w.Write(body[start : end+1])
	}))
	defer srv.Close()
	m := modelManager(t, []string{srv.URL}, body)
	if _, err := m.Ensure(t.Context(), "model:test", nil); err != nil {
		t.Fatal(err)
	}
	if downloads.Load() != modelConnections {
		t.Fatalf("a slow initial handshake must still allow four transfers: %d", downloads.Load())
	}
}

func TestModelResumesFourPartsAfterRestart(t *testing.T) {
	body := bytes.Repeat([]byte("abcdefgh"), 256<<10)
	var interrupted atomic.Bool
	interrupted.Store(true)
	var active, maxActive, resumed atomic.Int32
	arrived := make(chan struct{})
	var arriveOnce sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, end := serveRange(w, r, body)
		if r.Header.Get("Range") == probeRange {
			w.Write(body[start : end+1])
			return
		}
		if start%(len(body)/modelConnections) != 0 {
			resumed.Add(1)
		}
		n := active.Add(1)
		defer active.Add(-1)
		for old := maxActive.Load(); n > old && !maxActive.CompareAndSwap(old, n); old = maxActive.Load() {
		}
		if n == modelConnections {
			arriveOnce.Do(func() { close(arrived) })
		}
		select {
		case <-arrived:
		case <-time.After(2 * time.Second):
		}
		if interrupted.Load() {
			w.Write(body[start:min(start+64<<10, end+1)])
			return // Advertised Content-Length makes this an unexpected EOF.
		}
		w.Write(body[start : end+1])
	}))
	defer srv.Close()
	m := modelManager(t, []string{srv.URL}, body)
	if _, err := m.Ensure(t.Context(), "model:test", nil); err == nil {
		t.Fatal("an interrupted model must not be installed")
	}
	if maxActive.Load() != modelConnections {
		t.Fatalf("expected four overlapping transfers, got %d", maxActive.Load())
	}
	parts, _ := filepath.Glob(filepath.Join(m.Dir, "downloads", "*", "*.part"))
	if len(parts) == 0 {
		t.Fatal("partial downloads must survive failure")
	}
	interrupted.Store(false)
	restarted := &Manager{Dir: m.Dir, HTTP: srv.Client(), Assets: m.Assets}
	path, err := restarted.Ensure(t.Context(), "model:test", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if !bytes.Equal(got, body) || resumed.Load() == 0 {
		t.Fatalf("parts must resume at their saved offsets and pass checksum: resumed=%d", resumed.Load())
	}
}

func TestModelFallsBackWhenRangesAreIgnored(t *testing.T) {
	for _, probeOnly := range []bool{false, true} {
		t.Run(fmt.Sprint(probeOnly), func(t *testing.T) {
			body := bytes.Repeat([]byte("m"), 2<<20)
			var plainDownloads atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if probeOnly && r.Header.Get("Range") == probeRange {
					start, end := serveRange(w, r, body)
					w.Write(body[start : end+1])
					return
				}
				if r.Header.Get("Range") == "" {
					plainDownloads.Add(1)
				}
				w.Header().Set("Content-Length", fmt.Sprint(len(body)))
				w.Write(body)
			}))
			defer srv.Close()
			m := modelManager(t, []string{srv.URL}, body)
			path, err := m.Ensure(t.Context(), "model:test", nil)
			if err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(path)
			if !bytes.Equal(got, body) || plainDownloads.Load() != 1 {
				t.Fatalf("ignored Range must use one complete download: plain=%d", plainDownloads.Load())
			}
		})
	}
}

func TestModelRejectsCorruptPartsAndRetryRecovers(t *testing.T) {
	body := bytes.Repeat([]byte("m"), 2<<20)
	var invalid atomic.Bool
	invalid.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, end := serveRange(w, r, body)
		if r.Header.Get("Range") != probeRange && invalid.Load() {
			// The range headers are correct but the bytes have been corrupted.
			w.Write(bytes.Repeat([]byte("x"), end-start+1))
			return
		}
		w.Write(body[start : end+1])
	}))
	defer srv.Close()
	m := modelManager(t, []string{srv.URL}, body)
	if _, err := m.Ensure(t.Context(), "model:test", nil); err == nil || !strings.Contains(err.Error(), "校验失败") {
		t.Fatalf("corrupt parts must not be installed: %v", err)
	}
	parts, _ := filepath.Glob(filepath.Join(m.Dir, "downloads", "*", "*.part"))
	if len(parts) != 0 {
		t.Fatal("corrupt parts must be removed so retry can recover")
	}
	invalid.Store(false)
	if _, err := m.Ensure(t.Context(), "model:test", nil); err != nil {
		t.Fatal(err)
	}
}

func TestModelRejectsWrongContentRange(t *testing.T) {
	body := bytes.Repeat([]byte("m"), 2<<20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == probeRange {
			start, end := serveRange(w, r, body)
			w.Write(body[start : end+1])
			return
		}
		// A stale CDN response must not be appended at the requested offset.
		w.Header().Set("Content-Range", fmt.Sprintf("bytes 1-262144/%d", len(body)))
		w.WriteHeader(http.StatusPartialContent)
		w.Write(body[:262144])
	}))
	defer srv.Close()
	m := modelManager(t, []string{srv.URL}, body)
	if _, err := m.Ensure(t.Context(), "model:test", nil); err == nil || !strings.Contains(err.Error(), "分片范围") {
		t.Fatalf("incorrect byte ranges must be rejected: %v", err)
	}
	if _, ok := m.Find("model:test"); ok {
		t.Fatal("an invalid range response must not be installed")
	}
}

func TestModelCancellationPreservesResumeData(t *testing.T) {
	body := bytes.Repeat([]byte("m"), 2<<20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, end := serveRange(w, r, body)
		w.Write(body[start : end+1])
	}))
	defer srv.Close()
	m := modelManager(t, []string{srv.URL}, body)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err := m.Ensure(ctx, "model:test", func(_ string, done, total int64) {
		if done > 128<<10 {
			cancel()
		}
	})
	if err == nil {
		t.Fatal("canceled downloads must not be installed")
	}
	if _, ok := m.Find("model:test"); ok {
		t.Fatal("a canceled model must not be installed")
	}
	parts, _ := filepath.Glob(filepath.Join(m.Dir, "downloads", "*", "*.part"))
	if len(parts) == 0 {
		t.Fatal("canceling must retain partial data for the next launch")
	}
	if _, err := m.Ensure(t.Context(), "model:test", nil); err != nil {
		t.Fatal(err)
	}
}

func TestModelPartRetriesTransientDrop(t *testing.T) {
	oldDelay := modelRetryDelay
	modelRetryDelay = func(int) time.Duration { return time.Millisecond }
	t.Cleanup(func() { modelRetryDelay = oldDelay })

	body := bytes.Repeat([]byte("retry-ok"), 256<<10)
	var dropped atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, end := serveRange(w, r, body)
		if r.Header.Get("Range") != probeRange && start == 0 && !dropped.Swap(true) {
			w.Write(body[start : start+64<<10])
			return
		}
		w.Write(body[start : end+1])
	}))
	defer srv.Close()
	m := modelManager(t, []string{srv.URL}, body)
	path, err := m.Ensure(t.Context(), "model:test", nil)
	if err != nil {
		t.Fatalf("transient drop should recover via part retry: %v", err)
	}
	got, _ := os.ReadFile(path)
	if !bytes.Equal(got, body) {
		t.Fatal("recovered model content mismatch")
	}
}
